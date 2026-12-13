// Package uploads streams browser uploads into a cache directory.
package uploads

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrTooLarge means the upload exceeded the configured byte limit.
var ErrTooLarge = errors.New("upload exceeds the configured limit")

const (
	maxFilenameRunes = 180
	maxExtensionLen  = 32
)

var (
	invalidFilenameChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	reservedBasenames    = map[string]bool{
		"con": true, "prn": true, "aux": true, "nul": true,
		"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
		"com6": true, "com7": true, "com8": true, "com9": true,
		"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
		"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
	}
)

// Store owns the upload directory under the application cache.
type Store struct {
	root string
}

// New creates a store rooted at dir. The directory is created on first write.
func New(dir string) *Store {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return &Store{root: filepath.Clean(dir)}
}

// Save streams r into a fresh upload directory and returns the stored path.
func (s *Store) Save(filename string, r io.Reader, maxBytes int64) (string, error) {
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return "", fmt.Errorf("create upload directory: %w", err)
	}

	dir, err := os.MkdirTemp(s.root, "upload-")
	if err != nil {
		return "", fmt.Errorf("create upload directory: %w", err)
	}

	path := filepath.Join(dir, safeFilename(filename))
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}

	reader := r
	if maxBytes > 0 {
		reader = io.LimitReader(r, maxBytes+1)
	}
	written, copyErr := io.Copy(file, reader)
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.RemoveAll(dir)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.RemoveAll(dir)
		return "", closeErr
	}
	if maxBytes > 0 && written > maxBytes {
		_ = os.RemoveAll(dir)
		return "", ErrTooLarge
	}

	return path, nil
}

// Remove deletes the upload directory that holds path. Paths outside the
// uploads root are ignored.
func (s *Store) Remove(path string) error {
	dir := filepath.Dir(filepath.Clean(path))
	rel, err := filepath.Rel(s.root, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil
	}
	if strings.Contains(rel, string(filepath.Separator)) {
		return nil
	}
	return os.RemoveAll(dir)
}

// CleanupOlderThan removes upload directories last modified before the cutoff.
func (s *Store) CleanupOlderThan(age time.Duration) error {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	cutoff := time.Now().Add(-age)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(s.root, entry.Name()))
	}
	return nil
}

func safeFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	name = invalidFilenameChars.ReplaceAllString(name, "_")
	name = strings.TrimSpace(name)
	name = strings.Trim(name, ".")

	if name == "" {
		return "upload"
	}

	base := strings.TrimSuffix(name, filepath.Ext(name))
	if reservedBasenames[strings.ToLower(base)] {
		name = "_" + name
	}

	if utf8.RuneCountInString(name) > maxFilenameRunes {
		ext := filepath.Ext(name)
		if utf8.RuneCountInString(ext) > maxExtensionLen {
			ext = ""
		}
		limit := maxFilenameRunes - utf8.RuneCountInString(ext)
		name = string([]rune(name)[:limit]) + ext
	}

	return name
}
