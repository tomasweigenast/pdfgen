package fonts

import (
	"log/slog"

	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Registry holds the fonts of a document, in the order they were first used,
// and writes them out when the document is assembled.
type Registry struct {
	full  bool
	fonts []*Font
	byID  map[string]*Font
	// whole holds the IDs of the faces that form fields use.
	whole map[string]bool
	// writers are given to the fonts added; nil means defaultWriters.
	writers []programWriter
	// Logger receives the warnings about the fonts; nil means
	// logging.Logger.
	Logger *slog.Logger
}

// NewRegistry returns an empty registry. With full set, fonts are embedded
// whole and their CIDs are glyph indices, which makes every glyph of the
// font available to later editing and form filling.
func NewRegistry(full bool) *Registry {
	return &Registry{full: full, byID: map[string]*Font{}}
}

// Add returns the font that embeds face, creating it on first use. Faces with
// the same ID share one font.
func (r *Registry) Add(face *textfonts.Face) *Font {
	if f, ok := r.byID[face.ID]; ok {
		return f
	}
	f := newFont(face, r.full || r.whole[face.ID], r.Logger)
	f.forms = r.whole[face.ID]
	f.writers = r.writers
	r.byID[face.ID] = f
	r.fonts = append(r.fonts, f)
	return f
}

// Fonts returns the fonts in the order they were added.
func (r *Registry) Fonts() []*Font { return r.fonts }

// AddForForms marks face as used by form fields, which can show any of its
// glyphs: its font is embedded whole, with the advance and the text of every
// glyph. As the codes of a font cannot change once glyphs are shown, the face
// must be marked before its font is first added.
func (r *Registry) AddForForms(face *textfonts.Face) {
	if r.whole == nil {
		r.whole = map[string]bool{}
	}
	r.whole[face.ID] = true
}
