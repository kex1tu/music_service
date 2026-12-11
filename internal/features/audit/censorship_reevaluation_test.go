package audit

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"music-manager/internal/id3"
)

func TestCensorshipReevaluationKeepsDecisionHistoricalAndStreamsReference(t *testing.T) {
	database, sb := auditFixture(t)
	ctx := t.Context()
	a, err := NewCensorshipAudit(database.Conn(), sb, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	resolve := func(path string) string {
		t.Helper()
		full, err := sb.Resolve(path, false)
		if err != nil {
			t.Fatal(err)
		}
		return full
	}
	const track = "track.mp3"
	const reference = "reference.mp3"
	writeAudioFixture(t, resolve(reference), 660)
	for _, path := range []string{track, reference} {
		if err := id3.WriteTags(resolve(path), id3.TrackTags{Title: "Recording", Artist: "Artist"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(resolve(path))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	trackBefore, refBefore, lyricsBefore := read(track), read(reference), read("track.lrc")
	options := CensorshipOptions{Paths: []string{track}, References: map[string]string{track: reference}}
	run := func() (string, CensorshipItem) {
		t.Helper()
		id, err := a.Start(ctx, options)
		if err != nil {
			t.Fatal(err)
		}
		awaitCensorState(t, a, id, "completed")
		items, err := a.Items(ctx, id, "", 100, 0)
		if err != nil || len(items) != 1 || items[0].State != "done" ||
			items[0].Result.AudioHash == "" || items[0].Result.ReferenceAudioHash == "" {
			t.Fatalf("analysis failed: %+v %v", items, err)
		}
		return id, items[0]
	}
	router := chi.NewRouter()
	NewModule(&Service{censorship: a}).registerCensorshipRoutes(router)
	decision := func(item CensorshipItem, body string, want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/censorship-items/%d/decision", item.ID), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		withCensorshipAdmin(router).ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("decision status=%d want=%d: %s", rec.Code, want, rec.Body)
		}
	}
	listen := func(item CensorshipItem, ref bool, expected string, data []byte) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/censorship-items/%d/audio?reference=%t&expected_audio_hash=%s", item.ID, ref, expected), nil)
		req.Header.Set("Range", "bytes=128-255")
		withCensorshipAdmin(router).ServeHTTP(rec, req)
		if rec.Code != http.StatusPartialContent || rec.Header().Get("Content-Type") != "audio/mpeg" ||
			rec.Header().Get("Content-Range") != fmt.Sprintf("bytes 128-255/%d", len(data)) ||
			!bytes.Equal(rec.Body.Bytes(), data[128:256]) {
			t.Fatalf("wrong audio segment: status=%d range=%s bytes=%d", rec.Code, rec.Header().Get("Content-Range"), rec.Body.Len())
		}
	}
	oldRun, old := run()
	decision(old, `{"decision":"uncertain"}`, http.StatusConflict)
	decision(old, fmt.Sprintf(`{"decision":"uncertain","expected_audio_hash":%q}`, old.Result.AudioHash), http.StatusConflict)
	decision(old, fmt.Sprintf(`{"decision":"uncertain","note":"first review","expected_audio_hash":%q,"expected_reference_hash":%q}`, old.Result.AudioHash, old.Result.ReferenceAudioHash), http.StatusOK)
	newRun, current := run()
	if newRun == oldRun || current.ID == old.ID ||
		current.Result.AudioHash != old.Result.AudioHash || current.Result.ReferenceAudioHash != old.Result.ReferenceAudioHash ||
		current.Decision != "" || current.Note != "" || current.DecisionVerified ||
		current.PreviousDecision == nil || current.PreviousDecision.RunID != oldRun || current.PreviousDecision.Decision != "uncertain" {
		t.Fatalf("rerun incorrectly adopted historical decision: %+v", current)
	}
	listen(current, false, current.Result.AudioHash, trackBefore)
	listen(current, true, current.Result.ReferenceAudioHash, refBefore)
	decision(current, fmt.Sprintf(`{"decision":"cleared","expected_audio_hash":%q,"expected_reference_hash":%q}`, current.Result.AudioHash, current.Result.ReferenceAudioHash), http.StatusOK)
	previous, err := a.Items(ctx, oldRun, "", 100, 0)
	if err != nil || len(previous) != 1 || previous[0].Decision != "uncertain" || previous[0].Note != "first review" || !previous[0].DecisionVerified {
		t.Fatalf("historical record changed: %+v %v", previous, err)
	}
	if !bytes.Equal(trackBefore, read(track)) || !bytes.Equal(refBefore, read(reference)) || !bytes.Equal(lyricsBefore, read("track.lrc")) {
		t.Fatal("censorship analysis or playback modified media")
	}
}
