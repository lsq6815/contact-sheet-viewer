package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"contact-sheet-viewer/internal/api"
	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/cli"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/jobs"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/playback"
	"contact-sheet-viewer/internal/session"
	"contact-sheet-viewer/internal/sheet"
	"contact-sheet-viewer/internal/sources"
	"contact-sheet-viewer/internal/uploads"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "serve":
			args = args[1:]
		case "probe":
			return cli.Probe(args[1:], os.Stdout, os.Stderr)
		case "sheet":
			return cli.Sheet(args[1:], os.Stdout, os.Stderr)
		case "cache":
			return cli.Cache(args[1:], os.Stdout, os.Stderr)
		case "version":
			fmt.Println(version)
			return nil
		case "help", "-h", "--help":
			printUsage()
			return nil
		default:
			return fmt.Errorf("unknown command %q (try \"csviewer help\")", args[0])
		}
	}

	cfg, err := config.Load(args, os.Getenv)
	if err != nil {
		return err
	}
	cfg.Version = version

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: logLevel(cfg.LogLevel),
	}))

	ffmpeg := platform.DiscoverFFmpeg(cfg.FFmpegPath, cfg.FFprobePath)
	tonemapCtx, tonemapCancel := context.WithTimeout(context.Background(), 3*time.Second)
	ffmpeg.HDRTonemap = platform.DetectHDRTonemap(tonemapCtx, ffmpeg.FFmpegPath)
	tonemapCancel()
	sessions := session.NewStore(12 * time.Hour)

	cacheStore, err := cache.New(cfg.CacheDir)
	if err != nil {
		return err
	}
	uploadStore := uploads.New(filepath.Join(cfg.CacheDir, "uploads"))
	if err := uploadStore.CleanupOlderThan(24 * time.Hour); err != nil {
		logger.Warn("clean up stale uploads failed", "error", err)
	}
	registry := sources.NewRegistry(ffmpeg.FFprobePath, cfg.AllowRoots, 32)
	sheets := sheet.NewService(cacheStore, ffmpeg.FFmpegPath, ffmpeg.FFprobePath, cfg.ExtractWorkers, cfg.MaxTiles)
	jobManager := jobs.New(min(4, runtime.NumCPU()))
	defer jobManager.Close()

	encoderCtx, encoderCancel := context.WithTimeout(context.Background(), 15*time.Second)
	encoder := platform.DetectH264Encoder(encoderCtx, ffmpeg.FFmpegPath)
	encoderCancel()
	playbackService := playback.New(cacheStore, ffmpeg.FFmpegPath, cfg.MaxTranscodeLongSide, encoder, ffmpeg.HDRTonemap)
	defer playbackService.Close()

	handler := api.NewRouter(cfg, ffmpeg, sessions, registry, sheets, jobManager, playbackService, logger)

	listener, err := net.Listen("tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		return fmt.Errorf("listen on %s:%d: %w", cfg.Host, cfg.Port, err)
	}

	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		return errors.New("unexpected listener address type")
	}

	displayHost := cfg.Host
	if displayHost == "0.0.0.0" || displayHost == "::" {
		displayHost = "127.0.0.1"
	}
	url := "http://" + net.JoinHostPort(displayHost, strconv.Itoa(addr.Port))

	// Sidecar handshake for desktop shells; logs stay on stderr.
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"port":    addr.Port,
		"token":   cfg.Token,
		"version": version,
	})

	logger.Info("server started",
		"url", url,
		"ffmpeg_available", ffmpeg.Available,
		"ffmpeg_version", ffmpeg.Version,
	)

	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()

	if cfg.Open {
		if err := platform.OpenBrowser(url); err != nil {
			logger.Warn("open browser failed", "error", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stdinClosed := stdinCloseSignal(cfg.ExitOnStdinClose, os.Stdin)

	select {
	case <-ctx.Done():
	case <-stdinClosed:
		logger.Info("stdin closed; shutting down")
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	return nil
}

func logLevel(value string) slog.Level {
	switch value {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func stdinCloseSignal(enabled bool, reader io.Reader) <-chan struct{} {
	if !enabled {
		return nil
	}

	closed := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, reader)
		close(closed)
	}()
	return closed
}

func printUsage() {
	fmt.Print(`Contact Sheet Viewer backend scaffold

Usage:
  csviewer serve [flags]    Start the local API and embedded web UI
  csviewer probe <file> [--json]                 Print media metadata
  csviewer sheet <file> --out <path> [flags]     Render a contact sheet
  csviewer cache clear [--cache-dir dir]         Remove generated cache
  csviewer version          Print the build version
  csviewer help             Show this help

Flags:
  --host string        Listen host (default 127.0.0.1)
  --port int           Listen port, 0 picks a free port (default 8787)
  --open               Open the browser after startup
  --exit-on-stdin-close  Shut down when stdin closes (Android/desktop embedders)
  --cache-dir string   Cache directory
  --log-level string   debug, info, warn, error (default info)
  --ffmpeg string      Path to the ffmpeg binary
  --ffprobe string     Path to the ffprobe binary
  --token string       Bearer token for non-browser clients
  --allow-root path    Additional allowed media root (repeatable)
  --max-tiles int      Maximum tiles per sheet (default 500)
  --max-upload-gb int  Maximum upload size in GiB (default 50)
  --extract-workers int Frame extraction concurrency (default 4)
  --max-transcode-long-side int  Maximum HLS transcoding long side (default 1920)
  --config string      Path to a TOML config file
`)
}
