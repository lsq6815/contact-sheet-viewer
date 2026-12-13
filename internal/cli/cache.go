package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/config"
)

// Cache runs the `csviewer cache` command.
func Cache(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "clear" {
		return errors.New(`usage: csviewer cache clear [--cache-dir dir]`)
	}

	fs := flag.NewFlagSet("cache clear", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cacheDir := fs.String("cache-dir", "", "cache directory")
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, "usage: csviewer cache clear [--cache-dir dir]\n")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	cfg, err := config.Load(nil, os.Getenv)
	if err != nil {
		return err
	}
	if *cacheDir != "" {
		cfg.CacheDir = *cacheDir
	}

	root, err := filepath.Abs(cfg.CacheDir)
	if err != nil {
		return fmt.Errorf("resolve cache directory: %w", err)
	}
	if err := ensureSafeCacheRoot(root); err != nil {
		return err
	}

	var freed int64
	for _, name := range []string{"sheets", "media", "playback", "uploads", "tmp"} {
		dir := filepath.Join(root, name)
		freed += directorySize(dir)
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove %s: %w", dir, err)
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if _, err := cache.New(root); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(stdout, "cleared %s (%s)\n", root, humanBytes(freed))
	return nil
}

func ensureSafeCacheRoot(root string) error {
	clean := filepath.Clean(root)
	volume := filepath.VolumeName(clean) + string(os.PathSeparator)
	if clean == volume {
		return errors.New("refusing to clear a filesystem root")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if samePath(clean, home) {
			return errors.New("refusing to clear the home directory")
		}
	}
	return nil
}

func samePath(left, right string) bool {
	left = filepath.Clean(left)
	right = filepath.Clean(right)
	if os.PathSeparator == '\\' {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func directorySize(dir string) int64 {
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

func humanBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for value := bytes / unit; value >= unit; value /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
