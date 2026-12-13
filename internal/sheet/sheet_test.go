package sheet

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"contact-sheet-viewer/internal/media"
)

func TestUniformTimes(t *testing.T) {
	times := uniformTimes(8, 4)
	want := []float64{1, 3, 5, 7}
	for index := range want {
		if times[index] != want[index] {
			t.Fatalf("times[%d] = %v, want %v", index, times[index], want[index])
		}
	}
}

func TestParamsValidate(t *testing.T) {
	params := DefaultParams()
	params.Gap = 0
	if err := params.Validate(500); err != nil {
		t.Fatalf("defaults with gap 0: %v", err)
	}
	if params.Gap != 0 {
		t.Errorf("Gap = %d, want explicit 0 to survive validation", params.Gap)
	}

	for _, strategy := range []string{StrategyUniform, StrategyInterval, StrategyScene, StrategyKeyframe} {
		candidate := DefaultParams()
		candidate.Strategy = strategy
		if err := candidate.Validate(500); err != nil {
			t.Errorf("strategy %q: %v", strategy, err)
		}
	}

	tooMany := DefaultParams()
	tooMany.Count = 501
	if err := tooMany.Validate(500); err == nil {
		t.Error("count above maxTiles should fail")
	}

	tooWide := DefaultParams()
	tooWide.Cols = 20
	tooWide.TileWidth = 512
	tooWide.Gap = 64
	if err := tooWide.Validate(500); err == nil {
		t.Error("grid wider than 8192 should fail")
	}

	badStrategy := DefaultParams()
	badStrategy.Strategy = "bogus"
	if err := badStrategy.Validate(500); err == nil {
		t.Error("unsupported strategy should fail")
	}

	tooFast := DefaultParams()
	tooFast.Strategy = StrategyInterval
	tooFast.IntervalSeconds = 0.01
	if err := tooFast.Validate(500); err == nil {
		t.Error("interval below 0.1s should fail")
	}

	tooLowThreshold := DefaultParams()
	tooLowThreshold.Strategy = StrategyScene
	tooLowThreshold.SceneThreshold = 0.001
	if err := tooLowThreshold.Validate(500); err == nil {
		t.Error("scene threshold below 0.01 should fail")
	}
}

func TestIntervalTimes(t *testing.T) {
	tests := []struct {
		name     string
		duration float64
		interval float64
		count    int
		want     []float64
	}{
		{name: "steps from zero", duration: 10, interval: 2, count: 24, want: []float64{0, 2, 4, 6, 8}},
		{name: "count caps tiles", duration: 10, interval: 2, count: 3, want: []float64{0, 2, 4}},
		{name: "single sample", duration: 1, interval: 5, count: 24, want: []float64{0}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := intervalTimes(test.duration, test.interval, test.count)
			if len(got) != len(test.want) {
				t.Fatalf("len = %d, want %d (%v)", len(got), len(test.want), got)
			}
			for index := range test.want {
				if got[index] != test.want[index] {
					t.Errorf("times[%d] = %v, want %v", index, got[index], test.want[index])
				}
			}
		})
	}
}

func TestPickEvenly(t *testing.T) {
	values := []float64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	got := pickEvenly(values, 4)
	want := []float64{0, 3, 6, 9}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("picked[%d] = %v, want %v", index, got[index], want[index])
		}
	}

	all := pickEvenly(values, 20)
	if len(all) != len(values) {
		t.Errorf("len = %d, want %d when count exceeds values", len(all), len(values))
	}

	middle := pickEvenly(values, 1)
	if len(middle) != 1 || middle[0] != 5 {
		t.Errorf("single pick = %v, want [5]", middle)
	}
}

