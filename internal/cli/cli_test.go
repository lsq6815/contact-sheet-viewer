package cli

import (
	"bytes"
	"encoding/json"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"contact-sheet-viewer/internal/media"
)

func TestProbeRequiresOneFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := Probe(nil, &stdout, &stderr); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}

func TestSheetRequiresOut(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := Sheet([]string{"missing.mp4"}, &stdout, &stderr); err == nil {
		t.Fatal("expected an error for a missing --out")
	}
}

func TestOutputPaths(t *testing.T) {
	single := outputPaths("sheet.jpg", 1)
	if len(single) != 1 || single[0] != "sheet.jpg" {
		t.Fatalf("single page paths = %v", single)
	}

	multiple := outputPaths("sheet.jpg", 3)
	want := []string{"sheet-1.jpg", "sheet-2.jpg", "sheet-3.jpg"}
	if strings.Join(multiple, ",") != strings.Join(want, ",") {
		t.Fatalf("multiple page paths = %v, want %v", multiple, want)
	}

	noExt := outputPaths("sheet", 2)
	if noExt[0] != "sheet-1.jpg" || noExt[1] != "sheet-2.jpg" {
		t.Fatalf("extensionless paths = %v", noExt)
	}
}

func TestCacheClear(t *testing.T) {
	root := t.TempDir()
	sheetDir := filepath.Join(root, "sheets", "asset_deadbeef")
	if err := os.MkdirAll(sheetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sheetDir, "0.jpg"), []byte("cached"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := Cache([]string{"clear", "--cache-dir", root}, &stdout, &stderr); err != nil {
		t.Fatalf("cache clear: %v: %s", err, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(root, "sheets", "asset_deadbeef")); !os.IsNotExist(err) {
		t.Fatalf("sheet cache still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "sheets")); err != nil {
		t.Fatalf("cache layout was not recreated: %v", err)
	}
	if !strings.Contains(stdout.String(), "cleared") {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
}

func TestProbeJSON(t *testing.T) {
	fixture := makeFixture(t)

	var stdout, stderr bytes.Buffer
	if err := Probe([]string{fixture, "--json"}, &stdout, &stderr); err != nil {
		t.Fatalf("probe: %v: %s", err, stderr.String())
	}

	var document probeDocument
	if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
		t.Fatalf("decode json: %v: %s", err, stdout.String())
	}
	if document.Kind != media.KindVideo {
		t.Fatalf("kind = %q, want video", document.Kind)
	}
	if document.Video == nil || document.Video.Width != 320 || document.Video.Height != 180 {
		t.Fatalf("video = %+v", document.Video)
	}
	if document.DurationSeconds < 0.5 {
		t.Fatalf("duration = %v", document.DurationSeconds)
	}
}

func TestSheetWritesJPEG(t *testing.T) {
	fixture := makeFixture(t)
	out := filepath.Join(t.TempDir(), "sheet.jpg")
	cacheDir := t.TempDir()

	var stdout, stderr bytes.Buffer
	err := Sheet([]string{
		fixture,
		"--out", out,
		"--count", "4",
		"--cols", "2",
		"--tile-width", "64",
		"--cache-dir", cacheDir,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("sheet: %v: %s", err, stderr.String())
	}

	file, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	image, err := jpeg.Decode(file)
	if err != nil {
		t.Fatalf("decode sheet: %v", err)
	}
	bounds := image.Bounds()
	if bounds.Dx() == 0 || bounds.Dy() == 0 {
		t.Fatalf("empty sheet image: %v", bounds)
	}
	if !strings.Contains(stdout.String(), out) {
		t.Fatalf("output does not mention %s: %s", out, stdout.String())
	}
}

func makeFixture(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping ffmpeg integration test in short mode")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}

	fixture := filepath.Join(t.TempDir(), "fixture.mp4")
	cmd := exec.Command(ffmpeg,
		"-hide_banner", "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24",
		"-t", "1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		fixture,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate fixture: %v: %s", err, output)
	}
	return fixture
}
