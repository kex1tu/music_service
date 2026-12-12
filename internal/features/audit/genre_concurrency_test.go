package audit_test

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"music-manager/internal/features/audit"
	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

type observedAuditChanger struct {
	organizer.TrackChanger
	entered chan struct{}
}

func (c observedAuditChanger) ChangeTrack(ctx context.Context, source, target string, merged bool, change func() error) error {
	close(c.entered)
	return c.TrackChanger.ChangeTrack(ctx, source, target, merged, change)
}

func TestAuditGenreCorrectionPreservesConcurrentEditorChanges(t *testing.T) {
	env := testkit.NewEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rel := "Artist/Album/01. Song.mp3"
	env.CreateDummyMP3(rel, "Song", "Artist", "Album")
	full, err := env.MusicSandbox.Resolve(rel, false)
	if err != nil {
		t.Fatal(err)
	}
	tags, err := id3.ReadTags(full, rel)
	if err != nil {
		t.Fatal(err)
	}
	tags.Genre = "Рок\x00Jazz"
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	if err := id3.WriteTags(full, *tags, &id3.CoverInfo{MimeType: "image/jpeg", Data: jpg.Bytes()}); err != nil {
		t.Fatal(err)
	}
	coverBefore, err := id3.ReadCover(full)
	if err != nil || coverBefore == nil {
		t.Fatalf("read fixture cover: %v", err)
	}
	sidecar := strings.TrimSuffix(full, filepath.Ext(full)) + ".lrc"
	if err := os.WriteFile(sidecar, []byte("[00:00.00]lyrics"), 0600); err != nil {
		t.Fatal(err)
	}
	audio := func() []byte {
		data, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) < 10 || string(data[:3]) != "ID3" {
			t.Fatal("missing ID3 header")
		}
		size := int(data[6])<<21 | int(data[7])<<14 | int(data[8])<<7 | int(data[9])
		if 10+size > len(data) {
			t.Fatal("invalid ID3 size")
		}
		return data[10+size:]
	}
	audioBefore := audio()
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := index.ScanAll(ctx); err != nil {
		t.Fatal(err)
	}
	editorEntered := make(chan struct{})
	auditEntered := make(chan struct{})
	releaseEditor := make(chan struct{})
	editorDone := make(chan error, 1)
	auditDone := make(chan error, 1)
	service := audit.NewService(audit.ServiceConfig{
		MusicSandbox: env.MusicSandbox,
		Repo: audit.NewRepository(env.DB.Conn()),
		DB: env.DB.Conn(),
		Scanner: index,
		TrackIndex: observedAuditChanger{TrackChanger: index, entered: auditEntered},
	})
	defer service.Close()
	go func() {
		editorDone <- index.ChangeTrack(ctx, full, full, false, func() error {
			close(editorEntered)
			select {
			case <-releaseEditor:
			case <-ctx.Done():
				return ctx.Err()
			}
			current, err := id3.ReadTags(full, rel)
			if err != nil {
				return err
			}
			current.Title = "Concurrent title"
			current.Artist = "Artist\x00Guest"
			current.Genre = "Рок\x00Jazz\x00Blues"
			return id3.WriteTags(full, *current, nil)
		})
	}()
	select {
	case <-editorEntered:
	case err := <-editorDone:
		t.Fatalf("editor failed before acquiring lock: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() {
		result, err := service.RetagGenres(ctx, audit.NonEnGenreItem{Path: rel, CurrentGenre: "Рок"})
		if err == nil && (result == nil || !result.Success || result.UpdatedCount != 1) {
			err = errGenreCorrectionFailed{}
		}
		auditDone <- err
	}()
	select {
	case <-auditEntered:
	case err := <-auditDone:
		cancel()
		t.Fatalf("audit failed before acquiring lock: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(releaseEditor)
	for _, done := range []chan error{editorDone, auditDone} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	current, err := id3.ReadTags(full, rel)
	if err != nil {
		t.Fatal(err)
	}
	genres := make(map[string]bool)
	for _, genre := range id3.ParseGenres(current.Genre) {
		genres[genre] = true
	}
	if len(genres) != 3 || !genres["Rock"] || !genres["Jazz"] || !genres["Blues"] ||
		current.Title != "Concurrent title" || !strings.Contains(current.Artist, "Guest") {
		t.Fatalf("concurrent metadata lost: %+v", current)
	}
	coverAfter, err := id3.ReadCover(full)
	if err != nil || coverAfter == nil || !bytes.Equal(coverBefore.Data, coverAfter.Data) {
		t.Fatalf("embedded cover changed: %v", err)
	}
	if !bytes.Equal(audioBefore, audio()) {
		t.Fatal("audio payload changed")
	}
	lyrics, err := os.ReadFile(sidecar)
	if err != nil || string(lyrics) != "[00:00.00]lyrics" {
		t.Fatalf("lyrics sidecar changed: %q, %v", lyrics, err)
	}
}

type errGenreCorrectionFailed struct{}

func (errGenreCorrectionFailed) Error() string { return "genre correction did not update one assignment" }
