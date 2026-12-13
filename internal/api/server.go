package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"contact-sheet-viewer/internal/api/gen"
	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/jobs"
	"contact-sheet-viewer/internal/media"
	"contact-sheet-viewer/internal/platform"
	"contact-sheet-viewer/internal/playback"
	"contact-sheet-viewer/internal/sheet"
	"contact-sheet-viewer/internal/sources"
	"contact-sheet-viewer/internal/uploads"
)

// Server implements the generated strict OpenAPI interface.
type Server struct {
	cfg      config.Config
	ffmpeg   platform.FFmpegInfo
	sources  *sources.Registry
	sheets   *sheet.Service
	jobs     *jobs.Manager
	playback *playback.Service
	uploads  *uploads.Store
	logger   *slog.Logger
}

// NewServer builds the API implementation.
func NewServer(cfg config.Config, ffmpeg platform.FFmpegInfo, registry *sources.Registry, sheets *sheet.Service, jobManager *jobs.Manager, playbackService *playback.Service, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		cfg:      cfg,
		ffmpeg:   ffmpeg,
		sources:  registry,
		sheets:   sheets,
		jobs:     jobManager,
		playback: playbackService,
		uploads:  uploads.New(filepath.Join(cfg.CacheDir, "uploads")),
		logger:   logger,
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
	features := []string{"health", "capabilities", "session", "sources", "uploads", "stream", "sheets", "sheet-jobs", "sheet-interval", "sheet-scene", "sheet-keyframe", "jobs", "assets", "playback", "remux", "hls"}
	if s.ffmpeg.HDRTonemap {
		features = append(features, "hdr-tonemap")
	}

	return gen.GetCapabilities200JSONResponse{
		ServerVersion: s.cfg.Version,
		GoVersion:     runtime.Version(),
		Ffmpeg: gen.FFmpegInfo{
			Available: s.ffmpeg.Available,
			Version:   s.ffmpeg.Version,
		},
		Features: features,
		Limits: gen.Limits{
			MaxTiles:       int32(s.cfg.MaxTiles),
			MaxUploadBytes: s.cfg.MaxUploadBytes(),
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

// CreateUpload streams a multipart file into the uploads directory, registers
// it as a source, and removes the stored copy when registration fails.
func (s *Server) CreateUpload(ctx context.Context, request gen.CreateUploadRequestObject) (gen.CreateUploadResponseObject, error) {
	if request.Body == nil {
		return nil, newHTTPError(http.StatusBadRequest, "invalid_request", "A multipart file upload is required.")
	}

	for {
		part, err := request.Body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if mapped := uploadSizeError(err); mapped != nil {
				return nil, mapped
			}
			return nil, newHTTPError(http.StatusBadRequest, "invalid_request", "The multipart body could not be read.")
		}

		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}

		path, saveErr := s.uploads.Save(part.FileName(), part, s.cfg.MaxUploadBytes())
		_ = part.Close()
		if saveErr != nil {
			if mapped := uploadSizeError(saveErr); mapped != nil {
				return nil, mapped
			}
			return nil, saveErr
		}

		source, registerErr := s.sources.RegisterStored(ctx, path)
		if registerErr != nil {
			_ = s.uploads.Remove(path)
			return nil, registerErr
		}

		return gen.CreateUpload201JSONResponse(toAPISource(source)), nil
	}

	return nil, newHTTPError(http.StatusBadRequest, "invalid_request", "A multipart file part is required.")
}

func uploadSizeError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.Is(err, uploads.ErrTooLarge) || errors.As(err, &tooLarge) {
		return newHTTPError(http.StatusRequestEntityTooLarge, "upload_too_large", "The upload exceeds the configured size limit.")
	}
	return nil
}

func (s *Server) GetSource(_ context.Context, request gen.GetSourceRequestObject) (gen.GetSourceResponseObject, error) {
	source, ok := s.sources.Get(request.SourceId)
	if !ok {
		return nil, sources.ErrSourceNotFound
	}
	return gen.GetSource200JSONResponse(toAPISource(source)), nil
}

