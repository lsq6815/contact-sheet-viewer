package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(nil, func(string) string { return "" })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Host != "127.0.0.1" {
		t.Errorf("Host = %q, want 127.0.0.1", cfg.Host)
	}
	if cfg.Port != 8787 {
		t.Errorf("Port = %d, want 8787", cfg.Port)
	}
	if cfg.Token == "" {
		t.Error("Token is empty")
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if cfg.MaxTiles != 500 {
		t.Errorf("MaxTiles = %d, want 500", cfg.MaxTiles)
	}
	if cfg.MaxUploadGB != 50 {
		t.Errorf("MaxUploadGB = %d, want 50", cfg.MaxUploadGB)
	}
	if got := cfg.MaxUploadBytes(); got != 50<<30 {
		t.Errorf("MaxUploadBytes() = %d, want %d", got, int64(50)<<30)
	}
	if cfg.ExtractWorkers != 4 {
		t.Errorf("ExtractWorkers = %d, want 4", cfg.ExtractWorkers)
	}
	if cfg.MaxTranscodeLongSide != 1920 {
		t.Errorf("MaxTranscodeLongSide = %d, want 1920", cfg.MaxTranscodeLongSide)
	}
	if len(cfg.AllowRoots) == 0 {
		t.Error("AllowRoots is empty, want the user home directory")
	}
}

func TestLoadPrecedence(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	content := `host = "file-host"
port = 9001
open = true
log_level = "warn"
`
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		"CSVIEWER_HOST": "env-host",
		"CSVIEWER_PORT": "9002",
		"CSVIEWER_OPEN": "false",
	}

	cfg, err := Load(
		[]string{"--config", configPath, "--host", "flag-host", "--port", "9003"},
		func(key string) string { return env[key] },
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Host != "flag-host" {
		t.Errorf("Host = %q, want flag-host", cfg.Host)
	}
	if cfg.Port != 9003 {
		t.Errorf("Port = %d, want 9003", cfg.Port)
	}
	if cfg.Open {
		t.Error("Open = true, want env false to override file true")
	}
	if cfg.LogLevel != "warn" {
		t.Errorf("LogLevel = %q, want warn from file", cfg.LogLevel)
	}
}

func TestLoadDesktopEnv(t *testing.T) {
	cfg, err := Load(nil, func(key string) string {
		if key == "CSVIEWER_DESKTOP" {
			return "true"
		}
		return ""
	})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.Desktop {
		t.Error("Desktop = false, want true")
	}
}

func TestLoadExitOnStdinClose(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(configPath, []byte("exit_on_stdin_close = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load([]string{"--config", configPath}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.ExitOnStdinClose {
		t.Error("ExitOnStdinClose = false, want true from file")
	}

	cfg, err = Load(nil, func(key string) string {
		if key == "CSVIEWER_EXIT_ON_STDIN_CLOSE" {
			return "true"
		}
		return ""
	})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.ExitOnStdinClose {
		t.Error("ExitOnStdinClose = false, want true from env")
	}

	cfg, err = Load(
		[]string{"--config", configPath, "--exit-on-stdin-close=false"},
		func(string) string { return "" },
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.ExitOnStdinClose {
		t.Error("ExitOnStdinClose = true, want flag false to override file true")
	}
}

func TestLoadRejectsInvalidLogLevel(t *testing.T) {
	_, err := Load([]string{"--log-level", "verbose"}, func(string) string { return "" })
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
}

func TestLoadMissingExplicitConfig(t *testing.T) {
	_, err := Load([]string{"--config", filepath.Join(t.TempDir(), "missing.toml")}, func(string) string { return "" })
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
}

func TestLoadMediaSettings(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()

	cfg, err := Load(
		[]string{"--max-tiles", "64", "--extract-workers", "2", "--allow-root", rootA, "--allow-root", rootB},
		func(string) string { return "" },
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.MaxTiles != 64 {
		t.Errorf("MaxTiles = %d, want 64", cfg.MaxTiles)
	}
	if cfg.ExtractWorkers != 2 {
		t.Errorf("ExtractWorkers = %d, want 2", cfg.ExtractWorkers)
	}
	for _, root := range []string{rootA, rootB} {
		found := false
		for _, allowed := range cfg.AllowRoots {
			if allowed == root {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("AllowRoots %v does not contain %s", cfg.AllowRoots, root)
		}
	}
}

func TestLoadMediaSettingsFromEnv(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	env := map[string]string{
		"CSVIEWER_MAX_TILES":       "32",
		"CSVIEWER_EXTRACT_WORKERS": "3",
		"CSVIEWER_ALLOW_ROOTS":     rootA + string(os.PathListSeparator) + rootB,
	}

	cfg, err := Load(nil, func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.MaxTiles != 32 {
		t.Errorf("MaxTiles = %d, want 32", cfg.MaxTiles)
	}
	if cfg.ExtractWorkers != 3 {
		t.Errorf("ExtractWorkers = %d, want 3", cfg.ExtractWorkers)
	}
	for _, root := range []string{rootA, rootB} {
		found := false
		for _, allowed := range cfg.AllowRoots {
			if allowed == root {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("AllowRoots %v does not contain %s", cfg.AllowRoots, root)
		}
	}
}

func TestLoadMaxUploadGBPrecedence(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(configPath, []byte("max_upload_gb = 60\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(
		[]string{"--config", configPath, "--max-upload-gb", "80"},
		func(key string) string {
			if key == "CSVIEWER_MAX_UPLOAD_GB" {
				return "70"
			}
			return ""
		},
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MaxUploadGB != 80 {
		t.Errorf("MaxUploadGB = %d, want flag 80", cfg.MaxUploadGB)
	}

	cfg, err = Load([]string{"--config", configPath}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MaxUploadGB != 60 {
		t.Errorf("MaxUploadGB = %d, want file 60", cfg.MaxUploadGB)
	}
}

func TestValidateRejectsInvalidMaxUploadGB(t *testing.T) {
	cfg := Defaults()
	cfg.MaxUploadGB = 0
	if err := cfg.Validate(); err == nil {
		t.Error("Validate() accepted max upload GB of 0")
	}
}
