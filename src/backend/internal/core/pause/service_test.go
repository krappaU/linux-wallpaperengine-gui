package pause

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"linux-wallpaperengine-gui/src/backend/internal/core/wallpaper"
	"linux-wallpaperengine-gui/src/backend/internal/platform/display"
)

func TestCutSpanSplitsByLayout(t *testing.T) {
	directory := t.TempDir()
	// What the engine saves for a span over two screens, at half the layout
	// size: the whole span view (left half red, right half blue) squeezed
	// into each screen's place, twice.
	picture := image.NewRGBA(image.Rect(0, 0, 200, 50))
	for x := 0; x < 200; x++ {
		for y := 0; y < 50; y++ {
			shade := color.RGBA{R: 255, A: 255}
			if x%100 >= 50 {
				shade = color.RGBA{B: 255, A: 255}
			}
			picture.Set(x, y, shade)
		}
	}
	framePath := filepath.Join(directory, "span.png")
	file, err := os.Create(framePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, picture); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	frame := wallpaper.Frame{Path: framePath, Outputs: []string{"DP-1", "DP-2"}}
	geometries := []display.Geometry{
		{Name: "DP-1", X: 0, Y: 0, Width: 400, Height: 100},
		{Name: "DP-2", X: 400, Y: 0, Width: 400, Height: 100},
	}
	pieces, err := cutSpan(frame, geometries, directory)
	if err != nil {
		t.Fatal(err)
	}

	for output, wantBlue := range map[string]bool{"DP-1": false, "DP-2": true} {
		file, err := os.Open(pieces[output])
		if err != nil {
			t.Fatalf("%s: %v", output, err)
		}
		piece, err := png.Decode(file)
		_ = file.Close()
		if err != nil {
			t.Fatalf("%s: %v", output, err)
		}
		if piece.Bounds().Dx() != 400 || piece.Bounds().Dy() != 100 {
			t.Errorf("%s size = %v, want 400x100", output, piece.Bounds().Size())
		}
		// Away from the seam the whole screen is one colour.
		for _, x := range []int{20, 200, 380} {
			red, _, blue, _ := piece.At(x, 50).RGBA()
			if (blue > red) != wantBlue {
				t.Errorf("%s at x=%d has the wrong half of the span", output, x)
			}
		}
	}
}

func TestCutSpanRejectsDisconnectedOutput(t *testing.T) {
	frame := wallpaper.Frame{Path: filepath.Join(t.TempDir(), "missing.png"), Outputs: []string{"DP-1", "DP-9"}}
	if _, err := cutSpan(frame, nil, t.TempDir()); err == nil {
		t.Fatal("expected an error")
	}
}
