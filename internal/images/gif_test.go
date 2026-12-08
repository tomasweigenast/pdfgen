package images

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

// screenGIF returns a GIF whose 20×10 screen shows one 5×5 frame at (3, 2),
// filled with the color at index.
func screenGIF(t *testing.T, palette color.Palette, index uint8) []byte {
	t.Helper()
	frame := image.NewPaletted(image.Rect(3, 2, 8, 7), palette)
	for i := range frame.Pix {
		frame.Pix[i] = index
	}
	var buf bytes.Buffer
	g := &gif.GIF{Image: []*image.Paletted{frame}, Delay: []int{0}, Config: image.Config{Width: 20, Height: 10, ColorModel: palette}}
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A first frame smaller than the screen is shown on the whole screen, as
// other GIF readers do: the rest has the transparent color of the frame, or
// its first color.
func TestGIFFrameIsShownOnItsScreen(t *testing.T) {
	red, white := color.RGBA{255, 0, 0, 255}, color.RGBA{255, 255, 255, 255}
	for _, c := range []struct {
		name            string
		palette         color.Palette
		index           uint8
		outside, inside [3]byte
		alpha           []byte // outside and inside, nil when opaque
	}{
		{"opaque", color.Palette{red, white}, 1, [3]byte{255, 0, 0}, [3]byte{255, 255, 255}, nil},
		{"transparent", color.Palette{red, color.RGBA{}}, 0, [3]byte{0, 0, 0}, [3]byte{255, 0, 0}, []byte{0, 255}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, err := NewRaster("gif", screenGIF(t, c.palette, c.index), OrientationFromImage, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if r.width != 20 || r.height != 10 || r.components != 3 {
				t.Fatalf("%d×%d with %d components, want 20×10 RGB", r.width, r.height, r.components)
			}
			at := func(x, y int) [3]byte { i := 3 * (y*20 + x); return [3]byte(r.samples[i : i+3]) }
			if got := at(0, 0); got != c.outside {
				t.Errorf("outside the frame: %v, want %v", got, c.outside)
			}
			if got := at(4, 3); got != c.inside {
				t.Errorf("inside the frame: %v, want %v", got, c.inside)
			}
			var alpha []byte
			if r.alpha != nil {
				alpha = []byte{r.alpha[0], r.alpha[3*20+4]}
			}
			if !bytes.Equal(alpha, c.alpha) {
				t.Errorf("opacity %v, want %v", alpha, c.alpha)
			}
		})
	}
}
