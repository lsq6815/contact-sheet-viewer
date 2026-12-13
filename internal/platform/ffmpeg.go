package platform

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// FFmpegInfo describes the media toolchain available to the server.
type FFmpegInfo struct {
	Available   bool
	Version     string
	FFmpegPath  string
	FFprobePath string
	HDRTonemap  bool
}

// DiscoverFFmpeg resolves ffmpeg/ffprobe from an explicit path, a sibling bin/
// directory, or PATH. The server still starts when FFmpeg is unavailable.
func DiscoverFFmpeg(explicitFFmpeg, explicitFFprobe string) FFmpegInfo {
	ffmpeg := resolveBinary(explicitFFmpeg, "ffmpeg")
	if ffmpeg == "" {
		return FFmpegInfo{}
	}

	ffprobe := resolveBinary(explicitFFprobe, "ffprobe")
	if ffprobe == "" {
		ffprobe = siblingBinary(ffmpeg, "ffprobe")
	}

	return FFmpegInfo{
		Available:   true,
		Version:     binaryVersion(ffmpeg),
		FFmpegPath:  ffmpeg,
		FFprobePath: ffprobe,
	}
}

func resolveBinary(explicit, name string) string {
	if explicit != "" {
		if path, err := exec.LookPath(explicit); err == nil {
			return path
		}
		return existingFile(explicit)
	}

	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "bin", binaryName(name))
		if path := existingFile(candidate); path != "" {
			return path
		}
	}

	if path, err := exec.LookPath(name); err == nil {
		return path
	}

	return ""
}

func siblingBinary(binary, name string) string {
	return existingFile(filepath.Join(filepath.Dir(binary), binaryName(name)))
}

func binaryName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func existingFile(path string) string {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return ""
	}
	return path
}

// H264Encoder is the H.264 encoder selected for transcoding.
type H264Encoder struct {
	Name     string
	Hardware bool
}

var h264EncoderCandidates = []H264Encoder{
	{Name: "h264_videotoolbox", Hardware: true},
	{Name: "h264_nvenc", Hardware: true},
	{Name: "h264_qsv", Hardware: true},
	{Name: "h264_amf", Hardware: true},
	{Name: "libx264"},
}

// DetectH264Encoder prefers a platform hardware encoder and falls back to
// libx264. Advertised hardware encoders are probed with a tiny encode because
// FFmpeg can list encoders whose drivers or devices are unavailable.
func DetectH264Encoder(ctx context.Context, ffmpegPath string) H264Encoder {
	fallback := H264Encoder{Name: "libx264"}
	if ffmpegPath == "" {
		return fallback
	}

	out, err := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-nostdin", "-encoders").Output()
	if err != nil {
		return fallback
	}
	return selectH264Encoder(string(out), func(name string) bool {
		return encoderWorks(ctx, ffmpegPath, name)
	})
}

func encoderWorks(ctx context.Context, ffmpegPath, name string) bool {
	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-hide_banner", "-v", "error", "-nostdin",
		"-f", "lavfi", "-i", "color=c=black:s=64x64:r=10",
		"-frames:v", "1", "-pix_fmt", "yuv420p",
		"-c:v", name, "-f", "null", "-",
	)
	return cmd.Run() == nil
}

// DetectHDRTonemap reports whether FFmpeg provides the zscale and tonemap
// filters required for HDR to SDR conversion.
func DetectHDRTonemap(ctx context.Context, ffmpegPath string) bool {
	if ffmpegPath == "" {
		return false
	}
	out, err := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-nostdin", "-filters").Output()
	if err != nil {
		return false
	}
	return parseHDRTonemap(string(out))
}

func parseHDRTonemap(output string) bool {
	available := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			available[fields[1]] = true
		}
	}
	return available["zscale"] && available["tonemap"]
}

func parseH264Encoder(output string) H264Encoder {
	return selectH264Encoder(output, func(string) bool { return true })
}

func selectH264Encoder(output string, works func(string) bool) H264Encoder {
	available := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			available[fields[1]] = true
		}
	}

	for _, candidate := range h264EncoderCandidates {
		if !available[candidate.Name] {
			continue
		}
		if !candidate.Hardware || works(candidate.Name) {
			return candidate
		}
	}
	return H264Encoder{Name: "libx264"}
}

func binaryVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, path, "-version").Output()
	if err != nil {
		return ""
	}

	line := strings.SplitN(string(out), "\n", 2)[0]
	return strings.TrimSpace(line)
}
