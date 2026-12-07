package images

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"testing"
)

// reencodeSlowly is how a JPEG was recompressed: through its RGB samples.
func reencodeSlowly(img image.Image, angle int, flip bool, quality int) ([]byte, int, int) {
	pm := extract(img, false)
	pm.samples, pm.width, pm.height = orient(pm.samples, pm.width, pm.height, pm.components, angle, flip)
	data, err := encodeJPEG(pm, quality)
	if err != nil {
		panic(err)
	}
	return data, pm.width, pm.height
}

func reencodeImages() []image.Image {
	rnd := rand.New(rand.NewPCG(3, 4))
	fill := func(pix []byte) {
		for i := range pix {
			pix[i] = byte(rnd.Uint32())
		}
	}
	r := image.Rect(2, 7, 2+23, 7+17)
	var images []image.Image
	for _, ratio := range []image.YCbCrSubsampleRatio{
		image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio411,
	} {
		ycbcr := image.NewYCbCr(r, ratio)
		fill(ycbcr.Y)
		fill(ycbcr.Cb)
		fill(ycbcr.Cr)
		images = append(images, ycbcr)
	}
	rgba := image.NewRGBA(r)
	fill(rgba.Pix)
	for i := 3; i < len(rgba.Pix); i += 4 {
		rgba.Pix[i] = 255
	}
	images = append(images, rgba)
	nrgba := image.NewNRGBA(r)
	fill(nrgba.Pix)
	images = append(images, nrgba)
	paletted := image.NewPaletted(r, color.Palette{color.Black, color.NRGBA{200, 100, 50, 255}})
	for i := range paletted.Pix {
		paletted.Pix[i] = byte(rnd.IntN(2))
	}
	images = append(images, paletted)
	return images
}

func TestReencodeJPEGLikeThroughSamples(t *testing.T) {
	for _, img := range reencodeImages() {
		for orientation := 1; orientation <= 8; orientation++ {
			angle, flip := exifTransform(orientation)
			want, ww, wh := reencodeSlowly(img, angle, flip, 85)
			pm, ok, err := reencodeJPEG(img, angle, flip, 85)
			if err != nil || !ok {
				t.Fatalf("%T: %v, %v", img, ok, err)
			}
			if !bytes.Equal(pm.jpeg, want) || pm.width != ww || pm.height != wh || pm.components != 3 {
				t.Errorf("%T, orientation %d: other JPEG data", img, orientation)
			}
			if pm.samples != nil || pm.alpha != nil {
				t.Errorf("%T: samples kept", img)
			}
		}
	}
	for _, img := range []image.Image{image.NewGray(image.Rect(0, 0, 4, 4)), image.NewCMYK(image.Rect(0, 0, 4, 4))} {
		if _, ok, _ := reencodeJPEG(img, 0, false, 85); ok {
			t.Errorf("%T recompressed as RGB", img)
		}
	}
}

func BenchmarkReencodeJPEG(b *testing.B) {
	ycbcr := image.NewYCbCr(image.Rect(0, 0, 1200, 900), image.YCbCrSubsampleRatio420)
	for i := range ycbcr.Y {
		ycbcr.Y[i] = byte(i)
	}
	for _, orientation := range []int{1, 6} {
		angle, flip := exifTransform(orientation)
		b.Run(fmt.Sprint(orientation), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				reencodeJPEG(ycbcr, angle, flip, 85)
			}
		})
	}
}
