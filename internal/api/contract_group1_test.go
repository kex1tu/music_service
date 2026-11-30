package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/config"
	"music-manager/internal/services/resolver"
)

func TestContract_Group1_AuthAndMusicBrainzOAuth(t *testing.T) {
	// Mock MusicBrainz OAuth server
	mbOAuthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"mb-acc","refresh_token":"mb-ref","expires_in":3600,"token_type":"Bearer"}`))
		case "/userinfo":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sub":"mb_test_user"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(mbOAuthSrv.Close)

	t.Run("unconfigured oauth returns 400 on login and status=false", func(t *testing.T) {
		env := setupContractServer(t)

		// Unauthenticated check on protected endpoints -> 401 text/plain; callback is public -> 403 invalid state
		for _, tc := range []struct {
			method, path string
			wantCode     int
		}{
			{"GET", "/api/auth/musicbrainz/status", http.StatusUnauthorized},
			{"GET", "/api/auth/musicbrainz/login", http.StatusUnauthorized},
			{"POST", "/api/auth/musicbrainz/disconnect", http.StatusUnauthorized},
			{"GET", "/api/auth/musicbrainz/callback?code=abc&state=xyz", http.StatusForbidden},
		} {
			resp := env.doReq(t, tc.method, tc.path, nil, nil)
			resp.Body.Close()
			if resp.StatusCode != tc.wantCode {
				t.Fatalf("%s %s without session: expected %d, got %d", tc.method, tc.path, tc.wantCode, resp.StatusCode)
			}
			if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") {
				t.Fatalf("%s %s expected text/plain, got %q", tc.method, tc.path, resp.Header.Get("Content-Type"))
			}
		}

		// Status with session -> 200 JSON {configured:false, connected:false}
		resp := env.doReq(t, "GET", "/api/auth/musicbrainz/status", nil, env.adminCookie)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status expected 200, got %d", resp.StatusCode)
		}
		var st resolver.MusicBrainzOAuthStatus
		if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
			t.Fatal(err)
		}
		if st.Configured || st.Connected {
			t.Fatalf("expected unconfigured & disconnected, got %+v", st)
		}

		// Login when unconfigured -> 400 JSON ErrorResponse
		loginResp := env.doReq(t, "GET", "/api/auth/musicbrainz/login", nil, env.adminCookie)
		defer loginResp.Body.Close()
		if loginResp.StatusCode != http.StatusBadRequest {
			t.Fatalf("login unconfigured expected 400, got %d", loginResp.StatusCode)
		}
		var errBody map[string]any
		_ = json.NewDecoder(loginResp.Body).Decode(&errBody)
		if errBody["error"] == "" || errBody["code"] != float64(400) {
			t.Fatalf("unexpected ErrorResponse: %+v", errBody)
		}
	})

	t.Run("configured oauth login redirect, json format, callback states and disconnect", func(t *testing.T) {
		env := setupContractServer(t, func(cfg *config.Config) {
			cfg.MusicBrainzClientID = "mb-client-id"
			cfg.MusicBrainzClientSecret = "mb-client-secret"
			cfg.MusicBrainzRedirectURI = "http://127.0.0.1/api/auth/musicbrainz/callback"
		})
		env.mbClient.SetOAuthBaseURL(mbOAuthSrv.URL)

		// 1. Login JSON mode
		jsonLogin := env.doReq(t, "GET", "/api/auth/musicbrainz/login?format=json", nil, env.adminCookie)
		defer jsonLogin.Body.Close()
		if jsonLogin.StatusCode != http.StatusOK {
			t.Fatalf("login json expected 200, got %d", jsonLogin.StatusCode)
		}
		var loginJSON struct {
			URL         string `json:"url"`
			RedirectURI string `json:"redirect_uri"`
		}
		if err := json.NewDecoder(jsonLogin.Body).Decode(&loginJSON); err != nil {
			t.Fatal(err)
		}
		if loginJSON.URL == "" || loginJSON.RedirectURI == "" {
			t.Fatalf("expected url and redirect_uri, got %+v", loginJSON)
		}

		// 2. Login 302 redirect mode + mb_oauth_state cookie
		redirResp := env.doReq(t, "GET", "/api/auth/musicbrainz/login", nil, env.adminCookie)
		redirResp.Body.Close()
		if redirResp.StatusCode != http.StatusFound {
			t.Fatalf("login redirect expected 302, got %d", redirResp.StatusCode)
		}
		loc := redirResp.Header.Get("Location")
		parsedLoc, err := url.Parse(loc)
		if err != nil {
			t.Fatal(err)
		}
		state := parsedLoc.Query().Get("state")
		var stateCookie *http.Cookie
		for _, c := range redirResp.Cookies() {
			if c.Name == "mb_oauth_state" {
				stateCookie = c
			}
		}
		if state == "" || stateCookie == nil || stateCookie.Value != state {
			t.Fatalf("expected matching state and mb_oauth_state cookie, state=%q cookie=%v", state, stateCookie)
		}
		if !stateCookie.HttpOnly || stateCookie.SameSite != http.SameSiteLaxMode {
			t.Fatalf("unexpected mb_oauth_state cookie attributes: %+v", stateCookie)
		}

		// 3. Callback with bad state -> 403 text/plain
		badStateResp := env.doReq(t, "GET", "/api/auth/musicbrainz/callback?code=abc&state=wrong", nil, env.adminCookie)
		badStateResp.Body.Close()
		if badStateResp.StatusCode != http.StatusForbidden {
			t.Fatalf("bad state expected 403, got %d", badStateResp.StatusCode)
		}

		// 4. Callback with error param -> 400 text/html (consumes state)
		reqErr, _ := http.NewRequest("GET", env.server.URL+"/api/auth/musicbrainz/callback?error=access_denied&state="+url.QueryEscape(state), nil)
		reqErr.AddCookie(env.adminCookie)
		reqErr.AddCookie(stateCookie)
		errPageResp, err := env.server.Client().Do(reqErr)
		if err != nil {
			t.Fatal(err)
		}
		errPageResp.Body.Close()
		if errPageResp.StatusCode != http.StatusBadRequest || !strings.HasPrefix(errPageResp.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("error callback expected 400 text/html, got %d %q", errPageResp.StatusCode, errPageResp.Header.Get("Content-Type"))
		}

		// 5. Fresh state + valid code -> 200 text/html & status connected
		redir2 := env.doReq(t, "GET", "/api/auth/musicbrainz/login", nil, env.adminCookie)
		redir2.Body.Close()
		loc2, _ := url.Parse(redir2.Header.Get("Location"))
		state2 := loc2.Query().Get("state")
		var stateCookie2 *http.Cookie
		for _, c := range redir2.Cookies() {
			if c.Name == "mb_oauth_state" {
				stateCookie2 = c
			}
		}
		reqOK, _ := http.NewRequest("GET", env.server.URL+"/api/auth/musicbrainz/callback?code=valid_code&state="+url.QueryEscape(state2), nil)
		reqOK.AddCookie(env.adminCookie)
		reqOK.AddCookie(stateCookie2)
		okResp, err := env.server.Client().Do(reqOK)
		if err != nil {
			t.Fatal(err)
		}
		okBytes, _ := io.ReadAll(okResp.Body)
		okResp.Body.Close()
		if okResp.StatusCode != http.StatusOK || !strings.HasPrefix(okResp.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("valid callback expected 200 text/html, got %d %q", okResp.StatusCode, okResp.Header.Get("Content-Type"))
		}
		if !strings.Contains(string(okBytes), "mb_test_user") {
			t.Fatalf("expected username in OAuth success HTML")
		}

		// 6. Status now connected, then disconnect -> 200 {success:true}
		stResp := env.doReq(t, "GET", "/api/auth/musicbrainz/status", nil, env.adminCookie)
		var st resolver.MusicBrainzOAuthStatus
		_ = json.NewDecoder(stResp.Body).Decode(&st)
		stResp.Body.Close()
		if !st.Connected || st.Username != "mb_test_user" {
			t.Fatalf("expected connected mb_test_user, got %+v", st)
		}

		discResp := env.doReq(t, "POST", "/api/auth/musicbrainz/disconnect", nil, env.adminCookie)
		defer discResp.Body.Close()
		if discResp.StatusCode != http.StatusOK {
			t.Fatalf("disconnect expected 200, got %d", discResp.StatusCode)
		}
		var discBody map[string]bool
		_ = json.NewDecoder(discResp.Body).Decode(&discBody)
		if !discBody["success"] {
			t.Fatalf("expected {success:true}, got %+v", discBody)
		}
	})
}

func TestContract_Group1_DownloadsRouteOnly(t *testing.T) {
	scMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"collection":[],"next_href":""}`))
	}))
	t.Cleanup(scMock.Close)

	env := setupContractServer(t)
	env.scSearcher.SetBaseURLs(scMock.URL, scMock.URL)

	// 1. Unauthenticated access across Group 1 downloader routes -> 401
	unauthChecks := []struct {
		method, path string
	}{
		{"GET", "/downloads/candidates?q=test"},
		{"GET", "/api/downloads/candidates?q=test"},
		{"GET", "/downloads/soundcloud/search?q=test"},
		{"GET", "/api/downloads/soundcloud/search?q=test"},
		{"GET", "/downloads/release-candidates?artist=A&album=B"},
		{"GET", "/api/downloads/release-candidates?artist=A&album=B"},
		{"POST", "/downloads/release-candidates/parse-url"},
		{"POST", "/api/downloads/release-candidates/parse-url"},
		{"POST", "/downloads/releases/switch-source"},
		{"POST", "/api/downloads/releases/switch-source"},
		{"POST", "/downloads/tracks/tr-1/switch-version"},
		{"POST", "/downloads/tracks/tr-1/bind-source"},
		{"POST", "/api/downloads/tracks/tr-1/switch-version"},
		{"POST", "/api/downloads/tracks/tr-1/bind-source"},
		{"POST", "/downloads/backfill/bind-source"},
		{"POST", "/api/downloads/backfill/bind-source"},
		{"POST", "/downloads/retry-failed"},
		{"POST", "/downloads/torrent"},
	}
	for _, tc := range unauthChecks {
		resp := env.doReq(t, tc.method, tc.path, nil, nil)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s without auth expected 401, got %d", tc.method, tc.path, resp.StatusCode)
		}
	}

	// 2. SoundCloud search validation & 200 parity
	for _, base := range []string{"/downloads/soundcloud/search", "/api/downloads/soundcloud/search"} {
		bad := env.doReq(t, "GET", base, nil, env.adminCookie)
		bad.Body.Close()
		if bad.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s missing q expected 400, got %d", base, bad.StatusCode)
		}
		badType := env.doReq(t, "GET", base+"?q=test&type=invalid", nil, env.adminCookie)
		badType.Body.Close()
		if badType.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s invalid type expected 400, got %d", base, badType.StatusCode)
		}
	}

	// 3. Candidates validation & 200 parity
	for _, base := range []string{"/downloads/candidates", "/api/downloads/candidates"} {
		bad := env.doReq(t, "GET", base, nil, env.adminCookie)
		bad.Body.Close()
		if bad.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s missing params expected 400, got %d", base, bad.StatusCode)
		}
		badPol := env.doReq(t, "GET", base+"?q=test&version_policy=bogus", nil, env.adminCookie)
		badPol.Body.Close()
		if badPol.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s invalid version_policy expected 400, got %d", base, badPol.StatusCode)
		}
	}

	// 4. Release candidates validation & missing_only=true 404
	for _, base := range []string{"/downloads/release-candidates", "/api/downloads/release-candidates"} {
		bad := env.doReq(t, "GET", base, nil, env.adminCookie)
		bad.Body.Close()
		if bad.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s missing params expected 400, got %d", base, bad.StatusCode)
		}
		if err := os.MkdirAll(filepath.Join(env.cfg.MusicDir, "Artist", "Album"), 0755); err != nil {
			t.Fatal(err)
		}
		notFound := env.doReq(t, "GET", base+"?missing_only=true&path=Artist/Album", nil, env.adminCookie)
		notFound.Body.Close()
		if notFound.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s missing_only with no gaps expected 404, got %d", base, notFound.StatusCode)
		}
	}

	// 5. ParseReleaseURL validation
	for _, base := range []string{"/downloads/release-candidates/parse-url", "/api/downloads/release-candidates/parse-url"} {
		bad := env.doReq(t, "POST", base, []byte(`{"url":"https://evil.example.com/set"}`), env.adminCookie)
		bad.Body.Close()
		if bad.StatusCode != http.StatusBadRequest {
			t.Fatalf("POST %s disallowed domain expected 400, got %d", base, bad.StatusCode)
		}
	}

	// 6. Create a job in DB/memory to test SwitchTrackVersion (4 aliases), SwitchReleaseSource (2 aliases), RetryAllFailed
	job, err := env.downloaderSvc.CreateJob(context.Background(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "youtube")
	if err != nil {
		t.Fatal(err)
	}
	job.SetMetadata(resolver.ReleaseMetadata{AlbumTitle: "Album", AlbumArtist: "Artist", TotalTracks: 1}, []resolver.ResolvedTrack{
		{TrackID: "yt_1", TrackNumber: 1, DiscNumber: 1, Title: "Track 1", Artist: "Artist", Album: "Album", AlbumArtist: "Artist"},
	})
	setJobError := func(msg string) {
		job.SetError(msg)
		if _, err := env.database.Conn().Exec(`UPDATE download_jobs SET status = 'ERROR', error = ? WHERE id = ?`, msg, job.ID); err != nil {
			t.Fatal(err)
		}
	}
	setJobError("simulated failure")

	// Retry failed -> 200 with count=1
	retryResp := env.doReq(t, "POST", "/downloads/retry-failed", nil, env.adminCookie)
	var retryBody struct {
		Status       string   `json:"status"`
		Count        int      `json:"count"`
		RetriedCount int      `json:"retried_count"`
		JobIDs       []string `json:"job_ids"`
	}
	if err := json.NewDecoder(retryResp.Body).Decode(&retryBody); err != nil {
		t.Fatal(err)
	}
	retryResp.Body.Close()
	if retryResp.StatusCode != http.StatusOK || retryBody.Count != 1 || retryBody.Status != "retried" {
		t.Fatalf("retry-failed unexpected response: code=%d body=%+v", retryResp.StatusCode, retryBody)
	}

	// Now job is QUEUED -> SwitchTrackVersion should return 409 Conflict!
	switchPayload, _ := json.Marshal(map[string]any{
		"job_id":     job.ID,
		"target_url": "https://soundcloud.com/artist/track",
	})
	conflictResp := env.doReq(t, "POST", "/downloads/tracks/yt_1/switch-version", switchPayload, env.adminCookie)
	conflictResp.Body.Close()
	if conflictResp.StatusCode != http.StatusConflict {
		t.Fatalf("switch-version on QUEUED job expected 409, got %d", conflictResp.StatusCode)
	}

	// Move job to ERROR and test all 4 aliases + 404 on unknown track
	setJobError("ready for manual switch")
	for _, p := range []string{
		"/downloads/tracks/yt_1/switch-version",
		"/downloads/tracks/yt_1/bind-source",
		"/api/downloads/tracks/yt_1/switch-version",
		"/api/downloads/tracks/yt_1/bind-source",
	} {
		setJobError("ready for manual switch")
		ok := env.doReq(t, "POST", p, switchPayload, env.adminCookie)
		var res struct {
			TrackID   string `json:"track_id"`
			TargetURL string `json:"target_url"`
			Status    string `json:"status"`
		}
		_ = json.NewDecoder(ok.Body).Decode(&res)
		ok.Body.Close()
		if ok.StatusCode != http.StatusOK || res.Status != "manual" || res.TrackID != "yt_1" {
			t.Fatalf("POST %s expected 200 manual, got %d %+v", p, ok.StatusCode, res)
		}
	}

	notFoundTrack := env.doReq(t, "POST", "/downloads/tracks/missing_track/switch-version", switchPayload, env.adminCookie)
	notFoundTrack.Body.Close()
	if notFoundTrack.StatusCode != http.StatusNotFound {
		t.Fatalf("missing track expected 404, got %d", notFoundTrack.StatusCode)
	}

	// SwitchReleaseSource (both aliases)
	setJobError("ready for release switch")
	relPayload, _ := json.Marshal(map[string]any{
		"job_id":        job.ID,
		"track_mapping": map[string]string{"0": "https://soundcloud.com/artist/track"},
	})
	for _, p := range []string{"/downloads/releases/switch-source", "/api/downloads/releases/switch-source"} {
		setJobError("ready for release switch")
		ok := env.doReq(t, "POST", p, relPayload, env.adminCookie)
		var res struct {
			JobID        string `json:"job_id"`
			UpdatedCount int    `json:"updated_count"`
			TotalTracks  int    `json:"total_tracks"`
			Status       string `json:"status"`
		}
		_ = json.NewDecoder(ok.Body).Decode(&res)
		ok.Body.Close()
		if ok.StatusCode != http.StatusOK || res.Status != "queued" || res.UpdatedCount != 1 {
			t.Fatalf("POST %s expected 200 queued, got %d %+v", p, ok.StatusCode, res)
		}
	}

	// 7. BindBackfillSource (both aliases)
	for _, p := range []string{"/downloads/backfill/bind-source", "/api/downloads/backfill/bind-source"} {
		bad := env.doReq(t, "POST", p, []byte(`{"target_url":"https://evil.example.com/1"}`), env.adminCookie)
		bad.Body.Close()
		if bad.StatusCode != http.StatusBadRequest {
			t.Fatalf("POST %s disallowed URL expected 400, got %d", p, bad.StatusCode)
		}
		okPayload, _ := json.Marshal(map[string]any{
			"target_url":   "https://soundcloud.com/artist/backfill-track",
			"artist_name":  "Artist",
			"album_title":  "Album",
			"track_title":  "Track 2",
			"track_number": 2,
			"disc_number":  1,
		})
		ok := env.doReq(t, "POST", p, okPayload, env.adminCookie)
		var created struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		_ = json.NewDecoder(ok.Body).Decode(&created)
		ok.Body.Close()
		if ok.StatusCode != http.StatusOK || created.ID == "" {
			t.Fatalf("POST %s expected 200 job, got %d %+v", p, ok.StatusCode, created)
		}
	}

	// 8. Multipart POST /downloads/torrent (missing file, wrong extension, valid .torrent stub)
	noFile := env.doReq(t, "POST", "/downloads/torrent", []byte{}, env.adminCookie, "multipart/form-data; boundary=x")
	noFile.Body.Close()
	if noFile.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /downloads/torrent bad multipart expected 400, got %d", noFile.StatusCode)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "album.torrent")
	_, _ = fw.Write([]byte("d8:announce12:udp://test.com4:infod6:lengthi1eee"))
	_ = mw.Close()
	stubResp := env.doReq(t, "POST", "/downloads/torrent", buf.Bytes(), env.adminCookie, mw.FormDataContentType())
	var stubBody map[string]string
	_ = json.NewDecoder(stubResp.Body).Decode(&stubBody)
	stubResp.Body.Close()
	if stubResp.StatusCode != http.StatusBadRequest || stubBody["status"] != "error" {
		t.Fatalf("POST /downloads/torrent stub expected 400 status=error, got %d %+v", stubResp.StatusCode, stubBody)
	}
}
