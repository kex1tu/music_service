package audit

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"music-manager/internal/id3"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

func catalogFixtureJPEG(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, color.RGBA{R: shade, G: 20, B: 40, A: 255})
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func catalogCoverFixture(t *testing.T) (*testkit.TestEnv, *scanner.Scanner, *Service) {
	t.Helper()
	env := testkit.NewEnv(t)
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	svc := NewService(ServiceConfig{
		MusicSandbox: env.MusicSandbox, Repo: NewRepository(env.DB.Conn()),
		Scanner: index, TrackIndex: index, HTTPClient: env.Client,
	})
	t.Cleanup(func() {
		if err := svc.Close(); err != nil {
			t.Error(err)
		}
	})
	return env, index, svc
}

func catalogReadVersion(t *testing.T, full, rel string) string {
	t.Helper()
	tags, err := id3.ReadTags(full, rel)
	if err != nil {
		t.Fatal(err)
	}
	return tagVersion(tags)
}

func TestCatalogCoverRejectsStaleBeforeAndDuringDownload(t *testing.T) {
	env, index, svc := catalogCoverFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	const rel = "Artist/Album/song.mp3"
	full := env.CreateDummyMP3(rel, "Song", "Artist", "Album")
	if err := index.IndexFile(full, rel); err != nil {
		t.Fatal(err)
	}
	sidecar, err := env.MusicSandbox.Resolve("Artist/Album/cover.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	const url = "https://covers.example.invalid/stale.jpg"
	requests := 0
	env.MockHTTP.RegisterHandler(url, func(req *http.Request) (*http.Response, error) {
		requests++
		return nil, errors.New("stale request reached cover provider")
	})
	for _, version := range []string{"", "old-version"} {
		if err := svc.ApplyCatalogTags(ctx, ApplyCatalogTagsRequest{
			Path: rel, Title: "Stale", CoverURL: url, ExpectedVersion: version, requireVersion: true,
		}); !errors.Is(err, ErrAuditConflict) {
			t.Fatalf("single stale version: %v", err)
		}
		result, err := svc.ApplyCatalogAlbum(ctx, ApplyCatalogAlbumRequest{
			FolderPath: "Artist/Album", CoverURL: url,
			Tracks: []ApplyCatalogAlbumTrackItem{{Path: rel, Title: "Stale", ExpectedVersion: version}},
		})
		if err != nil || result == nil || result.Success || result.FixedCount != 0 || len(result.Errors) != 1 {
			t.Fatalf("album stale version: %+v, %v", result, err)
		}
	}
	if requests != 0 {
		t.Fatalf("stale proposals performed %d HTTP requests", requests)
	}
	version := catalogReadVersion(t, full, rel)
	jpg := catalogFixtureJPEG(t, 80)
	for _, operation := range []string{"single", "album"} {
		t.Run(operation, func(t *testing.T) {
			entered, release := make(chan struct{}), make(chan struct{})
			env.MockHTTP.RegisterHandler(url, func(req *http.Request) (*http.Response, error) {
				close(entered)
				select {
				case <-release:
				case <-req.Context().Done():
					return nil, req.Context().Err()
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"image/jpeg"}},
					Body: io.NopCloser(bytes.NewReader(jpg)), ContentLength: int64(len(jpg))}, nil
			})
			runCtx, stop := context.WithCancel(ctx)
			done := make(chan struct{})
			var applyErr error
			var result *FixBatchResponse
			go func() {
				defer close(done)
				if operation == "single" {
					applyErr = svc.ApplyCatalogTags(runCtx, ApplyCatalogTagsRequest{
						Path: rel, Title: "Stale", CoverURL: url, ExpectedVersion: version, requireVersion: true,
					})
				} else {
					result, applyErr = svc.ApplyCatalogAlbum(runCtx, ApplyCatalogAlbumRequest{
						FolderPath: "Artist/Album", CoverURL: url,
						Tracks: []ApplyCatalogAlbumTrackItem{{Path: rel, Title: "Stale", ExpectedVersion: version}},
					})
				}
			}()
			defer func() { stop(); <-done }()
			select {
			case <-entered:
			case <-done:
				t.Fatalf("operation exited before cover download: %v", applyErr)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if err := index.ChangeTrack(ctx, full, full, false, func() error {
				tags, err := id3.ReadTags(full, rel)
				if err != nil {
					return err
				}
				tags.Title = "Concurrent " + operation
				return id3.WriteTags(full, *tags, nil)
			}); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(full)
			if err != nil {
				t.Fatal(err)
			}
			close(release)
			select {
			case <-done:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if operation == "single" {
				if !errors.Is(applyErr, ErrAuditConflict) {
					t.Fatalf("single accepted stale version after download: %v", applyErr)
				}
			} else if applyErr != nil || result == nil || result.Success || result.FixedCount != 0 || len(result.Errors) != 1 {
				t.Fatalf("album accepted stale version after download: %+v, %v", result, applyErr)
			}
			if after, err := os.ReadFile(full); err != nil || !bytes.Equal(before, after) {
				t.Fatalf("stale request changed MP3: %v", err)
			}
			if _, err := os.Stat(sidecar); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("stale request published sidecar: %v", err)
			}
			version = catalogReadVersion(t, full, rel)
		})
	}
}

