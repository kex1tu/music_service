package tageditor_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/features/tageditor"
	"music-manager/internal/id3"
	"music-manager/internal/testkit"
)

func TestBatchImportAppliesExplicitTrackEdits(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	oldCover, newCover := fixtureTrackCover(t, 40), fixtureTrackCover(t, 220)
	const source = "job-review/converted"
	req := tageditor.BatchSaveRequest{
		SourceDir:  "tmp_downloads/" + source,
		Reorganize: true,
		TrackEdits: make(map[string]tageditor.BatchTrackEdit),
	}
	year := 2024
	req.Album.Year = &year
	req.Album.Genre = "Rock"
	req.Album.Album = "Edited album"
	req.Album.AlbumArtist = "Edited artist"
	for i, name := range []string{"Removed", "Replaced", "Preserved"} {
		file := filepath.Join(source, name+".mp3")
		tags := id3.TrackTags{Path: "tmp_downloads/" + file, Title: name, Artist: "Edited artist", TrackNumber: i + 1, ISRC: "TEST12345678"}
		if _, err := testkit.CreateDummyMP3WithTags(env.TmpSandbox, file, tags, &id3.CoverInfo{Data: oldCover, MimeType: "image/jpeg"}); err != nil {
			t.Fatal(err)
		}
		env.CreateDummyFile(env.TmpSandbox, filepath.Join(source, name+".jpg"), oldCover)
		req.Tracks = append(req.Tracks, tags)
	}
	env.CreateDummyFile(env.TmpSandbox, filepath.Join(source, "cover.jpg"), oldCover)
	req.TrackEdits[req.Tracks[0].Path] = tageditor.BatchTrackEdit{ClearYear: true, ClearGenre: true, RemoveCover: true}
	req.CoverUploads = map[string]string{"new": "invalid!"}
	req.TrackEdits[req.Tracks[1].Path] = tageditor.BatchTrackEdit{CoverUpload: "new"}
	invalid := env.PostJSON("/tags/batch", req)
	if invalid.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid cover returned %d: %s", invalid.StatusCode, env.ReadBody(invalid))
	}
	for _, track := range req.Tracks {
		sourcePath, err := env.TmpSandbox.Resolve(strings.TrimPrefix(track.Path, "tmp_downloads/"), false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := safefs.Stat(sourcePath); err != nil {
			t.Fatal(err)
		}
	}

	req.CoverUploads["new"] = base64.StdEncoding.EncodeToString(newCover)
	response := env.PostJSON("/tags/batch", req)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("import returned %d: %s", response.StatusCode, env.ReadBody(response))
	}
	var result tageditor.BatchSaveResponse
	env.DecodeJSON(response, &result)
	if !result.Success || len(result.Tracks) != len(req.Tracks) || result.DestinationDir != "Edited album - Edited artist" {
		t.Fatalf("incorrect import result: %+v", result)
	}
	for i, track := range result.Tracks {
		full, err := env.MusicSandbox.Resolve(track.Path, false)
		if err != nil {
			t.Fatal(err)
		}
		actual, err := id3.ReadTags(full, track.Path)
		if err != nil {
			t.Fatal(err)
		}
		imageBytes := [][]byte{nil, newCover, oldCover}[i]
		wantYear := []int{0, year, year}[i]
		wantGenre := []string{"", "Rock", "Rock"}[i]
		if actual.Year != wantYear || actual.Genre != wantGenre || actual.ISRC != "TEST12345678" {
			t.Fatalf("incorrect tags on %s: %+v", track.Title, actual)
		}
		cover, placement, err := id3.ReadCoverState(full)
		if err != nil || placement != []id3.CoverPlacement{id3.CoverRemoved, id3.CoverTrackOnly, id3.CoverDefault}[i] || (cover != nil) != (imageBytes != nil) {
			t.Fatalf("incorrect cover state on %s: placement=%v, error=%v", track.Title, placement, err)
		}
		if cover != nil && !bytes.Equal(cover.Data, imageBytes) {
			t.Fatalf("incorrect embedded image on %s", track.Title)
		}
		get := env.Get("/tags/cover?path=" + url.QueryEscape(track.Path))
		body := env.ReadBody(get)
		if i == 0 && get.StatusCode != http.StatusNotFound {
			t.Fatalf("removed image fell back to the album cover: %d", get.StatusCode)
		}
		if i != 0 && (get.StatusCode != http.StatusOK || !bytes.Equal(body, imageBytes)) {
			t.Fatalf("incorrect cover response for %s: %d", track.Title, get.StatusCode)
		}
		sidecar := strings.TrimSuffix(full, ".mp3") + ".jpg"
		data, err := safefs.ReadFile(sidecar)
		if (i == 0 && !os.IsNotExist(err)) || (i != 0 && (err != nil || !bytes.Equal(data, imageBytes))) {
			t.Fatalf("incorrect sidecar for %s: %v", track.Title, err)
		}
	}
}

