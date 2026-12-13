package uploads

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveStoresFileWithSafeName(t *testing.T) {
	root := t.TempDir()
	store := New(root)

	path, err := store.Save(`..\evil<>:"|?*.mp4`, strings.NewReader("video"), 1<<20)
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	if name := filepath.Base(path); name != "evil_______.mp4" {
		t.Errorf("stored name = %q, want evil_______.mp4", name)
	}
	if !strings.HasPrefix(path, root+string(filepath.Separator)) {
		t.Errorf("stored path %q is outside %q", path, root)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "video" {
		t.Errorf("stored content = %q, want video", data)
	}
}

func TestSaveRejectsOversizedUpload(t *testing.T) {
	root := t.TempDir()
	store := New(root)

	_, err := store.Save("clip.mp4", strings.NewReader("0123456789"), 4)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Save() error = %v, want ErrTooLarge", err)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("oversized upload left %d entries behind", len(entries))
	}
}

func TestRemoveDeletesUploadDirectory(t *testing.T) {
	root := t.TempDir()
	store := New(root)

	path, err := store.Save("clip.mp4", strings.NewReader("video"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(path); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("upload directory still exists: %v", err)
	}
}

func TestRemoveIgnoresPathsOutsideRoot(t *testing.T) {
	outside := t.TempDir()
	path := filepath.Join(outside, "media.mp4")
	if err := os.WriteFile(path, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}

	store := New(t.TempDir())
	if err := store.Remove(path); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("outside file was removed: %v", err)
	}

	nested := filepath.Join(store.root, "upload-a", "nested", "media.mp4")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(nested); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if _, err := os.Stat(nested); err != nil {
		t.Errorf("nested file was removed: %v", err)
	}
}

func TestCleanupOlderThanRemovesStaleUploads(t *testing.T) {
	root := t.TempDir()
	store := New(root)

	stale := filepath.Join(root, "upload-stale")
	fresh := filepath.Join(root, "upload-fresh")
	for _, dir := range []string{stale, fresh} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}

	if err := store.CleanupOlderThan(24 * time.Hour); err != nil {
		t.Fatalf("CleanupOlderThan() error = %v", err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale upload still exists: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("fresh upload was removed: %v", err)
	}
}
