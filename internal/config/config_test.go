package config

import (
	"os"
	"strings"
	"testing"

	"music-manager/internal/core/auth"
)

func TestLoadConfig(t *testing.T) {
	hash, err := auth.HashPassword("test-only-password")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SECRET_KEY", strings.Repeat("x", 32))
	t.Setenv("ADMIN_PASSWORD_HASH", hash)
	t.Setenv("DATABASE_PATH", t.TempDir()+"/test.db")

	tempMusic, err := os.MkdirTemp("", "cfg_music_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempMusic)

	tempTmp, err := os.MkdirTemp("", "cfg_tmp_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempTmp)

	os.Setenv("MUSIC_DIR", tempMusic)
	os.Setenv("TMP_DIR", tempTmp)
	os.Setenv("PORT", "9999")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	if cfg.Port != 9999 {
		t.Errorf("expected port 9999, got %d", cfg.Port)
	}
	if cfg.MusicDir != tempMusic {
		t.Errorf("expected music dir '%s', got '%s'", tempMusic, cfg.MusicDir)
	}
}

func TestMissingSecretsFailBeforeStorageAccess(t *testing.T) {
	for _, secret := range []string{"", "short", "change_me_in_production"} {
		t.Setenv("SECRET_KEY", secret)
		t.Setenv("ADMIN_PASSWORD_HASH", "")
		t.Setenv("MUSIC_DIR", t.TempDir()+"/must-not-create")
		t.Setenv("TMP_DIR", t.TempDir()+"/must-not-create-tmp")
		if _, err := loadEnvironment(); err == nil {
			t.Fatal("accepted missing or invalid SECRET_KEY")
		}
		if _, err := os.Stat(os.Getenv("MUSIC_DIR")); !os.IsNotExist(err) {
			t.Fatal("touched storage before validating secrets")
		}
	}
}

func TestRuntimeConfigDoesNotRequireBootstrapPasswordHash(t *testing.T) {
	t.Setenv("SECRET_KEY", strings.Repeat("x", 32))
	t.Setenv("ADMIN_PASSWORD_HASH", "")
	t.Setenv("DATABASE_PATH", t.TempDir()+"/test.db")
	music, err := os.MkdirTemp("", "cfg_music_*")
	if err != nil { t.Fatal(err) }
	defer os.RemoveAll(music)
	tmp, err := os.MkdirTemp("", "cfg_tmp_*")
	if err != nil { t.Fatal(err) }
	defer os.RemoveAll(tmp)
	t.Setenv("MUSIC_DIR", music)
	t.Setenv("TMP_DIR", tmp)
	cfg, err := loadEnvironment()
	if err != nil { t.Fatalf("runtime config should not require bootstrap hash: %v", err) }
	if cfg.AdminPasswordHash != "" { t.Fatal("unexpected bootstrap hash") }
}

func TestRuntimeConfigIgnoresLegacyBootstrapHash(t *testing.T) {
	t.Setenv("SECRET_KEY", strings.Repeat("x", 32))
	t.Setenv("ADMIN_PASSWORD_HASH", "not-a-bcrypt-hash")
	t.Setenv("DATABASE_PATH", t.TempDir()+"/test.db")
	music, err := os.MkdirTemp("", "cfg_music_*")
	if err != nil { t.Fatal(err) }
	defer os.RemoveAll(music)
	tmp, err := os.MkdirTemp("", "cfg_tmp_*")
	if err != nil { t.Fatal(err) }
	defer os.RemoveAll(tmp)
	t.Setenv("MUSIC_DIR", music)
	t.Setenv("TMP_DIR", tmp)
	cfg, err := loadEnvironment()
	if err != nil { t.Fatalf("runtime must ignore the one-time bootstrap hash: %v", err) }
	if cfg.AdminPasswordHash != "not-a-bcrypt-hash" { t.Fatal("legacy hash not retained for the bootstrap command") }
}

func TestTrustedProxyIP(t *testing.T) {
	t.Setenv("SECRET_KEY", strings.Repeat("x", 32))
	t.Setenv("MUSIC_DIR", t.TempDir())
	t.Setenv("TMP_DIR", t.TempDir())
	t.Setenv("DATABASE_PATH", t.TempDir()+"/test.db")
	for _, raw := range []string{"0.0.0.0", "127.0.0.1/8", "not-an-address", "::"} {
		t.Setenv("TRUSTED_PROXY_IP", raw)
		if _, err := loadEnvironment(); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	t.Setenv("TRUSTED_PROXY_IP", "::ffff:127.0.0.1")
	cfg, err := loadEnvironment()
	if err != nil || cfg.TrustedProxyIP.String() != "127.0.0.1" {
		t.Fatal("proxy IP not normalized", err)
	}
}
