package playback

import (
	"testing"

	"contact-sheet-viewer/internal/media"
)

func TestDecideSelectsPlaybackModes(t *testing.T) {
	tests := []struct {
		name      string
		probe     media.Probe
		container string
		caps      *Capabilities
		mode      media.PlaybackMode
		mime      string
		muteAudio bool
	}{
		{
			name: "animated image plays natively",
			probe: media.Probe{
				Kind:            media.KindAnimatedImage,
				DurationSeconds: 2,
				FormatName:      "gif",
				Video:           &media.VideoStream{Codec: "gif", Width: 320, Height: 240},
			},
			container: "gif",
			mode:      media.PlaybackNativeImage,
			mime:      "image/gif",
		},
		{
			name: "mp4 h264 aac is direct",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "h264", Width: 1920, Height: 1080},
				Audio:           &media.AudioStream{Codec: "aac"},
			},
			container: "mp4",
			mode:      media.PlaybackDirect,
			mime:      "video/mp4",
		},
		{
			name: "mkv h264 aac is remuxed",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "h264", Width: 1920, Height: 1080},
				Audio:           &media.AudioStream{Codec: "aac"},
			},
			container: "matroska",
			mode:      media.PlaybackRemux,
			mime:      "video/mp4",
		},
		{
			name: "mkv h264 pcm is remuxed with muted audio",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "h264", Width: 1920, Height: 1080},
				Audio:           &media.AudioStream{Codec: "pcm_s16le"},
			},
			container: "matroska",
			mode:      media.PlaybackRemux,
			muteAudio: true,
		},
		{
			name: "prores requires hls",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "prores", Width: 1920, Height: 1080},
				Audio:           &media.AudioStream{Codec: "pcm_s16le"},
			},
			container: "mp4",
			mode:      media.PlaybackHLS,
			mime:      hlsMime,
		},
		{
			name: "hdr requires hls",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "h264", ColorTransfer: "smpte2084", Width: 3840, Height: 2160},
			},
			container: "mp4",
			mode:      media.PlaybackHLS,
		},
		{
			name: "ten bit requires hls",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "h264", PixelFormat: "yuv420p10le", Width: 1920, Height: 1080},
			},
			container: "mp4",
			mode:      media.PlaybackHLS,
		},
		{
			name: "alpha requires hls",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "h264", HasAlpha: true, Width: 1920, Height: 1080},
			},
			container: "mp4",
			mode:      media.PlaybackHLS,
		},
		{
			name: "client without h264 decodes via hls",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "h264", Width: 1920, Height: 1080},
			},
			container: "mp4",
			caps:      &Capabilities{Containers: []string{"mp4"}, VideoCodecs: []string{"vp09"}},
			mode:      media.PlaybackHLS,
		},
		{
			name: "client resolution limit triggers hls",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "h264", Width: 3840, Height: 2160},
			},
			container: "mp4",
			caps: &Capabilities{
				Containers:  []string{"mp4"},
				VideoCodecs: []string{"avc1.640028"},
				AudioCodecs: []string{"mp4a.40.2"},
				MaxWidth:    1920,
				MaxHeight:   1080,
			},
			mode: media.PlaybackHLS,
		},
		{
			name: "hevc direct when the client reports support",
			probe: media.Probe{
				Kind:            media.KindVideo,
				DurationSeconds: 10,
				Video:           &media.VideoStream{Codec: "hevc", Width: 1920, Height: 1080},
				Audio:           &media.AudioStream{Codec: "aac"},
			},
			container: "mp4",
			caps: &Capabilities{
				Containers:  []string{"mp4"},
				VideoCodecs: []string{"hvc1.1.6.L120.90"},
				AudioCodecs: []string{"mp4a.40.2"},
			},
			mode: media.PlaybackDirect,
			mime: "video/mp4",
		},
		{
			name:      "audio only is unsupported",
			probe:     media.Probe{Kind: media.KindAudioOnly, DurationSeconds: 10},
			container: "mp3",
			mode:      media.PlaybackUnsupported,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			decision := Decide(test.probe, test.container, test.caps)
			if decision.Mode != test.mode {
				t.Fatalf("mode = %q, want %q (reason %q)", decision.Mode, test.mode, decision.Reason)
			}
			if test.mime != "" && decision.Mime != test.mime {
				t.Errorf("mime = %q, want %q", decision.Mime, test.mime)
			}
			if decision.AudioIncompatible != test.muteAudio {
				t.Errorf("audio incompatible = %v, want %v", decision.AudioIncompatible, test.muteAudio)
			}
		})
	}
}

func TestDecideRejectsUnknownClientCodec(t *testing.T) {
	probe := media.Probe{
		Kind:            media.KindVideo,
		DurationSeconds: 5,
		Video:           &media.VideoStream{Codec: "prores", Width: 1920, Height: 1080},
	}
	decision := Decide(probe, "mp4", &Capabilities{
		Containers:  []string{"mp4"},
		VideoCodecs: []string{"avc1"},
		AudioCodecs: []string{"mp4a"},
	})
	if decision.Mode != media.PlaybackHLS {
		t.Fatalf("mode = %q, want hls", decision.Mode)
	}
}
