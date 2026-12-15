package images

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"log/slog"
	"math"
	"os"
	"strconv"

	xdraw "golang.org/x/image/draw"

	"github.com/tomasweigenast/pdfgen/internal/images/exif"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/units"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	_ "image/gif"
	_ "image/png"
)

// defaultJPEGQuality is the quality of JPEG data that has to be re-encoded
// when no quality was asked for.
const defaultJPEGQuality = 75

// pixmap is an image in the form it is written to the PDF: either JPEG data
// or 8-bit samples that are compressed on embedding.
type pixmap struct {
	width, height int
	// components is the number of color components per pixel: 1 (gray),
	// 3 (RGB) or 4 (CMYK).
	components int
	// jpeg, when set, holds the DCT-encoded image and samples is unused.
	jpeg []byte
	// samples holds the interleaved color components, row by row.
	samples []byte
	// alpha holds one opacity byte per pixel, or is nil for opaque images.
	alpha []byte
	// invert marks CMYK JPEG data stored with 255 meaning no ink.
	invert bool
}

// Raster is a bitmap image: JPEG, PNG, GIF, WebP, TIFF or BMP.
type Raster struct {
	pixmap
	id    string
	ratio float64
	opts  Options
	// unchanged reports that the JPEG data is the file as it was loaded.
	unchanged bool
	// store, when set, holds the bytes of the pixmap, which then has none:
	// the image data is kept under its source key, or read from localPath.
	store     Store
	localPath string
	// local describes the file at localPath as it was read, and localSum
	// is the hash of its bytes: the file is embedded only if it still
	// holds them.
	local    os.FileInfo
	localSum [sha256.Size]byte
	isJPEG   bool
	hasAlpha bool
}

// Raster does the decoding and scaling of its images before they are embedded.
var _ stream.Preparer = (*Raster)(nil)

// NewRaster decodes an image file. id names the image's XObject, so it must
// be unique per distinct image. A JPEG file is kept as it is unless the
// orientation or the options ask for a change; anything else is decoded.
func NewRaster(id string, data []byte, orientation Orientation, opts Options) (*Raster, error) {
	// A cached raster outlives the rendering: it keeps no logger.
	logger := opts.Logger
	opts.Logger = nil
	r := &Raster{id: id, opts: opts}

	isJPEG := bytes.HasPrefix(data, []byte{0xff, 0xd8})

	angle, flip := orientation.Angle, orientation.Flip
	if orientation.FromImage {
		angle, flip = 0, false
		if tiff, ok := exif.Find(data); ok {
			if v, ok := exif.Orientation(tiff); ok {
				angle, flip = exifTransform(v)
			}
		}
	}
	// A file whose Exif block says it is upright is embedded as it is: only
	// an actual rotation or flip justifies recompressing a JPEG.
	transformed := angle != 0 || flip

	var passthrough pixmap
	var info jpegInfo
	if isJPEG {
		var err error
		info, err = scanJPEG(data)
		if err != nil {
			return nil, err
		}
		if info.components != 1 && info.components != 3 && info.components != 4 {
			return nil, fmt.Errorf("unsupported JPEG with %d components", info.components)
		}
		passthrough = pixmap{
			width: info.width, height: info.height, components: info.components,
			jpeg: data, invert: info.components == 4 && info.adobe,
		}
		if !transformed && !opts.OptimizeImages && opts.JPEGQuality == 0 {
			r.pixmap, r.unchanged = passthrough, true
			return r.finish()
		}
	}

	// The cost of decoding is known from the header, before the pixels
	// are allocated.
	if isJPEG {
		if err := checkJPEGDecode(data, info); err != nil {
			logging.Warnf(logger, "Cannot decode JPEG image %s to rewrite it, embedding it unchanged: %s", id, err)
			r.pixmap, r.unchanged = passthrough, true
			return r.finish()
		}
	}
	var screen image.Rectangle
	if !isJPEG {
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if err := checkDecodeCost(config.Width, config.Height, config.ColorModel); err != nil {
			return nil, err
		}
		screen = image.Rect(0, 0, config.Width, config.Height)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		if !isJPEG {
			return nil, err
		}
		// The decoder covers fewer JPEG variants than the PDF does, so the
		// file is still embedded as it is.
		logging.Warnf(logger, "Cannot decode JPEG image %s to rewrite it, embedding it unchanged: %s", id, err)
		r.pixmap, r.unchanged = passthrough, true
		return r.finish()
	}
	if isJPEG {
		quality := cmpOr(opts.JPEGQuality, defaultJPEGQuality)
		pm, ok, err := reencodeJPEG(img, angle, flip, quality)
		if err != nil {
			return nil, err
		}
		if ok {
			r.pixmap = pm
			return r.finish()
		}
	}
	if p, ok := img.(*image.Paletted); ok && format == "gif" && p.Rect != screen {
		img = onScreen(p, screen)
	}
	pm := extract(img, format == "png")
	img = nil // the decoded image can be collected from here on
	width, height := pm.width, pm.height
	pm.samples, pm.width, pm.height = orient(pm.samples, width, height, pm.components, angle, flip)
	if pm.alpha != nil {
		pm.alpha, _, _ = orient(pm.alpha, width, height, 1, angle, flip)
	}
	r.pixmap = pm
	if isJPEG && pm.components != 4 {
		quality := cmpOr(opts.JPEGQuality, defaultJPEGQuality)
		encoded, err := encodeJPEG(pm, quality)
		if err != nil {
			return nil, err
		}
		r.pixmap = pixmap{width: pm.width, height: pm.height, components: pm.components, jpeg: encoded}
	}
	return r.finish()
}

