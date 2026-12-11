package audit

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"music-manager/internal/services/resolver"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

func TestBatchCoversCancelKeepsWorkerReservedUntilExit(t *testing.T) {
	env := testkit.NewEnv(t)
	env.CreateDummyMP3("Artist/Album/song.mp3", "Song", "Artist", "Album")
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := index.ScanAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	type lookup struct {
		ctx     context.Context
		release chan struct{}
	}
	started := make(chan lookup, 2)
	stop := make(chan struct{})
	env.MockHTTP.RegisterHandler("itunes.apple.com/search", func(req *http.Request) (*http.Response, error) {
		gate := lookup{ctx: req.Context(), release: make(chan struct{})}
		select {
		case started <- gate:
		case <-stop:
			return nil, context.Canceled
		}
		// Simulate a provider that notices cancellation but cannot return yet.
		select {
		case <-gate.release:
		case <-stop:
			return nil, context.Canceled
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"results":[]}`))}, nil
	})
	svc := NewService(ServiceConfig{
		MusicSandbox: env.MusicSandbox,
		Repo:         NewRepository(env.DB.Conn()),
		Scanner:      index,
		TrackIndex:   index,
		ITunes:       resolver.NewITunesClient(env.Client),
		HTTPClient:   env.Client,
	})
	t.Cleanup(func() {
		close(stop)
		if err := svc.Close(); err != nil {
			t.Error(err)
		}
	})
	awaitLookup := func() lookup {
		t.Helper()
		select {
		case gate := <-started:
			return gate
		case <-time.After(10 * time.Second):
			t.Fatal("cover lookup did not start")
			return lookup{}
		}
	}
	awaitExit := func() {
		t.Helper()
		done := make(chan struct{})
		go func() { svc.wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("cover worker did not exit")
		}
	}

	requestCtx, cancelRequest := context.WithCancel(t.Context())
	defer cancelRequest()
	if _, err := svc.StartBatchCovers(requestCtx); err != nil {
		t.Fatal(err)
	}
	first := awaitLookup()
	cancelRequest()
	if err := first.ctx.Err(); err != nil {
		t.Fatalf("worker inherited request cancellation: %v", err)
	}
	if !svc.CancelBatchCovers() {
		t.Fatal("first cancel was not accepted")
	}
	if !errors.Is(first.ctx.Err(), context.Canceled) {
		t.Fatalf("worker provider did not receive cancellation: %v", first.ctx.Err())
	}
	if svc.CancelBatchCovers() {
		t.Fatal("duplicate cancel unexpectedly accepted")
	}
	if progress, err := svc.StartBatchCovers(t.Context()); !errors.Is(err, ErrBatchAlreadyRunning) || !progress.IsRunning {
		t.Fatalf("restart admitted while old worker still blocked: progress=%+v err=%v", progress, err)
	}
	if got := svc.GetBatchCoversProgress(); !got.IsRunning || got.Total != 1 || got.Current != 1 || got.Found != 0 || got.Failed != 0 {
		t.Fatalf("cancelled worker lost reservation before exit: %+v", got)
	}
	select {
	case <-started:
		t.Fatal("a second provider call overlapped the first")
	default:
	}
	close(first.release)
	awaitExit()
	if got := svc.GetBatchCoversProgress(); got.IsRunning || got.CurrentAlbum != "" || got.Found != 0 || got.Failed != 0 {
		t.Fatalf("cancelled worker terminal progress: %+v", got)
	}

	if _, err := svc.StartBatchCovers(t.Context()); err != nil {
		t.Fatalf("restart rejected after worker exit: %v", err)
	}
	second := awaitLookup()
	if got := svc.GetBatchCoversProgress(); !got.IsRunning || got.Total != 1 || got.Current != 1 || got.Found != 0 || got.Failed != 0 {
		t.Fatalf("new worker did not start with fresh progress: %+v", got)
	}
	close(second.release)
	awaitExit()
	if got := svc.GetBatchCoversProgress(); got.IsRunning || got.CurrentAlbum != "" || got.Total != 1 || got.Current != 1 || got.Found != 0 || got.Failed != 1 {
		t.Fatalf("second worker terminal progress: %+v", got)
	}
}
