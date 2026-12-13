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

func TestSelectH264EncoderSkipsUnusableHardware(t *testing.T) {
	output := `
 V....D h264_nvenc           NVIDIA NVENC H.264 encoder (codec h264)
 V....D libx264              libx264 H.264 / AVC / MPEG-4 AVC (codec h264)
`
	var probed []string
	encoder := selectH264Encoder(output, func(name string) bool {
		probed = append(probed, name)
		return false
	})
	if encoder.Name != "libx264" || encoder.Hardware {
		t.Fatalf("encoder = %+v, want software libx264", encoder)
	}
	if len(probed) != 1 || probed[0] != "h264_nvenc" {
		t.Fatalf("probed = %v, want only h264_nvenc", probed)
	}
}

func TestSelectH264EncoderUsesWorkingHardware(t *testing.T) {
	output := `
 V..... h264_qsv             H.264 / AVC / MPEG-4 AVC (codec h264)
 V....D libx264              libx264 H.264 / AVC / MPEG-4 AVC (codec h264)
`
	encoder := selectH264Encoder(output, func(name string) bool {
		return name == "h264_qsv"
	})
	if encoder.Name != "h264_qsv" || !encoder.Hardware {
		t.Fatalf("encoder = %+v, want hardware h264_qsv", encoder)
	}
}

func TestSelectH264EncoderFallsBackWhenLibx264Missing(t *testing.T) {
	output := `
 V....D h264_nvenc           NVIDIA NVENC H.264 encoder (codec h264)
`
	encoder := selectH264Encoder(output, func(string) bool { return false })
	if encoder.Name != "libx264" {
		t.Fatalf("encoder = %+v, want libx264 fallback", encoder)
	}
}

func TestParseHDRTonemapRequiresBothFilters(t *testing.T) {
	output := `
 ..S zscale           V->V       Apply resizing, colorspace and bit depth conversion.
 ..S tonemap          V->V       Conversion to/from different dynamic ranges.
`
	if !parseHDRTonemap(output) {
		t.Error("zscale + tonemap should be detected")
	}

	if parseHDRTonemap(" ..S zscale V->V Apply resizing") {
		t.Error("zscale without tonemap should not enable tone mapping")
	}
	if parseHDRTonemap(" ..S tonemap V->V Conversion") {
		t.Error("tonemap without zscale should not enable tone mapping")
	}
}