func (r *Raster) finish() (*Raster, error) {
	if r.width <= 0 || r.height <= 0 {
		return nil, fmt.Errorf("image has no pixels")
	}
	r.ratio = math.Inf(1)
	if r.height != 0 {
		r.ratio = float64(r.width) / float64(r.height)
	}
	return r, nil
}

// moveTo moves the bytes of the image to store, under keys named after the
// image ID. When the image is the unchanged content of the local file at
// localPath, nothing is stored: the file is read again when it is written.
// Samples and opacity are stored compressed: a document keeps the images
// it loads until it is written, and the pixels of a few small files can
// take gigabytes once decoded.
func (r *Raster) moveTo(store Store, localPath string, local os.FileInfo) error {
	if store == nil {
		return nil
	}
	isJPEG, hasAlpha := r.jpeg != nil, r.alpha != nil
	if r.unchanged && localPath != "" && local != nil && local.Mode().IsRegular() && local.Size() == int64(len(r.jpeg)) {
		r.local, r.localSum = local, sha256.Sum256(r.jpeg)
	} else {
		localPath = ""
		source := r.jpeg
		if !isJPEG {
			source = compressPlane(r.samples)
		}
		if err := store.Put(storeKey(r.id, "source", r.opts.DPI), source); err != nil {
			return err
		}
		if hasAlpha {
			if err := store.Put(storeKey(r.id, "sourcealpha", r.opts.DPI), compressPlane(r.alpha)); err != nil {
				return err
			}
		}
	}
	r.store, r.localPath, r.isJPEG, r.hasAlpha = store, localPath, isJPEG, hasAlpha
	r.jpeg, r.samples, r.alpha = nil, nil, nil
	return nil
}

// errLocalFileChanged is returned when the file that an image is read again
// from no longer holds the bytes that were decoded.
var errLocalFileChanged = errors.New("the image file changed after it was loaded")