func fixtureTrackCover(t *testing.T, shade uint8) []byte {
	t.Helper()
	var data bytes.Buffer
	picture := image.NewGray(image.Rect(0, 0, 4, 4))
	for i := range picture.Pix {
		picture.Pix[i] = shade
	}
	if err := jpeg.Encode(&data, picture, nil); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestBatchImportDoesNotPromoteTrackCoverDuringRetry(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	const source = "cover-retry/converted"
	tags := func(n int, name string) id3.TrackTags {
		return id3.TrackTags{Path: "tmp_downloads/" + source + "/" + name + ".mp3", Title: name,
			Album: "Retry album", Artist: "Artist", AlbumArtist: "Artist", TrackNumber: n}
	}
	first, second := tags(1, "First"), tags(2, "Second")
	stage := func(track id3.TrackTags) {
		t.Helper()
		if _, err := testkit.CreateDummyMP3WithTags(env.TmpSandbox, strings.TrimPrefix(track.Path, "tmp_downloads/"), track, nil); err != nil {
			t.Fatal(err)
		}
	}
	stage(first)
	req := tageditor.BatchSaveRequest{
		SourceDir: "tmp_downloads/" + source, Reorganize: true, Tracks: []id3.TrackTags{first, second},
		TrackEdits:   map[string]tageditor.BatchTrackEdit{first.Path: {CoverUpload: "first"}},
		CoverUploads: map[string]string{"first": base64.StdEncoding.EncodeToString(fixtureTrackCover(t, 200))},
	}
	importTracks := func() tageditor.BatchSaveResponse {
		t.Helper()
		resp := env.PostJSON("/tags/batch", req)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("import status %d: %s", resp.StatusCode, env.ReadBody(resp))
		}
		var result tageditor.BatchSaveResponse
		env.DecodeJSON(resp, &result)
		return result
	}
	firstRun := importTracks()
	if firstRun.Success || len(firstRun.Tracks) != 1 || firstRun.TrackResults[1].Status != "missing" {
		t.Fatalf("incorrect partial import: %+v", firstRun)
	}
	stage(second)
	req.Tracks = []id3.TrackTags{second}
	req.TrackEdits, req.CoverUploads = nil, nil
	retry := importTracks()
	if !retry.Success || len(retry.Tracks) != 1 {
		t.Fatalf("retry failed: %+v", retry)
	}
	resp := env.Get("/tags/cover?path=" + url.QueryEscape(retry.Tracks[0].Path))
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("track without a cover inherited another track's artwork: %d", resp.StatusCode)
	}
	env.ReadBody(resp)
	firstCover := env.Get("/tags/cover?path=" + url.QueryEscape(firstRun.Tracks[0].Path))
	if firstCover.StatusCode != http.StatusOK || len(env.ReadBody(firstCover)) == 0 {
		t.Fatalf("retry lost the first track's artwork: %d", firstCover.StatusCode)
	}
}
