package fonts

// Names of the font program writers, for tests that force one.
const (
	PathHarfBuzz = "harfbuzz"
	PathOwn      = "own"
	PathWhole    = "whole"
	PathOutlines = "outlines"
)

// ForcePaths makes the fonts added from now on write their program with the
// named writers only, in order.
func (r *Registry) ForcePaths(names ...string) {
	r.writers = nil
	for _, name := range names {
		for _, w := range allWriters {
			if w.name() == name {
				r.writers = append(r.writers, w)
			}
		}
	}
}

// Program returns the font program that Build embeds for f.
func (f *Font) Program(o BuildOptions) ([]byte, error) { return f.fontFile(o) }

// Order returns the glyph of each CID of a subset font.
func (f *Font) Order() []uint16 { return f.order }
