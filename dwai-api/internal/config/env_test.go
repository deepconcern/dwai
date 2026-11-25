package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/deepconcern/dwai/dwai-api/internal/config"
)

func TestLoadEnvMissingFile(t *testing.T) {
	if err := config.LoadEnv(filepath.Join(t.TempDir(), ".env")); err != nil {
		t.Fatalf("LoadEnv with a missing file: got %v, want nil", err)
	}
}

func TestLoadEnvLoadsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("DWAI_TEST_DOTENV=loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DWAI_TEST_DOTENV", "")
	if err := os.Unsetenv("DWAI_TEST_DOTENV"); err != nil {
		t.Fatal(err)
	}

	if err := config.LoadEnv(path); err != nil {
		t.Fatalf("LoadEnv: %v", err)
	}
	if got := os.Getenv("DWAI_TEST_DOTENV"); got != "loaded" {
		t.Errorf("DWAI_TEST_DOTENV = %q, want %q", got, "loaded")
	}
}

func TestLoadEnvUnreadableFile(t *testing.T) {
	// A directory named .env exists but can't be read as a file, which is a
	// real error, unlike a missing file.
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := config.LoadEnv(path); err == nil {
		t.Error("LoadEnv with an unreadable .env: got nil, want an error")
	}
}
