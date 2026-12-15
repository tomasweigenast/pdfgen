package stream

import "github.com/tomasweigenast/pdfgen/internal/logging"

// MaxDrawnNodes is the number of nodes that the pages of a document draw
// together for vector images (SVG documents and color glyphs), box shadows
// and borders cut into dots or dashes. Each image or side already stops at
// its own limit, but nothing bounded how often they are drawn: a 1 kB SVG
// document that reaches its limit, shown a few hundred times by a few
// kilobytes of HTML, a color glyph repeated in a paragraph, or a blurred
// shadow given to every element made gigabytes of page content. A node
// costs about 200 bytes of content and of memory while the document is
// written; measured, a node of shadows, filters or masks holds 400 to 700
// bytes at the peak of the rendering, so the limit keeps these drawings
// under a gigabyte. Real documents draw a few thousand nodes per image.
const MaxDrawnNodes = 1 << 20

// drawBudget counts the nodes of vector images drawn on the streams of a
// document.
type drawBudget struct {
	nodes  int
	warned bool
	// warnedOnce holds the keys of the warnings given by WarnOnce.
	warnedOnce map[string]bool
	// fatal is the first error that stops the document, such as a failed
	// fetch of a fetcher that asks for them to stop the rendering.
	fatal error
}

func (s *Stream) drawBudget() *drawBudget {
	if s.res == nil {
		if s.budget == nil {
			s.budget = new(drawBudget)
		}
		return s.budget
	}
	return s.res.drawBudget()
}

func (r *Resources) drawBudget() *drawBudget {
	if r.budget == nil {
		r.budget = new(drawBudget)
	}
	return r.budget
}

// ChargeNodes counts n nodes of a vector image drawn on s against the
// budget of the document, shared by all its pages, forms and patterns, and
// reports whether the budget holds them. The first time it does not, a
// warning says that the rest of the vector images are left out.
func (s *Stream) ChargeNodes(n int) bool {
	n = max(n, 0)
	b := s.drawBudget()
	if b.nodes > MaxDrawnNodes-n {
		b.nodes = MaxDrawnNodes + 1
		if !b.warned {
			b.warned = true
			logging.Warnf(s.opts.Logger, "The document draws more than %d nodes of vector images, color glyphs, shadows, filters, masks and dotted or dashed borders: the following ones are left out or drawn solid", MaxDrawnNodes)
		}
		return false
	}
	b.nodes += n
	return true
}

// SetFatal records an error found while drawing, which an image cannot
// return because it is drawn on a stream, so that writing the document fails
// with it. Only the first one is kept.
func (s *Stream) SetFatal(err error) {
	if b := s.drawBudget(); b.fatal == nil {
		b.fatal = err
	}
}

// Fatal returns the error recorded by SetFatal on the streams of the
// document, or nil.
func (r *Resources) Fatal() error { return r.drawBudget().fatal }

// WarnOnce logs a warning the first time the document gives key, and
// nothing the next times: a feature drawn in a degraded way would otherwise
// repeat its warning for every box that uses it.
func (s *Stream) WarnOnce(key, format string, args ...any) {
	b := s.drawBudget()
	if b.warnedOnce[key] {
		return
	}
	if b.warnedOnce == nil {
		b.warnedOnce = make(map[string]bool)
	}
	b.warnedOnce[key] = true
	logging.Warnf(s.opts.Logger, format, args...)
}

// NoTransparency reports whether the standard of the document forbids
// transparency, so that effects that need it are left out.
func (s *Stream) NoTransparency() bool { return s.res != nil && s.res.NoTransparency }

// NodesLeft reports whether the budget of drawn nodes of the document is
// not exhausted yet, so that a vector image is worth preparing.
func (s *Stream) NodesLeft() bool { return s.drawBudget().nodes <= MaxDrawnNodes }

// DocumentBytesPerNode is the number of bytes of an SVG document that cost
// as much to parse as one node costs to draw. A color glyph is parsed again
// each time it is drawn, so its size is charged to the budget of drawn
// nodes too, even when its drawing is small.
const DocumentBytesPerNode = 64

// glyphDocument is the image of a color glyph, built once per document:
// an SVG document, or a PNG image of width by height pixels.
type glyphDocument struct {
	doc           []byte
	width, height int
	ok            bool
}

// glyphDocument returns the SVG document of the color glyph id, built by
// build the first time the document shows the glyph and charged to the
// budget of drawn nodes. Building a large glyph again for each occurrence
// would cost as much as drawing it. ok is false when the glyph has no
// image or the budget is exhausted.
func (s *Stream) glyphDocument(id string, build func() ([]byte, bool)) (doc []byte, ok bool) {
	var cache map[string]glyphDocument
	if s.res != nil {
		cache = s.res.glyphDocuments()
		if g, found := cache[id]; found {
			return g.doc, g.ok
		}
	}
	if !s.NodesLeft() {
		return nil, false
	}
	doc, ok = build()
	if ok && !s.ChargeNodes(len(doc)/DocumentBytesPerNode) {
		doc, ok = nil, false
	}
	if cache != nil {
		cache[id] = glyphDocument{doc: doc, ok: ok}
	}
	return doc, ok
}

// glyphPNG returns the PNG image of the color glyph id and its size in
// pixels, read by read the first time the document shows the glyph and
// charged to the budget of drawn nodes like a glyph document. Each
// occurrence of the glyph shares it: reading it again would copy it each
// time. ok is false when the glyph has no image or the budget is exhausted.
func (s *Stream) glyphPNG(id string, read func() ([]byte, int, int, bool)) (data []byte, width, height int, ok bool) {
	var cache map[string]glyphDocument
	key := "png:" + id
	if s.res != nil {
		cache = s.res.glyphDocuments()
		if g, found := cache[key]; found {
			return g.doc, g.width, g.height, g.ok
		}
	}
	if !s.NodesLeft() {
		return nil, 0, 0, false
	}
	data, width, height, ok = read()
	if ok && !s.ChargeNodes(len(data)/DocumentBytesPerNode) {
		data, ok = nil, false
	}
	if cache != nil {
		cache[key] = glyphDocument{doc: data, width: width, height: height, ok: ok}
	}
	return data, width, height, ok
}
