package api

import (
	"context"
	"errors"
	"runtime"

	"contact-sheet-viewer/internal/api/gen"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/platform"
)

// Server implements the generated strict OpenAPI interface.
type Server struct {
	cfg    config.Config
	ffmpeg platform.FFmpegInfo
}

// NewServer builds the API implementation.
func NewServer(cfg config.Config, ffmpeg platform.FFmpegInfo) *Server {
	return &Server{cfg: cfg, ffmpeg: ffmpeg}
}

func (s *Server) GetHealth(context.Context, gen.GetHealthRequestObject) (gen.GetHealthResponseObject, error) {
	return gen.GetHealth200JSONResponse{
		Status:          "ok",
		Version:         s.cfg.Version,
		FfmpegAvailable: s.ffmpeg.Available,
	}, nil
}

func (s *Server) GetCapabilities(context.Context, gen.GetCapabilitiesRequestObject) (gen.GetCapabilitiesResponseObject, error) {
	return gen.GetCapabilities200JSONResponse{
		ServerVersion: s.cfg.Version,
		GoVersion:     runtime.Version(),
		Ffmpeg: gen.FFmpegInfo{
			Available: s.ffmpeg.Available,
			Version:   s.ffmpeg.Version,
		},
		Features: []string{"health", "capabilities", "session"},
		Limits: gen.Limits{
			MaxTiles:       500,
			MaxUploadBytes: 50 << 30,
		},
	}, nil
}

func (s *Server) GetSession(ctx context.Context, _ gen.GetSessionRequestObject) (gen.GetSessionResponseObject, error) {
	sess, ok := sessionFromContext(ctx)
	if !ok {
		return nil, errors.New("session missing from request context")
	}

	return gen.GetSession200JSONResponse{
		CsrfToken: sess.CSRF,
		ExpiresAt: sess.ExpiresAt,
		Version:   s.cfg.Version,
	}, nil
}