func TestCatalogCoverConcurrentPublicationKeepsExistingSidecar(t *testing.T) {
	env, index, svc := catalogCoverFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	const firstRel = "Artist/Album/first.mp3"
	const secondRel = "Artist/Album/second.mp3"
	first := env.CreateDummyMP3(firstRel, "First", "Artist", "Album")
	second := env.CreateDummyMP3(secondRel, "Second", "Artist", "Album")
	if _, err := index.ScanAll(ctx); err != nil {
		t.Fatal(err)
	}
	coverPath, err := env.MusicSandbox.Resolve("Artist/Album/cover.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	firstCover, secondCover := catalogFixtureJPEG(t, 20), catalogFixtureJPEG(t, 220)
	const slowURL = "https://covers.example.invalid/slow.jpg"
	const fastURL = "https://covers.example.invalid/fast.jpg"
	entered, release := make(chan struct{}), make(chan struct{})
	env.MockHTTP.RegisterHandler(slowURL, func(req *http.Request) (*http.Response, error) {
		close(entered)
		select {
		case <-release:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"image/jpeg"}},
			Body: io.NopCloser(bytes.NewReader(firstCover)), ContentLength: int64(len(firstCover))}, nil
	})
	env.MockHTTP.RegisterFixture(fastURL, http.StatusOK, "image/jpeg", secondCover)
	firstVersion := catalogReadVersion(t, first, firstRel)
	secondVersion := catalogReadVersion(t, second, secondRel)
	done := make(chan struct{})
	var slowErr error
	go func() {
		defer close(done)
		slowErr = svc.ApplyCatalogTags(ctx, ApplyCatalogTagsRequest{
			Path: firstRel, Title: "First edited", ExpectedVersion: firstVersion, CoverURL: slowURL,
		})
	}()
	defer func() { cancel(); <-done }()
	select {
	case <-entered:
	case <-done:
		t.Fatalf("slow publisher exited before overlap: %v", slowErr)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := svc.ApplyCatalogTags(ctx, ApplyCatalogTagsRequest{
		Path: secondRel, Title: "Second edited", ExpectedVersion: secondVersion, CoverURL: fastURL,
	}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(coverPath); err != nil || !bytes.Equal(data, secondCover) {
		t.Fatalf("fast publisher did not establish sidecar: %v", err)
	}
	// The first file's version includes live cover metadata. If the new
	// sidecar changes that version, the delayed request must reject instead
	// of touching its MP3. Otherwise it may update that file, not the sidecar.
	beforeFirst, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	nowVersion := catalogReadVersion(t, first, firstRel)
	close(release)
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if nowVersion != firstVersion {
		if !errors.Is(slowErr, ErrAuditConflict) {
			t.Fatalf("changed cover evidence accepted: %v", slowErr)
		}
		if data, err := os.ReadFile(first); err != nil || !bytes.Equal(data, beforeFirst) {
			t.Fatalf("rejected publication modified MP3: %v", err)
		}
	} else {
		if slowErr != nil {
			t.Fatal(slowErr)
		}
		tags, err := id3.ReadTags(first, firstRel)
		if err != nil || tags.Title != "First edited" {
			t.Fatalf("first track: %+v, %v", tags, err)
		}
	}
	if data, err := os.ReadFile(coverPath); err != nil || !bytes.Equal(data, secondCover) {
		t.Fatalf("delayed publisher overwrote existing sidecar: %v", err)
	}
	// Directly exercise exclusive creation independently of tag versions.
	if err := publishMissingCatalogCover(filepath.Dir(coverPath), &id3.CoverInfo{Data: firstCover, MimeType: "image/jpeg"}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(coverPath); err != nil || !bytes.Equal(data, secondCover) {
		t.Fatalf("exclusive publication replaced sidecar: %v", err)
	}
}

type catalogCountingBody struct {
	io.Reader
	read   int
	closed bool
}

func (b *catalogCountingBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err
}

func (b *catalogCountingBody) Close() error {
	b.closed = true
	return nil
}

func TestCatalogCoverRejectsInvalidOrOversizedResponsesBeforeMutation(t *testing.T) {
	env, index, svc := catalogCoverFixture(t)
	ctx := t.Context()
	const rel = "Artist/Album/song.mp3"
	full := env.CreateDummyMP3(rel, "Song", "Artist", "Album")
	tags, err := id3.ReadTags(full, rel)
	if err != nil {
		t.Fatal(err)
	}
	originalCover := catalogFixtureJPEG(t, 170)
	if err := id3.WriteTags(full, *tags, &id3.CoverInfo{Data: originalCover, MimeType: "image/jpeg"}); err != nil {
		t.Fatal(err)
	}
	if err := index.IndexFile(full, rel); err != nil {
		t.Fatal(err)
	}
	version := catalogReadVersion(t, full, rel)
	before, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := env.MusicSandbox.Resolve("Artist/Album/cover.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		status     int
		length     int64
		data       string
		maxRead    int
	}{
		{"status", http.StatusBadGateway, -1, "bad gateway", 0},
		{"declared_size", http.StatusOK, int64(id3.MaxCoverDownloadBytes) + 1, "too large", 0},
		{"stream_size", http.StatusOK, -1, strings.Repeat("x", id3.MaxCoverDownloadBytes+2), id3.MaxCoverDownloadBytes + 1},
		{"not_image", http.StatusOK, -1, "<html>error</html>", len("<html>error</html>")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &catalogCountingBody{Reader: strings.NewReader(tc.data)}
			const url = "https://covers.example.invalid/invalid.jpg"
			env.MockHTTP.RegisterHandler(url, func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, ContentLength: tc.length,
					Header: http.Header{"Content-Type": {"image/jpeg"}}, Body: body}, nil
			})
			err := svc.ApplyCatalogTags(ctx, ApplyCatalogTagsRequest{
				Path: rel, Title: "Must not change", ExpectedVersion: version, CoverURL: url,
			})
			if err == nil || !body.closed || body.read > tc.maxRead {
				t.Fatalf("invalid response: err=%v closed=%v read=%d", err, body.closed, body.read)
			}
			if data, err := os.ReadFile(full); err != nil || !bytes.Equal(data, before) {
				t.Fatalf("invalid cover changed audio or APIC: %v", err)
			}
			if _, err := os.Stat(sidecar); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid cover published sidecar: %v", err)
			}
		})
	}
}