func (s *Server) DeleteSource(_ context.Context, request gen.DeleteSourceRequestObject) (gen.DeleteSourceResponseObject, error) {
	source, ok := s.sources.Get(request.SourceId)
	if !ok || !s.sources.Delete(request.SourceId) {
		return nil, sources.ErrSourceNotFound
	}
	_ = s.uploads.Remove(source.Path)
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
		if body.IntervalSeconds != nil {
			params.IntervalSeconds = *body.IntervalSeconds
		}
		if body.SceneThreshold != nil {
			params.SceneThreshold = *body.SceneThreshold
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

	input := sheet.Input{
		SourceID:    source.ID,
		Path:        source.Path,
		Fingerprint: source.Fingerprint,
		Probe:       source.Probe,
	}
	cached, found, err := s.sheets.Lookup(input, params)
	if err != nil {
		return nil, err
	}
	if found {
		return gen.CreateSheet200JSONResponse(toAPISheet(cached)), nil
	}
	if !s.ffmpeg.Available {
		return nil, sheet.ErrFFmpegUnavailable
	}

	job := s.jobs.Submit(jobs.Spec{
		Type:     "sheet",
		SourceID: source.ID,
		Run: func(ctx context.Context, report func(jobs.Progress)) (any, error) {
			return s.sheets.GenerateWithProgress(ctx, input, params, func(progress sheet.Progress) {
				report(jobs.Progress{
					Phase:     progress.Phase,
					Processed: progress.Processed,
					Total:     progress.Total,
				})
			})
		},
	})

	return gen.CreateSheet202JSONResponse(toAPIJob(job)), nil
}

func (s *Server) GetJob(_ context.Context, request gen.GetJobRequestObject) (gen.GetJobResponseObject, error) {
	job, ok := s.jobs.Get(string(request.JobId))
	if !ok {
		return nil, jobs.ErrNotFound
	}
	return gen.GetJob200JSONResponse(toAPIJob(job)), nil
}

func (s *Server) CancelJob(_ context.Context, request gen.CancelJobRequestObject) (gen.CancelJobResponseObject, error) {
	job, ok := s.jobs.Cancel(string(request.JobId))
	if !ok {
		return nil, jobs.ErrNotFound
	}
	return gen.CancelJob202JSONResponse(toAPIJob(job)), nil
}

func (s *Server) GetJobEvents(ctx context.Context, request gen.GetJobEventsRequestObject) (gen.GetJobEventsResponseObject, error) {
	snapshot, events, unsubscribe, ok := s.jobs.Subscribe(string(request.JobId))
	if !ok {
		return nil, jobs.ErrNotFound
	}

	reader, writer := io.Pipe()
	go streamJobEvents(ctx, writer, snapshot, events, unsubscribe)
	return gen.GetJobEvents200TexteventStreamResponse{Body: reader}, nil
}

func (s *Server) CreatePlayback(ctx context.Context, request gen.CreatePlaybackRequestObject) (gen.CreatePlaybackResponseObject, error) {
	source, ok := s.sources.Get(request.SourceId)
	if !ok {
		return nil, sources.ErrSourceNotFound
	}

	var capabilities *playback.Capabilities
	strategy := ""
	if request.Body != nil {
		if request.Body.Strategy != nil {
			strategy = string(*request.Body.Strategy)
		}
		if request.Body.Capabilities != nil {
			reported := request.Body.Capabilities
			capabilities = &playback.Capabilities{
				Containers:  stringsFromPointer(reported.Containers),
				VideoCodecs: stringsFromPointer(reported.VideoCodecs),
				AudioCodecs: stringsFromPointer(reported.AudioCodecs),
				MaxWidth:    int(int32FromPointer(reported.MaxWidth)),
				MaxHeight:   int(int32FromPointer(reported.MaxHeight)),
			}
		}
	}

	session, err := s.playback.Create(ctx, source, capabilities, strategy)
	if err != nil {
		return nil, err
	}
	return gen.CreatePlayback200JSONResponse(toAPIPlayback(session)), nil
}

func (s *Server) GetPlaybackMaster(ctx context.Context, request gen.GetPlaybackMasterRequestObject) (gen.GetPlaybackMasterResponseObject, error) {
	opened, err := s.playback.OpenMaster(ctx, string(request.SessionId))
	if err != nil {
		return nil, err
	}

	cacheControl := opened.CacheControl
	return gen.GetPlaybackMaster200ApplicationvndAppleMpegurlResponse{
		Body:          opened.File,
		ContentLength: opened.Info.Size(),
		Headers: gen.GetPlaybackMaster200ResponseHeaders{
			CacheControl: &cacheControl,
		},
	}, nil
}

func (s *Server) GetPlaybackFile(ctx context.Context, request gen.GetPlaybackFileRequestObject) (gen.GetPlaybackFileResponseObject, error) {
	opened, err := s.playback.OpenFile(ctx, string(request.SessionId), string(request.File))
	if err != nil {
		return nil, err
	}

	httpRequest, _ := httpRequestFromContext(ctx)
	return playbackFileResponse{request: httpRequest, opened: opened}, nil
}

func (s *Server) DeletePlayback(_ context.Context, request gen.DeletePlaybackRequestObject) (gen.DeletePlaybackResponseObject, error) {
	if err := s.playback.Delete(string(request.SessionId)); err != nil {
		return nil, err
	}
	return gen.DeletePlayback204Response{}, nil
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
		Strategy:        gen.SheetParamsStrategy(result.Params.Strategy),
		Count:           int32(result.Params.Count),
		IntervalSeconds: result.Params.IntervalSeconds,
		SceneThreshold:  result.Params.SceneThreshold,
		TileWidth:       int32(result.Params.TileWidth),
		Cols:            int32(result.Params.Cols),
		Gap:             int32(result.Params.Gap),
		Format:          gen.SheetParamsFormat(result.Params.Format),
		Quality:         int32(result.Params.Quality),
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

func toAPIJob(job jobs.Job) gen.Job {
	result := gen.Job{
		Id:       job.ID,
		Type:     gen.JobType(job.Type),
		SourceId: job.SourceID,
		State:    gen.JobState(job.State),
		Progress: gen.JobProgress{
			Phase:     job.Progress.Phase,
			Percent:   int32(job.Progress.Percent),
			Processed: int32(job.Progress.Processed),
			Total:     int32(job.Progress.Total),
		},
		CreatedAt: job.CreatedAt,
	}

	if job.StartedAt != nil {
		started := *job.StartedAt
		result.StartedAt = &started
	}
	if job.FinishedAt != nil {
		finished := *job.FinishedAt
		result.FinishedAt = &finished
	}
	if job.Error != "" {
		message := job.Error
		result.Error = &message
	}

	switch value := job.Result.(type) {
	case sheet.Sheet:
		converted := toAPISheet(value)
		result.Result = &gen.JobResult{Sheet: &converted}
	case *sheet.Sheet:
		if value != nil {
			converted := toAPISheet(*value)
			result.Result = &gen.JobResult{Sheet: &converted}
		}
	}

	return result
}

func toAPIPlayback(session playback.Session) gen.PlaybackSession {
	result := gen.PlaybackSession{Mode: gen.PlaybackMode(session.Mode)}
	if session.ID != "" {
		id := session.ID
		result.SessionId = &id
	}
	if session.URL != "" {
		url := session.URL
		result.Url = &url
	}
	if session.Mime != "" {
		mime := session.Mime
		result.Mime = &mime
	}
	if session.Reason != "" {
		reason := session.Reason
		result.Reason = &reason
	}
	if session.Width > 0 {
		width := int32(session.Width)
		result.Width = &width
	}
	if session.Height > 0 {
		height := int32(session.Height)
		result.Height = &height
	}
	return result
}

type playbackFileResponse struct {
	request *http.Request
	opened  *playback.OpenedFile
}

func (r playbackFileResponse) VisitGetPlaybackFileResponse(w http.ResponseWriter) error {
	defer func() { _ = r.opened.File.Close() }()

	w.Header().Set("Content-Type", r.opened.ContentType)
	w.Header().Set("Cache-Control", r.opened.CacheControl)
	w.Header().Set("Accept-Ranges", "bytes")

	if r.request == nil {
		return nil
	}
	http.ServeContent(w, r.request, r.opened.Info.Name(), r.opened.Info.ModTime(), r.opened.File)
	return nil
}

func stringsFromPointer(value *[]string) []string {
	if value == nil {
		return nil
	}
	return append([]string(nil), (*value)...)
}

func int32FromPointer(value *int32) int32 {
	if value == nil {
		return 0
	}
	return *value
}

func streamJobEvents(ctx context.Context, writer *io.PipeWriter, snapshot jobs.Job, events <-chan jobs.Event, unsubscribe func()) {
	defer unsubscribe()
	defer func() { _ = writer.Close() }()

	if _, err := io.WriteString(writer, "retry: 3000\n\n"); err != nil {
		return
	}

	writeEvent := func(event jobs.Event) error {
		data, err := json.Marshal(toAPIJob(event.Job))
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(writer, "event: %s\ndata: %s\n\n", event.Type, data)
		return err
	}

	if !terminalState(snapshot.State) {
		if err := writeEvent(jobs.Event{Type: "job.progress", Job: snapshot}); err != nil {
			return
		}
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			if err := writeEvent(event); err != nil {
				return
			}
			if isTerminalEventType(event.Type) {
				return
			}
		case <-heartbeat.C:
			if _, err := io.WriteString(writer, ": ping\n\n"); err != nil {
				return
			}
		}
	}
}

func terminalState(state jobs.State) bool {
	switch state {
	case jobs.StateCompleted, jobs.StateFailed, jobs.StateCancelled:
		return true
	default:
		return false
	}
}

func isTerminalEventType(eventType string) bool {
	switch eventType {
	case "job.completed", "job.failed", "job.cancelled":
		return true
	default:
		return false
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
	case errors.Is(err, jobs.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "job_not_found", "The requested job does not exist.")
	case errors.Is(err, playback.ErrSessionNotFound):
		writeProblem(w, http.StatusNotFound, "playback_session_not_found", "The requested playback session does not exist.")
	case errors.Is(err, playback.ErrTranscodeFailed):
		writeProblem(w, http.StatusBadGateway, "transcode_failed", "The media could not be transcoded.")
	case errors.Is(err, playback.ErrNotReady):
		writeProblem(w, http.StatusServiceUnavailable, "playback_not_ready", "The playback stream is not ready yet.")
	case errors.Is(err, context.Canceled):
		writeProblem(w, http.StatusRequestTimeout, "request_cancelled", "The request was cancelled.")
	default:
		logger.Error("request failed", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
	}
}