func TestParseKeyframeTimes(t *testing.T) {
	data := []byte(`{"frames":[
		{"best_effort_timestamp_time":"2.0"},
		{"best_effort_timestamp_time":"0.0"},
		{"pts_time":"4.0"},
		{"pkt_pts_time":"2.0"},
		{"best_effort_timestamp_time":"N/A","pts_time":"6.0"},
		{}
	]}`)

	got, err := parseKeyframeTimes(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{0, 2, 4, 6}
	if len(got) != len(want) {
		t.Fatalf("times = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("times[%d] = %v, want %v", index, got[index], want[index])
		}
	}

	if _, err := parseKeyframeTimes([]byte("not json")); err == nil {
		t.Error("invalid JSON should fail")
	}
}

func TestParseSceneTimestamp(t *testing.T) {
	line := "[Parsed_showinfo_2 @ 000001] n:0 pts:123456 pts_time:5.125 duration:1"
	got, ok := parseSceneTimestamp(line)
	if !ok || got != 5.125 {
		t.Fatalf("timestamp = %v, ok = %v", got, ok)
	}
	if _, ok := parseSceneTimestamp("frame= 12 fps=0.0"); ok {
		t.Error("non-showinfo line should be ignored")
	}
}

func TestCanonicalIncludesSamplingParams(t *testing.T) {
	base := DefaultParams()
	base.IntervalSeconds = 2
	base.SceneThreshold = 0.3

	interval := base
	interval.Strategy = StrategyInterval
	interval.IntervalSeconds = 5

	scenes := base
	scenes.Strategy = StrategyScene
	scenes.SceneThreshold = 0.5

	if string(base.Canonical()) == string(interval.Canonical()) {
		t.Error("intervalSeconds should affect the cache key")
	}
	if string(base.Canonical()) == string(scenes.Canonical()) {
		t.Error("sceneThreshold should affect the cache key")
	}
}

func TestComposeSinglePage(t *testing.T) {
	frames := makeFrames(t, 12, 16, 9)
	params := DefaultParams()
	params.Count = 12
	params.Cols = 6
	params.Gap = 2
	params.TileWidth = 16
	params.Quality = 80

	result, images, err := compose("asset_00000000000000000000000000000000", Input{
		SourceID: "src_test",
		Probe:    media.Probe{Video: &media.VideoStream{FPS: 24}},
	}, params, uniformTimes(2, 12), frames)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Pages) != 1 || len(images) != 1 {
		t.Fatalf("pages = %d, images = %d, want 1", len(result.Pages), len(images))
	}
	page := result.Pages[0]
	if page.Width != 2*margin+6*16+5*2 {
		t.Errorf("page width = %d", page.Width)
	}
	if page.Height != 2*margin+2*9+2 {
		t.Errorf("page height = %d", page.Height)
	}
	if page.Rows != 2 || page.Cols != 6 {
		t.Errorf("page grid = %dx%d, want 6x2", page.Cols, page.Rows)
	}
	if len(result.Tiles) != 12 {
		t.Fatalf("tiles = %d, want 12", len(result.Tiles))
	}
	if result.Tiles[6].X != margin || result.Tiles[6].Y != margin+9+2 {
		t.Errorf("tile 6 position = (%d,%d)", result.Tiles[6].X, result.Tiles[6].Y)
	}

	decoded, err := jpeg.Decode(bytes.NewReader(images[0]))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != page.Width || decoded.Bounds().Dy() != page.Height {
		t.Errorf("decoded page = %v, want %dx%d", decoded.Bounds(), page.Width, page.Height)
	}
}

func TestComposePaginatesTallGrids(t *testing.T) {
	frames := makeFrames(t, 100, 16, 80)
	params := DefaultParams()
	params.Count = 100
	params.Cols = 1
	params.Gap = 2
	params.TileWidth = 16
	params.Quality = 70

	result, images, err := compose("asset_11111111111111111111111111111111", Input{
		SourceID: "src_test",
		Probe:    media.Probe{Video: &media.VideoStream{FPS: 24}},
	}, params, uniformTimes(10, 100), frames)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Pages) != 2 || len(images) != 2 {
		t.Fatalf("pages = %d, images = %d, want 2", len(result.Pages), len(images))
	}
	if result.Pages[0].Height > maxSheetEdge || result.Pages[1].Height > maxSheetEdge {
		t.Errorf("page height exceeded max edge: %d, %d", result.Pages[0].Height, result.Pages[1].Height)
	}
	last := result.Tiles[len(result.Tiles)-1]
	if last.Sheet != 1 {
		t.Errorf("last tile sheet = %d, want 1", last.Sheet)
	}
}

func makeFrames(t *testing.T, count, width, height int) [][]byte {
	t.Helper()

	frames := make([][]byte, count)
	for index := range frames {
		img := image.NewRGBA(image.Rect(0, 0, width, height))
		fill := color.RGBA{R: uint8(index * 2), G: 0x40, B: 0x80, A: 0xff}
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				img.Set(x, y, fill)
			}
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
			t.Fatal(err)
		}
		frames[index] = buf.Bytes()
	}
	return frames
}
