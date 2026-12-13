// Package sources validates local media paths, fingerprints files, and keeps
// an in-memory registry of recently opened sources.
package sources

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"contact-sheet-viewer/internal/media"
)

var (
	// ErrPathNotAllowed means the path is outside the configured roots.
	ErrPathNotAllowed = errors.New("path not allowed")
	// ErrSourceNotFound means the path or registry entry does not exist.
	ErrSourceNotFound = errors.New("source not found")
	// ErrInvalidPath means the path is empty, a directory, or a device path.
	ErrInvalidPath = errors.New("invalid path")
)

// Source is a registered media file and its probe result.
type Source struct {
	ID                string
	Path              string
	Name              string
	SizeBytes         int64
	Fingerprint       string
	Probe             media.Probe
	SuggestedPlayback media.PlaybackMode
	CreatedAt         time.Time
}

// Registry tracks recently opened sources.
type Registry struct {
	mu          sync.Mutex
	entries     map[string]Source
	order       []string
	limit       int
	ffprobePath string
	allowRoots  []string
	now         func() time.Time
}

// NewRegistry builds a registry. ffprobePath may be empty, in which case
// registration fails with media.ErrFFmpegUnavailable.
func NewRegistry(ffprobePath string, allowRoots []string, limit int) *Registry {
	if limit <= 0 {
		limit = 32
	}

	roots := make([]string, 0, len(allowRoots))
	for _, root := range allowRoots {
		if normalized := normalizeRoot(root); normalized != "" {
			roots = append(roots, normalized)
		}
	}

	return &Registry{
		entries:     make(map[string]Source),
		limit:       limit,
		ffprobePath: ffprobePath,
		allowRoots:  roots,
		now:         time.Now,
	}
}

// Register validates, probes, and stores a local media file.
func (r *Registry) Register(ctx context.Context, rawPath string) (Source, error) {
	return r.register(ctx, rawPath, false)
}

// RegisterStored probes and stores a file the server itself wrote, such as an
// upload. The path is trusted and skips the allowed-roots check.
func (r *Registry) RegisterStored(ctx context.Context, rawPath string) (Source, error) {
	return r.register(ctx, rawPath, true)
}

func (r *Registry) register(ctx context.Context, rawPath string, trusted bool) (Source, error) {
	path, err := r.resolvePath(rawPath, trusted)
	if err != nil {
		return Source{}, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return Source{}, fmt.Errorf("%w: %v", ErrSourceNotFound, err)
	}
	if info.IsDir() {
		return Source{}, fmt.Errorf("%w: directories cannot be opened", ErrInvalidPath)
	}

	fingerprint, err := fingerprintFile(path, info)
	if err != nil {
		return Source{}, fmt.Errorf("%w: %v", ErrSourceNotFound, err)
	}

	probe, err := media.ProbeFile(ctx, r.ffprobePath, path)
	if err != nil {
		return Source{}, err
	}

	source := Source{
		ID:                newID("src"),
		Path:              path,
		Name:              filepath.Base(path),
		SizeBytes:         info.Size(),
		Fingerprint:       fingerprint,
		Probe:             probe,
		SuggestedPlayback: media.SuggestedPlayback(probe),
		CreatedAt:         r.now().UTC(),
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for id, existing := range r.entries {
		if existing.Path == path {
			existing.Probe = source.Probe
			existing.Fingerprint = source.Fingerprint
			existing.SizeBytes = source.SizeBytes
			existing.SuggestedPlayback = source.SuggestedPlayback
			r.entries[id] = existing
			r.touch(id)
			return existing, nil
		}
	}

	r.entries[source.ID] = source
	r.order = append(r.order, source.ID)
	r.evict()

	return source, nil
}

// Get returns a registered source.
func (r *Registry) Get(id string) (Source, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	source, ok := r.entries[id]
	if !ok {
		return Source{}, false
	}
	r.touch(id)
	return source, true
}

// Delete removes a source from the registry without touching the file.
func (r *Registry) Delete(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.entries[id]; !ok {
		return false
	}
	delete(r.entries, id)

	for index, existing := range r.order {
		if existing == id {
			r.order = append(r.order[:index], r.order[index+1:]...)
			break
		}
	}
	return true
}

func (r *Registry) touch(id string) {
	for index, existing := range r.order {
		if existing == id {
			r.order = append(r.order[:index], r.order[index+1:]...)
			r.order = append(r.order, id)
			return
		}
	}
}

func (r *Registry) evict() {
	for len(r.order) > r.limit {
		oldest := r.order[0]
		r.order = r.order[1:]
		delete(r.entries, oldest)
	}
}

func (r *Registry) resolvePath(rawPath string, trusted bool) (string, error) {
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" {
		return "", fmt.Errorf("%w: path is empty", ErrInvalidPath)
	}
	if isDevicePath(rawPath) {
		return "", fmt.Errorf("%w: device paths are not allowed", ErrPathNotAllowed)
	}

	abs, err := filepath.Abs(rawPath)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidPath, err)
	}
	abs = filepath.Clean(abs)

	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrSourceNotFound, err)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidPath, err)
	}

	if !trusted && !r.allowed(resolved) {
		return "", fmt.Errorf("%w: the path is outside the configured roots", ErrPathNotAllowed)
	}

	return resolved, nil
}

func (r *Registry) allowed(path string) bool {
	for _, root := range r.allowRoots {
		if runtime.GOOS == "windows" {
			lowerRoot := strings.ToLower(root)
			lowerPath := strings.ToLower(path)
			if lowerPath == lowerRoot || strings.HasPrefix(lowerPath, lowerRoot+string(filepath.Separator)) {
				return true
			}
			continue
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

func normalizeRoot(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return filepath.Clean(abs)
}

func isDevicePath(path string) bool {
	upper := strings.ToUpper(path)
	return strings.HasPrefix(upper, `\\.\`) || strings.HasPrefix(upper, `\\?\GLOBALROOT`)
}

// Fingerprint returns the content key used for cache addressing.
func Fingerprint(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("%w: directories cannot be fingerprinted", ErrInvalidPath)
	}
	return fingerprintFile(path, info)
}

func fingerprintFile(path string, info os.FileInfo) (string, error) {
	const window = 1 << 20

	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()

	hash := sha256.New()
	head := make([]byte, window)
	read, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	_, _ = hash.Write(head[:read])

	if info.Size() > window {
		tailSize := int64(window)
		if info.Size() < 2*window {
			tailSize = info.Size() - window
		}
		if tailSize > 0 {
			if _, err := file.Seek(info.Size()-tailSize, io.SeekStart); err != nil {
				return "", err
			}
			tail := make([]byte, tailSize)
			read, err := io.ReadFull(file, tail)
			if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
				return "", err
			}
			_, _ = hash.Write(tail[:read])
		}
	}

	_, _ = fmt.Fprintf(hash, "|%d|%d", info.Size(), info.ModTime().UnixNano())
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func newID(prefix string) string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buf)
}
