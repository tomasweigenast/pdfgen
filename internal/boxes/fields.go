package boxes

import (
	"fmt"

	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/units"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Radius is the horizontal and vertical radius of a rounded corner, in CSS
// pixels.
type Radius struct{ X, Y float64 }

// Radii are the radii of the four corners of a box.
type Radii struct{ TopLeft, TopRight, BottomRight, BottomLeft Radius }

// Rect is a rectangle in CSS pixels.
type Rect struct{ X, Y, Width, Height float64 }

// Sides holds one value for each side of a box.
type Sides struct{ Top, Right, Bottom, Left float64 }

// DecorationSides is the set of sides whose margin, padding and border were
// removed when the box was split (CSS Fragmentation 3 §5.4).
type DecorationSides uint8

// The sides of a box.
const (
	SideTop DecorationSides = 1 << iota
	SideRight
	SideBottom
	SideLeft
)

// Has reports whether s contains every side of o.
func (s DecorationSides) Has(o DecorationSides) bool { return s&o == o }

// StringSetItem is a string assigned by string-set: its name and its text.
type StringSetItem struct {
	Name, Text string
}

// BoxFields holds what every box has: the element and style it comes from,
// the used values that layout sets, and the flags that building and layout
// attach to boxes. The geometry methods are defined on it.
//
// Fields documented as used values are meaningless until layout resolves
// them. Lengths that can be auto during layout are [units.MaybeFloat].
type BoxFields struct {
	// ElementTag is the tag of the element, followed by the pseudo-element
	// for generated boxes, such as "p::before". It is empty for boxes that
	// have no element.
	ElementTag string
	Element    *html.Element
	Style      *computed.Style

	// rare holds the fields that few boxes set, nil until one is: most of
	// the boxes of a document have none of them, and boxes are many.
	rare *rareFields

	// budget is the budget of the tree the box was built in, kept by its
	// copies, so that the anonymous boxes that layout creates for each
	// page share it.
	budget *treeBudget

	// Index is the position of the box among its siblings when it was
	// taken from the tree, which resume points refer to.
	Index int

	// Used values.
	PositionX, PositionY float64
	Width, Height        units.MaybeFloat
	MinWidth, MaxWidth   units.MaybeFloat
	MinHeight, MaxHeight units.MaybeFloat

	// Offsets of positioned boxes.
	Top, Right, Bottom, Left units.MaybeFloat

	MarginTop, MarginRight, MarginBottom, MarginLeft     units.MaybeFloat
	PaddingTop, PaddingRight, PaddingBottom, PaddingLeft float64
	BorderTopWidth, BorderRightWidth                     float64
	BorderBottomWidth, BorderLeftWidth                   float64

	// radii are the used radii of the corners, nil when they are all
	// zero, as they mostly are. They are never changed in place, so copies
	// of the box share them.
	radii *Radii

	// Baseline is the distance from the top of the margin box to the
	// baseline, nil when the box has none.
	Baseline *float64
	// Background is the resolved background of the box, set by layout and
	// read by drawing; nil when there is nothing to paint.
	Background *Background

	// Keep the one-byte fields together to avoid padding between larger fields.
	kind Kind

	// Flags that building and layout set on instances.
	IsTableWrapper   bool
	IsFlexItem       bool
	IsGridItem       bool
	IsForRootElement bool
	IsColumn         bool
	IsLeader         bool
	IsOutsideMarker  bool
	// NotFloated makes IsFloated report false, for children of flex
	// containers, which ignore float.
	NotFloated bool
	// ForceFragmentation is set on boxes that must be split even when they
	// would fit.
	ForceFragmentation bool

	// Collapsible spaces removed at the start and end of the text of the
	// box, kept as wrap opportunities.
	LeadingCollapsibleSpace  bool
	TrailingCollapsibleSpace bool

	// RemoveDecorationSides are the sides whose decoration was removed by
	// RemoveDecoration.
	RemoveDecorationSides DecorationSides

	// CollapsedBordersResolved distinguishes resolved zero widths from borders
	// whose used widths still need to be read from the style.
	CollapsedBordersResolved bool

	// CounterValues are the counters in effect at the box, kept for
	// target-counter() and for content built during pagination.
	CounterValues targets.CounterValues
	// Link is the destination of the link the box is, or is inside of.
	Link *urls.Link
}

// rareFields are the fields of a box that few boxes set. Copies of a box
// get their own copy, as they would of fields of the box itself.
type rareFields struct {
	// clearance is the space added above a block to clear floats, nil when
	// there is none.
	clearance                        *float64
	firstLetterStyle, firstLineStyle *computed.Style
	// borderImage and maskBorderImage are the images of border-image-source
	// and mask-border-source.
	borderImage, maskBorderImage images.Image
	transformationMatrix         *matrix.Matrix
	// viewportOverflow is the overflow of the root or body element, which
	// propagates to the viewport: the values of both axes separated by a
	// space. It is set on the root box; see ViewportOverflowAxes.
	viewportOverflow string

	// Generated content and GCPM data.
	bookmarkLabel string
	stringSet     []StringSetItem
	// footnote is the footnote box a footnote call points to.
	footnote Box
	// note, noteCall and noteCallback link a note() box with its call and
	// callback boxes.
	note, noteCall, noteCallback Box
	// missingLinkBox ties the boxes made from a box whose content has
	// counters known only during pagination to the original box.
	missingLinkBox Box
}

// setRare sets a rare field with set, unless the box has none and the value
// is the zero value, zero.
func (b *BoxFields) setRare(zero bool, set func(*rareFields)) {
	if b.rare == nil {
		if zero {
			return
		}
		b.rare = &rareFields{}
	}
	set(b.rare)
}

// copyRare gives a copy of a box its own rare fields.
func (b *BoxFields) copyRare() {
	if b.rare != nil {
		rare := *b.rare
		b.rare = &rare
	}
}

// Radii are the used radii of the corners of the border box.
func (b *BoxFields) Radii() Radii {
	if b.radii == nil {
		return Radii{}
	}
	return *b.radii
}

// SetRadii sets the radii returned by Radii.
func (b *BoxFields) SetRadii(r Radii) {
	if r == (Radii{}) {
		b.radii = nil
		return
	}
	b.radii = &r
}

// Clearance is the space added above a block to clear floats, nil when
// there is none.
func (b *BoxFields) Clearance() *float64 {
	if b.rare == nil {
		return nil
	}
	return b.rare.clearance
}

// SetClearance sets the value returned by Clearance.
func (b *BoxFields) SetClearance(c *float64) {
	b.setRare(c == nil, func(r *rareFields) { r.clearance = c })
}

// FirstLetterStyle is the style of the ::first-letter of the box, or nil.
func (b *BoxFields) FirstLetterStyle() *computed.Style {
	if b.rare == nil {
		return nil
	}
	return b.rare.firstLetterStyle
}

// SetFirstLetterStyle sets the style returned by FirstLetterStyle.
func (b *BoxFields) SetFirstLetterStyle(s *computed.Style) {
	b.setRare(s == nil, func(r *rareFields) { r.firstLetterStyle = s })
}

// FirstLineStyle is the style of the ::first-line of the box, or nil.
func (b *BoxFields) FirstLineStyle() *computed.Style {
	if b.rare == nil {
		return nil
	}
	return b.rare.firstLineStyle
}

// SetFirstLineStyle sets the style returned by FirstLineStyle.
func (b *BoxFields) SetFirstLineStyle(s *computed.Style) {
	b.setRare(s == nil, func(r *rareFields) { r.firstLineStyle = s })
}

// BorderImage is the image of border-image-source, or nil.
func (b *BoxFields) BorderImage() images.Image {
	if b.rare == nil {
		return nil
	}
	return b.rare.borderImage
}

// SetBorderImage sets the image returned by BorderImage.
func (b *BoxFields) SetBorderImage(img images.Image) {
	b.setRare(img == nil, func(r *rareFields) { r.borderImage = img })
}

// MaskBorderImage is the image of mask-border-source, or nil.
func (b *BoxFields) MaskBorderImage() images.Image {
	if b.rare == nil {
		return nil
	}
	return b.rare.maskBorderImage
}

// SetMaskBorderImage sets the image returned by MaskBorderImage.
func (b *BoxFields) SetMaskBorderImage(img images.Image) {
	b.setRare(img == nil, func(r *rareFields) { r.maskBorderImage = img })
}

// TransformationMatrix is the transform of the box, or nil.
func (b *BoxFields) TransformationMatrix() *matrix.Matrix {
	if b.rare == nil {
		return nil
	}
	return b.rare.transformationMatrix
}

// SetTransformationMatrix sets the matrix returned by TransformationMatrix.
func (b *BoxFields) SetTransformationMatrix(m *matrix.Matrix) {
	b.setRare(m == nil, func(r *rareFields) { r.transformationMatrix = m })
}

// ViewportOverflow is the overflow of the root or body element, which
// propagates to the viewport: the values of both axes separated by a space.
// It is set on the root box; see ViewportOverflowAxes.
func (b *BoxFields) ViewportOverflow() string {
	if b.rare == nil {
		return ""
	}
	return b.rare.viewportOverflow
}

// SetViewportOverflow sets the value returned by ViewportOverflow.
func (b *BoxFields) SetViewportOverflow(v string) {
	b.setRare(v == "", func(r *rareFields) { r.viewportOverflow = v })
}

// BookmarkLabel is the bookmark-label of the box, empty when it has none.
func (b *BoxFields) BookmarkLabel() string {
	if b.rare == nil {
		return ""
	}
	return b.rare.bookmarkLabel
}

// SetBookmarkLabel sets the label returned by BookmarkLabel.
func (b *BoxFields) SetBookmarkLabel(label string) {
	b.setRare(label == "", func(r *rareFields) { r.bookmarkLabel = label })
}

// StringSet are the named strings that the box sets.
func (b *BoxFields) StringSet() []StringSetItem {
	if b.rare == nil {
		return nil
	}
	return b.rare.stringSet
}

// SetStringSet sets the strings returned by StringSet.
func (b *BoxFields) SetStringSet(items []StringSetItem) {
	b.setRare(items == nil, func(r *rareFields) { r.stringSet = items })
}

// Footnote is the footnote box a footnote call points to, or nil.
func (b *BoxFields) Footnote() Box {
	if b.rare == nil {
		return nil
	}
	return b.rare.footnote
}

// SetFootnote sets the box returned by Footnote.
func (b *BoxFields) SetFootnote(box Box) {
	b.setRare(box == nil, func(r *rareFields) { r.footnote = box })
}

// Note is the note() box that a call points to, or nil.
func (b *BoxFields) Note() Box {
	if b.rare == nil {
		return nil
	}
	return b.rare.note
}

// SetNote sets the box returned by Note.
func (b *BoxFields) SetNote(box Box) {
	b.setRare(box == nil, func(r *rareFields) { r.note = box })
}

// NoteCall is the call of a note() box, or nil.
func (b *BoxFields) NoteCall() Box {
	if b.rare == nil {
		return nil
	}
	return b.rare.noteCall
}

// SetNoteCall sets the box returned by NoteCall.
func (b *BoxFields) SetNoteCall(box Box) {
	b.setRare(box == nil, func(r *rareFields) { r.noteCall = box })
}

// NoteCallback is the callback box of a note() box, or nil.
func (b *BoxFields) NoteCallback() Box {
	if b.rare == nil {
		return nil
	}
	return b.rare.noteCallback
}

// SetNoteCallback sets the box returned by NoteCallback.
func (b *BoxFields) SetNoteCallback(box Box) {
	b.setRare(box == nil, func(r *rareFields) { r.noteCallback = box })
}

// MissingLinkBox is the original box that the boxes made from a box whose
// content has counters known only during pagination are tied to, or nil.
func (b *BoxFields) MissingLinkBox() Box {
	if b.rare == nil {
		return nil
	}
	return b.rare.missingLinkBox
}

// Base returns the fields of the box.
func (b *BoxFields) Base() *BoxFields { return b }

// Kind returns the concrete type of the box.
func (b *BoxFields) Kind() Kind { return b.kind }

// String describes the box for debugging, as <Block div>.
func (b *BoxFields) String() string {
	return fmt.Sprintf("<%s %s>", b.kind, b.ElementTag)
}

// Attr returns an attribute of the element of the box, for attr() links.
func (b *BoxFields) Attr(name string) (string, bool) {
	if b.Element == nil {
		return "", false
	}
	return b.Element.Lookup(name)
}

// BaseURL returns the base URL of the style of the box.
func (b *BoxFields) BaseURL() string { return b.Style.BaseURL() }

// CachedCounterValues returns the counters in effect at the box, or nil.
func (b *BoxFields) CachedCounterValues() targets.CounterValues { return b.CounterValues }

// SetCachedCounterValues sets the counters in effect at the box.
func (b *BoxFields) SetCachedCounterValues(v targets.CounterValues) { b.CounterValues = v }

// MissingLink returns the box that the boxes made from this one point to,
// or nil. It is an interface so that it satisfies targets.Linked.
func (b *BoxFields) MissingLink() any {
	if link := b.MissingLinkBox(); link != nil {
		return link
	}
	return nil
}

// SetMissingLink sets the box returned by MissingLink. Values that are not
// boxes clear it.
func (b *BoxFields) SetMissingLink(v any) {
	box, _ := v.(Box)
	b.setRare(box == nil, func(r *rareFields) { r.missingLinkBox = box })
}

var (
	_ targets.Source = (*BoxFields)(nil)
	_ targets.Target = (*BoxFields)(nil)
	_ targets.Linked = (*BoxFields)(nil)
)
