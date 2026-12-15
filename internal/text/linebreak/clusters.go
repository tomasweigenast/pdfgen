package linebreak

import (
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/gotext/segmenter"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Span is the horizontal extent of a piece of the text of a line: a glyph
// cluster, or a grapheme cluster, depending on the method that returns it.
type Span struct {
	// Start and End are the byte range of the span in the text of the
	// layout.
	Start, End int
	// X is the distance in px from the start of the line to the left edge
	// of the span, and Width its advance in px.
	X, Width float64
	// rtl tells that the glyphs of the span are set from right to left.
	rtl bool
}

// GraphemeSpans returns the extended grapheme clusters (UAX #29) of the
// line that are drawn, in logical order. A cluster of glyphs that stands for
// several graphemes, such as a ligature, gives them equal shares of its
// width; several clusters of glyphs for one grapheme, such as a base
// character and the mark placed on it, give the extent of them all. Runs
// standing for an inserted ellipsis, and glyphs that are not drawn such as
// tabs, have no span. Letter-spacing and word-spacing count in the width, as
// they do in the advances of the glyphs.
func (l *Line) GraphemeSpans() []Span {
	var clusters []Span
	x := 0
	for _, run := range l.Runs {
		clusters = run.appendClusterSpans(clusters, x)
		x += run.Width()
	}
	if len(clusters) == 0 {
		return nil
	}
	slices.SortFunc(clusters, func(a, b Span) int { return a.Start - b.Start })

	// Grapheme boundaries, as byte offsets in the text of the layout.
	text := l.layout.Text
	end := min(l.Start+l.Length, len(text))
	base := min(l.Start, end)
	runes := []rune(text[base:end])
	var seg segmenter.Segmenter
	seg.Init(runes)
	var bounds []int
	offset := base
	for it := seg.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		bounds = append(bounds, offset)
		offset += g.LengthInBytes
	}
	bounds = append(bounds, offset)
	graphemes := len(bounds) - 1
	if graphemes == 0 {
		return nil
	}
	// grapheme returns the index of the grapheme that holds byte offset b.
	grapheme := func(b int) int {
		i, found := slices.BinarySearch(bounds, b)
		if !found {
			i--
		}
		return min(max(i, 0), graphemes-1)
	}

	type extent struct {
		left, right float64
		set         bool
	}
	extents := make([]extent, graphemes)
	grow := func(g int, left, right float64) {
		e := &extents[g]
		if !e.set {
			*e = extent{left, right, true}
			return
		}
		e.left, e.right = min(e.left, left), max(e.right, right)
	}
	for _, c := range clusters {
		first, last := grapheme(c.Start), grapheme(max(c.End-1, c.Start))
		if first == last {
			grow(first, c.X, c.X+c.Width)
			continue
		}
		// A ligature: the graphemes share the width in the order of the
		// text, which runs against the glyphs of a right-to-left run.
		n := float64(last - first + 1)
		for g := first; g <= last; g++ {
			i := float64(g - first)
			if c.rtl {
				i = float64(last - g)
			}
			grow(g, c.X+c.Width*i/n, c.X+c.Width*(i+1)/n)
		}
	}

	spans := make([]Span, 0, graphemes)
	for g, e := range extents {
		if e.set {
			spans = append(spans, Span{Start: bounds[g], End: bounds[g+1], X: e.left, Width: e.right - e.left})
		}
	}
	return spans
}

// appendClusterSpans adds the clusters of the run, which starts x 1/1024 px
// from the start of the line.
func (r *Run) appendClusterSpans(spans []Span, x int) []Span {
	if r.Ellipsis != "" || len(r.Glyphs) == 0 {
		return spans
	}
	// The cluster of a glyph is relative to the start of the run. A cluster
	// ends where the next greater one starts, whatever the direction.
	starts := make([]int, 0, len(r.Glyphs)+1)
	for _, g := range r.Glyphs {
		starts = append(starts, int(g.Cluster))
	}
	starts = append(starts, r.End-r.Start)
	slices.Sort(starts)
	starts = slices.Compact(starts)
	next := func(c int) int {
		i, _ := slices.BinarySearch(starts, c)
		if i+1 < len(starts) {
			return starts[i+1]
		}
		return c
	}

	for i := 0; i < len(r.Glyphs); {
		cluster := int(r.Glyphs[i].Cluster)
		start := x
		empty := true
		for ; i < len(r.Glyphs) && int(r.Glyphs[i].Cluster) == cluster; i++ {
			g := r.Glyphs[i]
			empty = empty && g.Empty
			x += int(g.XAdvance)
		}
		if empty {
			continue
		}
		spans = append(spans, Span{
			Start: r.Start + cluster,
			End:   r.Start + next(cluster),
			X:     fonts.FromUnits(int32(start)),
			Width: fonts.FromUnits(int32(x - start)),
			rtl:   r.RTL(),
		})
	}
	return spans
}

// Derive returns a layout of text in style that shares the fonts and the
// shaper of l and does not wrap.
func (l *Layout) Derive(text string, style *Style) *Layout {
	return NewLayout(l.ctx, text, style, nil, 0)
}
