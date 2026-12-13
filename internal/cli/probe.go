package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/media"
	"contact-sheet-viewer/internal/platform"
)

// Probe runs the `csviewer probe` command.
func Probe(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the probe result as JSON")
	ffprobe := fs.String("ffprobe", "", "path to the ffprobe binary")
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, "usage: csviewer probe <file> [--json] [--ffprobe path]\n")
	}
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	path, err := singleFileArg(positional)
	if err != nil {
		return err
	}

	cfg, err := config.Load(nil, os.Getenv)
	if err != nil {
		return err
	}
	ff := platform.DiscoverFFmpeg(cfg.FFmpegPath, firstNonEmpty(*ffprobe, cfg.FFprobePath))
	if ff.FFprobePath == "" {
		return errors.New("ffprobe is unavailable; install FFmpeg or pass --ffprobe")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	probe, err := media.ProbeFile(ctx, ff.FFprobePath, path)
	if err != nil {
		return err
	}

	if *asJSON {
		return json.NewEncoder(stdout).Encode(newProbeDocument(path, probe))
	}
	printProbe(stdout, path, probe)
	return nil
}

type probeDocument struct {
	Path            string         `json:"path"`
	Kind            media.Kind     `json:"kind"`
	DurationSeconds float64        `json:"durationSeconds"`
	Format          string         `json:"format"`
	Video           *videoDocument `json:"video,omitempty"`
	Audio           *audioDocument `json:"audio,omitempty"`
}

type videoDocument struct {
	Codec         string  `json:"codec"`
	Profile       string  `json:"profile,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	FPS           float64 `json:"fps"`
	Rotation      int     `json:"rotation"`
	PixelFormat   string  `json:"pixelFormat,omitempty"`
	ColorTransfer string  `json:"colorTransfer,omitempty"`
	HasAlpha      bool    `json:"hasAlpha"`
}

type audioDocument struct {
	Codec      string `json:"codec"`
	SampleRate int    `json:"sampleRate"`
	Channels   int    `json:"channels"`
}

func newProbeDocument(path string, probe media.Probe) probeDocument {
	doc := probeDocument{
		Path:            path,
		Kind:            probe.Kind,
		DurationSeconds: probe.DurationSeconds,
		Format:          probe.FormatName,
	}
	if probe.Video != nil {
		doc.Video = &videoDocument{
			Codec:         probe.Video.Codec,
			Profile:       probe.Video.Profile,
			Width:         probe.Video.Width,
			Height:        probe.Video.Height,
			FPS:           probe.Video.FPS,
			Rotation:      probe.Video.Rotation,
			PixelFormat:   probe.Video.PixelFormat,
			ColorTransfer: probe.Video.ColorTransfer,
			HasAlpha:      probe.Video.HasAlpha,
		}
	}
	if probe.Audio != nil {
		doc.Audio = &audioDocument{
			Codec:      probe.Audio.Codec,
			SampleRate: probe.Audio.SampleRate,
			Channels:   probe.Audio.Channels,
		}
	}
	return doc
}

func printProbe(w io.Writer, path string, probe media.Probe) {
	_, _ = fmt.Fprintf(w, "%s\n", path)
	_, _ = fmt.Fprintf(w, "kind:     %s\n", probe.Kind)
	_, _ = fmt.Fprintf(w, "duration: %.3fs\n", probe.DurationSeconds)
	if probe.FormatName != "" {
		_, _ = fmt.Fprintf(w, "format:   %s\n", probe.FormatName)
	}
	if video := probe.Video; video != nil {
		profile := ""
		if video.Profile != "" {
			profile = " (" + video.Profile + ")"
		}
		_, _ = fmt.Fprintf(w, "video:    %s%s %dx%d @ %.3f fps\n", video.Codec, profile, video.Width, video.Height, video.FPS)
		if video.Rotation != 0 {
			_, _ = fmt.Fprintf(w, "rotation: %d\n", video.Rotation)
		}
		if video.HasAlpha {
			_, _ = fmt.Fprintln(w, "alpha:    yes")
		}
	}
	if audio := probe.Audio; audio != nil {
		_, _ = fmt.Fprintf(w, "audio:    %s %d Hz %d ch\n", audio.Codec, audio.SampleRate, audio.Channels)
	}
}

func singleFileArg(args []string) (string, error) {
	if len(args) != 1 {
		return "", errors.New("expected exactly one media file")
	}
	path, err := filepath.Abs(args[0])
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a directory", path)
	}
	return path, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
