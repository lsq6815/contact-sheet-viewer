// Package sheet samples a source into a uniform grid of thumbnails and
// composes the pages in pure Go.
package sheet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"

	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/media"
)

const (
	defaultCount           = 24
	defaultTileWidth       = 192
	defaultCols            = 6
	defaultGap             = 8
	defaultQuality         = 88
	defaultIntervalSeconds = 2
	defaultSceneThreshold  = 0.3
	margin                 = 8
	maxSheetEdge           = 8192
	backgroundR            = 0x0f
	backgroundG            = 0x11
	backgroundB            = 0x15
	extractJPEGQuality     = 3
)

// Strategy names accepted by the sheet API.
const (
	StrategyUniform  = "uniform"
	StrategyInterval = "interval"
	StrategyScene    = "scene"
	StrategyKeyframe = "keyframe"
)

var (
	// ErrInvalidParams means the sheet request parameters are out of range.
	ErrInvalidParams = errors.New("invalid sheet parameters")
	// ErrUnsupportedMedia means the source cannot produce a contact sheet.
	ErrUnsupportedMedia = errors.New("source has no usable video stream")
	// ErrNoSceneChanges means scene sampling found no frame above the threshold.
	ErrNoSceneChanges = errors.New("no scene changes detected")
	// ErrFFmpegUnavailable means frame extraction cannot run.
	ErrFFmpegUnavailable = errors.New("ffmpeg is unavailable")
)

// Params controls sampling and layout.
type Params struct {
	Strategy        string  `json:"strategy"`
	Count           int     `json:"count"`
	IntervalSeconds float64 `json:"intervalSeconds"`
	SceneThreshold  float64 `json:"sceneThreshold"`
	TileWidth       int     `json:"tileWidth"`
	Cols            int     `json:"cols"`
	Gap             int     `json:"gap"`
	Format          string  `json:"format"`
	Quality         int     `json:"quality"`
}

// DefaultParams returns the documented defaults.
func DefaultParams() Params {
	return Params{
		Strategy:        StrategyUniform,
		Count:           defaultCount,
		IntervalSeconds: defaultIntervalSeconds,
		SceneThreshold:  defaultSceneThreshold,
		TileWidth:       defaultTileWidth,
		Cols:            defaultCols,
		Gap:             defaultGap,
		Format:          "jpeg",
		Quality:         defaultQuality,
	}
}

// Validate checks ranges and normalizes empty fields.
func (p *Params) Validate(maxTiles int) error {
	if p.Strategy == "" {
		p.Strategy = StrategyUniform
	}
	if p.Count == 0 {
		p.Count = defaultCount
	}
	if p.IntervalSeconds == 0 {
		p.IntervalSeconds = defaultIntervalSeconds
	}
	if p.SceneThreshold == 0 {
		p.SceneThreshold = defaultSceneThreshold
	}
	if p.TileWidth == 0 {
		p.TileWidth = defaultTileWidth
	}
	if p.Cols == 0 {
		p.Cols = defaultCols
	}
	if p.Format == "" {
		p.Format = "jpeg"
	}
	if p.Quality == 0 {
		p.Quality = defaultQuality
	}

	switch p.Strategy {
	case StrategyUniform, StrategyInterval, StrategyScene, StrategyKeyframe:
	default:
		return fmt.Errorf("%w: strategy %q is not supported", ErrInvalidParams, p.Strategy)
	}
	if p.IntervalSeconds < 0.1 || p.IntervalSeconds > 3600 {
		return fmt.Errorf("%w: intervalSeconds must be between 0.1 and 3600", ErrInvalidParams)
	}
	if p.SceneThreshold < 0.01 || p.SceneThreshold > 1 {
		return fmt.Errorf("%w: sceneThreshold must be between 0.01 and 1", ErrInvalidParams)
	}
	if p.Format != "jpeg" {
		return fmt.Errorf("%w: format %q is not supported", ErrInvalidParams, p.Format)
	}
	if p.Count < 1 || p.Count > maxTiles {
		return fmt.Errorf("%w: count must be between 1 and %d", ErrInvalidParams, maxTiles)
	}
	if p.TileWidth < 64 || p.TileWidth > 512 {
		return fmt.Errorf("%w: tileWidth must be between 64 and 512", ErrInvalidParams)
	}
	if p.Cols < 1 || p.Cols > 20 {
		return fmt.Errorf("%w: cols must be between 1 and 20", ErrInvalidParams)
	}
	if p.Gap < 0 || p.Gap > 64 {
		return fmt.Errorf("%w: gap must be between 0 and 64", ErrInvalidParams)
	}
	if p.Quality < 1 || p.Quality > 100 {
		return fmt.Errorf("%w: quality must be between 1 and 100", ErrInvalidParams)
	}

	width := 2*margin + p.Cols*p.TileWidth + (p.Cols-1)*p.Gap
	if width > maxSheetEdge {
		return fmt.Errorf("%w: requested grid is wider than %d pixels", ErrInvalidParams, maxSheetEdge)
	}

	return nil
}

