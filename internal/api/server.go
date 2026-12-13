package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"

	"contact-sheet-viewer/internal/api/gen"
	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/media"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/sheet"
	"contact-sheet-viewer/internal/sources"
)

// Server implements the generated strict OpenAPI interface.
type Server struct {
	cfg     config.Config
	ffmpeg  platform.FFmpegInfo
	sources *sources.Registry
	sheets  *sheet.Service
	logger  *slog.Logger
}

// NewServer builds the API implementation.
func NewServer(cfg config.Config, ffmpeg platform.FFmpegInfo, registry *sources.Registry, sheets *sheet.Service, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		cfg:     cfg,
		ffmpeg:  ffmpeg,
		sources: registry,
		sheets:  sheets,
		logger:  logger,
	}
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
		Features: []string{"health", "capabilities", "session", "sources", "stream", "sheets", "assets"},
		Limits: gen.Limits{
			MaxTiles:       int32(s.cfg.MaxTiles),
			MaxUploadBytes: 0,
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

func (s *Server) CreateSource(ctx context.Context, request gen.CreateSourceRequestObject) (gen.CreateSourceResponseObject, error) {
	if request.Body == nil || strings.TrimSpace(request.Body.Path) == "" {
		return nil, newHTTPError(http.StatusBadRequest, "invalid_request", "A non-empty media path is required.")
	}

	source, err := s.sources.Register(ctx, request.Body.Path)
	if err != nil {
		return nil, err
	}

	return gen.CreateSource201JSONResponse(toAPISource(source)), nil
}

func (s *Server) GetSource(_ context.Context, request gen.GetSourceRequestObject) (gen.GetSourceResponseObject, error) {
	source, ok := s.sources.Get(request.SourceId)
	if !ok {
		return nil, sources.ErrSourceNotFound
	}
	return gen.GetSource200JSONResponse(toAPISource(source)), nil
}

func (s *Server) DeleteSource(_ context.Context, request gen.DeleteSourceRequestObject) (gen.DeleteSourceResponseObject, error) {
	if !s.sources.Delete(request.SourceId) {
		return nil, sources.ErrSourceNotFound
	}
	return gen.DeleteSource204Response{}, nil
}

func (s *Server) CreateSheet(ctx context.Context, request gen.CreateSheetRequestObject) (gen.CreateSheetResponseObject, error) {
	source, ok := s.sources.Get(request.SourceId)
	if !ok {
		return nil, sources.ErrSourceNotFound
	}

	params := sheet.DefaultParams()
	if body := request.Body; body != nil {
		if body.Strategy != nil {
			params.Strategy = string(*body.Strategy)
		}
		if body.Count != nil {
			params.Count = int(*body.Count)
		}
		if body.TileWidth != nil {
			params.TileWidth = int(*body.TileWidth)
		}
		if body.Cols != nil {
			params.Cols = int(*body.Cols)
		}
		if body.Gap != nil {
			params.Gap = int(*body.Gap)
		}
		if body.Format != nil {
			params.Format = string(*body.Format)
		}
		if body.Quality != nil {
			params.Quality = int(*body.Quality)
		}
	}

	result, err := s.sheets.Generate(ctx, sheet.Input{
		SourceID:    source.ID,
		Path:        source.Path,
		Fingerprint: source.Fingerprint,
		Probe:       source.Probe,
	}, params)
	if err != nil {
		return nil, err
	}

	return gen.CreateSheet200JSONResponse(toAPISheet(result)), nil
}

func (s *Server) GetSheet(_ context.Context, request gen.GetSheetRequestObject) (gen.GetSheetResponseObject, error) {
	result, err := s.sheets.Load(request.AssetId)
	if err != nil {
		return nil, err
	}
	return gen.GetSheet200JSONResponse(toAPISheet(result)), nil
}

func (s *Server) GetAsset(_ context.Context, request gen.GetAssetRequestObject) (gen.GetAssetResponseObject, error) {
	file, err := s.sheets.OpenAsset(request.AssetId)
	if err != nil {
		return nil, err
	}

	etag := `"` + request.AssetId + `"`
	cacheControl := "private, max-age=31536000, immutable"
	return gen.GetAsset200ImagejpegResponse{
		Body: file,
		Headers: gen.GetAsset200ResponseHeaders{
			CacheControl: &cacheControl,
			ETag:         &etag,
		},
		ContentLength: file.Info.Size(),
	}, nil
}

func (s *Server) GetSourceStream(_ context.Context, request gen.GetSourceStreamRequestObject) (gen.GetSourceStreamResponseObject, error) {
	source, ok := s.sources.Get(request.SourceId)
	if !ok {
		return nil, sources.ErrSourceNotFound
	}

	file, err := os.Open(source.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, sources.ErrSourceNotFound
		}
		return nil, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}

	etag := `"` + source.Fingerprint[:16] + `"`
	lastModified := info.ModTime().UTC().Format(http.TimeFormat)
	acceptRanges := "bytes"

	rangeHeader := ""
	if request.Params.Range != nil {
		rangeHeader = strings.TrimSpace(*request.Params.Range)
	}
	if rangeHeader == "" {
		return gen.GetSourceStream200Videomp4Response{
			Body: file,
			Headers: gen.GetSourceStream200ResponseHeaders{
				AcceptRanges: &acceptRanges,
				ETag:         &etag,
				LastModified: &lastModified,
			},
			ContentLength: info.Size(),
		}, nil
	}

	start, end, err := parseRange(rangeHeader, info.Size())
	if err != nil {
		_ = file.Close()
		return nil, newHTTPError(http.StatusRequestedRangeNotSatisfiable, "range_not_satisfiable", "The requested byte range cannot be satisfied.")
	}

	length := end - start + 1
	section := io.NewSectionReader(file, start, length)
	contentRange := fmt.Sprintf("bytes %d-%d/%d", start, end, info.Size())
	return gen.GetSourceStream206Videomp4Response{
		Body: readCloser{Reader: section, Closer: file},
		Headers: gen.GetSourceStream206ResponseHeaders{
			AcceptRanges: &acceptRanges,
			ContentRange: &contentRange,
			ETag:         &etag,
			LastModified: &lastModified,
		},
		ContentLength: length,
	}, nil
}

