package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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
	"contact-sheet-viewer/internal/uploads"
)

func TestUploadCreatesSourceAndDeleteRemovesFile(t *testing.T) {
	ffmpeg, ffprobe, fixture := uploadFixture(t)
	cacheDir := t.TempDir()
	router := uploadRouter(t, ffmpeg, ffprobe, cacheDir)

	cookies, csrf := startSession(t, router)
	content, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}

	rec := doUpload(t, router, "fixture.mp4", content, csrf, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d; body=%s", rec.Code, rec.Body.String())
	}

	var source gen.Source
	if err := json.Unmarshal(rec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	if source.Name != "fixture.mp4" {
		t.Errorf("source name = %q, want fixture.mp4", source.Name)
	}
	uploadsRoot := filepath.Join(cacheDir, "uploads")
	if !strings.HasPrefix(source.Path, uploadsRoot+string(filepath.Separator)) {
		t.Errorf("source path %q is outside %q", source.Path, uploadsRoot)
	}
	if _, err := os.Stat(source.Path); err != nil {
		t.Errorf("uploaded file is missing: %v", err)
	}
	if source.Probe.Video == nil || source.Probe.Video.Width != 640 || source.Probe.Video.Height != 360 {
		t.Errorf("probe video = %+v", source.Probe.Video)
	}

	del := request(t, router, http.MethodDelete,
		"http://127.0.0.1:8787/v1/sources/"+source.Id, nil, csrf, cookies)
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d; body=%s", del.Code, del.Body.String())
	}
	if _, err := os.Stat(filepath.Dir(source.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("upload directory still exists after delete: %v", err)
	}
}

func TestUploadRequiresCSRF(t *testing.T) {
	router := uploadRouter(t, "", "", t.TempDir())
	cookies, _ := startSession(t, router)

	rec := doUpload(t, router, "clip.mp4", []byte("video"), "", cookies)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("upload status = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}
}

func TestUploadRejectsUnsupportedMediaAndCleansUp(t *testing.T) {
	ffmpeg, ffprobe, _ := uploadFixture(t)
	cacheDir := t.TempDir()
	router := uploadRouter(t, ffmpeg, ffprobe, cacheDir)
	cookies, csrf := startSession(t, router)

	rec := doUpload(t, router, "notes.txt", []byte("not a video"), csrf, cookies)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("upload status = %d, want 415; body=%s", rec.Code, rec.Body.String())
	}

	entries, err := os.ReadDir(filepath.Join(cacheDir, "uploads"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("rejected upload left %d entries behind", len(entries))
	}
}

func TestUploadSizeErrorMapping(t *testing.T) {
	for _, err := range []error{uploads.ErrTooLarge, &http.MaxBytesError{Limit: 8}} {
		mapped := uploadSizeError(err)
		var typed *httpError
		if !errors.As(mapped, &typed) {
			t.Fatalf("uploadSizeError(%v) = %v, want httpError", err, mapped)
		}
		if typed.status != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want 413", typed.status)
		}
	}
	if mapped := uploadSizeError(io.EOF); mapped != nil {
		t.Errorf("uploadSizeError(io.EOF) = %v, want nil", mapped)
	}
}

func uploadFixture(t *testing.T) (ffmpeg, ffprobe, fixture string) {
	t.Helper()

	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ffprobe, err = exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}

	fixture = filepath.Join(t.TempDir(), "fixture.mp4")
	generateFixture(t, ffmpeg, fixture)
	return ffmpeg, ffprobe, fixture
}

func uploadRouter(t *testing.T, ffmpeg, ffprobe, cacheDir string) http.Handler {
	t.Helper()

	cacheStore, err := cache.New(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	allowed := t.TempDir()
	registry := sources.NewRegistry(ffprobe, []string{allowed}, 32)
	sheets := sheet.NewService(cacheStore, ffmpeg, ffprobe, 4, 500)
	jobManager := jobs.New(2)
	t.Cleanup(jobManager.Close)
	playbackService := playback.New(cacheStore, ffmpeg, 1920, platform.H264Encoder{Name: "libx264"}, false)
	t.Cleanup(playbackService.Close)

	return NewRouter(
		config.Config{
			Host:           "127.0.0.1",
			Port:           8787,
			Version:        "test",
			Token:          "test-token",
			CacheDir:       cacheDir,
			AllowRoots:     []string{allowed},
			MaxTiles:       500,
			MaxUploadGB:    50,
			ExtractWorkers: 4,
		},
		platform.FFmpegInfo{Available: true, Version: "test", FFmpegPath: ffmpeg, FFprobePath: ffprobe},
		session.NewStore(time.Hour),
		registry,
		sheets,
		jobManager,
		playbackService,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
}

func doUpload(t *testing.T, router http.Handler, filename string, content []byte, csrf string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/v1/uploads", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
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
