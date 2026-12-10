package stream

import (
	"log/slog"
	"runtime"
	"strconv"
	"sync"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// Image is a raster image that can be stored as an image XObject
// (ISO 32000-1 §8.9.5).
type Image interface {
	// ID identifies the image across pages and streams: two images with
	// the same ID are the same XObject.
	ID() string
	// Embed adds the image, with any soft mask or color profile it needs,
	// to pdf and returns the reference of the image XObject. dpiRatio, in
	// (0, 1], is the largest reduction any use of the image asks for.
	Embed(logger *slog.Logger, pdf *writer.PDF, interpolate bool, dpiRatio float64) (writer.Ref, error)
}

// Preparer is an Image that can do the costly part of Embed in advance.
// Prepare is called for different images at the same time, and must leave
// what Embed writes unchanged.
type Preparer interface {
	Prepare(logger *slog.Logger, dpiRatio float64) error
}

// imageUse is an image XObject that has been drawn but not written yet.
type imageUse struct {
	image       Image
	interpolate bool
	dpiRatio    float64
}

// imageRegistry holds the images drawn through a set of resources, so that
// each one is embedded once however many pages and patterns use it.
type imageRegistry struct {
	uses map[string]*imageUse
	// log receives the warnings about the images; nil means
	// logging.Logger.
	log *slog.Logger
}

// pendingImage stands in an XObject dictionary for an image that
// [Resources.Embed] writes.
type pendingImage struct{ name string }

func (r *Resources) imageRegistry() *imageRegistry {
	if r.images == nil {
		r.images = &imageRegistry{uses: make(map[string]*imageUse), log: r.Logger}
	}
	return r.images
}

// AddImage registers img as an XObject and returns its resource name. The
// name is derived from the image ID and interpolation, so repeated calls and
// other streams of the same resources reuse one object. dpiRatio is the
// reduction this use allows; the largest one wins. Resources with
// NoInterpolation never interpolate.
func (s *Stream) AddImage(img Image, interpolate bool, dpiRatio float64) string {
	interpolate = interpolate && !s.res.NoInterpolation
	flag := 0
	if interpolate {
		flag = 1
	}
	name := "i" + img.ID() + strconv.Itoa(flag)
	s.res.xObject.set(name, pendingImage{name})

	reg := s.res.imageRegistry()
	if use, ok := reg.uses[name]; ok {
		use.dpiRatio = max(use.dpiRatio, dpiRatio)
		return name
	}
	reg.uses[name] = &imageUse{image: img, interpolate: interpolate, dpiRatio: dpiRatio}
	return name
}

// maxPreparing bounds the images prepared at the same time. Each one holds
// its pixels, their filtered copy and compression buffers in memory, even
// when the image bytes are otherwise kept on disk; a few goroutines get
// most of the gain.
const maxPreparing = 4

// prepare prepares the images of the registry that can be, in parallel,
// at most maxPreparing at a time and one per processor. The errors are left
// for Embed.
func (reg *imageRegistry) prepare() {
	type job struct {
		image    Preparer
		dpiRatio float64
	}
	seen := make(map[job]bool)
	limit := make(chan struct{}, min(runtime.GOMAXPROCS(0), maxPreparing))
	var wg sync.WaitGroup
	for _, use := range reg.uses {
		p, ok := use.image.(Preparer)
		if !ok || seen[job{p, use.dpiRatio}] {
			continue
		}
		seen[job{p, use.dpiRatio}] = true
		wg.Add(1)
		limit <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-limit }()
			// A panic would end the program from this goroutine. The image
			// is left unprepared, and Embed, which encodes it again on the
			// goroutine writing the file, meets the failure there.
			defer func() { _ = recover() }()
			_ = p.Prepare(reg.log, use.dpiRatio)
		}()
	}
	wg.Wait()
}

func (e *embedder) image(p pendingImage, r *Resources) writer.Object {
	if ref, ok := e.images[p.name]; ok {
		return ref
	}
	reg := r.imageRegistry()
	use, ok := reg.uses[p.name]
	if !ok {
		return writer.Null{}
	}
	ref, err := use.image.Embed(reg.log, e.pdf, use.interpolate, use.dpiRatio)
	if err != nil {
		e.err = err
		return writer.Null{}
	}
	e.images[p.name] = ref
	return ref
}
