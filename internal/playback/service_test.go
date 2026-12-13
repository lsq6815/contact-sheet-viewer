package playback

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	service := New(store, ffmpeg, 1920, platform.H264Encoder{Name: "libx264"}, false)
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

func TestHLSArgsApplyTonemapWhenAvailable(t *testing.T) {
	enabled := &Service{maxLongSide: 1920, encoder: platform.H264Encoder{Name: "libx264"}, hdrTonemap: true}
	filter := filterArg(enabled.hlsArgs("input.mov", true))
	if !strings.Contains(filter, "zscale") || !strings.Contains(filter, "tonemap=tonemap=hable") {
		t.Fatalf("HDR filter chain missing tone mapping: %s", filter)
	}

	unavailable := &Service{maxLongSide: 1920, encoder: platform.H264Encoder{Name: "libx264"}}
	filter = filterArg(unavailable.hlsArgs("input.mov", true))
	if strings.Contains(filter, "tonemap") || !strings.Contains(filter, "format=yuv420p") {
		t.Fatalf("fallback filter chain should keep plain SDR conversion: %s", filter)
	}

	filter = filterArg(enabled.hlsArgs("input.mov", false))
	if strings.Contains(filter, "zscale") {
		t.Fatalf("SDR input should not use tone mapping: %s", filter)
	}
}

func TestDescribeTranscodeExplainsHDRAndAlpha(t *testing.T) {
	hdr := &media.VideoStream{ColorTransfer: "smpte2084"}
	decision := describeTranscode(hdr, Decision{
		Mode:   media.PlaybackHLS,
		Reason: "HDR source requires transcoding",
	}, true)
	if !strings.Contains(decision.Reason, "tone mapping applied") {
		t.Errorf("reason = %q, want tone mapping note", decision.Reason)
	}

	decision = describeTranscode(hdr, Decision{
		Mode:   media.PlaybackHLS,
		Reason: "HDR source requires transcoding",
	}, false)
	if !strings.Contains(decision.Reason, "unavailable") {
		t.Errorf("reason = %q, want fallback note", decision.Reason)
	}

	alpha := &media.VideoStream{HasAlpha: true}
	decision = describeTranscode(alpha, Decision{Mode: media.PlaybackHLS, Reason: "alpha channel requires transcoding"}, true)
	if !strings.Contains(decision.Reason, "alpha channel is dropped") {
		t.Errorf("reason = %q, want alpha note", decision.Reason)
	}

	direct := describeTranscode(hdr, Decision{Mode: media.PlaybackDirect, Reason: "direct"}, true)
	if direct.Reason != "direct" {
		t.Errorf("direct reason = %q, want unchanged", direct.Reason)
	}
}

func filterArg(args []string) string {
	for index, arg := range args {
		if arg == "-vf" && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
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
