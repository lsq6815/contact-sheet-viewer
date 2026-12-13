// Package media probes media files with ffprobe and normalizes the result for
// the rest of the application.
package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// ErrFFmpegUnavailable indicates that no ffprobe binary is configured.
var ErrFFmpegUnavailable = errors.New("ffprobe is unavailable")

// ErrUnsupportedMedia indicates that ffprobe could not read the file.
var ErrUnsupportedMedia = errors.New("unsupported media")

// Kind classifies the primary media content.
type Kind string

const (
	KindVideo         Kind = "video"
	KindAnimatedImage Kind = "animated_image"
	KindAudioOnly     Kind = "audio_only"
)

// PlaybackMode is the backend's playback recommendation.
type PlaybackMode string

const (
	PlaybackDirect      PlaybackMode = "direct"
	PlaybackRemux       PlaybackMode = "remux"
	PlaybackHLS         PlaybackMode = "hls"
	PlaybackNativeImage PlaybackMode = "native_image"
	PlaybackUnsupported PlaybackMode = "unsupported"
)

// Probe is the normalized media description.
type Probe struct {
	Kind            Kind
	DurationSeconds float64
	FormatName      string
	Video           *VideoStream
	Audio           *AudioStream
}

// VideoStream describes the primary video stream.
type VideoStream struct {
	Codec         string
	Profile       string
	Width         int
	Height        int
	FPS           float64
	Rotation      int
	PixelFormat   string
	ColorTransfer string
	HasAlpha      bool
}

// AudioStream describes the primary audio stream.
type AudioStream struct {
	Codec      string
	SampleRate int
	Channels   int
}

// ProbeFile runs ffprobe against path and returns the normalized result.
func ProbeFile(ctx context.Context, ffprobePath, path string) (Probe, error) {
	if ffprobePath == "" {
		return Probe{}, ErrFFmpegUnavailable
	}

	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		"-show_chapters",
		path,
	)

	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return Probe{}, fmt.Errorf("%w: %s", ErrUnsupportedMedia, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return Probe{}, fmt.Errorf("%w: %v", ErrUnsupportedMedia, err)
	}

	probe, err := parseProbeOutput(out)
	if err != nil {
		return Probe{}, err
	}
	if probe.Video == nil && probe.Audio == nil {
		return Probe{}, fmt.Errorf("%w: no audio or video streams", ErrUnsupportedMedia)
	}
	if probe.DurationSeconds <= 0 {
		return Probe{}, fmt.Errorf("%w: duration is unknown", ErrUnsupportedMedia)
	}

	return probe, nil
}

type ffprobeOutput struct {
	Format struct {
		Duration   string `json:"duration"`
		FormatName string `json:"format_name"`
	} `json:"format"`
	Streams []ffprobeStream `json:"streams"`
}

type ffprobeStream struct {
	CodecType     string            `json:"codec_type"`
	CodecName     string            `json:"codec_name"`
	Profile       string            `json:"profile"`
	Width         int               `json:"width"`
	Height        int               `json:"height"`
	AvgFrameRate  string            `json:"avg_frame_rate"`
	RFrameRate    string            `json:"r_frame_rate"`
	PixFmt        string            `json:"pix_fmt"`
	ColorTransfer string            `json:"color_transfer"`
	Duration      string            `json:"duration"`
	SampleRate    string            `json:"sample_rate"`
	Channels      int               `json:"channels"`
	Tags          map[string]string `json:"tags"`
	SideDataList  []ffprobeSideData `json:"side_data_list"`
}

type ffprobeSideData struct {
	SideDataType string  `json:"side_data_type"`
	Rotation     float64 `json:"rotation"`
}

func parseProbeOutput(data []byte) (Probe, error) {
	var raw ffprobeOutput
	if err := json.Unmarshal(data, &raw); err != nil {
		return Probe{}, fmt.Errorf("%w: parse ffprobe output: %v", ErrUnsupportedMedia, err)
	}

	probe := Probe{
		FormatName: raw.Format.FormatName,
	}

	probe.DurationSeconds = parseFloat(raw.Format.Duration)

	for _, stream := range raw.Streams {
		switch stream.CodecType {
		case "video":
			if probe.Video == nil {
				probe.Video = videoStream(stream)
			}
		case "audio":
			if probe.Audio == nil {
				probe.Audio = &AudioStream{
					Codec:      stream.CodecName,
					SampleRate: int(parseFloat(stream.SampleRate)),
					Channels:   stream.Channels,
				}
			}
		}
	}

	if probe.DurationSeconds == 0 {
		for _, stream := range raw.Streams {
			if stream.CodecType == "video" {
				probe.DurationSeconds = parseFloat(stream.Duration)
				if probe.DurationSeconds > 0 {
					break
				}
			}
		}
	}

	switch {
	case probe.Video == nil:
		probe.Kind = KindAudioOnly
	case isAnimatedImage(probe.FormatName, probe.Video.Codec):
		probe.Kind = KindAnimatedImage
	default:
		probe.Kind = KindVideo
	}

	return probe, nil
}

