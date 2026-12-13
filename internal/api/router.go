package api

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"contact-sheet-viewer/internal/api/gen"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/jobs"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/playback"
	"contact-sheet-viewer/internal/session"
	"contact-sheet-viewer/internal/sheet"
	"contact-sheet-viewer/internal/sources"
	"contact-sheet-viewer/internal/webui"
)

// NewRouter builds the full HTTP surface: middleware, generated API routes,
// and the embedded SPA fallback.
func NewRouter(
	cfg config.Config,
	ffmpeg platform.FFmpegInfo,
	sessions *session.Store,
	sourceRegistry *sources.Registry,
	sheets *sheet.Service,
	jobManager *jobs.Manager,
	playbackService *playback.Service,
	logger *slog.Logger,
) http.Handler {
	srv := NewServer(cfg, ffmpeg, sourceRegistry, sheets, jobManager, playbackService, logger)

	r := chi.NewRouter()
	r.Use(CaptureRequest)
	r.Use(RequestID)
	r.Use(Logger(logger))
	r.Use(Recoverer(logger))
	r.Use(SecurityHeaders(cfg))
	r.Use(HostCheck(cfg))
	r.Use(OriginCheck(cfg))
	r.Use(SessionAuth(sessions, cfg.Token))
	r.Use(CSRF)
	r.Use(UploadLimit(cfg.MaxUploadBytes()))

	strictHandler := gen.NewStrictHandlerWithOptions(srv, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, "invalid_request", err.Error())
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, err, logger)
		},
	})
	gen.HandlerWithOptions(strictHandler, gen.ChiServerOptions{BaseRouter: r})

	ui, err := webui.Handler()
	if err != nil {
		logger.Error("initialize embedded UI", "error", err)
		ui = http.NotFoundHandler()
	}
	r.NotFound(ui.ServeHTTP)

	return r
}
