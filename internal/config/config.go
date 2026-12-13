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
	Host             string
	Port             int
	Open             bool
	ExitOnStdinClose bool
	CacheDir         string
	LogLevel         string
	FFmpegPath       string
	FFprobePath      string
	Token            string
	Version          string
	AllowRoots       []string
	MaxTiles         int
	MaxUploadGB      int
	ExtractWorkers   int

	MaxTranscodeLongSide int
	Desktop              bool
}

type fileConfig struct {
	Host             *string   `toml:"host"`
	Port             *int      `toml:"port"`
	Open             *bool     `toml:"open"`
	ExitOnStdinClose *bool     `toml:"exit_on_stdin_close"`
	CacheDir         *string   `toml:"cache_dir"`
	LogLevel         *string   `toml:"log_level"`
	FFmpegPath       *string   `toml:"ffmpeg"`
	FFprobePath      *string   `toml:"ffprobe"`
	Token            *string   `toml:"token"`
	AllowRoots       *[]string `toml:"allow_roots"`
	MaxTiles         *int      `toml:"max_tiles"`
	MaxUploadGB      *int      `toml:"max_upload_gb"`
	ExtractWorkers   *int      `toml:"extract_workers"`

	MaxTranscodeLongSide *int `toml:"max_transcode_long_side"`
}

// Defaults returns the built-in configuration.
func Defaults() Config {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = "."
	}

	allowRoots := []string{}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		allowRoots = append(allowRoots, home)
	}

	return Config{
		Host:           "127.0.0.1",
		Port:           8787,
		Open:           false,
		CacheDir:       filepath.Join(cacheDir, "contact-sheet-viewer"),
		LogLevel:       "info",
		Version:        "dev",
		AllowRoots:     allowRoots,
		MaxTiles:       500,
		MaxUploadGB:    50,
		ExtractWorkers: 4,

		MaxTranscodeLongSide: 1920,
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
	exitOnStdinClose := fs.Bool("exit-on-stdin-close", false, "shut down when stdin closes")
	cacheDir := fs.String("cache-dir", "", "cache directory")
	logLevel := fs.String("log-level", "", "log level: debug, info, warn, error")
	ffmpegPath := fs.String("ffmpeg", "", "path to the ffmpeg binary")
	ffprobePath := fs.String("ffprobe", "", "path to the ffprobe binary")
	token := fs.String("token", "", "bearer token for non-browser clients")
	configPath := fs.String("config", "", "path to a TOML config file")
	maxTiles := fs.Int("max-tiles", 0, "maximum number of tiles per sheet")
	maxUploadGB := fs.Int("max-upload-gb", 0, "maximum upload size in GiB")
	extractWorkers := fs.Int("extract-workers", 0, "parallel frame extraction workers")
	maxTranscodeLongSide := fs.Int("max-transcode-long-side", 0, "maximum HLS transcoding long side in pixels")
	var allowRoots stringList
	fs.Var(&allowRoots, "allow-root", "additional allowed media root (repeatable)")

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
	if seen["exit-on-stdin-close"] {
		cfg.ExitOnStdinClose = *exitOnStdinClose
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
	if seen["max-tiles"] {
		cfg.MaxTiles = *maxTiles
	}
	if seen["max-upload-gb"] {
		cfg.MaxUploadGB = *maxUploadGB
	}
	if seen["extract-workers"] {
		cfg.ExtractWorkers = *extractWorkers
	}
	if seen["max-transcode-long-side"] {
		cfg.MaxTranscodeLongSide = *maxTranscodeLongSide
	}
	cfg.AllowRoots = append(cfg.AllowRoots, allowRoots...)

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
	if fc.ExitOnStdinClose != nil {
		cfg.ExitOnStdinClose = *fc.ExitOnStdinClose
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
	if fc.AllowRoots != nil {
		cfg.AllowRoots = append(cfg.AllowRoots, (*fc.AllowRoots)...)
	}
	if fc.MaxTiles != nil {
		cfg.MaxTiles = *fc.MaxTiles
	}
	if fc.MaxUploadGB != nil {
		cfg.MaxUploadGB = *fc.MaxUploadGB
	}
	if fc.ExtractWorkers != nil {
		cfg.ExtractWorkers = *fc.ExtractWorkers
	}
	if fc.MaxTranscodeLongSide != nil {
		cfg.MaxTranscodeLongSide = *fc.MaxTranscodeLongSide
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
	if v := getenv("CSVIEWER_EXIT_ON_STDIN_CLOSE"); v != "" {
		if exit, err := strconv.ParseBool(v); err == nil {
			cfg.ExitOnStdinClose = exit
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
	if v := getenv("CSVIEWER_ALLOW_ROOTS"); v != "" {
		cfg.AllowRoots = append(cfg.AllowRoots, filepath.SplitList(v)...)
	}
	if v := getenv("CSVIEWER_MAX_TILES"); v != "" {
		if maxTiles, err := strconv.Atoi(v); err == nil {
			cfg.MaxTiles = maxTiles
		}
	}
	if v := getenv("CSVIEWER_MAX_UPLOAD_GB"); v != "" {
		if maxUploadGB, err := strconv.Atoi(v); err == nil {
			cfg.MaxUploadGB = maxUploadGB
		}
	}
	if v := getenv("CSVIEWER_EXTRACT_WORKERS"); v != "" {
		if workers, err := strconv.Atoi(v); err == nil {
			cfg.ExtractWorkers = workers
		}
	}
	if v := getenv("CSVIEWER_MAX_TRANSCODE_LONG_SIDE"); v != "" {
		if side, err := strconv.Atoi(v); err == nil {
			cfg.MaxTranscodeLongSide = side
		}
	}
	if v := getenv("CSVIEWER_DESKTOP"); v != "" {
		if desktop, err := strconv.ParseBool(v); err == nil {
			cfg.Desktop = desktop
		}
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

	if c.MaxTiles < 1 || c.MaxTiles > 500 {
		return fmt.Errorf("max tiles must be between 1 and 500, got %d", c.MaxTiles)
	}

	if c.MaxUploadGB < 1 || c.MaxUploadGB > 1024 {
		return fmt.Errorf("max upload GB must be between 1 and 1024, got %d", c.MaxUploadGB)
	}

	if c.ExtractWorkers < 1 || c.ExtractWorkers > 64 {
		return fmt.Errorf("extract workers must be between 1 and 64, got %d", c.ExtractWorkers)
	}

	if c.MaxTranscodeLongSide < 320 || c.MaxTranscodeLongSide > 8192 {
		return fmt.Errorf("max transcode long side must be between 320 and 8192, got %d", c.MaxTranscodeLongSide)
	}

	for _, root := range c.AllowRoots {
		if strings.TrimSpace(root) == "" {
			return errors.New("allowed root must not be empty")
		}
	}

	return nil
}

// MaxUploadBytes returns the upload limit in bytes.
func (c Config) MaxUploadBytes() int64 {
	return int64(c.MaxUploadGB) << 30
}

type stringList []string

func (l *stringList) String() string {
	return strings.Join(*l, string(os.PathListSeparator))
}

func (l *stringList) Set(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("allowed root must not be empty")
	}
	*l = append(*l, value)
	return nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
