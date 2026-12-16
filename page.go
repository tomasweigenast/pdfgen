package pdfgen

import (
	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Page is a page of a Document. Positions and sizes are in CSS pixels, with
// the origin at the top-left corner of the page.
type Page struct {
	// Width and Height are the size of the page in CSS pixels, including
	// its margins, with the zoom of the PDF file not applied.
	Width, Height float64
	// Bleed holds the widths of the bleed area around the page.
	Bleed Sides
	// Bookmarks are the entries of the outline that are on the page, in
	// document order.
	Bookmarks []Bookmark
	// Links are the hyperlinks of the page.
	Links []Link
	// Anchors maps each anchor name defined on the page to the box it
	// names. When several anchors of the document share a name, only the
	// first of them is a destination of the links.
	Anchors map[string]Rect
	// Forms are the form controls of the page, grouped by form. The first
	// entry holds the controls outside any form; the others are the forms
	// of the page in document order, with or without controls. Controls
	// are found only with the appearance property set to auto, which
	// PDFForms does for all of them.
	Forms []Form

	// page is the page that is drawn, which Copy and WritePDF use. It is nil
	// for a Page that does not come from a Document.
	page *pdf.Page
}

// Rect is a rectangle given by two opposite corners: (X1, Y1), the
// top-left one, and (X2, Y2), the bottom-right one, in CSS pixels from the
// top-left corner of the page. It holds corners, not a position and a size.
type Rect struct {
	// X1 and Y1 are the coordinates of the top-left corner.
	X1, Y1 float64
	// X2 and Y2 are the coordinates of the bottom-right corner.
	X2, Y2 float64
}

// rectOf converts the corners of an internal rectangle.
func rectOf(r [4]float64) Rect { return Rect{r[0], r[1], r[2], r[3]} }

// Sides holds a length for each side of a box.
type Sides struct {
	// Top, Right, Bottom and Left are the lengths of the sides, in CSS
	// pixels.
	Top, Right, Bottom, Left float64
}

// Bookmark is an entry of the outline found on a page.
type Bookmark struct {
	// Level is the depth of the entry, as the CSS bookmark-level property
	// sets it, starting from 1.
	Level int
	// Label is the text of the entry.
	Label string
	// X and Y are the position of the entry on the page.
	X, Y float64
	// State says how the entry is shown when the document opens.
	State BookmarkState
}

// Link is a hyperlink of a page.
type Link struct {
	// Kind is LinkExternal, LinkInternal or LinkAttachment.
	Kind LinkKind
	// Target is an absolute URL for an external link (or the reference as
	// written if the document has no base URL), the name of an anchor for
	// an internal link, and the URL of the file for an attachment. The
	// anchor of an internal link may be on another page, or missing: such
	// a link is left out of the PDF file.
	Target string
	// Rect is the clickable area, the bounding box of the link.
	Rect Rect
}

// Form is a form of a page, with the controls of the form that the page
// shows.
type Form struct {
	// Controls are the controls of the form on the page, in document
	// order.
	Controls []FormControl
}

// FormControl is a form control: an input, select, textarea or button
// element.
type FormControl struct {
	// Element is the tag name of the control, such as "input".
	Element string
	// Type and Name are the values of its type and name attributes.
	Type, Name string
	// Rect is the bounding box of its content area.
	Rect Rect
}

func newPage(p *pdf.Page) *Page {
	page := &Page{
		Width:  p.Width,
		Height: p.Height,
		Bleed:  Sides(p.Bleed),
		page:   p,
	}
	for _, b := range p.Bookmarks {
		page.Bookmarks = append(page.Bookmarks, Bookmark{
			Level: b.Level, Label: b.Label, X: b.X, Y: b.Y, State: BookmarkState(b.State),
		})
	}
	for _, l := range p.Links {
		page.Links = append(page.Links, linkOf(l))
	}
	for _, f := range p.Forms {
		form := Form{}
		for _, c := range f.Controls {
			e := c.Box.Base().Element
			form.Controls = append(form.Controls, FormControl{
				Element: e.LocalName(), Type: e.Get("type"), Name: e.Get("name"), Rect: rectOf(c.Rect),
			})
		}
		page.Forms = append(page.Forms, form)
	}
	page.Anchors = make(map[string]Rect, len(p.Anchors))
	for name, r := range p.Anchors {
		page.Anchors[name] = rectOf(r)
	}
	return page
}

func linkOf(l anchors.Link) Link {
	kind := LinkExternal
	switch {
	case l.Kind == urls.LinkInternal:
		kind = LinkInternal
	case l.Attachment:
		kind = LinkAttachment
	}
	return Link{Kind: kind, Target: l.Target, Rect: rectOf(l.Rect)}
}
