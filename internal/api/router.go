package api

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"contact-sheet-viewer/internal/api/gen"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/session"
	"contact-sheet-viewer/internal/webui"
)

// NewRouter builds the full HTTP surface: middleware, generated API routes,
// and the embedded SPA fallback.
func NewRouter(cfg config.Config, ffmpeg platform.FFmpegInfo, sessions *session.Store, logger *slog.Logger) http.Handler {
	srv := NewServer(cfg, ffmpeg)

	r := chi.NewRouter()
	r.Use(RequestID)
	r.Use(Logger(logger))
	r.Use(Recoverer(logger))
	r.Use(SecurityHeaders)
	r.Use(HostCheck(cfg))
	r.Use(OriginCheck(cfg))
	r.Use(SessionAuth(sessions, cfg.Token))
	r.Use(CSRF)

	strictHandler := gen.NewStrictHandler(srv, nil)
	gen.HandlerWithOptions(strictHandler, gen.ChiServerOptions{BaseRouter: r})

	ui, err := webui.Handler()
	if err != nil {
		logger.Error("initialize embedded UI", "error", err)
		ui = http.NotFoundHandler()
	}
	r.NotFound(ui.ServeHTTP)

	return r
}
