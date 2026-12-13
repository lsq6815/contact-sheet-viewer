package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"contact-sheet-viewer/internal/api/gen"
	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/jobs"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/playback"
	"contact-sheet-viewer/internal/session"
	"contact-sheet-viewer/internal/sheet"
	"contact-sheet-viewer/internal/sources"
)

func TestPlaybackRemuxAndHLS(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}

	dir := t.TempDir()
	mkv := filepath.Join(dir, "fixture.mkv")
	runFFmpeg(t, ffmpeg,
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		mkv,
	)
	prores := filepath.Join(dir, "fixture.mov")
	runFFmpeg(t, ffmpeg,
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "1",
		"-c:v", "prores_ks", "-profile:v", "3", "-pix_fmt", "yuv422p10le",
		"-c:a", "pcm_s16le",
		prores,
	)

	cacheStore, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry := sources.NewRegistry(ffprobe, []string{dir}, 32)
	sheets := sheet.NewService(cacheStore, ffmpeg, ffprobe, 4, 500)
	jobManager := jobs.New(2)
	t.Cleanup(jobManager.Close)
	playbackService := playback.New(cacheStore, ffmpeg, 1920, platform.H264Encoder{Name: "libx264"}, false)
	t.Cleanup(playbackService.Close)
	router := NewRouter(
		config.Config{
			Host:           "127.0.0.1",
			Port:           8787,
			Version:        "test",
			Token:          "test-token",
			MaxTiles:       500,
			ExtractWorkers: 4,
			AllowRoots:     []string{dir},
		},
		platform.FFmpegInfo{Available: true, Version: "test", FFmpegPath: ffmpeg, FFprobePath: ffprobe},
		session.NewStore(time.Hour),
		registry,
		sheets,
		jobManager,
		playbackService,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	cookies, csrf := startSession(t, router)

	capabilities := map[string]any{
		"capabilities": map[string]any{
			"containers":  []string{"mp4"},
			"videoCodecs": []string{"avc1.640028"},
			"audioCodecs": []string{"mp4a.40.2"},
		},
	}

	mkvSource := registerSource(t, router, mkv, csrf, cookies)
	remux := createPlayback(t, router, mkvSource.Id, capabilities, csrf, cookies)
	if remux.Mode != gen.PlaybackMode("remux") {
		t.Fatalf("mkv mode = %q, want remux (reason %v)", remux.Mode, remux.Reason)
	}
	if remux.SessionId == nil || remux.Url == nil {
		t.Fatalf("remux session is missing: %+v", remux)
	}

	mediaRec := request(t, router, http.MethodGet, "http://127.0.0.1:8787"+*remux.Url, nil, "", cookies)
	if mediaRec.Code != http.StatusOK {
		t.Fatalf("remux media status = %d; body=%s", mediaRec.Code, mediaRec.Body.String())
	}
	if contentType := mediaRec.Header().Get("Content-Type"); contentType != "video/mp4" {
		t.Errorf("remux content type = %q", contentType)
	}
	body := mediaRec.Body.Bytes()
	if len(body) < 12 || string(body[4:8]) != "ftyp" {
		t.Errorf("remuxed file is not an MP4")
	}
	deleteSession(t, router, *remux.SessionId, csrf, cookies)

	proresSource := registerSource(t, router, prores, csrf, cookies)
	hls := createPlayback(t, router, proresSource.Id, capabilities, csrf, cookies)
	if hls.Mode != gen.PlaybackMode("hls") {
		t.Fatalf("prores mode = %q, want hls (reason %v)", hls.Mode, hls.Reason)
	}
	if hls.SessionId == nil || hls.Url == nil {
		t.Fatalf("hls session is missing: %+v", hls)
	}

	playlistRec := request(t, router, http.MethodGet, "http://127.0.0.1:8787"+*hls.Url, nil, "", cookies)
	if playlistRec.Code != http.StatusOK {
		t.Fatalf("playlist status = %d; body=%s", playlistRec.Code, playlistRec.Body.String())
	}
	if contentType := playlistRec.Header().Get("Content-Type"); contentType != "application/vnd.apple.mpegurl" {
		t.Errorf("playlist content type = %q", contentType)
	}
	playlist := playlistRec.Body.String()
	if !strings.Contains(playlist, "#EXTM3U") || !strings.Contains(playlist, "init.mp4") {
		t.Errorf("playlist = %s", playlist)
	}

	initRec := request(t, router, http.MethodGet,
		"http://127.0.0.1:8787/v1/playback/"+*hls.SessionId+"/init.mp4", nil, "", cookies)
	if initRec.Code != http.StatusOK || initRec.Body.Len() == 0 {
		t.Fatalf("init segment status = %d len = %d body=%s", initRec.Code, initRec.Body.Len(), initRec.Body.String())
	}

	deleteSession(t, router, *hls.SessionId, csrf, cookies)
	afterDelete := request(t, router, http.MethodGet, "http://127.0.0.1:8787"+*hls.Url, nil, "", cookies)
	if afterDelete.Code != http.StatusNotFound {
		t.Errorf("playlist after delete status = %d, want 404", afterDelete.Code)
	}
}

func runFFmpeg(t *testing.T, ffmpeg string, args ...string) {
	t.Helper()

	full := append([]string{"-hide_banner", "-v", "error", "-y"}, args...)
	output, err := exec.Command(ffmpeg, full...).CombinedOutput()
	if err != nil {
		t.Fatalf("generate fixture: %v\n%s", err, output)
	}
}

func registerSource(t *testing.T, router http.Handler, path, csrf string, cookies []*http.Cookie) gen.Source {
	t.Helper()

	rec := request(t, router, http.MethodPost, "http://127.0.0.1:8787/v1/sources",
		strings.NewReader(string(mustJSON(t, map[string]string{"path": path}))), csrf, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create source status = %d; body=%s", rec.Code, rec.Body.String())
	}

	var source gen.Source
	if err := json.Unmarshal(rec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	return source
}

func createPlayback(t *testing.T, router http.Handler, sourceID string, body any, csrf string, cookies []*http.Cookie) gen.PlaybackSession {
	t.Helper()

	rec := request(t, router, http.MethodPost,
		"http://127.0.0.1:8787/v1/sources/"+sourceID+"/playback",
		strings.NewReader(string(mustJSON(t, body))), csrf, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("create playback status = %d; body=%s", rec.Code, rec.Body.String())
	}

	var session gen.PlaybackSession
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	return session
}

func deleteSession(t *testing.T, router http.Handler, id, csrf string, cookies []*http.Cookie) {
	t.Helper()

	rec := request(t, router, http.MethodDelete,
		"http://127.0.0.1:8787/v1/playback/"+id, nil, csrf, cookies)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete playback status = %d; body=%s", rec.Code, rec.Body.String())
	}
}