// readLocal reads the file an unchanged JPEG came from, and checks that it
// is the same file with the same bytes: the image dictionary describes
// what was decoded, and a file replaced or rewritten since then must not
// be embedded under it. At most the remembered size is read.
func (r *Raster) readLocal() ([]byte, error) {
	f, err := os.Open(r.localPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := r.local.Size()
	if !os.SameFile(info, r.local) || info.Size() != size || !info.ModTime().Equal(r.local.ModTime()) {
		return nil, errLocalFileChanged
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(f, data); err != nil {
		return nil, err
	}
	if sha256.Sum256(data) != r.localSum {
		return nil, errLocalFileChanged
	}
	return data, nil
}

// load returns the pixmap with its bytes, read from the store or the local
// file when they were moved there. The opacity is read only when withAlpha
// is set; loadAlpha reads it later.
func (r *Raster) load(withAlpha bool) (pixmap, error) {
	pm := r.pixmap
	if r.store == nil {
		return pm, nil
	}
	var data []byte
	var err error
	if r.localPath != "" {
		data, err = r.readLocal()
	} else {
		data, err = r.store.Get(storeKey(r.id, "source", r.opts.DPI))
	}
	if err != nil {
		return pm, fmt.Errorf("read image %s: %w", r.id, err)
	}
	n := pm.width * pm.height
	if r.isJPEG {
		pm.jpeg = data
	} else if pm.samples, err = decompressPlane(data, n*pm.components); err != nil {
		return pm, fmt.Errorf("read image %s: %w", r.id, err)
	}
	if withAlpha {
		pm.alpha, err = r.loadAlpha()
	}
	return pm, err
}

// loadAlpha returns the opacity plane of the image, nil when it is opaque.
func (r *Raster) loadAlpha() ([]byte, error) {
	if r.store == nil || !r.hasAlpha {
		return r.alpha, nil
	}
	data, err := r.store.Get(storeKey(r.id, "sourcealpha", r.opts.DPI))
	if err == nil {
		data, err = decompressPlane(data, r.width*r.height)
	}
	if err != nil {
		return nil, fmt.Errorf("read image %s: %w", r.id, err)
	}
	return data, nil
}

// compressPlane compresses samples quickly, for the store.
func compressPlane(samples []byte) []byte {
	var buf bytes.Buffer
	zw, _ := flate.NewWriter(&buf, flate.BestSpeed)
	_, _ = zw.Write(samples)
	_ = zw.Close()
	return buf.Bytes()
}

// decompressPlane returns the size bytes that compressPlane compressed into
// data, or an error when data does not hold exactly that many.
func decompressPlane(data []byte, size int) ([]byte, error) {
	out := make([]byte, size)
	zr := flate.NewReader(bytes.NewReader(data))
	if _, err := io.ReadFull(zr, out); err != nil {
		return nil, fmt.Errorf("stored samples: %w", err)
	}
	if n, _ := zr.Read(make([]byte, 1)); n != 0 {
		return nil, errors.New("stored samples: too many bytes")
	}
	return out, nil
}

// samplesStream and alphaStream return the compressed samples and opacity
// of pm, the image reduced by dpiRatio.
func (r *Raster) samplesStream(pm pixmap, dpiRatio float64) ([]byte, error) {
	return r.stream("stream", dpiRatio, func() []byte {
		return deflateFiltered(pm.samples, pm.width, pm.height, pm.components, r.opts.OptimizeImages)
	})
}

func (r *Raster) alphaStream(pm pixmap, dpiRatio float64) ([]byte, error) {
	return r.stream("streamalpha", dpiRatio, func() []byte {
		return deflateFiltered(pm.alpha, pm.width, pm.height, 1, r.opts.OptimizeImages)
	})
}

// Prepare compresses in advance the data that Embed writes for dpiRatio,
// when the image keeps it in a store. Different images can be prepared at
// the same time, so that the images of a document are compressed in
// parallel and then embedded in order. Embed reports the errors again.
func (r *Raster) Prepare(logger *slog.Logger, dpiRatio float64) error {
	if r.store == nil || r.isJPEG {
		return nil
	}
	// Cached streams read from disk and samples decoded on a cache miss
	// share the preparation budget.
	budget := preparing
	taken := budget.acquire(2 * int64(r.width) * int64(r.height) * int64(r.components+btoi(r.hasAlpha)))
	defer budget.release(taken)
	_, _, _, err := r.encode(logger, dpiRatio)
	return err
}

// prepared returns the stored streams for the image at dpiRatio and its
// soft mask, nil when it is opaque. Both required streams must be present.
func (r *Raster) prepared(dpiRatio float64) (data, mask []byte, ok bool) {
	if r.store == nil || r.isJPEG {
		return nil, nil, false
	}
	data, err := r.store.Get(r.streamKey("stream", dpiRatio))
	if err != nil {
		return nil, nil, false
	}
	if r.hasAlpha {
		if mask, err = r.store.Get(r.streamKey("streamalpha", dpiRatio)); err != nil {
			return nil, nil, false
		}
	}
	return data, mask, true
}

// encode returns the pixmap written for dpiRatio, with the data of its
// XObject and of its soft mask, nil when it is opaque. The data that Prepare
// stored is used as it is, without decompressing the samples again.
func (r *Raster) encode(logger *slog.Logger, dpiRatio float64) (pm pixmap, data, mask []byte, err error) {
	if data, mask, ok := r.prepared(dpiRatio); ok {
		pm := r.pixmap
		if dpiRatio < 1 {
			pm.width, pm.height = pm.scaledSize(dpiRatio)
		}
		return pm, data, mask, nil
	}
	// At full size, the opacity is only read once the samples are
	// compressed, so that both planes are not held at the same time.
	reduce := dpiRatio < 1
	if pm, err = r.load(reduce); err != nil {
		return pm, nil, nil, err
	}
	if reduce {
		pm = r.reduced(logger, pm, dpiRatio)
	}
	if pm.jpeg != nil {
		data = pm.jpeg
	} else if data, err = r.samplesStream(pm, dpiRatio); err != nil {
		return pm, nil, nil, err
	}
	if !reduce {
		pm.samples = nil
		if pm.alpha, err = r.loadAlpha(); err != nil {
			return pm, nil, nil, err
		}
	}
	if pm.alpha != nil {
		if mask, err = r.alphaStream(pm, dpiRatio); err != nil {
			return pm, nil, nil, err
		}
	}
	return pm, data, mask, nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// stream returns the encoded data of slot, computed by encode the first
// time and kept in the store for the next embeddings of the image. The data
// only depends on the image, its options (part of its ID) and dpiRatio.
func (r *Raster) stream(slot string, dpiRatio float64, encode func() []byte) ([]byte, error) {
	if r.store == nil {
		return encode(), nil
	}
	key := r.streamKey(slot, dpiRatio)
	if data, err := r.store.Get(key); err == nil {
		return data, nil
	}
	data := encode()
	if err := r.store.Put(key, data); err != nil {
		return nil, err
	}
	return data, nil
}

func (r *Raster) streamKey(slot string, dpiRatio float64) string {
	key := storeKey(r.id, slot, r.opts.DPI)
	if dpiRatio < 1 {
		key += "-" + strconv.FormatFloat(dpiRatio, 'g', -1, 64)
	}
	return key
}

func cmpOr(v, def int) int {
	if v != 0 {
		return v
	}
	return def
}

// extract converts a decoded image to 8-bit samples. Gray and CMYK images
// keep their color model; everything else becomes RGB, with the opacity in a
// separate plane when the image is not opaque. PNG images with an alpha
// channel keep it even if every pixel is opaque.
func extract(img image.Image, isPNG bool) pixmap {
	b := img.Bounds()
	pm := pixmap{width: b.Dx(), height: b.Dy()}
	n := pm.width * pm.height

	switch img := img.(type) {
	case *image.Gray:
		pm.components = 1
		pm.samples = make([]byte, 0, n)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			i := img.PixOffset(b.Min.X, y)
			pm.samples = append(pm.samples, img.Pix[i:i+pm.width]...)
		}
		return pm
	case *image.Gray16:
		pm.components = 1
		pm.samples = make([]byte, 0, n)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				pm.samples = append(pm.samples, img.Pix[img.PixOffset(x, y)])
			}
		}
		return pm
	case *image.CMYK:
		pm.components = 4
		pm.samples = make([]byte, 0, 4*n)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			i := img.PixOffset(b.Min.X, y)
			pm.samples = append(pm.samples, img.Pix[i:i+4*pm.width]...)
		}
		return pm
	}

	hasAlpha := !isOpaque(img)
	if isPNG {
		switch img.(type) {
		case *image.NRGBA, *image.NRGBA64:
			hasAlpha = true
		}
	}
	pm.components = 3
	pm.samples = make([]byte, 0, 3*n)
	if hasAlpha {
		pm.alpha = make([]byte, 0, n)
	}
	// Row by row, so that no RGBA copy of the whole image is ever held.
	nrgbaRows(img, func(_ int, row []byte) {
		for x := 0; x < len(row); x += 4 {
			pm.samples = append(pm.samples, row[x], row[x+1], row[x+2])
			if hasAlpha {
				pm.alpha = append(pm.alpha, row[x+3])
			}
		}
	})
	if isPNG && hasAlpha && isGrayscale(pm.samples) {
		gray := make([]byte, n)
		for i := range gray {
			gray[i] = pm.samples[3*i]
		}
		pm.components, pm.samples = 1, gray
	}
	return pm
}

