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
