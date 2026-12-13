package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config contains the runtime settings for the local server.
type Config struct {
	Host        string
	Port        int
	Open        bool
	CacheDir    string
	LogLevel    string
	FFmpegPath  string
	FFprobePath string
	Token       string
	Version     string
}

type fileConfig struct {
	Host        *string `toml:"host"`
	Port        *int    `toml:"port"`
	Open        *bool   `toml:"open"`
	CacheDir    *string `toml:"cache_dir"`
	LogLevel    *string `toml:"log_level"`
	FFmpegPath  *string `toml:"ffmpeg"`
	FFprobePath *string `toml:"ffprobe"`
	Token       *string `toml:"token"`
}

// Defaults returns the built-in configuration.
func Defaults() Config {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = "."
	}

	return Config{
		Host:     "127.0.0.1",
		Port:     8787,
		Open:     false,
		CacheDir: filepath.Join(cacheDir, "contact-sheet-viewer"),
		LogLevel: "info",
		Version:  "dev",
	}
}

// Load resolves configuration with precedence: flags > environment > TOML > defaults.
func Load(args []string, getenv func(string) string) (Config, error) {
	cfg := Defaults()

	fs := flag.NewFlagSet("csviewer", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	host := fs.String("host", "", "listen host")
	port := fs.Int("port", -1, "listen port (0 picks a free port)")
	open := fs.Bool("open", false, "open the browser after startup")
	cacheDir := fs.String("cache-dir", "", "cache directory")
	logLevel := fs.String("log-level", "", "log level: debug, info, warn, error")
	ffmpegPath := fs.String("ffmpeg", "", "path to the ffmpeg binary")
	ffprobePath := fs.String("ffprobe", "", "path to the ffprobe binary")
	token := fs.String("token", "", "bearer token for non-browser clients")
	configPath := fs.String("config", "", "path to a TOML config file")

	if err := fs.Parse(args); err != nil {
		return cfg, err
	}

	seen := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		seen[f.Name] = true
	})

	path := ""
	if seen["config"] {
		path = *configPath
	} else if envPath := getenv("CSVIEWER_CONFIG"); envPath != "" {
		path = envPath
	} else if _, err := os.Stat("config.toml"); err == nil {
		path = "config.toml"
	}

	if path != "" {
		if err := applyFile(&cfg, path); err != nil {
			return cfg, err
		}
	}

	applyEnv(&cfg, getenv)

	if seen["host"] {
		cfg.Host = *host
	}
	if seen["port"] {
		cfg.Port = *port
	}
	if seen["open"] {
		cfg.Open = *open
	}
	if seen["cache-dir"] {
		cfg.CacheDir = *cacheDir
	}
	if seen["log-level"] {
		cfg.LogLevel = *logLevel
	}
	if seen["ffmpeg"] {
		cfg.FFmpegPath = *ffmpegPath
	}
	if seen["ffprobe"] {
		cfg.FFprobePath = *ffprobePath
	}
	if seen["token"] {
		cfg.Token = *token
	}

	if cfg.Token == "" {
		tokenValue, err := randomToken()
		if err != nil {
			return cfg, fmt.Errorf("generate token: %w", err)
		}
		cfg.Token = tokenValue
	}

	if err := cfg.Validate(); err != nil {
		return cfg, err
	}

	return cfg, nil
}

func applyFile(cfg *Config, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config %s: %w", path, err)
	}

	var fc fileConfig
	if err := toml.Unmarshal(data, &fc); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}

	if fc.Host != nil {
		cfg.Host = *fc.Host
	}
	if fc.Port != nil {
		cfg.Port = *fc.Port
	}
	if fc.Open != nil {
		cfg.Open = *fc.Open
	}
	if fc.CacheDir != nil {
		cfg.CacheDir = *fc.CacheDir
	}
	if fc.LogLevel != nil {
		cfg.LogLevel = *fc.LogLevel
	}
	if fc.FFmpegPath != nil {
		cfg.FFmpegPath = *fc.FFmpegPath
	}
	if fc.FFprobePath != nil {
		cfg.FFprobePath = *fc.FFprobePath
	}
	if fc.Token != nil {
		cfg.Token = *fc.Token
	}

	return nil
}

func applyEnv(cfg *Config, getenv func(string) string) {
	if v := getenv("CSVIEWER_HOST"); v != "" {
		cfg.Host = v
	}
	if v := getenv("CSVIEWER_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Port = port
		}
	}
	if v := getenv("CSVIEWER_OPEN"); v != "" {
		if open, err := strconv.ParseBool(v); err == nil {
			cfg.Open = open
		}
	}
	if v := getenv("CSVIEWER_CACHE_DIR"); v != "" {
		cfg.CacheDir = v
	}
	if v := getenv("CSVIEWER_LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}
	if v := getenv("FFMPEG_PATH"); v != "" {
		cfg.FFmpegPath = v
	}
	if v := getenv("FFPROBE_PATH"); v != "" {
		cfg.FFprobePath = v
	}
	if v := getenv("CSVIEWER_TOKEN"); v != "" {
		cfg.Token = v
	}
}

// Validate checks values that cannot be corrected automatically.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Host) == "" {
		return errors.New("host must not be empty")
	}
	if c.Port < 0 || c.Port > 65535 {
		return fmt.Errorf("port must be between 0 and 65535, got %d", c.Port)
	}

	switch strings.ToLower(c.LogLevel) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("invalid log level %q", c.LogLevel)
	}

	if strings.TrimSpace(c.CacheDir) == "" {
		return errors.New("cache directory must not be empty")
	}

	return nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
