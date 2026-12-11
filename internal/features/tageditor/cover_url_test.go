package tageditor

import (
	"net/netip"
	"testing"
)

func TestValidateCoverURL(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"http://images.example.com/cover.jpg",
		"https://127.0.0.1/cover.jpg",
		"https://[::1]/cover.jpg",
		"https://user:pass@images.example.com/cover.jpg",
		"https://images.example.com:8443/cover.jpg",
		"https://metadata.google.internal/computeMetadata/v1/",
		"https://localhost/cover.jpg",
	} {
		t.Run(raw, func(t *testing.T) {
			if _, err := validateCoverURL(raw); err == nil {
				t.Fatalf("validateCoverURL(%q) unexpectedly succeeded", raw)
			}
		})
	}
	if _, err := validateCoverURL("https://images.example.com/covers/album.jpg"); err != nil {
		t.Fatalf("public HTTPS URL rejected: %v", err)
	}
}

func TestIsPublicCoverIP(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"0.0.0.0",
		"10.0.0.1",
		"100.64.0.1",
		"127.0.0.1",
		"169.254.169.254",
		"172.16.0.1",
		"192.168.1.1",
		"192.0.2.1",
		"198.18.0.1",
		"203.0.113.1",
		"224.0.0.1",
		"::",
		"::1",
		"fc00::1",
		"fe80::1",
		"2001:db8::1",
	} {
		t.Run(raw, func(t *testing.T) {
			ip := netip.MustParseAddr(raw)
			if isPublicCoverIP(ip) {
				t.Fatalf("%s unexpectedly accepted as public", raw)
			}
		})
	}
	for _, raw := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		t.Run(raw, func(t *testing.T) {
			ip := netip.MustParseAddr(raw)
			if !isPublicCoverIP(ip) {
				t.Fatalf("%s unexpectedly rejected as public", raw)
			}
		})
	}
}
