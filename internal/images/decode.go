package images

import (
	"bytes"
	"fmt"
	"image/color"
	"image/jpeg"
	"sync"
)

// maxDecodeBytes bounds the memory that decoding one image may take: the
// decoded pixels plus the 8-bit samples made from them, estimated from the
// dimensions and color model that the file declares, before anything is
// decoded. A file of a few kilobytes can declare a billion pixels that
// compress to nothing, so the dimensions alone tell nothing about the input
// size. Measured peaks of the Go heap, decoding and embedding an image at
// the limit, are 1.2 to 1.45 times the estimate (1.3 to 1.6 GB), whatever
// its format. The budget lets through 89 million pixels of 16-bit RGBA, 134
// million of 8-bit RGB or RGBA, 153 million of JPEG and 537 million of gray.
// Progressive JPEG also keeps 4 bytes per sample of coefficients, which
// lowers its limit to 45 million pixels in CMYK, 56 million in 4:4:4 color,
// 82 million in 4:2:0 and 179 million in gray.
// JPEG files embedded unchanged are not decoded and have no limit.
const maxDecodeBytes = 1 << 30

// decodedBytesPerPixel is the size of a pixel of the image that the Go
// decoders return for a color model, or 8 for an unknown model.
func decodedBytesPerPixel(model color.Model) int64 {
	// Checked first: a palette is a slice, which cannot be compared.
	if _, ok := model.(color.Palette); ok {
		return 1
	}
	switch model {
	case color.GrayModel, color.AlphaModel:
		return 1
	case color.Gray16Model, color.Alpha16Model:
		return 2
	case color.YCbCrModel:
		// 4:4:4 sampling, the largest.
		return 3
	case color.RGBAModel, color.NRGBAModel, color.CMYKModel, color.NYCbCrAModel:
		return 4
	}
	return 8
}

// samplesPerPixel is the number of 8-bit samples per pixel that extract
// keeps for a color model: gray stays gray, anything else may become RGB
// with an opacity plane, or is CMYK.
func samplesPerPixel(model color.Model) int64 {
	switch model {
	case color.GrayModel, color.Gray16Model:
		return 1
	}
	return 4
}

// checkDecodeCost reports an error when decoding a width×height image of a
// color model would take more than maxDecodeBytes.
func checkDecodeCost(width, height int, model color.Model) error {
	if width <= 0 || height <= 0 {
		return nil
	}
	perPixel := decodedBytesPerPixel(model) + samplesPerPixel(model)
	pixels := int64(width) * int64(height)
	if pixels > maxDecodeBytes/perPixel {
		return decodeCostError(width, height, pixels*perPixel)
	}
	return nil
}

func decodeCostError(width, height int, cost int64) error {
	return fmt.Errorf("image of %d×%d pixels would take about %d MiB to decode, more than the limit of %d MiB",
		width, height, cost>>20, maxDecodeBytes>>20)
}

// jpegDecodeCost estimates the bytes that decoding a JPEG takes: its pixels
// and samples, and the coefficients of a progressive one, which more than
// double the cost.
func jpegDecodeCost(info jpegInfo) int64 {
	model := jpegModel(info)
	perPixel := decodedBytesPerPixel(model) + samplesPerPixel(model)
	return int64(info.width)*int64(info.height)*perPixel + info.coefficientBytes()
}

// checkJPEGDecodeCost reports an error when decoding a JPEG would take more
// than maxDecodeBytes. Its dimensions are 16-bit, so the cost cannot
// overflow.
func checkJPEGDecodeCost(info jpegInfo) error {
	if cost := jpegDecodeCost(info); cost > maxDecodeBytes {
		return decodeCostError(info.width, info.height, cost)
	}
	return nil
}

// checkJPEGDecode reports an error when decoding data, a JPEG whose headers
// say info, would take more than maxDecodeBytes, or when the decoder reads
// another frame than info, whose cost then tells nothing.
func checkJPEGDecode(data []byte, info jpegInfo) error {
	if err := checkJPEGDecodeCost(info); err != nil {
		return err
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		// Decoding fails the same way, before allocating the image.
		return nil
	}
	if config.Width != info.width || config.Height != info.height || config.ColorModel != jpegModel(info) {
		return fmt.Errorf("the decoder reads a frame of %d×%d pixels, not %d×%d",
			config.Width, config.Height, info.width, info.height)
	}
	return nil
}

// jpegModel is the color model of a JPEG, as the Go decoder returns it.
func jpegModel(info jpegInfo) color.Model {
	switch {
	case info.components == 1:
		return color.GrayModel
	case info.components == 4:
		return color.CMYKModel
	case info.rgb:
		return color.RGBAModel
	}
	return color.YCbCrModel
}

// preparing is the memory budget of the images prepared at the same time:
// each one holds its samples decompressed and then filtered. An image
// larger than the whole budget is prepared alone.
var preparing = newBudget(maxDecodeBytes)

// budget is a number of bytes that goroutines take and give back, waiting
// until enough of them are free.
type budget struct {
	mu   sync.Mutex
	cond sync.Cond
	free int64
	// peak is the most that was ever taken at once.
	peak, size int64
}

func newBudget(size int64) *budget {
	b := &budget{free: size, size: size}
	b.cond.L = &b.mu
	return b
}

// acquire takes n bytes, or the whole budget when n is larger, waiting
// until they are free, and returns how many it took.
func (b *budget) acquire(n int64) int64 {
	n = min(n, b.size)
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.free < n {
		b.cond.Wait()
	}
	b.free -= n
	b.peak = max(b.peak, b.size-b.free)
	return n
}

// release gives back n bytes taken by acquire.
func (b *budget) release(n int64) {
	b.mu.Lock()
	b.free += n
	b.mu.Unlock()
	b.cond.Broadcast()
}