func toAPISource(source sources.Source) gen.Source {
	return gen.Source{
		Id:                source.ID,
		Path:              source.Path,
		Name:              source.Name,
		SizeBytes:         source.SizeBytes,
		Fingerprint:       source.Fingerprint,
		Probe:             toAPIProbe(source.Probe),
		SuggestedPlayback: gen.PlaybackMode(source.SuggestedPlayback),
		CreatedAt:         source.CreatedAt,
	}
}

func toAPIProbe(probe media.Probe) gen.Probe {
	result := gen.Probe{
		Kind:            gen.ProbeKind(probe.Kind),
		DurationSeconds: probe.DurationSeconds,
		FormatName:      probe.FormatName,
	}
	if probe.Video != nil {
		video := gen.VideoStream{
			Codec:    probe.Video.Codec,
			Width:    int32(probe.Video.Width),
			Height:   int32(probe.Video.Height),
			Fps:      probe.Video.FPS,
			Rotation: int32(probe.Video.Rotation),
			HasAlpha: probe.Video.HasAlpha,
		}
		if probe.Video.Profile != "" {
			video.Profile = &probe.Video.Profile
		}
		if probe.Video.PixelFormat != "" {
			video.PixelFormat = &probe.Video.PixelFormat
		}
		if probe.Video.ColorTransfer != "" {
			video.ColorTransfer = &probe.Video.ColorTransfer
		}
		result.Video = &video
	}
	if probe.Audio != nil {
		result.Audio = &gen.AudioStream{
			Codec:      probe.Audio.Codec,
			SampleRate: int32(probe.Audio.SampleRate),
			Channels:   int32(probe.Audio.Channels),
		}
	}
	return result
}

