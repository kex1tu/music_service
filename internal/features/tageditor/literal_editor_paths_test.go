package tageditor_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/features/tageditor"
	"music-manager/internal/services/resolver"
	"music-manager/internal/testkit"
)

type recordingShazam struct{ path string }

func (s *recordingShazam) Search(context.Context, string) ([]resolver.CatalogReleaseSummary, error) {
	return nil, nil
}
func (s *recordingShazam) RecognizeAudioFile(_ context.Context, path string) (*resolver.CatalogReleaseDetails, error) {
	s.path = path
	return &resolver.CatalogReleaseDetails{Title: "Recognized", Artist: "Artist"}, nil
}

func literalMP3(t *testing.T, env *testkit.TestEnv, rel string) (*tageditor.Service, string, *recordingShazam) {
	t.Helper()
	fixture := env.CreateDummyMP3("fixture.mp3", "Fixture", "Artist", "Album")
	content, err := safefs.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	full, err := env.MusicSandbox.Resolve(rel, false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := safefs.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := safefs.WriteFile(full, content, 0644); err != nil {
		t.Fatal(err)
	}
	shazam := &recordingShazam{}
	service := tageditor.NewService(tageditor.ServiceConfig{MusicSandbox: env.MusicSandbox, TmpSandbox: env.TmpSandbox, Shazam: shazam})
	return service, full, shazam
}

func TestLiteralEditorPathsRecognitionAndRename(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	for _, rel := range []string{"Artist %25/01.mp3", "Artist %2f/01.mp3", " Artist /01.mp3"} {
		t.Run(rel, func(t *testing.T) {
			service, full, shazam := literalMP3(t, env, rel)
			sidecar := full[:len(full)-len(".mp3")] + ".lrc"
			if err := safefs.WriteFile(sidecar, []byte("[00:01.00]line"), 0644); err != nil {
				t.Fatal(err)
			}
			recognized, err := service.RecognizeAudio(context.Background(), rel)
			if err != nil || !recognized.Recognized || shazam.path != full {
				t.Fatalf("recognize literal path: response=%+v path=%q err=%v", recognized, shazam.path, err)
			}
			shazam.path = ""
			search, err := service.SearchCatalog(context.Background(), "", rel)
			if err != nil || search.Shazam.Count != 1 || shazam.path != full {
				t.Fatalf("catalog audio path: response=%+v path=%q err=%v", search, shazam.path, err)
			}
			shazam.path = ""
			_, err = service.GetCatalogShazamTrack(context.Background(), "", "", rel)
			if err != nil || shazam.path != full {
				t.Fatalf("shazam audio path: path=%q err=%v", shazam.path, err)
			}
			response := env.PostJSON("/files/rename-pattern", tageditor.RenamePatternRequest{DryRun: true, Items: []tageditor.RenamePatternItem{{CurrentPath: rel, NewName: "02.mp3"}}})
			var httpResults []tageditor.RenamePatternResult
			env.DecodeJSON(response, &httpResults)
			if len(httpResults) != 1 || httpResults[0].Status != "ok" {
				t.Fatalf("HTTP dry-run literal path: %+v", httpResults)
			}
			for _, dryRun := range []bool{true, false} {
				results, err := service.RenamePattern(context.Background(), tageditor.RenamePatternRequest{DryRun: dryRun, Items: []tageditor.RenamePatternItem{{CurrentPath: rel, NewName: "02.mp3"}}})
				if err != nil || len(results) != 1 || results[0].Status != "ok" {
					t.Fatalf("rename dry_run=%t: %+v %v", dryRun, results, err)
				}
			}
			if _, err := safefs.Stat(full); !os.IsNotExist(err) {
				t.Fatalf("old path remains: %v", err)
			}
			if _, err := safefs.Stat(sidecar); !os.IsNotExist(err) {
				t.Fatalf("old sidecar remains: %v", err)
			}
			newSidecar := filepath.Join(filepath.Dir(full), "02.lrc")
			if data, err := safefs.ReadFile(newSidecar); err != nil || string(data) != "[00:01.00]line" {
				t.Fatalf("new sidecar: %q, %v", data, err)
			}
		})
	}
}

func TestLiteralRenameRejectsUnsafeSidecarAndTraversal(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	service, full, _ := literalMP3(t, env, "Artist %25/01.mp3")
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	sidecar := full[:len(full)-len(".mp3")] + ".txt"
	if err := os.Symlink(outside, sidecar); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"Artist %25/01.mp3", "../outside.mp3", "bad\x00.mp3"} {
		results, err := service.RenamePattern(context.Background(), tageditor.RenamePatternRequest{Items: []tageditor.RenamePatternItem{{CurrentPath: rel, NewName: "02.mp3"}}})
		if err != nil || len(results) != 1 || results[0].Status != "error" {
			t.Fatalf("unsafe rename %q: %+v %v", rel, results, err)
		}
	}
	if _, err := safefs.Stat(full); err != nil {
		t.Fatalf("source mp3 changed: %v", err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "secret" {
		t.Fatalf("external target changed: %q, %v", data, err)
	}
}

func TestLiteralRenameDoesNotOverwriteTargetSidecar(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	service, full, _ := literalMP3(t, env, "Artist %25/01.mp3")
	source := full[:len(full)-len(".mp3")] + ".lrc"
	target := filepath.Join(filepath.Dir(full), "02.lrc")
	if err := safefs.WriteFile(source, []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := safefs.WriteFile(target, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	results, err := service.RenamePattern(context.Background(), tageditor.RenamePatternRequest{Items: []tageditor.RenamePatternItem{{CurrentPath: "Artist %25/01.mp3", NewName: "02.mp3"}}})
	if err != nil || len(results) != 1 || results[0].Status != "error" {
		t.Fatalf("expected sidecar conflict: %+v %v", results, err)
	}
	if data, err := safefs.ReadFile(target); err != nil || string(data) != "keep" {
		t.Fatalf("target sidecar overwritten: %q, %v", data, err)
	}
	if _, err := safefs.Stat(full); err != nil {
		t.Fatalf("source MP3 moved despite collision: %v", err)
	}
}

func TestLiteralRenameRejectsDirectoryCompanion(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	service, full, _ := literalMP3(t, env, "Artist %25/01.mp3")
	sidecar := full[:len(full)-len(".mp3")] + ".txt"
	if err := safefs.Mkdir(sidecar, 0755); err != nil {
		t.Fatal(err)
	}
	results, err := service.RenamePattern(context.Background(), tageditor.RenamePatternRequest{Items: []tageditor.RenamePatternItem{{CurrentPath: "Artist %25/01.mp3", NewName: "02.mp3"}}})
	if err != nil || len(results) != 1 || results[0].Status != "error" {
		t.Fatalf("directory companion accepted: %+v %v", results, err)
	}
	if _, err := safefs.Stat(full); err != nil {
		t.Fatalf("source MP3 moved: %v", err)
	}
	if info, err := safefs.Stat(sidecar); err != nil || !info.IsDir() {
		t.Fatalf("directory companion moved: %+v, %v", info, err)
	}
}
