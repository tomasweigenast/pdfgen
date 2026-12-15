package pdfgen

import (
	"maps"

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
	// names: (x1, y1, x2, y2). When several anchors of the document share
	// a name, only the first of them is a destination of the links.
	Anchors map[string][4]float64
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

// Sides holds a length for each side of a box.
type Sides struct{ Top, Right, Bottom, Left float64 }

// Bookmark is an entry of the outline found on a page.
type Bookmark struct {
	// Level is the depth of the entry, as the CSS bookmark-level property
	// sets it, starting from 1.
	Level int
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
	// Rect is the clickable area: (x1, y1, x2, y2), the corners of its
	// bounding box. These are the corners, not a position and a size.
	Rect [4]float64
}

// Form is a form of a page, with the controls of the form that the page
// shows.
type Form struct {
	Controls []FormControl
}

// FormControl is a form control: an input, select, textarea or button
// element.
type FormControl struct {
	// Element is the tag name of the control, such as "input".
	Element string
	// Type and Name are the values of its type and name attributes.
	Type, Name string
	// Rect is the bounding box of its content area: (x1, y1, x2, y2).
	Rect [4]float64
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
				Element: e.LocalName(), Type: e.Get("type"), Name: e.Get("name"), Rect: c.Rect,
			})
		}
		page.Forms = append(page.Forms, form)
	}
	page.Anchors = maps.Clone(p.Anchors)
	if page.Anchors == nil {
		page.Anchors = map[string][4]float64{}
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
	return Link{Kind: kind, Target: l.Target, Rect: l.Rect}
}
