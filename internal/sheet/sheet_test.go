package sheet

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"contact-sheet-viewer/internal/media"
)

func TestUniformTimes(t *testing.T) {
	times := uniformTimes(8, 4)
	want := []float64{1, 3, 5, 7}
	for index := range want {
		if times[index] != want[index] {
			t.Fatalf("times[%d] = %v, want %v", index, times[index], want[index])
		}
	}
}

func TestParamsValidate(t *testing.T) {
	params := DefaultParams()
	params.Gap = 0
	if err := params.Validate(500); err != nil {
		t.Fatalf("defaults with gap 0: %v", err)
	}
	if params.Gap != 0 {
		t.Errorf("Gap = %d, want explicit 0 to survive validation", params.Gap)
	}

	tooMany := DefaultParams()
	tooMany.Count = 501
	if err := tooMany.Validate(500); err == nil {
		t.Error("count above maxTiles should fail")
	}

	tooWide := DefaultParams()
	tooWide.Cols = 20
	tooWide.TileWidth = 512
	tooWide.Gap = 64
	if err := tooWide.Validate(500); err == nil {
		t.Error("grid wider than 8192 should fail")
	}

	badStrategy := DefaultParams()
	badStrategy.Strategy = "scene"
	if err := badStrategy.Validate(500); err == nil {
		t.Error("unsupported strategy should fail")
	}
}

func TestComposeSinglePage(t *testing.T) {
	frames := makeFrames(t, 12, 16, 9)
	params := DefaultParams()
	params.Count = 12
	params.Cols = 6
	params.Gap = 2
	params.TileWidth = 16
	params.Quality = 80

	result, images, err := compose("asset_00000000000000000000000000000000", Input{
		SourceID: "src_test",
		Probe:    media.Probe{Video: &media.VideoStream{FPS: 24}},
	}, params, uniformTimes(2, 12), frames)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Pages) != 1 || len(images) != 1 {
		t.Fatalf("pages = %d, images = %d, want 1", len(result.Pages), len(images))
	}
	page := result.Pages[0]
	if page.Width != 2*margin+6*16+5*2 {
		t.Errorf("page width = %d", page.Width)
	}
	if page.Height != 2*margin+2*9+2 {
		t.Errorf("page height = %d", page.Height)
	}
	if page.Rows != 2 || page.Cols != 6 {
		t.Errorf("page grid = %dx%d, want 6x2", page.Cols, page.Rows)
	}
	if len(result.Tiles) != 12 {
		t.Fatalf("tiles = %d, want 12", len(result.Tiles))
	}
	if result.Tiles[6].X != margin || result.Tiles[6].Y != margin+9+2 {
		t.Errorf("tile 6 position = (%d,%d)", result.Tiles[6].X, result.Tiles[6].Y)
	}

	decoded, err := jpeg.Decode(bytes.NewReader(images[0]))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != page.Width || decoded.Bounds().Dy() != page.Height {
		t.Errorf("decoded page = %v, want %dx%d", decoded.Bounds(), page.Width, page.Height)
	}
}

func TestComposePaginatesTallGrids(t *testing.T) {
	frames := makeFrames(t, 100, 16, 80)
	params := DefaultParams()
	params.Count = 100
	params.Cols = 1
	params.Gap = 2
	params.TileWidth = 16
	params.Quality = 70

	result, images, err := compose("asset_11111111111111111111111111111111", Input{
		SourceID: "src_test",
		Probe:    media.Probe{Video: &media.VideoStream{FPS: 24}},
	}, params, uniformTimes(10, 100), frames)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Pages) != 2 || len(images) != 2 {
		t.Fatalf("pages = %d, images = %d, want 2", len(result.Pages), len(images))
	}
	if result.Pages[0].Height > maxSheetEdge || result.Pages[1].Height > maxSheetEdge {
		t.Errorf("page height exceeded max edge: %d, %d", result.Pages[0].Height, result.Pages[1].Height)
	}
	last := result.Tiles[len(result.Tiles)-1]
	if last.Sheet != 1 {
		t.Errorf("last tile sheet = %d, want 1", last.Sheet)
	}
}

func makeFrames(t *testing.T, count, width, height int) [][]byte {
	t.Helper()

	frames := make([][]byte, count)
	for index := range frames {
		img := image.NewRGBA(image.Rect(0, 0, width, height))
		fill := color.RGBA{R: uint8(index * 2), G: 0x40, B: 0x80, A: 0xff}
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				img.Set(x, y, fill)
			}
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
			t.Fatal(err)
		}
		frames[index] = buf.Bytes()
	}
	return frames
}
