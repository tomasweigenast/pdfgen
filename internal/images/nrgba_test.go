package images

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math/rand/v2"
	"testing"
)

// drawNRGBA converts img the generic way, pixel by pixel through 16-bit
// colors.
func drawNRGBA(img image.Image) *image.NRGBA {
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

func TestToNRGBAConvertsLikeDraw(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	fill := func(pix []byte) {
		for i := range pix {
			pix[i] = byte(rnd.Uint32())
		}
	}
	r := image.Rect(3, 5, 3+37, 5+29) // odd sizes and an offset origin
	var images []image.Image

	rgba := image.NewRGBA(r)
	fill(rgba.Pix)
	// Premultiplied colors are at most their alpha.
	for i := 0; i < len(rgba.Pix); i += 4 {
		a := rgba.Pix[i+3]
		switch i / 4 % 5 {
		case 0:
			a = 0
		case 1:
			a = 255
		}
		rgba.Pix[i+3] = a
		for c := range 3 {
			rgba.Pix[i+c] = byte(uint32(rgba.Pix[i+c]) * uint32(a) / 255)
		}
	}
	images = append(images, rgba)

	for _, ratio := range []image.YCbCrSubsampleRatio{
		image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420,
		image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410,
	} {
		ycbcr := image.NewYCbCr(r, ratio)
		fill(ycbcr.Y)
		fill(ycbcr.Cb)
		fill(ycbcr.Cr)
		images = append(images, ycbcr)
	}

	palette := color.Palette{color.NRGBA{1, 2, 3, 0}, color.NRGBA{200, 100, 50, 128}, color.RGBA{9, 8, 7, 255},
		color.Gray{77}, color.NRGBA64{0x1234, 0x5678, 0x9abc, 0x8000}, color.Alpha{3}}
	paletted := image.NewPaletted(r, palette)
	for i := range paletted.Pix {
		paletted.Pix[i] = byte(rnd.IntN(len(palette)))
	}
	images = append(images, paletted)

	rgba64 := image.NewRGBA64(r)
	fill(rgba64.Pix)
	images = append(images, rgba64)

	for _, img := range images {
		want, got := drawNRGBA(img), toNRGBA(img)
		if got.Rect != want.Rect || !bytes.Equal(got.Pix[:len(want.Pix)], want.Pix) || got.Stride != want.Stride {
			t.Errorf("%T converts to other pixels", img)
		}
	}
}

func BenchmarkToNRGBA(b *testing.B) {
	r := image.Rect(0, 0, 800, 600)
	ycbcr := image.NewYCbCr(r, image.YCbCrSubsampleRatio420)
	for i := range ycbcr.Y {
		ycbcr.Y[i] = byte(i)
	}
	rgba := image.NewRGBA(r)
	for i := range rgba.Pix {
		rgba.Pix[i] = byte(i * 3)
	}
	paletted := image.NewPaletted(r, color.Palette{color.Black, color.White, color.NRGBA{1, 2, 3, 4}})
	for i := range paletted.Pix {
		paletted.Pix[i] = byte(i % 3)
	}
	for _, img := range []image.Image{ycbcr, rgba, paletted} {
		b.Run(fmt.Sprintf("%T", img)[7:], func(b *testing.B) {
			for b.Loop() {
				toNRGBA(img)
			}
		})
	}
}
