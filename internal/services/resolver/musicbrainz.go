package resolver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"music-manager/internal/db"
)

const (
	defaultMusicBrainzBaseURL  = "https://musicbrainz.org/ws/2"
	defaultCoverArtBaseURL     = "https://coverartarchive.org/release"
	defaultMusicBrainzUserAgnt = "MusicManager/1.0 (contact@verymad.net)"
)

// MusicBrainzClient осуществляет запросы к MusicBrainz API v2 и Cover Art Archive.
type MusicBrainzClient struct {
	baseURL         string
	coverArtBaseURL string
	client          *http.Client
	userAgent       string
	requestSlot     chan struct{}
	lastRequest     time.Time
	minInterval     time.Duration
	cacheMu         sync.RWMutex
	cache           map[string]mbCacheEntry
}

type mbCacheEntry struct {
	data      any
	expiresAt time.Time
}

// NewMusicBrainzClient создает новый экземпляр клиента MusicBrainz.
func NewMusicBrainzClient(token string) *MusicBrainzClient {
	_ = token // Source compatibility with existing callers; public API is anonymous.
	return &MusicBrainzClient{
		baseURL:         defaultMusicBrainzBaseURL,
		coverArtBaseURL: defaultCoverArtBaseURL,
		client:          &http.Client{Timeout: 12 * time.Second},
		userAgent:       defaultMusicBrainzUserAgnt,
		minInterval:     time.Second,
		requestSlot:     make(chan struct{}, 1),
		cache:           make(map[string]mbCacheEntry),
	}
}

func (c *MusicBrainzClient) SetBaseURL(u string) { c.baseURL = strings.TrimRight(u, "/") }
func (c *MusicBrainzClient) SetCoverArtBaseURL(u string) {
	c.coverArtBaseURL = strings.TrimRight(u, "/")
}

func (c *MusicBrainzClient) waitRateLimit(ctx context.Context) error {
	if c.lastRequest.IsZero() {
		return ctx.Err()
	}
	wait := c.minInterval - time.Since(c.lastRequest)
	if wait <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// doRequest holds the shared permit through the HTTP response headers. A
// cancelled caller can leave the queue without consuming the next slot.
func (c *MusicBrainzClient) doRequest(ctx context.Context, client *http.Client, req *http.Request) (*http.Response, error) {
	select {
	case c.requestSlot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.requestSlot }()
	if err := c.waitRateLimit(ctx); err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	c.lastRequest = time.Now()
	return resp, err
}

// MusicBrainz Raw API Response Types

type MusicBrainzArtist struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Disambiguation string `json:"disambiguation,omitempty"`
	Score          int    `json:"score"`
}

