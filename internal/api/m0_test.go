package api

import (
	"bytes"
	"contact-sheet-viewer/internal/api/gen"
	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/jobs"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/playback"
	"contact-sheet-viewer/internal/session"
	"contact-sheet-viewer/internal/sheet"
	"contact-sheet-viewer/internal/sources"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestM0SourceSheetAndStreamFlow(t *testing.T) {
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

	sourceRec := request(t, router, http.MethodPost, "http://127.0.0.1:8787/v1/sources",
		bytes.NewReader(mustJSON(t, map[string]string{"path": fixture})), csrf, cookies)
	if sourceRec.Code != http.StatusCreated {
		t.Fatalf("create source status = %d; body=%s", sourceRec.Code, sourceRec.Body.String())
	}
	var source gen.Source
	if err := json.Unmarshal(sourceRec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	if source.Probe.Video == nil || source.Probe.Video.Width != 640 || source.Probe.Video.Height != 360 {
		t.Errorf("probe video = %+v", source.Probe.Video)
	}
	if source.SuggestedPlayback != gen.PlaybackMode("direct") {
		t.Errorf("suggestedPlayback = %q", source.SuggestedPlayback)
	}

	sheetRec := request(t, router, http.MethodPost,
		"http://127.0.0.1:8787/v1/sources/"+source.Id+"/sheets",
		bytes.NewReader(mustJSON(t, map[string]int{"count": 12})), csrf, cookies)
	if sheetRec.Code != http.StatusAccepted {
		t.Fatalf("create sheet status = %d; body=%s", sheetRec.Code, sheetRec.Body.String())
	}
	var accepted gen.Job
	if err := json.Unmarshal(sheetRec.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.Type != gen.JobType("sheet") {
		t.Errorf("job type = %q", accepted.Type)
	}

	job := waitForJob(t, router, accepted.Id, cookies)
	if job.Result == nil || job.Result.Sheet == nil {
		t.Fatalf("completed job has no sheet result: %+v", job)
	}
	generated := *job.Result.Sheet
	if len(generated.Tiles) != 12 {
		t.Fatalf("tiles = %d, want 12", len(generated.Tiles))
	}
	if len(generated.Sheets) != 1 {
		t.Fatalf("sheets = %d, want 1", len(generated.Sheets))
	}
	if generated.Sheets[0].Width != 1208 || generated.Sheets[0].Height != 240 {
		t.Errorf("sheet size = %dx%d", generated.Sheets[0].Width, generated.Sheets[0].Height)
	}

	eventsRec := request(t, router, http.MethodGet,
		"http://127.0.0.1:8787/v1/jobs/"+job.Id+"/events", nil, "", cookies)
	if eventsRec.Code != http.StatusOK {
		t.Fatalf("events status = %d; body=%s", eventsRec.Code, eventsRec.Body.String())
	}
	if contentType := eventsRec.Header().Get("Content-Type"); contentType != "text/event-stream" {
		t.Errorf("events content type = %q", contentType)
	}
	eventsBody := eventsRec.Body.String()
	if !strings.Contains(eventsBody, "retry: 3000") {
		t.Error("SSE response has no retry hint")
	}
	if !strings.Contains(eventsBody, "event: job.progress") {
		t.Errorf("SSE response has no progress event: %s", eventsBody)
	}
	if !strings.Contains(eventsBody, "event: job.completed") {
		t.Errorf("SSE response has no completed event: %s", eventsBody)
	}

	cachedRec := request(t, router, http.MethodPost,
		"http://127.0.0.1:8787/v1/sources/"+source.Id+"/sheets",
		bytes.NewReader(mustJSON(t, map[string]int{"count": 12})), csrf, cookies)
	if cachedRec.Code != http.StatusOK {
		t.Fatalf("cached sheet status = %d; body=%s", cachedRec.Code, cachedRec.Body.String())
	}
	var cached gen.Sheet
	if err := json.Unmarshal(cachedRec.Body.Bytes(), &cached); err != nil {
		t.Fatal(err)
	}
	if cached.AssetId != generated.AssetId || len(cached.Tiles) != 12 {
		t.Errorf("cached sheet differs: %+v", cached)
	}

	intervalRec := request(t, router, http.MethodPost,
		"http://127.0.0.1:8787/v1/sources/"+source.Id+"/sheets",
		bytes.NewReader(mustJSON(t, map[string]any{
			"strategy":        "interval",
			"intervalSeconds": 1,
			"count":           12,
		})), csrf, cookies)
	if intervalRec.Code != http.StatusAccepted {
		t.Fatalf("interval sheet status = %d; body=%s", intervalRec.Code, intervalRec.Body.String())
	}
	var intervalJob gen.Job
	if err := json.Unmarshal(intervalRec.Body.Bytes(), &intervalJob); err != nil {
		t.Fatal(err)
	}
	intervalDone := waitForJob(t, router, intervalJob.Id, cookies)
	if intervalDone.Result == nil || intervalDone.Result.Sheet == nil {
		t.Fatalf("interval job has no sheet result: %+v", intervalDone)
	}
	intervalSheet := *intervalDone.Result.Sheet
	if intervalSheet.Params.Strategy != gen.SheetParamsStrategy("interval") {
		t.Errorf("interval strategy = %q", intervalSheet.Params.Strategy)
	}
	if intervalSheet.Params.IntervalSeconds != 1 {
		t.Errorf("intervalSeconds = %v, want 1", intervalSheet.Params.IntervalSeconds)
	}
	if len(intervalSheet.Tiles) < 1 {
		t.Errorf("interval tiles = %d", len(intervalSheet.Tiles))
	}

	cancelRec := request(t, router, http.MethodDelete,
		"http://127.0.0.1:8787/v1/jobs/"+job.Id, nil, csrf, cookies)
	if cancelRec.Code != http.StatusAccepted {
		t.Errorf("cancel completed job status = %d, want 202", cancelRec.Code)
	}

	assetRec := request(t, router, http.MethodGet,
		"http://127.0.0.1:8787/v1/assets/"+generated.Sheets[0].AssetId, nil, "", cookies)
	if assetRec.Code != http.StatusOK {
		t.Fatalf("asset status = %d; body=%s", assetRec.Code, assetRec.Body.String())
	}
	if contentType := assetRec.Header().Get("Content-Type"); contentType != "image/jpeg" {
		t.Errorf("asset content type = %q", contentType)
	}
	if !bytes.HasPrefix(assetRec.Body.Bytes(), []byte{0xff, 0xd8}) {
		t.Error("asset is not a JPEG")
	}
	if etag := assetRec.Header().Get("ETag"); etag == "" {
		t.Error("asset ETag is empty")
	}

	streamReq := httptest.NewRequest(http.MethodGet,
		"http://127.0.0.1:8787/v1/sources/"+source.Id+"/stream", nil)
	streamReq.Header.Set("Range", "bytes=0-99")
	for _, cookie := range cookies {
		streamReq.AddCookie(cookie)
	}
	streamRec := httptest.NewRecorder()
	router.ServeHTTP(streamRec, streamReq)
	if streamRec.Code != http.StatusPartialContent {
		t.Fatalf("stream status = %d; body=%s", streamRec.Code, streamRec.Body.String())
	}
	if streamRec.Body.Len() != 100 {
		t.Errorf("stream length = %d, want 100", streamRec.Body.Len())
	}
	if streamRec.Header().Get("Content-Range") == "" {
		t.Error("Content-Range is missing")
	}

	deleteRec := request(t, router, http.MethodDelete,
		"http://127.0.0.1:8787/v1/sources/"+source.Id, nil, csrf, cookies)
	if deleteRec.Code != http.StatusNoContent {
		t.Errorf("delete status = %d", deleteRec.Code)
	}

	missingRec := request(t, router, http.MethodGet,
		"http://127.0.0.1:8787/v1/sources/"+source.Id+"/stream", nil, "", cookies)
	if missingRec.Code != http.StatusNotFound {
		t.Errorf("missing source status = %d, want 404", missingRec.Code)
	}
}

func generateFixture(t *testing.T, ffmpeg, path string) {
	t.Helper()

	cmd := exec.Command(ffmpeg,
		"-hide_banner", "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-movflags", "+faststart",
		path,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate fixture: %v\n%s", err, output)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func waitForJob(t *testing.T, router http.Handler, id string, cookies []*http.Cookie) gen.Job {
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
		switch job.State {
		case gen.JobState("completed"):
			return job
		case gen.JobState("failed"), gen.JobState("cancelled"):
			t.Fatalf("job ended as %s", job.State)
		}
		time.Sleep(20 * time.Millisecond)
	}

	t.Fatal("timed out waiting for job")
	return gen.Job{}
}

func startSession(t *testing.T, router http.Handler) ([]*http.Cookie, string) {
	t.Helper()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/v1/session", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("session status = %d", rec.Code)
	}

	var body gen.Session
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("session did not set a cookie")
	}
	return cookies, body.CsrfToken
}

func request(t *testing.T, router http.Handler, method, url string, body io.Reader, csrf string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, url, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