// onScreen returns the first frame of a GIF on its logical screen, when
// the frame does not cover all of it: the rest of the screen has the
// transparent color of the frame, or its first color when it has none
// (GIF89a §20 and §23).
func onScreen(frame *image.Paletted, screen image.Rectangle) *image.Paletted {
	var background uint8
	for i, c := range frame.Palette {
		// GIF colors are opaque: the decoder makes the transparent one
		// fully transparent.
		if _, _, _, a := c.RGBA(); a == 0 {
			background = uint8(i)
			break
		}
	}
	out := image.NewPaletted(screen, frame.Palette)
	if background != 0 {
		for i := range out.Pix {
			out.Pix[i] = background
		}
	}
	r := frame.Rect.Intersect(screen)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(out.Pix[out.PixOffset(r.Min.X, y):], frame.Pix[frame.PixOffset(r.Min.X, y):frame.PixOffset(r.Max.X, y)])
	}
	return out
}

func isOpaque(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	return false
}

func isGrayscale(rgb []byte) bool {
	for i := 0; i < len(rgb); i += 3 {
		if rgb[i] != rgb[i+1] || rgb[i] != rgb[i+2] {
			return false
		}
	}
	return true
}

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	nrgbaRows(img, func(y int, row []byte) {
		copy(dst.Pix[y*dst.Stride:], row)
	})
	return dst
}