// SearchArtists returns public artist identities for discography lookups.
func (c *MusicBrainzClient) SearchArtists(ctx context.Context, query string) ([]MusicBrainzArtist, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	key := "artists:" + query
	c.cacheMu.RLock()
	entry, ok := c.cache[key]
	c.cacheMu.RUnlock()
	if ok && time.Now().Before(entry.expiresAt) {
		return entry.data.([]MusicBrainzArtist), nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/artist?query=%s&fmt=json&limit=15", c.baseURL, url.QueryEscape(query)), nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)
	resp, err := c.doRequest(ctx, c.client, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("musicbrainz artist search failed with status %d", resp.StatusCode)
	}
	var data struct {
		Artists []MusicBrainzArtist `json:"artists"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	c.cacheMu.Lock()
	c.cache[key] = mbCacheEntry{data: data.Artists, expiresAt: time.Now().Add(5 * time.Minute)}
	c.cacheMu.Unlock()
	return data.Artists, nil
}

type mbArtistCredit struct {
	Name       string `json:"name"`
	Joinphrase string `json:"joinphrase"`
	Artist     struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"artist"`
}

type mbCoverArtArchive struct {
	Front   bool `json:"front"`
	Back    bool `json:"back"`
	Count   int  `json:"count"`
	Artwork bool `json:"artwork"`
}

type mbReleaseSearchItem struct {
	ID              string            `json:"id"`
	Score           int               `json:"score"`
	Title           string            `json:"title"`
	Status          string            `json:"status"`
	Date            string            `json:"date"`
	Country         string            `json:"country"`
	Barcode         string            `json:"barcode"`
	TrackCount      int               `json:"track-count"`
	ArtistCredit    []mbArtistCredit  `json:"artist-credit"`
	CoverArtArchive mbCoverArtArchive `json:"cover-art-archive"`
	LabelInfo       []struct {
		Label struct {
			Name string `json:"name"`
		} `json:"label"`
	} `json:"label-info"`
}

type mbReleaseSearchResponse struct {
	Count    int                   `json:"count"`
	Releases []mbReleaseSearchItem `json:"releases"`
}

type mbTrackRecording struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Length int      `json:"length"`
	ISRCs  []string `json:"isrcs,omitempty"`
}

type mbTrack struct {
	ID           string           `json:"id"`
	Number       string           `json:"number"`
	Position     int              `json:"position"`
	Title        string           `json:"title"`
	Length       int              `json:"length"` // Длительность в миллисекундах
	ArtistCredit []mbArtistCredit `json:"artist-credit"`
	Recording    mbTrackRecording `json:"recording"`
}

type mbMedium struct {
	Position   int       `json:"position"` // Номер диска
	Format     string    `json:"format"`
	TrackCount int       `json:"track-count"`
	Tracks     []mbTrack `json:"tracks"`
}

type mbReleaseDetailsResponse struct {
	ID              string            `json:"id"`
	Title           string            `json:"title"`
	Date            string            `json:"date"`
	Country         string            `json:"country"`
	Barcode         string            `json:"barcode"`
	ArtistCredit    []mbArtistCredit  `json:"artist-credit"`
	CoverArtArchive mbCoverArtArchive `json:"cover-art-archive"`
	Media           []mbMedium        `json:"media"`
	Genres          []struct {
		Name string `json:"name"`
	} `json:"genres"`
	LabelInfo []struct {
		Label struct {
			Name string `json:"name"`
		} `json:"label"`
	} `json:"label-info"`
}

// SearchReleases ищет релизы по текстовому запросу в каталоге MusicBrainz.
func (c *MusicBrainzClient) SearchReleases(ctx context.Context, query string) ([]CatalogReleaseSummary, error) {
	return c.searchReleases(ctx, query, c.client)
}

// SearchReleasesWithClient uses the shared MusicBrainz limiter with an injected HTTP client.
func (c *MusicBrainzClient) SearchReleasesWithClient(ctx context.Context, query string, client *http.Client) ([]CatalogReleaseSummary, error) {
	return c.searchReleases(ctx, query, client)
}

func (c *MusicBrainzClient) searchReleases(ctx context.Context, query string, client *http.Client) ([]CatalogReleaseSummary, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}

	cacheKey := "search:" + q
	c.cacheMu.RLock()
	if entry, ok := c.cache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
		c.cacheMu.RUnlock()
		if res, ok := entry.data.([]CatalogReleaseSummary); ok {
			return res, nil
		}
	}
	c.cacheMu.RUnlock()

	reqURL := fmt.Sprintf("%s/release?query=%s&fmt=json&limit=15", c.baseURL, url.QueryEscape(q))
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("mb request create: %w", err)
	}

	c.setHeaders(req)

	resp, err := c.doRequest(ctx, client, req)
	if err != nil {
		return nil, fmt.Errorf("mb search do: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("mb search failed (status %d): %s", resp.StatusCode, string(body))
	}

	var searchResp mbReleaseSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("mb search decode: %w", err)
	}

	summaries := make([]CatalogReleaseSummary, 0, len(searchResp.Releases))
	for _, rel := range searchResp.Releases {
		artistName := formatArtistCredit(rel.ArtistCredit)
		year := parseYear(rel.Date)

		var labelName string
		if len(rel.LabelInfo) > 0 && rel.LabelInfo[0].Label.Name != "" {
			labelName = rel.LabelInfo[0].Label.Name
		}

		coverURL := ""
		if rel.CoverArtArchive.Front || rel.CoverArtArchive.Count > 0 {
			coverURL = fmt.Sprintf("%s/%s/front-500.jpg", c.coverArtBaseURL, rel.ID)
		}

		summaries = append(summaries, CatalogReleaseSummary{
			ID:         rel.ID,
			Source:     "musicbrainz",
			Title:      rel.Title,
			Artist:     artistName,
			CoverURL:   coverURL,
			Year:       year,
			Date:       rel.Date,
			TrackCount: rel.TrackCount,
			Label:      labelName,
			Country:    rel.Country,
			Barcode:    rel.Barcode,
			Score:      rel.Score,
		})
	}

	c.cacheMu.Lock()
	c.cache[cacheKey] = mbCacheEntry{
		data:      summaries,
		expiresAt: time.Now().Add(5 * time.Minute),
	}
	c.cacheMu.Unlock()

	return summaries, nil
}

