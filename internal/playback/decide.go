package playback

import (
	"path/filepath"
	"strings"

	"contact-sheet-viewer/internal/media"
)

// Capabilities is the browser decode support reported by the client.
type Capabilities struct {
	Containers  []string
	VideoCodecs []string
	AudioCodecs []string
	MaxWidth    int
	MaxHeight   int
}

// Decision is the backend's playback plan for one source.
type Decision struct {
	Mode              media.PlaybackMode
	Mime              string
	Reason            string
	AudioIncompatible bool
}

// DefaultCapabilities approximates the union of modern browsers.
func DefaultCapabilities() Capabilities {
	return Capabilities{
		Containers:  []string{"mp4", "webm"},
		VideoCodecs: []string{"avc1", "vp08", "vp09", "av01"},
		AudioCodecs: []string{"mp4a.40.2", "mp4a.40.34", "mp3", "opus", "vorbis", "flac"},
	}
}

// ContainerFromPath maps a file extension to a browser-facing container name.
func ContainerFromPath(path string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch ext {
	case "mp4", "m4v", "mov":
		return "mp4"
	case "mkv":
		return "matroska"
	case "webm":
		return "webm"
	case "ogv", "ogg":
		return "ogg"
	case "ts", "m2ts":
		return "mpegts"
	default:
		return ext
	}
}

// Decide selects direct playback, remuxing, HLS transcoding, native image
// playback, or an unsupported result for the given probe and capabilities.
func Decide(probe media.Probe, container string, caps *Capabilities) Decision {
	if probe.Kind == media.KindAnimatedImage {
		return Decision{
			Mode:   media.PlaybackNativeImage,
			Mime:   imageMime(probe.FormatName),
			Reason: "animated image plays natively",
		}
	}

	if probe.Video == nil || probe.DurationSeconds <= 0 {
		return Decision{Mode: media.PlaybackUnsupported, Reason: "source has no usable video stream"}
	}

	video := probe.Video
	if video.HasAlpha {
		return Decision{Mode: media.PlaybackHLS, Mime: hlsMime, Reason: "alpha channel requires transcoding"}
	}
	if isHDR(video.ColorTransfer) {
		return Decision{Mode: media.PlaybackHLS, Mime: hlsMime, Reason: "HDR source requires transcoding"}
	}
	if isTenBit(video.PixelFormat) {
		return Decision{Mode: media.PlaybackHLS, Mime: hlsMime, Reason: "10-bit source requires transcoding"}
	}

	capabilities := DefaultCapabilities()
	if caps != nil {
		capabilities = normalize(*caps)
	}
	if !videoCodecSupported(video.Codec, capabilities.VideoCodecs) {
		return Decision{
			Mode:   media.PlaybackHLS,
			Mime:   hlsMime,
			Reason: "video codec " + video.Codec + " is not supported by this client",
		}
	}
	if capabilities.MaxWidth > 0 && video.Width > capabilities.MaxWidth ||
		capabilities.MaxHeight > 0 && video.Height > capabilities.MaxHeight {
		return Decision{Mode: media.PlaybackHLS, Mime: hlsMime, Reason: "video dimensions exceed client limits"}
	}

	audioOK := probe.Audio == nil || audioCodecSupported(probe.Audio.Codec, capabilities.AudioCodecs)
	containerOK := containerSupported(container, capabilities.Containers)

	if containerOK && audioOK {
		return Decision{Mode: media.PlaybackDirect, Mime: videoMime(container)}
	}

	if video.Codec == "h264" {
		reason := "container " + container + " requires remuxing"
		if audioOK {
			reason += " to mp4"
		} else {
			reason += "; audio codec " + probe.Audio.Codec + " is not browser-safe and will be muted"
		}
		return Decision{
			Mode:              media.PlaybackRemux,
			Mime:              "video/mp4",
			Reason:            reason,
			AudioIncompatible: !audioOK,
		}
	}

	return Decision{
		Mode:   media.PlaybackHLS,
		Mime:   hlsMime,
		Reason: "container " + container + " with codec " + video.Codec + " requires transcoding",
	}
}