// nrgbaRows calls yield with each row of img, y counted from the top of its
// bounds, as 8-bit non-premultiplied RGBA. The row is only valid during the
// call: it may be reused, or be the image's own memory.
func nrgbaRows(img image.Image, yield func(y int, row []byte)) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if src, ok := img.(*image.NRGBA); ok {
		for y := range h {
			yield(y, src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):][:4*w])
		}
		return
	}
	out := make([]byte, 4*w)
	// The decoded types get the pixels draw.Draw gives, which converts each
	// one through a 16-bit color, without its per-pixel interface calls.
	switch src := img.(type) {
	case *image.YCbCr:
		for y := range h {
			for x := range w {
				r, g, bl, _ := src.YCbCrAt(b.Min.X+x, b.Min.Y+y).RGBA()
				out[4*x], out[4*x+1], out[4*x+2], out[4*x+3] = uint8(r>>8), uint8(g>>8), uint8(bl>>8), 0xff
			}
			yield(y, out)
		}
	case *image.RGBA:
		for y := range h {
			in := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):][:4*w]
			for i := 0; i < len(in); i += 4 {
				c := unpremultiply(uint32(in[i])*0x101, uint32(in[i+1])*0x101, uint32(in[i+2])*0x101, uint32(in[i+3])*0x101)
				copy(out[i:i+4], c[:])
			}
			yield(y, out)
		}
	case *image.Paletted:
		colors := make([][4]byte, len(src.Palette))
		for i, c := range src.Palette {
			colors[i] = unpremultiply(c.RGBA())
		}
		for y := range h {
			in := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):][:w]
			for x, index := range in {
				copy(out[4*x:4*x+4], colors[index][:])
			}
			yield(y, out)
		}
	default:
		// Each pixel is converted on its own, so a row at a time gives the
		// same result as the whole image at once.
		row := &image.NRGBA{Pix: out, Stride: 4 * w, Rect: image.Rect(0, 0, w, 1)}
		for y := range h {
			draw.Draw(row, row.Rect, img, image.Pt(b.Min.X, b.Min.Y+y), draw.Src)
			yield(y, out)
		}
	}
}

