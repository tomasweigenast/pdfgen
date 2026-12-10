package images

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"runtime"
	"runtime/metrics"
	"sync"
	"testing"
	"time"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// fuzzImages returns small images of the color models that the decoders
// return, as seeds for the encoders.
func fuzzImages() []image.Image {
	r := image.Rect(0, 0, 7, 5)
	gray, gray16 := image.NewGray(r), image.NewGray16(r)
	nrgba, nrgba64, rgba := image.NewNRGBA(r), image.NewNRGBA64(r), image.NewRGBA(r)
	cmyk := image.NewCMYK(r)
	palette := color.Palette{color.Black, color.White, color.NRGBA{255, 0, 0, 128}, color.Transparent}
	paletted := image.NewPaletted(r, palette)
	for y := range 5 {
		for x := range 7 {
			v := uint8(x*37 + y*91)
			gray.SetGray(x, y, color.Gray{v})
			gray16.SetGray16(x, y, color.Gray16{uint16(v) * 257})
			nrgba.SetNRGBA(x, y, color.NRGBA{v, 255 - v, v * 3, uint8(x * 40)})
			nrgba64.SetNRGBA64(x, y, color.NRGBA64{uint16(v) << 8, 0, 0xffff, uint16(y) << 13})
			rgba.SetRGBA(x, y, color.RGBA{v / 2, v / 3, v / 4, 0xff})
			cmyk.SetCMYK(x, y, color.CMYK{v, 0, 255 - v, 10})
			paletted.SetColorIndex(x, y, uint8(x+y)%4)
		}
	}
	return []image.Image{gray, gray16, nrgba, nrgba64, rgba, cmyk, paletted}
}

// fuzzLoad loads data as an image of the document through the getter, the
// way a document does, and writes it to a PDF, checking that what comes out
// matches what the file declares and that decoding never takes more than
// the budget.
func fuzzLoad(t *testing.T, data []byte) {
	if f := flag.Lookup("test.fuzz"); f != nil && f.Value.String() != "" {
		watchHeap.Do(func() { go watchHeapOf(1 << 30) })
	}
	if len(data) > 1<<20 {
		t.Skip()
	}
	config, _, configErr := image.DecodeConfig(bytes.NewReader(data))
	isJPEG := bytes.HasPrefix(data, []byte{0xff, 0xd8})
	overBudget := configErr == nil && checkDecodeCost(config.Width, config.Height, config.ColorModel) != nil
	if configErr == nil && !overBudget && config.Width*config.Height > 1<<18 || tooLargeToFuzz(data) {
		// Valid and allowed, but too slow to fuzz.
		t.Skip()
	}

	fetcher := &fakeFetcher{resources: map[string]fakeResource{"image": {mime: "image/png", body: data}}}
	getter := NewGetter(context.Background(), fetcher, nil, Options{DPI: 300})
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	img, err := getter("image", "", OrientationFromImage)
	if err != nil {
		t.Fatalf("getter error: %v", err)
	}
	r, ok := img.(*Raster)
	if !ok {
		if img != nil {
			t.Fatalf("got a %T", img)
		}
		return
	}
	if !isJPEG {
		if configErr != nil {
			t.Fatalf("decoded an image whose header does not decode: %v", configErr)
		}
		if overBudget {
			t.Fatalf("decoded a %d×%d image over the budget", config.Width, config.Height)
		}
		w, h := config.Width, config.Height
		if (r.width != w || r.height != h) && (r.width != h || r.height != w) {
			t.Fatalf("raster is %d×%d, the header says %d×%d", r.width, r.height, w, h)
		}
	}

	for _, ratio := range []float64{1, 0.5} {
		pdf := writer.New()
		ref, err := r.Embed(nil, pdf, true, ratio)
		if err != nil {
			t.Fatalf("Embed(%g): %v", ratio, err)
		}
		o, _ := pdf.Object(ref)
		s := o.(*writer.Stream)
		width, _ := s.Dict.Get("Width")
		height, _ := s.Dict.Get("Height")
		w, h := int(width.(writer.Int)), int(height.(writer.Int))
		if w <= 0 || h <= 0 || w > r.width || h > r.height {
			t.Fatalf("XObject is %d×%d for a %d×%d image", w, h, r.width, r.height)
		}
		if filter, _ := s.Dict.Get("Filter"); filter == writer.Name("FlateDecode") {
			components := map[writer.Name]int{"DeviceGray": 1, "DeviceRGB": 3, "DeviceCMYK": 4}
			space, _ := s.Dict.Get("ColorSpace")
			if got, want := len(unpredict(t, s)), w*h*components[space.(writer.Name)]; got != want {
				t.Fatalf("%d bytes of samples for a %d×%d %s image, want %d", got, w, h, space, want)
			}
		}
	}

	if !isJPEG {
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		cost := uint64(config.Width) * uint64(config.Height) *
			uint64(decodedBytesPerPixel(config.ColorModel)+samplesPerPixel(config.ColorModel))
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 8*cost+64<<20 {
			t.Fatalf("allocated %d MiB for a %d×%d image estimated at %d MiB",
				allocated>>20, config.Width, config.Height, cost>>20)
		}
	}
}