const hlsMime = "application/vnd.apple.mpegurl"

func normalize(caps Capabilities) Capabilities {
	result := Capabilities{
		Containers:  caps.Containers,
		VideoCodecs: caps.VideoCodecs,
		AudioCodecs: caps.AudioCodecs,
		MaxWidth:    caps.MaxWidth,
		MaxHeight:   caps.MaxHeight,
	}
	return result
}

func containerSupported(container string, allowed []string) bool {
	if len(allowed) == 0 {
		allowed = DefaultCapabilities().Containers
	}
	for _, item := range allowed {
		if normalizeContainer(item) == container {
			return true
		}
	}
	return false
}

func normalizeContainer(value string) string {
	value = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(value, ".")))
	switch value {
	case "mp4", "m4v", "mov":
		return "mp4"
	case "mkv", "matroska":
		return "matroska"
	case "webm":
		return "webm"
	case "ogg", "ogv":
		return "ogg"
	case "ts", "m2ts", "mpegts":
		return "mpegts"
	default:
		return value
	}
}

func videoCodecSupported(codec string, allowed []string) bool {
	if len(allowed) == 0 {
		allowed = DefaultCapabilities().VideoCodecs
	}

	prefixes := codecPrefixes(codec)
	if len(prefixes) == 0 {
		return false
	}
	for _, item := range allowed {
		item = strings.ToLower(strings.TrimSpace(item))
		for _, prefix := range prefixes {
			if strings.HasPrefix(item, prefix) {
				return true
			}
		}
	}
	return false
}

func codecPrefixes(codec string) []string {
	switch strings.ToLower(codec) {
	case "h264":
		return []string{"avc1", "avc3"}
	case "hevc", "h265":
		return []string{"hvc1", "hev1"}
	case "vp8":
		return []string{"vp08", "vp8"}
	case "vp9":
		return []string{"vp09", "vp9"}
	case "av1":
		return []string{"av01", "av1"}
	default:
		return nil
	}
}

func audioCodecSupported(codec string, allowed []string) bool {
	if len(allowed) == 0 {
		allowed = DefaultCapabilities().AudioCodecs
	}

	var prefixes []string
	switch strings.ToLower(codec) {
	case "aac":
		prefixes = []string{"mp4a.40"}
	case "mp3":
		prefixes = []string{"mp4a.40.34", "mp3"}
	case "opus":
		prefixes = []string{"opus"}
	case "vorbis":
		prefixes = []string{"vorbis"}
	case "flac":
		prefixes = []string{"flac"}
	default:
		return false
	}

	for _, item := range allowed {
		item = strings.ToLower(strings.TrimSpace(item))
		for _, prefix := range prefixes {
			if strings.HasPrefix(item, prefix) {
				return true
			}
		}
	}
	return false
}

func isHDR(transfer string) bool {
	switch strings.ToLower(transfer) {
	case "smpte2084", "arib-std-b67", "smpte428", "bt2020-10", "bt2020-12":
		return true
	default:
		return false
	}
}

func isTenBit(pixelFormat string) bool {
	format := strings.ToLower(pixelFormat)
	return strings.Contains(format, "10le") || strings.Contains(format, "10be") ||
		strings.Contains(format, "12le") || strings.Contains(format, "12be")
}

func videoMime(container string) string {
	if container == "webm" {
		return "video/webm"
	}
	return "video/mp4"
}

func imageMime(formatName string) string {
	format := strings.ToLower(formatName)
	switch {
	case strings.Contains(format, "gif"):
		return "image/gif"
	case strings.Contains(format, "webp"):
		return "image/webp"
	case strings.Contains(format, "apng"), strings.Contains(format, "png"):
		return "image/apng"
	default:
		return "application/octet-stream"
	}
}
