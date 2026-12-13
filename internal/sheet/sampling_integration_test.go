package sheet

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"testing"

	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/media"
)

func TestGenerateSamplingStrategies(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping ffmpeg integration test in short mode")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}

	dir := t.TempDir()
	fixture := filepath.Join(dir, "scenes.mp4")
	cmd := exec.Command(ffmpeg,
		"-hide_banner", "-v", "error", "-y",
		"-f", "lavfi", "-i", "color=c=red:s=320x180:r=24:d=2",
		"-f", "lavfi", "-i", "color=c=blue:s=320x180:r=24:d=2",
		"-f", "lavfi", "-i", "color=c=green:s=320x180:r=24:d=2",
		"-filter_complex", "[0:v][1:v][2:v]concat=n=3:v=1:a=0[v]",
		"-map", "[v]", "-c:v", "libx264", "-pix_fmt", "yuv420p", fixture,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate fixture: %v: %s", err, output)
	}

	probe, err := media.ProbeFile(context.Background(), ffprobe, fixture)
	if err != nil {
		t.Fatal(err)
	}

	store, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store, ffmpeg, ffprobe, 2, 500)
	input := Input{
		SourceID:    "src_sampling",
		Path:        fixture,
		Fingerprint: "sampling-fixture",
		Probe:       probe,
	}

	tests := []struct {
		name   string
		params func(Params) Params
		want   []float64
	}{
		{
			name: "interval",
			params: func(params Params) Params {
				params.Strategy = StrategyInterval
				params.IntervalSeconds = 2
				return params
			},
			want: []float64{0, 2, 4},
		},
		{
			name: "keyframe",
			params: func(params Params) Params {
				params.Strategy = StrategyKeyframe
				return params
			},
			want: []float64{0, 2},
		},
		{
			name: "scene",
			params: func(params Params) Params {
				params.Strategy = StrategyScene
				params.SceneThreshold = 0.3
				return params
			},
			want: []float64{2, 4},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			params := test.params(DefaultParams())
			params.TileWidth = 64
			params.Quality = 70
			result, err := service.Generate(context.Background(), input, params)
			if err != nil {
				t.Fatal(err)
			}
			if result.Params.Strategy != params.Strategy {
				t.Errorf("strategy = %q, want %q", result.Params.Strategy, params.Strategy)
			}
			if len(result.Tiles) != len(test.want) {
				t.Fatalf("tiles = %d, want %d: %+v", len(result.Tiles), len(test.want), result.Tiles)
			}
			for index, want := range test.want {
				if math.Abs(result.Tiles[index].Time-want) > 0.1 {
					t.Errorf("tile[%d].time = %.3f, want %.3f", index, result.Tiles[index].Time, want)
				}
			}
			if len(result.Pages) == 0 {
				t.Error("expected at least one composed page")
			}
		})
	}
}