func FuzzLoadPNG(f *testing.F) {
	for _, name := range []string{"pattern.png", "pattern.palette.png", "icon.png", "logo_small.png"} {
		f.Add(readResource(f, name))
	}
	for _, img := range fuzzImages() {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err == nil {
			f.Add(buf.Bytes())
		}
	}
	f.Add(zeroPNG(f, 3, 2, 3, 1))
	for _, header := range tinyHeaders(f) {
		f.Add(header)
	}
	f.Fuzz(fuzzLoad)
}

func FuzzLoadGIF(f *testing.F) {
	f.Add(readResource(f, "pattern.gif"))
	for _, img := range fuzzImages() {
		var buf bytes.Buffer
		if err := gif.Encode(&buf, img, nil); err == nil {
			f.Add(buf.Bytes())
		}
	}
	// Animated, with a second frame that overflows the screen.
	anim := &gif.GIF{}
	for i, img := range fuzzImages()[:3] {
		p := image.NewPaletted(img.Bounds().Add(image.Pt(i, i)), color.Palette{color.Black, color.White})
		anim.Image = append(anim.Image, p)
		anim.Delay = append(anim.Delay, 1)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, anim); err == nil {
		f.Add(buf.Bytes())
	}
	f.Add(tinyHeaders(f)["gif"])
	f.Fuzz(fuzzLoad)
}

// FuzzLoadWebP has no encoder to make its seeds: they are in testdata.
func FuzzLoadWebP(f *testing.F) {
	f.Add(tinyHeaders(f)["webp"])
	f.Fuzz(fuzzLoad)
}

func FuzzLoadTIFF(f *testing.F) {
	for _, img := range fuzzImages() {
		for _, c := range []tiff.CompressionType{tiff.Uncompressed, tiff.Deflate} {
			var buf bytes.Buffer
			if err := tiff.Encode(&buf, img, &tiff.Options{Compression: c, Predictor: c == tiff.Deflate}); err == nil {
				f.Add(buf.Bytes())
			}
		}
	}
	f.Add(tinyHeaders(f)["tiff"])
	f.Fuzz(fuzzLoad)
}

func FuzzLoadBMP(f *testing.F) {
	for _, img := range fuzzImages() {
		var buf bytes.Buffer
		if err := bmp.Encode(&buf, img); err == nil {
			f.Add(buf.Bytes())
		}
	}
	f.Add(tinyHeaders(f)["bmp"])
	f.Fuzz(fuzzLoad)
}

// tooLargeToFuzz reports a JPEG whose frame header declares more than
// 262144 pixels within the decoding limit: it may be decoded to be rotated or
// reduced, which every fuzzing worker can afford only for small images.
func tooLargeToFuzz(data []byte) bool {
	info, err := scanJPEG(data)
	if err != nil || info.width*info.height <= 1<<18 {
		return false
	}
	return checkDecodeCost(info.width, info.height, jpegModel(info.components)) == nil
}

var watchHeap sync.Once

// watchHeapOf crashes the fuzzing worker when its heap grows past limit, so
// that the input being run is reported instead of the whole run being
// killed for its memory.
func watchHeapOf(limit uint64) {
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	for {
		metrics.Read(sample)
		if v := sample[0].Value.Uint64(); v > limit {
			panic(fmt.Sprintf("heap of %d MiB while loading one image", v>>20))
		}
		time.Sleep(5 * time.Millisecond)
	}
}
