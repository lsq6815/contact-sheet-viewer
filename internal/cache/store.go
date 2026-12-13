// Package cache stores immutable, content-addressed sheet assets on disk.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrNotFound means the requested asset is not cached.
	ErrNotFound = errors.New("asset not found")
	// ErrInvalidAssetID means the asset id is malformed.
	ErrInvalidAssetID = errors.New("invalid asset id")
)

var (
	assetIDPattern = regexp.MustCompile(`^asset_[0-9a-f]{32}(?:_[0-9]+)?$`)
	metaIDPattern  = regexp.MustCompile(`^asset_[0-9a-f]{32}$`)
)

// Store is a filesystem-backed asset cache.
type Store struct {
	root string
}

// New creates the cache layout under root.
func New(root string) (*Store, error) {
	store := &Store{root: root}
	for _, dir := range []string{"sheets", "tmp"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			return nil, fmt.Errorf("create cache directory: %w", err)
		}
	}
	return store, nil
}

// SheetAssetID derives a stable metadata asset id from a source fingerprint and
// canonical parameter JSON.
func SheetAssetID(fingerprint string, canonicalParams []byte) string {
	return assetIDFromParts(fingerprint, string(canonicalParams))
}

// ImageAssetID derives the image asset id for one sheet page.
func ImageAssetID(metaAssetID string, index int) string {
	return fmt.Sprintf("%s_%d", metaAssetID, index)
}

// ReadSheet returns cached sheet metadata.
func (s *Store) ReadSheet(assetID string) ([]byte, error) {
	metaID, _, err := parseAssetID(assetID)
	if err != nil {
		return nil, err
	}
	if metaID != assetID {
		return nil, fmt.Errorf("%w: not a sheet metadata id", ErrNotFound)
	}

	data, err := os.ReadFile(filepath.Join(s.root, "sheets", assetID, "meta.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// WriteSheet atomically stores metadata and page images.
func (s *Store) WriteSheet(assetID string, meta []byte, images [][]byte) error {
	if !isMetaID(assetID) {
		return fmt.Errorf("%w: %q", ErrInvalidAssetID, assetID)
	}

	finalDir := filepath.Join(s.root, "sheets", assetID)
	if _, err := os.Stat(finalDir); err == nil {
		return nil
	}

	tmpDir, err := os.MkdirTemp(filepath.Join(s.root, "tmp"), "sheet-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if err := os.WriteFile(filepath.Join(tmpDir, "meta.json"), meta, 0o644); err != nil {
		return err
	}
	for index, image := range images {
		if err := os.WriteFile(filepath.Join(tmpDir, fmt.Sprintf("%d.jpg", index)), image, 0o644); err != nil {
			return err
		}
	}

	if err := os.MkdirAll(filepath.Dir(finalDir), 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmpDir, finalDir); err != nil {
		if _, statErr := os.Stat(finalDir); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

// AssetFile is an opened cached image.
type AssetFile struct {
	*os.File
	Info os.FileInfo
}

// OpenAsset opens a cached sheet page image.
func (s *Store) OpenAsset(assetID string) (*AssetFile, error) {
	metaID, index, err := parseAssetID(assetID)
	if err != nil {
		return nil, err
	}
	if index < 0 {
		return nil, fmt.Errorf("%w: not an image asset id", ErrNotFound)
	}

	path := filepath.Join(s.root, "sheets", metaID, strconv.Itoa(index)+".jpg")
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return &AssetFile{File: file, Info: info}, nil
}

// ModTime is a convenience for tests and diagnostics.
func (s *Store) ModTime(assetID string) time.Time {
	file, err := s.OpenAsset(assetID)
	if err != nil {
		return time.Time{}
	}
	_ = file.Close()
	return file.Info.ModTime()
}

func parseAssetID(assetID string) (string, int, error) {
	if !assetIDPattern.MatchString(assetID) {
		return "", -1, fmt.Errorf("%w: %q", ErrInvalidAssetID, assetID)
	}

	rest := strings.TrimPrefix(assetID, "asset_")
	if strings.Contains(rest, "_") {
		parts := strings.SplitN(rest, "_", 2)
		index, err := strconv.Atoi(parts[1])
		if err != nil || index < 0 {
			return "", -1, fmt.Errorf("%w: %q", ErrInvalidAssetID, assetID)
		}
		return "asset_" + parts[0], index, nil
	}
	return assetID, -1, nil
}

func isMetaID(assetID string) bool {
	return metaIDPattern.MatchString(assetID)
}

func assetIDFromParts(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "asset_" + hex.EncodeToString(sum[:])[:32]
}