// GetRelease загружает подробные метаданные релиза с треклистом.
func (c *MusicBrainzClient) GetRelease(ctx context.Context, mbid string) (*CatalogReleaseDetails, error) {
	mbid = strings.TrimSpace(mbid)
	if mbid == "" {
		return nil, fmt.Errorf("empty release mbid")
	}

	cacheKey := "release:" + mbid
	c.cacheMu.RLock()
	if entry, ok := c.cache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
		c.cacheMu.RUnlock()
		if res, ok := entry.data.(*CatalogReleaseDetails); ok {
			return res, nil
		}
	}
	c.cacheMu.RUnlock()

	reqURL := fmt.Sprintf("%s/release/%s?inc=recordings+artist-credits+genres+labels+media&fmt=json", c.baseURL, url.PathEscape(mbid))
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("mb release request create: %w", err)
	}

	c.setHeaders(req)

	resp, err := c.doRequest(ctx, c.client, req)
	if err != nil {
		return nil, fmt.Errorf("mb get release do: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("mb release failed (status %d): %s", resp.StatusCode, string(body))
	}

	var detailsResp mbReleaseDetailsResponse
	if err := json.NewDecoder(resp.Body).Decode(&detailsResp); err != nil {
		return nil, fmt.Errorf("mb release decode: %w", err)
	}

	releaseArtist := formatArtistCredit(detailsResp.ArtistCredit)
	year := parseYear(detailsResp.Date)

	var labelName string
	if len(detailsResp.LabelInfo) > 0 && detailsResp.LabelInfo[0].Label.Name != "" {
		labelName = detailsResp.LabelInfo[0].Label.Name
	}

	var genreNames []string
	for _, g := range detailsResp.Genres {
		if g.Name != "" {
			genreNames = append(genreNames, g.Name)
		}
	}
	primaryGenre := ""
	if len(genreNames) > 0 {
		primaryGenre = genreNames[0]
	}

	coverURL := ""
	if detailsResp.CoverArtArchive.Front || detailsResp.CoverArtArchive.Count > 0 {
		coverURL = fmt.Sprintf("%s/%s/front-500.jpg", c.coverArtBaseURL, detailsResp.ID)
	}

	var tracks []CatalogTrackDetail
	posCounter := 1

	for _, medium := range detailsResp.Media {
		discNum := medium.Position
		if discNum <= 0 {
			discNum = 1
		}

		for _, t := range medium.Tracks {
			tArtist := formatArtistCredit(t.ArtistCredit)
			if tArtist == "" {
				tArtist = releaseArtist
			}

			artistList := extractArtistList(t.ArtistCredit)
			if len(artistList) == 0 && tArtist != "" {
				artistList = strings.Split(tArtist, "\\\\")
			}

			trackNum := t.Position
			if trackNum <= 0 {
				if parsedNum, err := strconv.Atoi(t.Number); err == nil {
					trackNum = parsedNum
				} else {
					trackNum = posCounter
				}
			}

			durSec := t.Length / 1000
			if durSec == 0 && t.Recording.Length > 0 {
				durSec = t.Recording.Length / 1000
			}

			isrc := ""
			if len(t.Recording.ISRCs) > 0 {
				isrc = t.Recording.ISRCs[0]
			}

			tracks = append(tracks, CatalogTrackDetail{
				Position:     posCounter,
				TrackNumber:  trackNum,
				DiscNumber:   discNum,
				Title:        t.Title,
				Artist:       tArtist,
				Artists:      artistList,
				Duration:     durSec,
				DurationMs:   t.Length,
				ISRC:         isrc,
				ReleaseTitle: detailsResp.Title,
			})
			posCounter++
		}
	}

	res := &CatalogReleaseDetails{
		ID:         detailsResp.ID,
		Source:     "musicbrainz",
		Title:      detailsResp.Title,
		Artist:     releaseArtist,
		CoverURL:   coverURL,
		Year:       year,
		Date:       detailsResp.Date,
		Genre:      primaryGenre,
		Genres:     genreNames,
		Label:      labelName,
		TrackCount: len(tracks),
		Tracks:     tracks,
	}

	c.cacheMu.Lock()
	c.cache[cacheKey] = mbCacheEntry{
		data:      res,
		expiresAt: time.Now().Add(5 * time.Minute),
	}
	c.cacheMu.Unlock()

	return res, nil
}

