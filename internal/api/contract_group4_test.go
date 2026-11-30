package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"music-manager/internal/db"
)

func TestContract_Group4_RadarAndCatalog(t *testing.T) {
	env := setupContractServer(t)

	// Mock external catalog APIs (Deezer, MusicBrainz, iTunes/Shazam).
	mockCatalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/search/artist"):
			_, _ = io.WriteString(w, `{"data":[{"id":777,"name":"RadarArtist","picture_xl":"https://cdn.example/a.jpg"}]}`)
		case strings.HasPrefix(p, "/artist/777/albums"):
			_, _ = io.WriteString(w, `{"data":[{"id":1234,"title":"New Dawn","cover_xl":"https://cdn.example/c.jpg","release_date":"2026-01-15","record_type":"album","nb_tracks":8,"link":"https://www.deezer.com/album/1234"}]}`)
		case strings.HasPrefix(p, "/search/album"):
			_, _ = io.WriteString(w, `{"data":[{"id":1234,"title":"New Dawn","cover_xl":"https://cdn.example/c.jpg","nb_tracks":8,"artist":{"id":777,"name":"RadarArtist"}}]}`)
		case strings.HasPrefix(p, "/album/1234/tracks"):
			_, _ = io.WriteString(w, `{"data":[{"id":555,"title":"Track One","track_position":1,"disk_number":1,"duration":200,"artist":{"id":777,"name":"RadarArtist"}}]}`)
		case strings.HasPrefix(p, "/album/1234"):
			_, _ = io.WriteString(w, `{
				"id":1234,"title":"New Dawn","cover_xl":"https://cdn.example/c.jpg","release_date":"2026-01-15",
				"label":"Synth Rec","nb_tracks":1,
				"artist":{"id":777,"name":"RadarArtist"},
				"genres":{"data":[{"name":"Electronic"}]},
				"tracks":{"data":[{"id":555,"title":"Track One","track_position":1,"disk_number":1,"duration":200,"isrc":"US1234567890","artist":{"id":777,"name":"RadarArtist"}}]}
			}`)
		case strings.HasPrefix(p, "/release-group"):
			_, _ = io.WriteString(w, `{"release-groups":[]}`)
		case strings.HasPrefix(p, "/release/mbid-rel-1"):
			_, _ = io.WriteString(w, `{
				"id":"mbid-rel-1","title":"New Dawn MB","date":"2026-01-15",
				"artist-credit":[{"artist":{"id":"mbid-art-1","name":"RadarArtist"},"name":"RadarArtist","joinphrase":""}],
				"label-info":[{"label":{"name":"Indie MB"}}],
				"media":[{"position":1,"tracks":[{"id":"t1","position":1,"number":"1","title":"Track One MB","length":210000,"artist-credit":[{"artist":{"id":"mbid-art-1","name":"RadarArtist"},"name":"RadarArtist","joinphrase":""}],"recording":{"id":"rec1","title":"Track One MB","isrcs":["USMB00000001"]}}]}]
			}`)
		case strings.HasPrefix(p, "/release"):
			_, _ = io.WriteString(w, `{
				"releases":[{
					"id":"mbid-rel-1","title":"New Dawn MB","date":"2026-01-15","country":"US","barcode":"123456789",
					"score":99,"track-count":8,
					"artist-credit":[{"name":"RadarArtist","joinphrase":""}],
					"label-info":[{"label":{"name":"Indie MB"}}]
				}]
			}`)
		case strings.HasPrefix(p, "/search"):
			_, _ = io.WriteString(w, `{
				"resultCount":1,
				"results":[{"trackId":909,"trackName":"Heroes","artistName":"David Bowie","collectionName":"Heroes (2017 Remaster)","primaryGenreName":"Rock","releaseDate":"1977-10-14T07:00:00Z","trackNumber":3,"trackTimeMillis":367000,"artworkUrl100":"https://is1-ssl.mzstatic.com/image/thumb/100x100bb.jpg"}]
			}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	defer mockCatalog.Close()

	env.deezerClient.SetBaseURL(mockCatalog.URL)
	env.mbClient.SetBaseURL(mockCatalog.URL)
	env.mbClient.SetCoverArtBaseURL(mockCatalog.URL)
	env.itunesClient.SetBaseURL(mockCatalog.URL)

	// 1. Unauthenticated -> 401 text/plain on all 13 Group 4 routes.
	unauthRoutes := []struct{ method, path string }{
		{"GET", "/api/radar/feed"},
		{"GET", "/api/radar/unread-count"},
		{"GET", "/api/radar/artists"},
		{"POST", "/api/radar/artists/RadarArtist/custom-links"},
		{"GET", "/api/radar/artists/RadarArtist/discography"},
		{"POST", "/api/radar/scan"},
		{"GET", "/api/radar/progress"},
		{"POST", "/api/radar/cancel"},
		{"POST", "/api/radar/releases/1/status"},
		{"GET", "/api/catalog/search?query=Heroes"},
		{"GET", "/api/catalog/deezer/album/1234"},
		{"GET", "/api/catalog/musicbrainz/release/mbid-rel-1"},
		{"GET", "/api/catalog/shazam/track/Heroes"},
	}
	for _, tc := range unauthRoutes {
		resp := env.doReq(t, tc.method, tc.path, nil, nil)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s without auth: got %d, want 401 (body=%s)", tc.method, tc.path, resp.StatusCode, string(body))
		}
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") {
			t.Fatalf("%s %s 401 content-type = %q, want text/plain", tc.method, tc.path, resp.Header.Get("Content-Type"))
		}
	}

	// Seed indexed track so tracked artist exists, plus one radar release in DB.
	relTrack := "RadarArtist/Initial Album/01. Intro.mp3"
	absTrack := createTestMP3File(t, env.musicSb, relTrack, "RadarArtist", "Initial Album", "Intro", 1)
	if err := env.scanner.IndexFile(absTrack, relTrack); err != nil {
		t.Fatal(err)
	}
	if err := env.database.UpsertTrackedArtist(context.Background(), "RadarArtist"); err != nil {
		t.Fatal(err)
	}
	rel := &db.RadarReleaseEntity{
		ArtistName:  "RadarArtist",
		Title:       "Seed Radar Single",
		ReleaseType: "single",
		ReleaseDate: "2026-02-01",
		Year:        2026,
		CoverURL:    "https://cdn.example/seed.jpg",
		TrackCount:  1,
		DeezerID:    "999001",
		SourceURL:   "https://www.deezer.com/album/999001",
		Status:      "new",
		IsRadar:     true,
	}
	if err := env.database.UpsertRadarRelease(context.Background(), rel); err != nil {
		t.Fatal(err)
	}

	// 2. GET /api/radar/unread-count -> 200
	resp := env.doReq(t, http.MethodGet, "/api/radar/unread-count", nil, env.adminCookie)
	var unreadBody struct {
		Unread int `json:"unread"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&unreadBody); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || unreadBody.Unread < 1 {
		t.Fatalf("GET /api/radar/unread-count = %d unread=%d, want 200 >=1", resp.StatusCode, unreadBody.Unread)
	}

	// 3. GET /api/radar/feed (check default clamping page=0&limit=0 -> page=1&limit=30)
	resp = env.doReq(t, http.MethodGet, "/api/radar/feed?type=all&search=Seed&page=0&limit=0", nil, env.adminCookie)
	var feedBody struct {
		Items  []db.RadarReleaseEntity `json:"items"`
		Total  int                     `json:"total"`
		Page   int                     `json:"page"`
		Limit  int                     `json:"limit"`
		Unread int                     `json:"unread"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&feedBody); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || feedBody.Page != 1 || feedBody.Limit != 30 || len(feedBody.Items) == 0 {
		t.Fatalf("GET /api/radar/feed got status=%d page=%d limit=%d len=%d", resp.StatusCode, feedBody.Page, feedBody.Limit, len(feedBody.Items))
	}
	seededID := feedBody.Items[0].ID

	// 4. GET /api/radar/artists
	resp = env.doReq(t, http.MethodGet, "/api/radar/artists?search=Radar", nil, env.adminCookie)
	var artistsBody struct {
		Items []db.TrackedArtistEntity `json:"items"`
		Total int                      `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&artistsBody); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(artistsBody.Items) == 0 {
		t.Fatalf("GET /api/radar/artists status=%d total=%d", resp.StatusCode, artistsBody.Total)
	}
	artistID := artistsBody.Items[0].ArtistID

	// 5. GET /api/radar/artists/{name}/discography
	escArtist := url.PathEscape("RadarArtist")
	resp = env.doReq(t, http.MethodGet, fmt.Sprintf("/api/radar/artists/%s/discography?artist_id=%d", escArtist, artistID), nil, env.adminCookie)
	var discogBody struct {
		Artist   string                  `json:"artist"`
		Tracked  *db.TrackedArtistEntity `json:"tracked"`
		Releases []db.RadarReleaseEntity `json:"releases"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&discogBody); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || discogBody.Artist != "RadarArtist" || discogBody.Tracked == nil {
		t.Fatalf("GET discography status=%d artist=%q tracked=%v", resp.StatusCode, discogBody.Artist, discogBody.Tracked != nil)
	}

	// 6. POST /api/radar/artists/{name}/custom-links -> 400, 404, 200
	for _, tc := range []struct {
		name string
		path string
		body string
		want int
	}{
		{"bad json", fmt.Sprintf("/api/radar/artists/%s/custom-links", escArtist), "{", http.StatusBadRequest},
		{"unknown name", "/api/radar/artists/NoSuchArtistXYZ/custom-links", `{"deezer_id":"1"}`, http.StatusInternalServerError},
		{"not found id", "/api/radar/artists/NoSuchArtistXYZ/custom-links", `{"artist_id":999999,"deezer_id":"1"}`, http.StatusNotFound},
		{"ok", fmt.Sprintf("/api/radar/artists/%s/custom-links", escArtist), fmt.Sprintf(`{"artist_id":%d,"alias":"RadarAlt","deezer_id":"777"}`, artistID), http.StatusOK},
	} {
		r := env.doReq(t, http.MethodPost, tc.path, []byte(tc.body), env.adminCookie)
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != tc.want {
			t.Fatalf("custom-links (%s): got %d, want %d (%s)", tc.name, r.StatusCode, tc.want, string(b))
		}
	}

	// 7. POST /api/radar/releases/{id}/status -> 400, 404, 200
	for _, tc := range []struct {
		path string
		body string
		want int
	}{
		{"/api/radar/releases/notanid/status", `{"status":"ignored"}`, http.StatusBadRequest},
		{fmt.Sprintf("/api/radar/releases/%d/status", seededID), `{"status":"invalid_state"}`, http.StatusBadRequest},
		{"/api/radar/releases/9999999/status", `{"status":"ignored"}`, http.StatusNotFound},
		{fmt.Sprintf("/api/radar/releases/%d/status", seededID), `{"status":"ignored"}`, http.StatusOK},
	} {
		r := env.doReq(t, http.MethodPost, tc.path, []byte(tc.body), env.adminCookie)
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != tc.want {
			t.Fatalf("set release status (%s %s): got %d, want %d (%s)", tc.path, tc.body, r.StatusCode, tc.want, string(b))
		}
	}

	// 8. POST /api/radar/scan -> 404 (missing artist_id), 200 single artist, 200 full scan
	resp = env.doReq(t, http.MethodPost, "/api/radar/scan", []byte(`{"artist_id":999999}`), env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("scan missing artist_id: got %d, want 404", resp.StatusCode)
	}

	resp = env.doReq(t, http.MethodPost, "/api/radar/scan", []byte(fmt.Sprintf(`{"artist_id":%d}`, artistID)), env.adminCookie)
	var singleScan struct {
		ArtistName      string `json:"artist_name"`
		TotalDiscovered int    `json:"total_discovered"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&singleScan); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || singleScan.ArtistName != "RadarArtist" || singleScan.TotalDiscovered < 1 {
		t.Fatalf("single scan status=%d body=%+v", resp.StatusCode, singleScan)
	}

	resp = env.doReq(t, http.MethodPost, "/api/radar/scan", []byte(`{}`), env.adminCookie)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"started"`) {
		t.Fatalf("full scan: got %d (%s)", resp.StatusCode, string(b))
	}

	// 9. GET /api/radar/progress & POST /api/radar/cancel
	resp = env.doReq(t, http.MethodGet, "/api/radar/progress", nil, env.adminCookie)
	var prog map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&prog); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/radar/progress = %d", resp.StatusCode)
	}
	if _, ok := prog["is_running"]; !ok {
		t.Fatalf("progress missing is_running field: %v", prog)
	}

	resp = env.doReq(t, http.MethodPost, "/api/radar/cancel", nil, env.adminCookie)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"cancelled"`) {
		t.Fatalf("cancel scan: got %d (%s)", resp.StatusCode, string(b))
	}

	// 10. Catalog endpoints
	resp = env.doReq(t, http.MethodGet, "/api/catalog/search", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("catalog search empty params: got %d, want 400", resp.StatusCode)
	}

	resp = env.doReq(t, http.MethodGet, "/api/catalog/search?query=Heroes", nil, env.adminCookie)
	var catSearch struct {
		Query  string `json:"query"`
		Deezer struct {
			Count int `json:"count"`
		} `json:"deezer"`
		Shazam struct {
			Count int `json:"count"`
		} `json:"shazam"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&catSearch); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || catSearch.Query != "Heroes" || catSearch.Deezer.Count != 1 || catSearch.Shazam.Count != 1 {
		t.Fatalf("catalog search got status=%d body=%+v", resp.StatusCode, catSearch)
	}

	resp = env.doReq(t, http.MethodGet, "/api/catalog/deezer/album/1234", nil, env.adminCookie)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"source":"deezer"`) {
		t.Fatalf("catalog deezer album = %d (%s)", resp.StatusCode, string(b))
	}

	resp = env.doReq(t, http.MethodGet, "/api/catalog/musicbrainz/release/mbid-rel-1", nil, env.adminCookie)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"source":"musicbrainz"`) {
		t.Fatalf("catalog mb release = %d (%s)", resp.StatusCode, string(b))
	}

	// Shazam track: 403 traversal, 404 missing file, 500 empty id/query, 200 match
	resp = env.doReq(t, http.MethodGet, "/api/catalog/shazam/track/x?audio_path=../../etc/passwd", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("shazam traversal: got %d, want 403", resp.StatusCode)
	}

	resp = env.doReq(t, http.MethodGet, "/api/catalog/shazam/track/x?audio_path=missing.mp3", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("shazam missing file: got %d, want 404", resp.StatusCode)
	}

	resp = env.doReq(t, http.MethodGet, "/api/catalog/shazam/track/%20", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("shazam empty trimmed id: got %d, want 500", resp.StatusCode)
	}

	resp = env.doReq(t, http.MethodGet, "/api/catalog/shazam/track/Heroes", nil, env.adminCookie)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"source":"shazam"`) {
		t.Fatalf("shazam match: got %d (%s)", resp.StatusCode, string(b))
	}
}