func videoStream(stream ffprobeStream) *VideoStream {
	fps := parseRate(stream.AvgFrameRate)
	if fps == 0 {
		fps = parseRate(stream.RFrameRate)
	}

	rotation := normalizeRotation(parseRotation(stream.SideDataList, stream.Tags))
	width, height := stream.Width, stream.Height
	if rotation == 90 || rotation == 270 {
		width, height = height, width
	}

	return &VideoStream{
		Codec:         stream.CodecName,
		Profile:       stream.Profile,
		Width:         width,
		Height:        height,
		FPS:           fps,
		Rotation:      rotation,
		PixelFormat:   stream.PixFmt,
		ColorTransfer: stream.ColorTransfer,
		HasAlpha:      hasAlpha(stream.PixFmt),
	}
}

func parseRotation(sideData []ffprobeSideData, tags map[string]string) float64 {
	for _, item := range sideData {
		if item.SideDataType == "Display Matrix" && item.Rotation != 0 {
			return item.Rotation
		}
	}
	if value, ok := tags["rotate"]; ok {
		if rotation, err := strconv.ParseFloat(value, 64); err == nil {
			return rotation
		}
	}
	return 0
}

func normalizeRotation(value float64) int {
	rotation := int(math.Round(value)) % 360
	if rotation < 0 {
		rotation += 360
	}
	switch {
	case rotation >= 45 && rotation < 135:
		return 90
	case rotation >= 135 && rotation < 225:
		return 180
	case rotation >= 225 && rotation < 315:
		return 270
	default:
		return 0
	}
}

func parseRate(value string) float64 {
	parts := strings.SplitN(value, "/", 2)
	if len(parts) == 2 {
		num, errNum := strconv.ParseFloat(parts[0], 64)
		den, errDen := strconv.ParseFloat(parts[1], 64)
		if errNum == nil && errDen == nil && den != 0 {
			return num / den
		}
	}
	return parseFloat(value)
}

func parseFloat(value string) float64 {
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0
	}
	return parsed
}

func hasAlpha(pixelFormat string) bool {
	switch {
	case strings.HasPrefix(pixelFormat, "yuva"),
		strings.HasPrefix(pixelFormat, "rgba"),
		strings.HasPrefix(pixelFormat, "bgra"),
		strings.HasPrefix(pixelFormat, "argb"),
		strings.HasPrefix(pixelFormat, "abgr"),
		strings.HasPrefix(pixelFormat, "ya"),
		strings.Contains(pixelFormat, "a64"):
		return true
	default:
		return false
	}
}

func isAnimatedImage(formatName, codec string) bool {
	format := strings.ToLower(formatName)
	codec = strings.ToLower(codec)
	if codec == "gif" || codec == "apng" || codec == "webp" {
		return true
	}
	return strings.Contains(format, "gif") || strings.Contains(format, "apng") || strings.Contains(format, "webp")
}

// SuggestedPlayback recommends how the browser should play this file. M0 only
// implements direct playback; anything else is reported as unsupported.
func SuggestedPlayback(probe Probe) PlaybackMode {
	if probe.Kind == KindAnimatedImage {
		return PlaybackNativeImage
	}
	if probe.Video == nil {
		return PlaybackUnsupported
	}
	if probe.Video.HasAlpha {
		return PlaybackUnsupported
	}
	if probe.Video.ColorTransfer == "smpte2084" || probe.Video.ColorTransfer == "arib-std-b67" {
		return PlaybackUnsupported
	}

	container := strings.ToLower(probe.FormatName)
	containerOK := strings.Contains(container, "mp4") || strings.Contains(container, "mov")
	videoOK := probe.Video.Codec == "h264" || probe.Video.Codec == "av1"
	audioOK := probe.Audio == nil || probe.Audio.Codec == "aac" || probe.Audio.Codec == "mp3" || probe.Audio.Codec == "opus"

	if containerOK && videoOK && audioOK {
		return PlaybackDirect
	}
	return PlaybackUnsupported
}

// FrameAt returns an approximate frame number for a timestamp at the given
// nominal frame rate.
func FrameAt(seconds, fps float64) int64 {
	if fps <= 0 || seconds <= 0 {
		return 0
	}
	return int64(math.Round(seconds * fps))
}