func (c *MusicBrainzClient) setHeaders(req *http.Request) {
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
}

// formatArtistCredit объединяет имена артистов с разделителем "\\" (инвариант проекта для фронтенда).
func formatArtistCredit(credits []mbArtistCredit) string {
	if len(credits) == 0 {
		return ""
	}
	var names []string
	for _, ac := range credits {
		name := strings.TrimSpace(ac.Name)
		if name == "" {
			name = strings.TrimSpace(ac.Artist.Name)
		}
		if name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, "\\\\")
}

// extractArtistList возвращает срез отдельных имен артистов.
func extractArtistList(credits []mbArtistCredit) []string {
	var list []string
	for _, ac := range credits {
		name := strings.TrimSpace(ac.Name)
		if name == "" {
			name = strings.TrimSpace(ac.Artist.Name)
		}
		if name != "" {
			list = append(list, name)
		}
	}
	return list
}

func parseYear(dateStr string) int {
	dateStr = strings.TrimSpace(dateStr)
	if len(dateStr) >= 4 {
		if y, err := strconv.Atoi(dateStr[:4]); err == nil && y > 1800 && y < 2100 {
			return y
		}
	}
	return 0
}

// GetArtistReleaseGroups запрашивает дискографию релиз-групп артиста.
func (c *MusicBrainzClient) GetArtistReleaseGroups(ctx context.Context, mbid string) ([]CatalogReleaseSummary, error) {
	mbid = strings.TrimSpace(mbid)
	if mbid == "" {
		return nil, fmt.Errorf("mbid cannot be empty")
	}

	cacheKey := "artist-release-groups:" + mbid
	c.cacheMu.RLock()
	if entry, ok := c.cache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
		c.cacheMu.RUnlock()
		if cached, ok := entry.data.([]CatalogReleaseSummary); ok {
			return cached, nil
		}
	}
	c.cacheMu.RUnlock()

	reqURL := fmt.Sprintf("%s/release-group?artist=%s&type=album|ep|single|compilation&inc=artist-credits+url-rels&limit=100&fmt=json", c.baseURL, url.PathEscape(mbid))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)

	resp, err := c.doRequest(ctx, c.client, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("musicbrainz request failed with status %d", resp.StatusCode)
	}

	var data struct {
		ReleaseGroups []struct {
			ID               string           `json:"id"`
			Title            string           `json:"title"`
			PrimaryType      string           `json:"primary-type"`
			SecondaryTypes   []string         `json:"secondary-types"`
			FirstReleaseDate string           `json:"first-release-date"`
			ArtistCredit     []mbArtistCredit `json:"artist-credit"`
			Relations        []struct {
				URL struct {
					Resource string `json:"resource"`
				} `json:"url"`
			} `json:"relations"`
		} `json:"release-groups"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}

	results := make([]CatalogReleaseSummary, 0, len(data.ReleaseGroups))
	for _, rg := range data.ReleaseGroups {
		artist := formatArtistCredit(rg.ArtistCredit)
		year := parseYear(rg.FirstReleaseDate)
		releaseType := strings.ToLower(rg.PrimaryType)
		for _, secondary := range rg.SecondaryTypes {
			if strings.EqualFold(secondary, "compilation") {
				releaseType = "compilation"
				break
			}
		}
		summary := CatalogReleaseSummary{
			ID:          rg.ID,
			ReleaseType: releaseType,
			Source:      "musicbrainz",
			Title:       rg.Title,
			Artist:      artist,
			Year:        year,
			Date:        rg.FirstReleaseDate,
		}
		summary.ProviderCredits = make([]db.RadarCredit, 0, len(rg.ArtistCredit))
		for _, credit := range rg.ArtistCredit {
			name := strings.TrimSpace(credit.Name)
			if name == "" {
				name = strings.TrimSpace(credit.Artist.Name)
			}
			if name != "" {
				summary.ProviderCredits = append(summary.ProviderCredits, db.RadarCredit{Name: name, ExternalID: credit.Artist.ID})
			}
		}
		for _, relation := range rg.Relations {
			summary.DeezerAlbumLinks = append(summary.DeezerAlbumLinks, relation.URL.Resource)
		}
		results = append(results, summary)
	}
	c.cacheMu.Lock()
	c.cache[cacheKey] = mbCacheEntry{data: results, expiresAt: time.Now().Add(5 * time.Minute)}
	c.cacheMu.Unlock()
	return results, nil
}
