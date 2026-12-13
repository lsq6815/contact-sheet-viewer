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
