package platform

import "testing"

func TestParseH264EncoderPrefersHardware(t *testing.T) {
	output := `
 V..... h264_amf             AMD AMF H.264 Encoder (codec h264)
 V....D h264_nvenc           NVIDIA NVENC H.264 encoder (codec h264)
 V....D libx264              libx264 H.264 / AVC / MPEG-4 AVC (codec h264)
`
	encoder := parseH264Encoder(output)
	if encoder.Name != "h264_nvenc" || !encoder.Hardware {
		t.Fatalf("encoder = %+v, want hardware h264_nvenc", encoder)
	}
}

func TestParseH264EncoderFallsBackToSoftware(t *testing.T) {
	output := `
 V....D libx264              libx264 H.264 / AVC / MPEG-4 AVC (codec h264)
`
	encoder := parseH264Encoder(output)
	if encoder.Name != "libx264" || encoder.Hardware {
		t.Fatalf("encoder = %+v, want software libx264", encoder)
	}
}

func TestParseH264EncoderWithoutMatch(t *testing.T) {
	encoder := parseH264Encoder("encoders are unavailable")
	if encoder.Name != "libx264" {
		t.Fatalf("encoder = %+v, want libx264 fallback", encoder)
	}
}