func toAPISheet(result sheet.Sheet) gen.Sheet {
	params := gen.SheetParams{
		Strategy:  gen.SheetParamsStrategy(result.Params.Strategy),
		Count:     int32(result.Params.Count),
		TileWidth: int32(result.Params.TileWidth),
		Cols:      int32(result.Params.Cols),
		Gap:       int32(result.Params.Gap),
		Format:    gen.SheetParamsFormat(result.Params.Format),
		Quality:   int32(result.Params.Quality),
	}

	pages := make([]gen.SheetImage, 0, len(result.Pages))
	for _, page := range result.Pages {
		pages = append(pages, gen.SheetImage{
			AssetId:    page.AssetID,
			Url:        page.URL,
			Width:      int32(page.Width),
			Height:     int32(page.Height),
			Cols:       int32(page.Cols),
			Rows:       int32(page.Rows),
			TileWidth:  int32(page.TileWidth),
			TileHeight: int32(page.TileHeight),
		})
	}

	tiles := make([]gen.Tile, 0, len(result.Tiles))
	for _, tile := range result.Tiles {
		tiles = append(tiles, gen.Tile{
			Index: int32(tile.Index),
			Time:  tile.Time,
			Frame: tile.Frame,
			Sheet: int32(tile.Sheet),
			X:     int32(tile.X),
			Y:     int32(tile.Y),
			W:     int32(tile.W),
			H:     int32(tile.H),
		})
	}

	return gen.Sheet{
		AssetId:  result.AssetID,
		SourceId: result.SourceID,
		Params:   params,
		Sheets:   pages,
		Tiles:    tiles,
	}
}

type readCloser struct {
	io.Reader
	io.Closer
}

func parseRange(header string, size int64) (int64, int64, error) {
	if size <= 0 {
		return 0, 0, errors.New("empty file")
	}
	if !strings.HasPrefix(header, "bytes=") {
		return 0, 0, errors.New("unsupported range unit")
	}

	spec := strings.TrimSpace(strings.TrimPrefix(header, "bytes="))
	if strings.Contains(spec, ",") {
		return 0, 0, errors.New("multiple ranges are not supported")
	}

	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return 0, 0, errors.New("malformed range")
	}

	startText := strings.TrimSpace(parts[0])
	endText := strings.TrimSpace(parts[1])

	if startText == "" {
		suffix, err := strconv.ParseInt(endText, 10, 64)
		if err != nil || suffix <= 0 {
			return 0, 0, errors.New("malformed suffix range")
		}
		if suffix > size {
			suffix = size
		}
		return size - suffix, size - 1, nil
	}

	start, err := strconv.ParseInt(startText, 10, 64)
	if err != nil || start < 0 || start >= size {
		return 0, 0, errors.New("range start is out of bounds")
	}

	end := size - 1
	if endText != "" {
		end, err = strconv.ParseInt(endText, 10, 64)
		if err != nil || end < start {
			return 0, 0, errors.New("range end is invalid")
		}
		if end >= size {
			end = size - 1
		}
	}

	return start, end, nil
}

type httpError struct {
	status int
	code   string
	detail string
}

func (e *httpError) Error() string {
	return e.detail
}

func newHTTPError(status int, code, detail string) error {
	return &httpError{status: status, code: code, detail: detail}
}

func writeError(w http.ResponseWriter, err error, logger *slog.Logger) {
	var typed *httpError
	if errors.As(err, &typed) {
		writeProblem(w, typed.status, typed.code, typed.detail)
		return
	}

	switch {
	case errors.Is(err, sources.ErrPathNotAllowed):
		writeProblem(w, http.StatusForbidden, "path_not_allowed", "The path is outside the configured allowed roots.")
	case errors.Is(err, sources.ErrSourceNotFound):
		writeProblem(w, http.StatusNotFound, "source_not_found", "The source could not be found.")
	case errors.Is(err, sources.ErrInvalidPath):
		writeProblem(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, media.ErrFFmpegUnavailable), errors.Is(err, sheet.ErrFFmpegUnavailable):
		writeProblem(w, http.StatusServiceUnavailable, "ffmpeg_unavailable", "FFmpeg is not available on this machine.")
	case errors.Is(err, media.ErrUnsupportedMedia), errors.Is(err, sheet.ErrUnsupportedMedia):
		writeProblem(w, http.StatusUnsupportedMediaType, "unsupported_media", err.Error())
	case errors.Is(err, sheet.ErrInvalidParams):
		writeProblem(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, cache.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", "The requested asset does not exist.")
	case errors.Is(err, cache.ErrInvalidAssetID):
		writeProblem(w, http.StatusNotFound, "not_found", "The requested asset does not exist.")
	case errors.Is(err, context.Canceled):
		writeProblem(w, http.StatusRequestTimeout, "request_cancelled", "The request was cancelled.")
	default:
		logger.Error("request failed", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
	}
}
