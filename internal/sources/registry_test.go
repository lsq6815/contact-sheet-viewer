package sources

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"contact-sheet-viewer/internal/media"
)

func TestRegisterRejectsPathOutsideRoots(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	file := filepath.Join(outside, "media.mp4")
	if err := os.WriteFile(file, []byte("not really a video"), 0o600); err != nil {
		t.Fatal(err)
	}

	registry := NewRegistry("", []string{root}, 32)
	_, err := registry.Register(context.Background(), file)
	if !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("Register() error = %v, want ErrPathNotAllowed", err)
	}
}

func TestRegisterAcceptsPathWithoutFFmpeg(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "media.mp4")
	if err := os.WriteFile(file, []byte("not really a video"), 0o600); err != nil {
		t.Fatal(err)
	}

	registry := NewRegistry("", []string{root}, 32)
	_, err := registry.Register(context.Background(), file)
	if !errors.Is(err, media.ErrFFmpegUnavailable) {
		t.Fatalf("Register() error = %v, want ErrFFmpegUnavailable", err)
	}
}

func TestRegisterStoredSkipsAllowedRoots(t *testing.T) {
	outside := t.TempDir()
	file := filepath.Join(outside, "media.mp4")
	if err := os.WriteFile(file, []byte("not really a video"), 0o600); err != nil {
		t.Fatal(err)
	}

	registry := NewRegistry("", []string{t.TempDir()}, 32)
	_, err := registry.RegisterStored(context.Background(), file)
	if !errors.Is(err, media.ErrFFmpegUnavailable) {
		t.Fatalf("RegisterStored() error = %v, want ErrFFmpegUnavailable", err)
	}
}

func TestRegisterRejectsDirectory(t *testing.T) {
	root := t.TempDir()
	registry := NewRegistry("", []string{root}, 32)
	_, err := registry.Register(context.Background(), root)
	if !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("Register() error = %v, want ErrInvalidPath", err)
	}
}

func TestFingerprintTracksContent(t *testing.T) {
	file := filepath.Join(t.TempDir(), "media.bin")
	if err := os.WriteFile(file, []byte("first version"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	first, err := fingerprintFile(file, info)
	if err != nil {
		t.Fatal(err)
	}
	second, err := fingerprintFile(file, info)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Errorf("fingerprint is not stable: %q vs %q", first, second)
	}

	if err := os.WriteFile(file, []byte("second version with a different length"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := fingerprintFile(file, info)
	if err != nil {
		t.Fatal(err)
	}
	if changed == first {
		t.Error("fingerprint did not change after content change")
	}
}

func TestRegistryEvictsOldest(t *testing.T) {
	registry := NewRegistry("", nil, 2)
	registry.entries["src_a"] = Source{ID: "src_a"}
	registry.entries["src_b"] = Source{ID: "src_b"}
	registry.entries["src_c"] = Source{ID: "src_c"}
	registry.order = []string{"src_a", "src_b", "src_c"}

	registry.evict()

	if _, ok := registry.entries["src_a"]; ok {
		t.Error("oldest entry was not evicted")
	}
	if len(registry.order) != 2 {
		t.Errorf("order length = %d, want 2", len(registry.order))
	}
}

func TestRegistryGetDelete(t *testing.T) {
	registry := NewRegistry("", nil, 32)
	registry.entries["src_a"] = Source{ID: "src_a", Name: "a.mp4"}
	registry.order = []string{"src_a"}

	if source, ok := registry.Get("src_a"); !ok || source.Name != "a.mp4" {
		t.Errorf("Get() = %+v, %v", source, ok)
	}
	if !registry.Delete("src_a") {
		t.Error("Delete() = false, want true")
	}
	if _, ok := registry.Get("src_a"); ok {
		t.Error("source still present after Delete")
	}
	if registry.Delete("src_a") {
		t.Error("second Delete() = true, want false")
	}
}
