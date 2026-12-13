package sheet

import (
	"context"
	"errors"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"contact-sheet-viewer/internal/cache"
	"contact-sheet-viewer/internal/media"
)

func TestSceneSamplingExplainsMissingChanges(t *testing.T) {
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

	fixture := filepath.Join(t.TempDir(), "static.mp4")
	cmd := exec.Command(ffmpeg,
		"-hide_banner", "-v", "error", "-y",
		"-f", "lavfi", "-i", "color=c=gray:s=320x180:r=24:d=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", fixture,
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
	params := DefaultParams()
	params.Strategy = StrategyScene
	params.SceneThreshold = 0.3

	_, err = service.Generate(context.Background(), Input{
		SourceID:    "src_static",
		Path:        fixture,
		Fingerprint: "static-fixture",
		Probe:       probe,
	}, params)
	if !errors.Is(err, ErrNoSceneChanges) {
		t.Fatalf("error = %v, want ErrNoSceneChanges", err)
	}
	if strings.Contains(err.Error(), "no usable video stream") {
		t.Errorf("error should not claim the source lacks a video stream: %v", err)
	}
	if !strings.Contains(err.Error(), "lower the threshold") {
		t.Errorf("error should suggest lowering the threshold: %v", err)
	}
}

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
