package cache

import (
	"errors"
	"os"
	"testing"
)

func TestSheetAssetIDIsStable(t *testing.T) {
	params := []byte(`{"count":12,"strategy":"uniform"}`)
	first := SheetAssetID("fingerprint", params)
	second := SheetAssetID("fingerprint", params)
	if first != second {
		t.Fatalf("asset ids differ: %q vs %q", first, second)
	}
	if !isMetaID(first) {
		t.Errorf("asset id %q is not a metadata id", first)
	}
	if other := SheetAssetID("other", params); other == first {
		t.Error("different fingerprints should produce different asset ids")
	}
	if other := SheetAssetID("fingerprint", []byte(`{"count":13}`)); other == first {
		t.Error("different params should produce different asset ids")
	}
}

func TestWriteReadAndOpenAsset(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	metaID := SheetAssetID("fp", []byte("params"))
	meta := []byte(`{"assetId":"` + metaID + `"}`)
	imageID := ImageAssetID(metaID, 0)
	if err := store.WriteSheet(metaID, meta, [][]byte{[]byte("jpeg-bytes")}); err != nil {
		t.Fatal(err)
	}

	data, err := store.ReadSheet(metaID)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(meta) {
		t.Errorf("metadata = %q, want %q", data, meta)
	}

	file, err := store.OpenAsset(imageID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if file.Info.Size() != int64(len("jpeg-bytes")) {
		t.Errorf("asset size = %d", file.Info.Size())
	}

	if _, err := store.ReadSheet(imageID); !errors.Is(err, ErrNotFound) {
		t.Errorf("ReadSheet(image) error = %v, want ErrNotFound", err)
	}
	if _, err := store.OpenAsset(metaID); !errors.Is(err, ErrNotFound) {
		t.Errorf("OpenAsset(meta) error = %v, want ErrNotFound", err)
	}
	if _, err := store.OpenAsset("../../etc/passwd"); !errors.Is(err, ErrInvalidAssetID) {
		t.Errorf("traversal error = %v, want ErrInvalidAssetID", err)
	}
}

func TestWriteSheetIsIdempotent(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	metaID := SheetAssetID("fp", []byte("params"))
	if err := store.WriteSheet(metaID, []byte("first"), [][]byte{[]byte("a")}); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteSheet(metaID, []byte("second"), [][]byte{[]byte("b")}); err != nil {
		t.Fatal(err)
	}

	data, err := store.ReadSheet(metaID)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "first" {
		t.Errorf("metadata = %q, want the first write to win", data)
	}

	entries, err := os.ReadDir(store.root + "/tmp")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("temporary directory not cleaned up: %d entries", len(entries))
	}
}
