package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/jobs"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/playback"
	"contact-sheet-viewer/internal/session"
	"contact-sheet-viewer/internal/sheet"
	"contact-sheet-viewer/internal/sources"
)

func testRouter(t *testing.T) http.Handler {
	t.Helper()

	cacheStore, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry := sources.NewRegistry("", []string{t.TempDir()}, 32)
	sheets := sheet.NewService(cacheStore, "", "", 4, 500)
	jobManager := jobs.New(2)
	t.Cleanup(jobManager.Close)
	playbackService := playback.New(cacheStore, "", 1920, platform.H264Encoder{Name: "libx264"}, false)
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
		platform.FFmpegInfo{Available: true, Version: "ffmpeg version test"},
		session.NewStore(time.Hour),
		registry,
		sheets,
		jobManager,
		playbackService,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
}

func TestHealth(t *testing.T) {
	router := testRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Errorf("status body = %v, want ok", body["status"])
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("Content-Security-Policy header is missing")
	}
}

func TestSecurityHeadersDesktopAddsIPC(t *testing.T) {
	cfg := config.Defaults()
	cfg.Desktop = true

	rec := httptest.NewRecorder()
	SecurityHeaders(cfg)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/", nil))

	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "ipc: http://ipc.localhost") {
		t.Fatalf("desktop CSP is missing the Tauri IPC scheme: %q", csp)
	}
}

func TestCapabilitiesRequiresSession(t *testing.T) {
	router := testRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/v1/capabilities", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != "application/problem+json; charset=utf-8" {
		t.Errorf("Content-Type = %q", contentType)
	}
}

func TestSessionCookieUnlocksCapabilities(t *testing.T) {
	router := testRouter(t)

	sessionRec := httptest.NewRecorder()
	router.ServeHTTP(sessionRec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/v1/session", nil))
	if sessionRec.Code != http.StatusOK {
		t.Fatalf("session status = %d; body=%s", sessionRec.Code, sessionRec.Body.String())
	}

	cookies := sessionRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("session response did not set a cookie")
	}

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/v1/capabilities", nil)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("capabilities status = %d; body=%s", rec.Code, rec.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["serverVersion"] != "test" {
		t.Errorf("serverVersion = %v, want test", body["serverVersion"])
	}
}

func TestBearerAuth(t *testing.T) {
	router := testRouter(t)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/v1/capabilities", nil)
	req.Header.Set("Authorization", "Bearer test-token")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHostCheckRejectsUnknownHost(t *testing.T) {
	router := testRouter(t)
	req := httptest.NewRequest(http.MethodGet, "http://evil.example/healthz", nil)
	req.Host = "evil.example"

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}
}

func TestOriginCheck(t *testing.T) {
	router := testRouter(t)

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/healthz", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unknown origin status = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/healthz", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dev origin status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestCSRF(t *testing.T) {
	store := session.NewStore(time.Hour)
	sess := store.Create()

	router := chi.NewRouter()
	router.Use(SessionAuth(store, ""))
	router.Use(CSRF)
	router.Post("/v1/protected", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/v1/protected", nil)
	req.AddCookie(&http.Cookie{Name: session.CookieName, Value: sess.ID})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/v1/protected", nil)
	req.AddCookie(&http.Cookie{Name: session.CookieName, Value: sess.ID})
	req.Header.Set("X-CSRF-Token", sess.CSRF)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("valid CSRF status = %d, want 204; body=%s", rec.Code, rec.Body.String())
	}
}