// Canonical returns the stable cache-key representation.
func (p Params) Canonical() []byte {
	data, _ := json.Marshal(struct {
		Strategy        string  `json:"strategy"`
		Count           int     `json:"count"`
		IntervalSeconds float64 `json:"intervalSeconds"`
		SceneThreshold  float64 `json:"sceneThreshold"`
		TileWidth       int     `json:"tileWidth"`
		Cols            int     `json:"cols"`
		Gap             int     `json:"gap"`
		Format          string  `json:"format"`
		Quality         int     `json:"quality"`
	}{
		Strategy:        p.Strategy,
		Count:           p.Count,
		IntervalSeconds: p.IntervalSeconds,
		SceneThreshold:  p.SceneThreshold,
		TileWidth:       p.TileWidth,
		Cols:            p.Cols,
		Gap:             p.Gap,
		Format:          p.Format,
		Quality:         p.Quality,
	})
	return data
}

// Tile is one thumbnail position in a sheet page.
type Tile struct {
	Index int     `json:"index"`
	Time  float64 `json:"time"`
	Frame int64   `json:"frame"`
	Sheet int     `json:"sheet"`
	X     int     `json:"x"`
	Y     int     `json:"y"`
	W     int     `json:"w"`
	H     int     `json:"h"`
}

// Page describes one composed image.
type Page struct {
	AssetID    string `json:"assetId"`
	URL        string `json:"url"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
	TileWidth  int    `json:"tileWidth"`
	TileHeight int    `json:"tileHeight"`
}

// Sheet is the cached metadata for a contact sheet.
type Sheet struct {
	AssetID  string `json:"assetId"`
	SourceID string `json:"sourceId"`
	Params   Params `json:"params"`
	Pages    []Page `json:"sheets"`
	Tiles    []Tile `json:"tiles"`
}

// Input is the source information needed to build a sheet.
type Input struct {
	SourceID    string
	Path        string
	Fingerprint string
	Probe       media.Probe
}

// Service generates and caches contact sheets.
type Service struct {
	cache       *cache.Store
	ffmpegPath  string
	ffprobePath string
	workers     int
	maxTiles    int
}

// NewService builds a sheet service.
func NewService(store *cache.Store, ffmpegPath, ffprobePath string, workers, maxTiles int) *Service {
	if workers <= 0 {
		workers = 4
	}
	if maxTiles <= 0 {
		maxTiles = 500
	}
	return &Service{
		cache:       store,
		ffmpegPath:  ffmpegPath,
		ffprobePath: ffprobePath,
		workers:     workers,
		maxTiles:    maxTiles,
	}
}

// Generate returns a cached sheet when possible, otherwise samples and composes
// a new one.
func (s *Service) Generate(ctx context.Context, input Input, params Params) (Sheet, error) {
	return s.GenerateWithProgress(ctx, input, params, nil)
}

// Progress reports extraction progress for long-running sheet jobs.
type Progress struct {
	Phase     string
	Processed int
	Total     int
}

// GenerateWithProgress behaves like Generate and reports progress per extracted
// frame. The callback may be nil.
func (s *Service) GenerateWithProgress(ctx context.Context, input Input, params Params, progress func(Progress)) (Sheet, error) {
	cached, ok, err := s.Lookup(input, params)
	if err != nil {
		return Sheet{}, err
	}
	if ok {
		return cached, nil
	}
	if s.ffmpegPath == "" {
		return Sheet{}, ErrFFmpegUnavailable
	}

	times, err := s.sampleTimes(ctx, input, params, progress)
	if err != nil {
		return Sheet{}, err
	}
	if len(times) == 0 {
		return Sheet{}, fmt.Errorf("%w: no frames selected", ErrUnsupportedMedia)
	}

	metaID := cache.SheetAssetID(input.Fingerprint, params.Canonical())
	frames, err := extractFrames(ctx, s.ffmpegPath, input.Path, times, params.TileWidth, input.Probe.Video.FPS, s.workers, func(processed, total int) {
		if progress != nil {
			progress(Progress{Phase: "extract", Processed: processed, Total: total})
		}
	})
	if err != nil {
		return Sheet{}, err
	}

	if progress != nil {
		progress(Progress{Phase: "compose", Processed: len(times), Total: len(times)})
	}

	result, images, err := compose(metaID, input, params, times, frames)
	if err != nil {
		return Sheet{}, err
	}

	meta, err := json.Marshal(result)
	if err != nil {
		return Sheet{}, err
	}
	if err := s.cache.WriteSheet(metaID, meta, images); err != nil {
		return Sheet{}, err
	}

	return result, nil
}

// Lookup returns a cached sheet for the given source and parameters without
// generating anything. The second result reports whether the cache hit.
func (s *Service) Lookup(input Input, params Params) (Sheet, bool, error) {
	if err := params.Validate(s.maxTiles); err != nil {
		return Sheet{}, false, err
	}
	if input.Fingerprint == "" {
		return Sheet{}, false, fmt.Errorf("%w: source fingerprint is empty", ErrInvalidParams)
	}
	if input.Probe.Video == nil || input.Probe.DurationSeconds <= 0 {
		return Sheet{}, false, ErrUnsupportedMedia
	}

	metaID := cache.SheetAssetID(input.Fingerprint, params.Canonical())
	cached, err := s.cache.ReadSheet(metaID)
	if err != nil {
		return Sheet{}, false, nil
	}

	var result Sheet
	if err := json.Unmarshal(cached, &result); err != nil {
		return Sheet{}, false, nil
	}
	if !s.assetsExist(result) {
		return Sheet{}, false, nil
	}
	return result, true, nil
}

// Load returns cached sheet metadata by asset id.
func (s *Service) Load(assetID string) (Sheet, error) {
	data, err := s.cache.ReadSheet(assetID)
	if err != nil {
		return Sheet{}, err
	}
	var result Sheet
	if err := json.Unmarshal(data, &result); err != nil {
		return Sheet{}, err
	}
	return result, nil
}

// OpenAsset opens a cached page image.
func (s *Service) OpenAsset(assetID string) (*cache.AssetFile, error) {
	return s.cache.OpenAsset(assetID)
}

func (s *Service) assetsExist(sheet Sheet) bool {
	for _, page := range sheet.Pages {
		file, err := s.cache.OpenAsset(page.AssetID)
		if err != nil {
			return false
		}
		_ = file.Close()
	}
	return len(sheet.Pages) > 0
}

func uniformTimes(duration float64, count int) []float64 {
	times := make([]float64, count)
	for index := range times {
		times[index] = (float64(index) + 0.5) * duration / float64(count)
	}
	return times
}

func compose(metaID string, input Input, params Params, times []float64, frames [][]byte) (Sheet, [][]byte, error) {
	first, err := jpeg.Decode(bytes.NewReader(frames[0]))
	if err != nil {
		return Sheet{}, nil, fmt.Errorf("%w: decode frame: %v", ErrUnsupportedMedia, err)
	}

	tileWidth := first.Bounds().Dx()
	tileHeight := first.Bounds().Dy()
	if tileWidth <= 0 || tileHeight <= 0 {
		return Sheet{}, nil, fmt.Errorf("%w: empty frame", ErrUnsupportedMedia)
	}

	tileCount := len(frames)
	totalRows := (tileCount + params.Cols - 1) / params.Cols
	width := 2*margin + params.Cols*tileWidth + (params.Cols-1)*params.Gap

	availableHeight := maxSheetEdge - 2*margin
	rowsPerPage := (availableHeight + params.Gap) / (tileHeight + params.Gap)
	if rowsPerPage < 1 {
		rowsPerPage = 1
	}

	pageCount := (totalRows + rowsPerPage - 1) / rowsPerPage
	pageImages := make([][]byte, 0, pageCount)
	result := Sheet{
		AssetID:  metaID,
		SourceID: input.SourceID,
		Params:   params,
		Pages:    make([]Page, 0, pageCount),
		Tiles:    make([]Tile, 0, tileCount),
	}

	background := &image.Uniform{C: color.RGBA{R: backgroundR, G: backgroundG, B: backgroundB, A: 0xff}}

	for pageIndex := 0; pageIndex < pageCount; pageIndex++ {
		startRow := pageIndex * rowsPerPage
		rows := minInt(rowsPerPage, totalRows-startRow)
		height := 2*margin + rows*tileHeight + (rows-1)*params.Gap
		canvas := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.Draw(canvas, canvas.Bounds(), background, image.Point{}, draw.Src)

		for index := startRow * params.Cols; index < tileCount; index++ {
			row := index / params.Cols
			if row >= startRow+rows {
				break
			}
			col := index % params.Cols

			frame, err := jpeg.Decode(bytes.NewReader(frames[index]))
			if err != nil {
				return Sheet{}, nil, fmt.Errorf("%w: decode frame %d: %v", ErrUnsupportedMedia, index, err)
			}

			x := margin + col*(tileWidth+params.Gap)
			y := margin + (row-startRow)*(tileHeight+params.Gap)
			draw.Draw(canvas, image.Rect(x, y, x+tileWidth, y+tileHeight), frame, frame.Bounds().Min, draw.Src)

			result.Tiles = append(result.Tiles, Tile{
				Index: index,
				Time:  times[index],
				Frame: media.FrameAt(times[index], input.Probe.Video.FPS),
				Sheet: pageIndex,
				X:     x,
				Y:     y,
				W:     tileWidth,
				H:     tileHeight,
			})
		}

		var encoded bytes.Buffer
		if err := jpeg.Encode(&encoded, canvas, &jpeg.Options{Quality: params.Quality}); err != nil {
			return Sheet{}, nil, err
		}
		pageImages = append(pageImages, encoded.Bytes())

		assetID := cache.ImageAssetID(metaID, pageIndex)
		result.Pages = append(result.Pages, Page{
			AssetID:    assetID,
			URL:        "/v1/assets/" + assetID,
			Width:      width,
			Height:     height,
			Cols:       params.Cols,
			Rows:       rows,
			TileWidth:  tileWidth,
			TileHeight: tileHeight,
		})
	}

	return result, pageImages, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
