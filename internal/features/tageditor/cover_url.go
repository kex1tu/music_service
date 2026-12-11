package tageditor

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	maxCoverImageBytes = 20 << 20
	maxCoverRedirects  = 3
)

func validateCoverURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid cover URL: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.Opaque != "" {
		return nil, fmt.Errorf("cover URL must use HTTPS")
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("cover URL must not contain credentials")
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if host == "" {
		return nil, fmt.Errorf("cover URL host is required")
	}
	if literal, parseErr := netip.ParseAddr(host); parseErr == nil && !isPublicCoverIP(literal) {
		return nil, fmt.Errorf("cover URL host is not publicly routable")
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return nil, fmt.Errorf("cover URL must use the HTTPS port")
	}
	for _, suffix := range []string{"localhost", ".localhost", ".local", ".internal", ".test", ".invalid", ".example"} {
		if host == suffix || strings.HasSuffix(host, suffix) {
			return nil, fmt.Errorf("cover URL host is not publicly routable")
		}
	}
	return parsed, nil
}

func isPublicCoverIP(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	for _, cidr := range []string{
		"100.64.0.0/10",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"2002::/16",
		"2001::/32",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"192.88.99.0/24",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"240.0.0.0/4",
		"2001:db8::/32",
	} {
		prefix, _ := netip.ParsePrefix(cidr)
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func resolvePublicCoverIPs(ctx context.Context, host string) ([]net.IPAddr, error) {
	if literal, err := netip.ParseAddr(host); err == nil {
		if !isPublicCoverIP(literal) {
			return nil, fmt.Errorf("cover URL resolves to a non-public IP address")
		}
		return []net.IPAddr{{IP: net.IP(literal.Unmap().AsSlice())}}, nil
	}

	resolved, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve cover host: %w", err)
	}
	if len(resolved) == 0 {
		return nil, fmt.Errorf("cover host has no IP addresses")
	}
	public := make([]net.IPAddr, 0, len(resolved))
	for _, candidate := range resolved {
		addr, ok := netip.AddrFromSlice(candidate.IP)
		if !ok || !isPublicCoverIP(addr) {
			return nil, fmt.Errorf("cover URL resolves to a non-public IP address")
		}
		public = append(public, net.IPAddr{IP: net.IP(addr.Unmap().AsSlice())})
	}
	return public, nil
}

func (s *Service) safeCoverClient(host string, ips []net.IPAddr) (*http.Client, error) {
	base := s.httpClient
	if base == nil {
		base = &http.Client{Timeout: 10 * time.Second}
	}

	var transport *http.Transport
	switch configured := base.Transport.(type) {
	case nil:
		transport = http.DefaultTransport.(*http.Transport).Clone()
	case *http.Transport:
		transport = configured.Clone()
	default:
		return nil, fmt.Errorf("custom HTTP transport is not supported for safe cover downloads")
	}

	// Do not inherit environment proxies: the request must connect directly to
	// the IP addresses validated above, not to an untrusted proxy target.
	transport.Proxy = nil
	transport.DialTLS = nil
	transport.DialTLSContext = nil
	transport.DisableKeepAlives = true
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		targetHost, targetPort, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(targetHost, host) || targetPort != "443" {
			return nil, fmt.Errorf("unexpected cover dial target")
		}
		var lastErr error
		for _, ip := range ips {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), targetPort))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("cover host has no validated IP addresses")
		}
		return nil, lastErr
	}

	client := *base
	client.Transport = transport
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if client.Timeout <= 0 {
		client.Timeout = 10 * time.Second
	}
	return &client, nil
}

func (s *Service) downloadImage(ctx context.Context, rawURL string) ([]byte, error) {
	currentURL := rawURL
	for redirect := 0; redirect <= maxCoverRedirects; redirect++ {
		target, err := validateCoverURL(currentURL)
		if err != nil {
			return nil, err
		}
		ips, err := resolvePublicCoverIPs(ctx, target.Hostname())
		if err != nil {
			return nil, err
		}
		client, err := s.safeCoverClient(target.Hostname(), ips)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "image/*")
		req.Header.Set("User-Agent", "MusicManager/1.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			location, locationErr := resp.Location()
			_ = resp.Body.Close()
			if locationErr != nil {
				return nil, fmt.Errorf("cover redirect has no valid location")
			}
			if redirect == maxCoverRedirects {
				return nil, fmt.Errorf("too many cover redirects")
			}
			currentURL = target.ResolveReference(location).String()
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("download cover status %d", resp.StatusCode)
		}
		contentType, _, typeErr := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if typeErr != nil || !strings.HasPrefix(strings.ToLower(contentType), "image/") {
			return nil, fmt.Errorf("cover response is not an image")
		}
		if resp.ContentLength > maxCoverImageBytes {
			return nil, fmt.Errorf("cover image exceeds size limit")
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxCoverImageBytes+1))
		if readErr != nil {
			return nil, readErr
		}
		if len(data) == 0 || len(data) > maxCoverImageBytes {
			return nil, fmt.Errorf("cover image is empty or exceeds size limit")
		}
		return data, nil
	}
	return nil, fmt.Errorf("too many cover redirects")
}
