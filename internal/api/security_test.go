package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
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

func TestRejectsPathOutsideAllowedRoots(t *testing.T) {
	allowed := t.TempDir()
	outside := t.TempDir()
	file := filepath.Join(outside, "secret.mp4")
	if err := os.WriteFile(file, []byte("not media"), 0o600); err != nil {
		t.Fatal(err)
	}

	cacheStore, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry := sources.NewRegistry("", []string{allowed}, 32)
	sheets := sheet.NewService(cacheStore, "", "", 4, 500)
	router := testRouterWithService(t, registry, sheets, cacheStore, platform.FFmpegInfo{})
	cookies, csrf := startSession(t, router)

	rec := request(t, router, http.MethodPost, "http://127.0.0.1:8787/v1/sources",
		strings.NewReader(string(mustJSON(t, map[string]string{"path": file}))), csrf, cookies)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}

	var problem gen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.Code == nil || *problem.Code != "path_not_allowed" {
		t.Errorf("code = %v, want path_not_allowed", problem.Code)
	}
}

func TestFFmpegUnavailableReturnsProblem(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}

	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.mp4")
	generateFixture(t, ffmpeg, fixture)

	cacheStore, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry := sources.NewRegistry(ffprobe, []string{dir}, 32)
	sheets := sheet.NewService(cacheStore, ffmpeg, ffprobe, 4, 500)

	available := testRouterWithService(t, registry, sheets, cacheStore,
		platform.FFmpegInfo{Available: true, Version: "test", FFmpegPath: ffmpeg, FFprobePath: ffprobe})
	cookies, csrf := startSession(t, available)
	source := registerSource(t, available, fixture, csrf, cookies)

	unavailable := testRouterWithService(t, registry, sheets, cacheStore, platform.FFmpegInfo{})
	newCookies, newCSRF := startSession(t, unavailable)

	rec := request(t, unavailable, http.MethodPost,
		"http://127.0.0.1:8787/v1/sources/"+source.Id+"/sheets",
		strings.NewReader(string(mustJSON(t, map[string]int{"count": 4}))), newCSRF, newCookies)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body=%s", rec.Code, rec.Body.String())
	}

	var problem gen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.Code == nil || *problem.Code != "ffmpeg_unavailable" {
		t.Errorf("code = %v, want ffmpeg_unavailable", problem.Code)
	}
}

func TestCancelJobEmitsCancelledAndWritesNoSheet(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}

	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.mp4")
	generateFixture(t, ffmpeg, fixture)

	cacheStore, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry := sources.NewRegistry(ffprobe, []string{dir}, 32)
	sheets := sheet.NewService(cacheStore, ffmpeg, ffprobe, 4, 500)
	router := testRouterWithService(t, registry, sheets, cacheStore,
		platform.FFmpegInfo{Available: true, Version: "test", FFmpegPath: ffmpeg, FFprobePath: ffprobe})
	cookies, csrf := startSession(t, router)

	source := registerSource(t, router, fixture, csrf, cookies)
	rec := request(t, router, http.MethodPost,
		"http://127.0.0.1:8787/v1/sources/"+source.Id+"/sheets",
		strings.NewReader(string(mustJSON(t, map[string]int{"count": 500}))), csrf, cookies)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("create sheet status = %d; body=%s", rec.Code, rec.Body.String())
	}

	var accepted gen.Job
	if err := json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}

	cancelRec := request(t, router, http.MethodDelete,
		"http://127.0.0.1:8787/v1/jobs/"+accepted.Id, nil, csrf, cookies)
	if cancelRec.Code != http.StatusAccepted {
		t.Fatalf("cancel status = %d; body=%s", cancelRec.Code, cancelRec.Body.String())
	}

	job := waitForJobState(t, router, accepted.Id, cookies, gen.JobState("cancelled"))
	if job.Result != nil {
		t.Errorf("cancelled job has a result: %+v", job.Result)
	}

	eventsRec := request(t, router, http.MethodGet,
		"http://127.0.0.1:8787/v1/jobs/"+accepted.Id+"/events", nil, "", cookies)
	if !strings.Contains(eventsRec.Body.String(), "event: job.cancelled") {
		t.Errorf("SSE events do not contain job.cancelled: %s", eventsRec.Body.String())
	}

	entries, err := os.ReadDir(filepath.Join(cacheStore.Root(), "sheets"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			t.Errorf("cancelled job wrote sheet asset %s", entry.Name())
		}
	}
}

func testRouterWithService(
	t *testing.T,
	registry *sources.Registry,
	sheets *sheet.Service,
	cacheStore *cache.Store,
	ffmpegInfo platform.FFmpegInfo,
) http.Handler {
	t.Helper()

	jobManager := jobs.New(2)
	t.Cleanup(jobManager.Close)
	playbackService := playback.New(cacheStore, ffmpegInfo.FFmpegPath, 1920, platform.H264Encoder{Name: "libx264"}, false)
	t.Cleanup(playbackService.Close)

	return NewRouter(
		config.Config{
			Host:           "127.0.0.1",
			Port:           8787,
			Version:        "test",
			Token:          "test-token",
			MaxTiles:       500,
			ExtractWorkers: 4,
		},
		ffmpegInfo,
		session.NewStore(time.Hour),
		registry,
		sheets,
		jobManager,
		playbackService,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
}

func waitForJobState(t *testing.T, router http.Handler, id string, cookies []*http.Cookie, want gen.JobState) gen.Job {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		rec := request(t, router, http.MethodGet, "http://127.0.0.1:8787/v1/jobs/"+id, nil, "", cookies)
		if rec.Code != http.StatusOK {
			t.Fatalf("get job status = %d; body=%s", rec.Code, rec.Body.String())
		}

		var job gen.Job
		if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
			t.Fatal(err)
		}
		if job.State == want {
			return job
		}
		if job.State == gen.JobState("completed") || job.State == gen.JobState("failed") {
			t.Fatalf("job ended as %s, want %s", job.State, want)
		}
		time.Sleep(20 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for job state %s", want)
	return gen.Job{}
}
