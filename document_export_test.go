package pdfgen

import "github.com/tomasweigenast/pdfgen/internal/pdf/anchors"

// ResolvedAnchor is a destination that a page defines once the links of the
// whole document are resolved.
type ResolvedAnchor struct {
	Name string
	X, Y float64
}

// ResolvedPage is what the links of a page become once the links of the
// whole document are resolved.
type ResolvedPage struct {
	Links   []Link
	Anchors []ResolvedAnchor
}

// ResolvedLinks resolves the links of the pages of d, as the PDF file does
// when it is written: links to missing anchors are dropped with an error and
// the first anchor of a name is its destination.
func ResolvedLinks(d *Document) []ResolvedPage {
	data := make([]*anchors.Data, len(d.doc.Pages))
	for i, p := range d.doc.Pages {
		data[i] = &p.Data
	}
	var out []ResolvedPage
	for _, r := range anchors.ResolveLinks(nil, data) {
		var page ResolvedPage
		for _, l := range r.Links {
			page.Links = append(page.Links, linkOf(l))
		}
		for _, a := range r.Destinations {
			page.Anchors = append(page.Anchors, ResolvedAnchor{a.Name, a.X, a.Y})
		}
		out = append(out, page)
	}
	return out
}
