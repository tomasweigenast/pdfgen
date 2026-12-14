package shape

// BatchShaper is a Shaper that can shape several runs in one call, which
// costs less than shaping them one by one.
type BatchShaper interface {
	Shaper
	// ShapeBatch sets out[i] to the glyphs Shape gives runs[i]. out must
	// be at least as long as runs. The glyphs of the runs may share one
	// backing array, each limited to its own length and capacity.
	ShapeBatch(runs []Run, out [][]Glyph)
}

// ShapeBatch sets out[i] to the glyphs s gives runs[i], in one batch when s
// is a BatchShaper and one run at a time otherwise.
func ShapeBatch(s Shaper, runs []Run, out [][]Glyph) {
	if b, ok := s.(BatchShaper); ok {
		b.ShapeBatch(runs, out)
		return
	}
	for i, r := range runs {
		out[i] = s.Shape(r)
	}
}

// CanBatch reports whether s can shape multiple runs in one backend call.
func CanBatch(s Shaper) bool {
	if cache, ok := s.(*Cache); ok {
		s = cache.shaper
	}
	_, ok := s.(BatchShaper)
	return ok
}
