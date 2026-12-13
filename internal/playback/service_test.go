package playback

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/media"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/sources"
)

func TestServiceProducesHLSPlaylistAndInitSegment(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.mov")
	output, err := exec.Command(ffmpeg,
		"-hide_banner", "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24",
		"-t", "1",
		"-c:v", "prores_ks", "-profile:v", "3", "-pix_fmt", "yuv422p10le",
		fixture,
	).CombinedOutput()
	if err != nil {
		t.Fatalf("generate fixture: %v\n%s", err, output)
	}

	store, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := New(store, ffmpeg, 1920, platform.H264Encoder{Name: "libx264"})
	t.Cleanup(service.Close)

	source := sources.Source{
		ID:          "src_test",
		Path:        fixture,
		Fingerprint: "fingerprint",
		Probe: media.Probe{
			Kind:            media.KindVideo,
			DurationSeconds: 1,
			Video:           &media.VideoStream{Codec: "prores", Width: 640, Height: 360, FPS: 24},
		},
	}

	ctx := context.Background()
	session, err := service.Create(ctx, source, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if session.Mode != media.PlaybackHLS {
		t.Fatalf("mode = %q, want hls", session.Mode)
	}

	master, err := service.OpenMaster(ctx, session.ID)
	if err != nil {
		entries, _ := os.ReadDir(filepath.Join(store.Root(), "playback", session.ID))
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		logData, _ := os.ReadFile(filepath.Join(store.Root(), "playback", session.ID, "ffmpeg.log"))
		t.Fatalf("open master: %v; files=%v log=%s", err, names, logData)
	}
	_ = master.File.Close()

	initSegment, err := service.OpenFile(ctx, session.ID, "init.mp4")
	if err != nil {
		service.mu.Lock()
		state := service.sessions[session.ID]
		exitErr := state.exitErr
		select {
		case <-state.done:
			t.Logf("ffmpeg finished with %v", exitErr)
		default:
			t.Log("ffmpeg still running")
		}
		service.mu.Unlock()
		entries, _ := os.ReadDir(filepath.Join(store.Root(), "playback", session.ID))
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		logData, _ := os.ReadFile(filepath.Join(store.Root(), "playback", session.ID, "ffmpeg.log"))
		t.Fatalf("open init: %v; files=%v log=%s", err, names, logData)
	}
	defer func() { _ = initSegment.File.Close() }()

	if initSegment.Info.Size() == 0 {
		t.Fatal("init segment is empty")
	}
}

func TestRunRemuxWrapsFailure(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	dir := t.TempDir()
	err = runRemux(context.Background(), ffmpeg, filepath.Join(dir, "missing.mov"), filepath.Join(dir, "out.mp4"), false)
	if !errors.Is(err, ErrTranscodeFailed) {
		t.Fatalf("error = %v, want ErrTranscodeFailed", err)
	}
}
