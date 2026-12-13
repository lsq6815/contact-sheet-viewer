package media

import (
	"math"
	"testing"
)

func TestParseProbeOutputNormalizesRotationAndVFR(t *testing.T) {
	raw := []byte(`{
		"format": {"duration": "12.5", "format_name": "mov,mp4,m4a,3gp,3g2,mj2"},
		"streams": [
			{
				"codec_type": "video",
				"codec_name": "hevc",
				"profile": "Main 10",
				"width": 1920,
				"height": 1080,
				"avg_frame_rate": "0/0",
				"r_frame_rate": "30000/1001",
				"pix_fmt": "yuv420p10le",
				"color_transfer": "smpte2084",
				"side_data_list": [{"side_data_type": "Display Matrix", "rotation": -90}]
			},
			{"codec_type": "audio", "codec_name": "aac", "sample_rate": "48000", "channels": 2}
		]
	}`)

	probe, err := parseProbeOutput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if probe.Kind != KindVideo {
		t.Errorf("Kind = %q, want video", probe.Kind)
	}
	if probe.DurationSeconds != 12.5 {
		t.Errorf("DurationSeconds = %v, want 12.5", probe.DurationSeconds)
	}
	if probe.Video == nil {
		t.Fatal("Video is nil")
	}
	if probe.Video.Width != 1080 || probe.Video.Height != 1920 {
		t.Errorf("display size = %dx%d, want 1080x1920", probe.Video.Width, probe.Video.Height)
	}
	if probe.Video.Rotation != 270 {
		t.Errorf("Rotation = %d, want 270", probe.Video.Rotation)
	}
	if math.Abs(probe.Video.FPS-29.97) > 0.01 {
		t.Errorf("FPS = %v, want ~29.97", probe.Video.FPS)
	}
	if probe.Audio == nil || probe.Audio.SampleRate != 48000 || probe.Audio.Channels != 2 {
		t.Errorf("Audio = %+v", probe.Audio)
	}
}

func TestParseProbeOutputAnimatedImage(t *testing.T) {
	raw := []byte(`{
		"format": {"duration": "1.2", "format_name": "gif"},
		"streams": [{"codec_type": "video", "codec_name": "gif", "width": 320, "height": 180, "avg_frame_rate": "10/1"}]
	}`)

	probe, err := parseProbeOutput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if probe.Kind != KindAnimatedImage {
		t.Errorf("Kind = %q, want animated_image", probe.Kind)
	}
	if got := SuggestedPlayback(probe); got != PlaybackNativeImage {
		t.Errorf("SuggestedPlayback = %q, want native_image", got)
	}
}

func TestSuggestedPlayback(t *testing.T) {
	direct := Probe{
		Kind:       KindVideo,
		FormatName: "mov,mp4,m4a,3gp,3g2,mj2",
		Video:      &VideoStream{Codec: "h264", Width: 640, Height: 360},
		Audio:      &AudioStream{Codec: "aac"},
	}
	if got := SuggestedPlayback(direct); got != PlaybackDirect {
		t.Errorf("h264 mp4 = %q, want direct", got)
	}

	prores := direct
	prores.Video = &VideoStream{Codec: "prores", Width: 1920, Height: 1080}
	if got := SuggestedPlayback(prores); got != PlaybackUnsupported {
		t.Errorf("prores = %q, want unsupported", got)
	}

	hdr := direct
	hdr.Video = &VideoStream{Codec: "h264", ColorTransfer: "smpte2084"}
	if got := SuggestedPlayback(hdr); got != PlaybackUnsupported {
		t.Errorf("hdr = %q, want unsupported", got)
	}
}

func TestFrameAt(t *testing.T) {
	if got := FrameAt(1.5, 24); got != 36 {
		t.Errorf("FrameAt = %d, want 36", got)
	}
	if got := FrameAt(1.5, 0); got != 0 {
		t.Errorf("FrameAt without fps = %d, want 0", got)
	}
}