// unpremultiply returns the 8-bit non-premultiplied color of a 16-bit
// premultiplied one, as image.NRGBA stores it.
func unpremultiply(r, g, b, a uint32) [4]byte {
	if a != 0 && a != 0xffff {
		r, g, b = r*0xffff/a, g*0xffff/a, b*0xffff/a
	}
	return [4]byte{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

// reencodeJPEG compresses a decoded JPEG that becomes RGB again, oriented,
// with the data that compressing its RGB samples gives. ok is false for the
// gray and CMYK images, which extract keeps as they are.
func reencodeJPEG(img image.Image, angle int, flip bool, quality int) (pm pixmap, ok bool, err error) {
	switch img.(type) {
	case *image.Gray, *image.Gray16, *image.CMYK:
		return pixmap{}, false, nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	pix := make([]byte, 4*w*h)
	if src, ok := img.(*image.YCbCr); ok {
		// As toNRGBA converts it, without the intermediate image.
		for y := range h {
			out := pix[4*w*y : 4*w*(y+1)]
			for x := range w {
				r, g, bl, _ := src.YCbCrAt(b.Min.X+x, b.Min.Y+y).RGBA()
				out[4*x], out[4*x+1], out[4*x+2], out[4*x+3] = uint8(r>>8), uint8(g>>8), uint8(bl>>8), 0xff
			}
		}
	} else {
		nrgbaRows(img, func(y int, row []byte) {
			copy(pix[4*w*y:4*w*(y+1)], row)
		})
	}
	// The encoder only reads the color channels, which are the samples
	// extract gives.
	pix, w, h = orient(pix, w, h, 4, angle, flip)
	rgba := &image.RGBA{Pix: pix, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, rgba, &jpeg.Options{Quality: quality}); err != nil {
		return pixmap{}, false, err
	}
	return pixmap{width: w, height: h, components: 3, jpeg: buf.Bytes()}, true, nil
}

// encodeJPEG compresses gray or RGB samples. CMYK is not supported by the
// encoder.
func encodeJPEG(pm pixmap, quality int) ([]byte, error) {
	var img image.Image
	switch pm.components {
	case 1:
		img = &image.Gray{Pix: pm.samples, Stride: pm.width, Rect: image.Rect(0, 0, pm.width, pm.height)}
	case 3:
		rgba := image.NewRGBA(image.Rect(0, 0, pm.width, pm.height))
		for i, j := 0, 0; i < len(pm.samples); i, j = i+3, j+4 {
			rgba.Pix[j], rgba.Pix[j+1], rgba.Pix[j+2], rgba.Pix[j+3] = pm.samples[i], pm.samples[i+1], pm.samples[i+2], 255
		}
		img = rgba
	default:
		return nil, fmt.Errorf("cannot encode %d-component JPEG", pm.components)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ID returns the name that identifies the image's XObject.
func (r *Raster) ID() string { return r.id }

// IntrinsicSize returns the pixel dimensions divided by the image
// resolution, in CSS pixels per dppx, and the aspect ratio.
func (r *Raster) IntrinsicSize(resolution, _ float64) (w, h, ratio units.MaybeFloat) {
	return units.F(float64(r.width) / resolution), units.F(float64(r.height) / resolution), units.F(r.ratio)
}

// Draw paints the image into a w×h box. When a maximum DPI is set and the
// box would show the image at a higher resolution, the XObject is built from
// a reduced copy.
func (r *Raster) Draw(s *stream.Stream, w, h float64, rendering string) {
	if r.width <= 0 || r.height <= 0 {
		return
	}
	ratio := 1.0
	if r.opts.DPI > 0 {
		const ptToIn = 4.0 / 3 / 96
		ctm := s.CTM()
		widthInches := math.Abs(w * ctm[0][0] * ptToIn)
		heightInches := math.Abs(h * ctm[1][1] * ptToIn)
		if widthInches > 0 && heightInches > 0 {
			dpi := max(float64(r.width)/widthInches, float64(r.height)/heightInches)
			if dpi > float64(r.opts.DPI) {
				ratio = float64(r.opts.DPI) / dpi
			}
		}
	}
	name := s.AddImage(r, rendering == "auto", ratio)
	s.Transform(w, 0, 0, -h, 0, h)
	s.DrawXObject(name)
}

// Embed writes the image XObject, with its soft mask.
func (r *Raster) Embed(logger *slog.Logger, pdf *writer.PDF, interpolate bool, dpiRatio float64) (writer.Ref, error) {
	pm, data, maskData, err := r.encode(logger, dpiRatio)
	if err != nil {
		return writer.Ref{}, err
	}

	ref := pdf.Reserve()
	dict := writer.NewDict(
		"Type", writer.Name("XObject"),
		"Subtype", writer.Name("Image"),
		"Width", pm.width,
		"Height", pm.height,
		"ColorSpace", colorSpace(pm.components),
		"BitsPerComponent", 8,
		"Interpolate", interpolate,
	)
	if pm.jpeg != nil {
		if pm.invert {
			dict.Set("Decode", writer.Array{
				writer.Int(1), writer.Int(0), writer.Int(1), writer.Int(0),
				writer.Int(1), writer.Int(0), writer.Int(1), writer.Int(0),
			})
		}
		dict.Set("Filter", writer.Name("DCTDecode"))
	} else {
		dict.Set("Filter", writer.Name("FlateDecode"))
		parms := writer.NewDict("Predictor", 15, "Columns", pm.width)
		if pm.components > 1 {
			parms.Set("Colors", writer.Int(pm.components))
		}
		dict.Set("DecodeParms", parms)
	}

	if maskData != nil {
		mask := writer.NewDict(
			"Filter", writer.Name("FlateDecode"),
			"Type", writer.Name("XObject"),
			"Subtype", writer.Name("Image"),
			"DecodeParms", writer.NewDict("Predictor", 15, "Columns", pm.width),
			"Width", pm.width,
			"Height", pm.height,
			"ColorSpace", writer.Name("DeviceGray"),
			"BitsPerComponent", 8,
			"Interpolate", interpolate,
		)
		dict.Set("SMask", pdf.Add(rawStream(mask, maskData)))
	}
	if err := pdf.Set(ref, rawStream(dict, data)); err != nil {
		return writer.Ref{}, err
	}
	return ref, nil
}

// rawStream returns a stream whose data is already encoded as its Filter
// says, so the writer must not compress it again.
func rawStream(dict *writer.Dict, data []byte) *writer.Stream {
	off := false
	return &writer.Stream{Dict: dict, Data: data, Compress: &off}
}

// colorSpace returns the device color space for n components. Embedded
// profiles are not used: they only apply through @color-profile.
func colorSpace(n int) writer.Name {
	switch n {
	case 1:
		return "DeviceGray"
	case 4:
		return "DeviceCMYK"
	}
	return "DeviceRGB"
}

// reduced returns pm, the image's pixmap, scaled by ratio, or pm itself when
// it cannot be scaled.
func (r *Raster) reduced(logger *slog.Logger, pm pixmap, ratio float64) pixmap {
	width, height := pm.scaledSize(ratio)
	if width >= pm.width && height >= pm.height {
		return pm
	}

	src := pm
	if src.jpeg != nil {
		info, err := scanJPEG(src.jpeg)
		if err == nil {
			err = checkJPEGDecode(src.jpeg, info)
		}
		if err != nil {
			logging.Warnf(logger, "Cannot reduce the resolution of image %s: %s", r.id, err)
			return pm
		}
		img, _, err := image.Decode(bytes.NewReader(src.jpeg))
		if err != nil {
			logging.Warnf(logger, "Cannot reduce the resolution of image %s: %s", r.id, err)
			return pm
		}
		src = extract(img, false)
	}
	out := pixmap{width: width, height: height, components: src.components}
	if src.alpha != nil {
		out.samples, out.alpha = scaleWithAlpha(src, width, height)
	} else {
		out.samples = scalePlanes(src.samples, src.width, src.height, src.components, width, height)
	}
	if pm.jpeg != nil && out.components != 4 {
		encoded, err := encodeJPEG(out, defaultJPEGQuality)
		if err != nil {
			logging.Warnf(logger, "Cannot reduce the resolution of image %s: %s", r.id, err)
			return pm
		}
		out.jpeg, out.samples = encoded, nil
	}
	return out
}

func (pm pixmap) scaledSize(ratio float64) (width, height int) {
	return max(1, int(math.Round(float64(pm.width)*ratio))),
		max(1, int(math.Round(float64(pm.height)*ratio)))
}

// scalePlanes resamples interleaved samples one component at a time.
func scalePlanes(samples []byte, width, height, n, newWidth, newHeight int) []byte {
	out := make([]byte, newWidth*newHeight*n)
	for c := 0; c < n; c++ {
		src := image.NewGray(image.Rect(0, 0, width, height))
		for i := range src.Pix {
			src.Pix[i] = samples[i*n+c]
		}
		dst := image.NewGray(image.Rect(0, 0, newWidth, newHeight))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		for i, v := range dst.Pix {
			out[i*n+c] = v
		}
	}
	return out
}

// scaleWithAlpha resamples with premultiplied colors, so that transparent
// pixels do not bleed their color into the edges.
func scaleWithAlpha(pm pixmap, newWidth, newHeight int) (samples, alpha []byte) {
	src := image.NewNRGBA(image.Rect(0, 0, pm.width, pm.height))
	for i := 0; i < pm.width*pm.height; i++ {
		if pm.components == 1 {
			g := pm.samples[i]
			src.Pix[4*i], src.Pix[4*i+1], src.Pix[4*i+2] = g, g, g
		} else {
			copy(src.Pix[4*i:4*i+3], pm.samples[3*i:3*i+3])
		}
		src.Pix[4*i+3] = pm.alpha[i]
	}
	dst := image.NewNRGBA(image.Rect(0, 0, newWidth, newHeight))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	samples = make([]byte, 0, newWidth*newHeight*pm.components)
	alpha = make([]byte, 0, newWidth*newHeight)
	for i := 0; i < len(dst.Pix); i += 4 {
		if pm.components == 1 {
			samples = append(samples, dst.Pix[i])
		} else {
			samples = append(samples, dst.Pix[i:i+3]...)
		}
		alpha = append(alpha, dst.Pix[i+3])
	}
	return samples, alpha
}
