package svg

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
	"github.com/tomasweigenast/pdfgen/internal/units"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func init() {
	images.RegisterSVGDecoder(func(data []byte, url string, env images.SVGEnv) (images.Image, error) {
		return NewImage(data, url, env)
	})
}

// Image is an SVG document used as an image.
type Image struct {
	svg     *SVG
	baseURL string
	// busy is set while a drawing writes to the tree of svg, and src is the
	// image that the tree was copied from, which is never drawn: a drawing
	// that finds the image busy (drawn by another goroutine, or by itself
	// through an image it references) draws a copy of src instead.
	busy atomic.Bool
	src  *Image
	// An image without src has no copy to draw. Its drawings are taken one
	// at a time with mu, and owner is the node counter of the drawing that
	// holds it, shared by the images that drawing nests, so that the image
	// drawn again through an image it references does not wait for itself.
	// Images reached from another one come bound from the image getter, so
	// no drawing holds mu while it waits for another image's.
	mu    sync.Mutex
	owner atomic.Pointer[int]
	// env is the environment of the copy, kept apart from svg, which a
	// drawing writes to.
	env Env
}

// NewImage parses an SVG document found at url as an image.
func NewImage(data []byte, url string, env Env) (*Image, error) {
	doc, err := Parse(data, url, env)
	if err != nil {
		return nil, err
	}
	return &Image{svg: doc, baseURL: url}, nil
}

// WithEnv returns the image drawn with the environment of another rendering:
// its fetcher and image getter for the images it references, its fonts and
// its logger. Drawing writes to the nodes of the document (text extents,
// marker vertices, cached boxes, rewritten masks and patterns), so the
// result owns a copy of the element tree and of everything derived from it:
// renderings that share a cached image draw their own copies concurrently
// without a lock. The copy is made from an image that is not being drawn,
// as the cached ones are not.
func (i *Image) WithEnv(env images.SVGEnv) images.Image {
	s := *i.svg
	s.env = env
	s.text, s.letters = nil, nil
	s.stream, s.textChunks, s.textStream = nil, nil, nil
	s.restores, s.rewrites, s.visited = nil, nil, nil
	root := i.svg.tree.el.clone(nil)
	s.tree = newNode(root, i.svg.tree.style)
	s.useCache = map[string]*Node{}
	s.initDefs()
	s.tree.cascade(s.tree)
	src := i.src
	if src == nil {
		src = i
	}
	return &Image{svg: &s, baseURL: i.baseURL, src: src, env: env}
}

// NewInlineLoader returns the function that makes the image of an svg
// element of an HTML document, for boxes.Builder.InlineSVG.
func NewInlineLoader(ctx context.Context, fetcher urls.Fetcher, getImage images.Getter, fontConfig *fonts.FontConfiguration, shaper shape.Shaper, logger *slog.Logger) func(el *html.Element) (images.Image, error) {
	env := Env{Context: ctx, Fetcher: fetcher, GetImage: getImage, FontConfig: fontConfig, Shaper: shaper, Logger: logger}
	return func(el *html.Element) (images.Image, error) {
		baseURL := ""
		if doc := el.Document(); doc != nil {
			baseURL = doc.BaseURL
		}
		img, err := NewImage([]byte(el.SVGMarkup()), baseURL, env)
		if err != nil {
			return nil, err
		}
		// The text is laid out when the image is drawn, with the fonts
		// registered so far, those of the image included.
		if fontConfig != nil {
			img.svg.env.FontConfig = fontConfig.Snapshot()
		}
		return img, nil
	}
}

// IntrinsicSize returns the width and height attributes of the document,
// and the ratio given by them or by the viewBox.
func (i *Image) IntrinsicSize(_, fontSize float64) (w, h, ratio units.MaybeFloat) {
	auto := units.MaybeFloat{Auto: true}
	defer func() {
		if r := recover(); r != nil {
			logging.Errorf(i.svg.env.Logger, "Failed to compute the size of SVG image %s", i.baseURL)
			logging.Debugf(i.svg.env.Logger, "Error while computing the size of SVG image: %v", r)
			w, h, ratio = auto, auto, auto
		}
	}()
	width, height := i.svg.intrinsicSize(fontSize)
	maybe := func(f *float64) units.MaybeFloat {
		if f == nil {
			return auto
		}
		return units.F(*f)
	}
	switch {
	case width == nil || height == nil:
		viewbox := i.svg.tree.Viewbox()
		if len(viewbox) > 0 {
			if len(viewbox) < 4 {
				fail("viewBox must have 4 values, not %d", len(viewbox))
			}
		}
		if len(viewbox) > 0 && viewbox[2] != 0 && viewbox[3] != 0 {
			r := viewbox[2] / viewbox[3]
			if width != nil && *width != 0 {
				v := *width / r
				height = &v
			} else if height != nil && *height != 0 {
				v := *height * r
				width = &v
			}
			return maybe(width), maybe(height), units.F(r)
		}
		return maybe(width), maybe(height), auto
	case *width != 0 && *height != 0:
		return units.F(*width), units.F(*height), units.F(*width / *height)
	default:
		return units.F(*width), units.F(*height), units.F(1)
	}
}

// Draw draws the document into a w×h box. A document that fails to draw is
// reported and left out.
func (i *Image) Draw(s *stream.Stream, w, h float64, _ string) {
	i.draw(s, w, h, new(int), 0)
}

// draw draws the document, counting the drawn nodes in visited, its root
// being nested depth nodes deep.
func (i *Image) draw(s *stream.Stream, w, h float64, visited *int, depth int) {
	if !s.NodesLeft() {
		// Reported once, when the budget of the document ran out.
		return
	}
	// What a failed drawing drew is taken back: it can be the groups of
	// hundreds of thousands of nodes.
	checkpoint := s.Checkpoint()
	defer func() {
		if r := recover(); r != nil {
			s.Rollback(checkpoint)
			logging.Errorf(s.Logger(), "Failed to render SVG image %s", i.baseURL)
			logging.Debugf(s.Logger(), "Error while rendering SVG image: %v", r)
		}
	}()
	if i.src == nil {
		if i.owner.Load() != visited {
			i.mu.Lock()
			defer i.mu.Unlock()
			i.owner.Store(visited)
			defer i.owner.Store(nil)
		}
		i.svg.draw(s, w, h, i.baseURL, visited, depth)
		return
	}
	if i.busy.CompareAndSwap(false, true) {
		defer i.busy.Store(false)
		i.svg.draw(s, w, h, i.baseURL, visited, depth)
		return
	}
	c := i.src.WithEnv(i.env).(*Image)
	c.svg.draw(s, w, h, i.baseURL, visited, depth)
}
