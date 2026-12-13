package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/media"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/sheet"
	"contact-sheet-viewer/internal/sources"
)

// Sheet runs the `csviewer sheet` command.
func Sheet(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("sheet", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "", "output image path")
	count := fs.Int("count", 0, "number of tiles")
	cols := fs.Int("cols", 0, "tiles per row")
	tileWidth := fs.Int("tile-width", 0, "thumbnail width in pixels")
	gap := fs.Int("gap", 0, "gap between tiles in pixels")
	quality := fs.Int("quality", 0, "JPEG quality")
	strategy := fs.String("strategy", "", "uniform, interval, scene, or keyframe")
	interval := fs.Float64("interval", 0, "seconds between samples for interval strategy")
	sceneThreshold := fs.Float64("scene-threshold", 0, "scene change threshold")
	ffmpeg := fs.String("ffmpeg", "", "path to the ffmpeg binary")
	ffprobe := fs.String("ffprobe", "", "path to the ffprobe binary")
	cacheDir := fs.String("cache-dir", "", "cache directory")
	workers := fs.Int("extract-workers", 0, "parallel frame extraction workers")
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, `usage: csviewer sheet <file> --out <path> [flags]

flags:
  --count n              number of tiles (default 24)
  --cols n               tiles per row (default 6)
  --tile-width px        thumbnail width (default 192)
  --gap px               gap between tiles (default 8)
  --quality n            JPEG quality (default 88)
  --strategy name        uniform, interval, scene, or keyframe
  --interval seconds     sampling interval for interval strategy
  --scene-threshold n    scene change threshold
  --cache-dir dir        cache directory
  --extract-workers n    parallel frame extraction workers
`)
	}
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(*out) == "" {
		return errors.New("--out is required")
	}
	path, err := singleFileArg(positional)
	if err != nil {
		return err
	}

	cfg, err := config.Load(nil, os.Getenv)
	if err != nil {
		return err
	}
	ff := platform.DiscoverFFmpeg(firstNonEmpty(*ffmpeg, cfg.FFmpegPath), firstNonEmpty(*ffprobe, cfg.FFprobePath))
	if ff.FFmpegPath == "" || ff.FFprobePath == "" {
		return errors.New("ffmpeg and ffprobe are required; install FFmpeg or pass --ffmpeg/--ffprobe")
	}
	if *cacheDir != "" {
		cfg.CacheDir = *cacheDir
	}
	if *workers > 0 {
		cfg.ExtractWorkers = *workers
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	probe, err := media.ProbeFile(ctx, ff.FFprobePath, path)
	if err != nil {
		return err
	}
	fingerprint, err := sources.Fingerprint(path)
	if err != nil {
		return err
	}

	params := sheet.DefaultParams()
	if *strategy != "" {
		params.Strategy = *strategy
	}
	if *count > 0 {
		params.Count = *count
	}
	if *cols > 0 {
		params.Cols = *cols
	}
	if *tileWidth > 0 {
		params.TileWidth = *tileWidth
	}
	if *gap > 0 {
		params.Gap = *gap
	}
	if *quality > 0 {
		params.Quality = *quality
	}
	if *interval > 0 {
		params.IntervalSeconds = *interval
	}
	if *sceneThreshold > 0 {
		params.SceneThreshold = *sceneThreshold
	}
	if err := params.Validate(cfg.MaxTiles); err != nil {
		return err
	}

	store, err := cache.New(cfg.CacheDir)
	if err != nil {
		return err
	}
	service := sheet.NewService(store, ff.FFmpegPath, ff.FFprobePath, cfg.ExtractWorkers, cfg.MaxTiles)
	result, err := service.Generate(ctx, sheet.Input{
		SourceID:    "src_cli",
		Path:        path,
		Fingerprint: fingerprint,
		Probe:       probe,
	}, params)
	if err != nil {
		return err
	}

	paths := outputPaths(*out, len(result.Pages))
	for index, page := range result.Pages {
		if err := writeAsset(store, page.AssetID, paths[index]); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "%s %dx%d\n", paths[index], page.Width, page.Height)
	}
	return nil
}

func outputPaths(out string, pages int) []string {
	if pages <= 1 {
		return []string{out}
	}
	ext := filepath.Ext(out)
	base := strings.TrimSuffix(out, ext)
	if ext == "" {
		ext = ".jpg"
	}
	paths := make([]string, pages)
	for index := range paths {
		paths[index] = fmt.Sprintf("%s-%d%s", base, index+1, ext)
	}
	return paths
}

func writeAsset(store *cache.Store, assetID, destination string) error {
	asset, err := store.OpenAsset(assetID)
	if err != nil {
		return err
	}
	defer func() { _ = asset.Close() }()

	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".csviewer-sheet-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := io.Copy(tmp, asset); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, destination)
}
