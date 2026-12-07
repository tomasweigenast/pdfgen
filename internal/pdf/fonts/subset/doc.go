// Package subset reduces an OpenType font to the glyphs a document uses and
// writes it back as a standalone sfnt, ready to be embedded in a PDF
// (ISO 32000-1 section 9.9, OpenType Font File).
//
// Glyphs are renumbered in the order they are given: glyph i of the result is
// glyph glyphs[i] of the source, so a PDF font that assigns CIDs in first-use
// order can use CIDToGIDMap /Identity. The output is deterministic: nothing
// in it depends on the wall clock.
//
// CFF charstrings are flattened: subroutine calls are replaced by the code
// they run, and the subset has no subroutines.
//
// Supported sources are TrueType outlines (glyf) and CFF, name-keyed or
// CID-keyed. The glyphs of a CID-keyed subset get their index as CID, so
// that a PDF CIDFontType0 font selects them like the glyphs of the other
// subsets.
//
// Variable fonts are instanced: [ParseInstance] and [FullInstance] take the
// coordinates of the instance on the variation axes and give a static font
// whose outlines, advances and metrics are those of the instance. CFF2
// outlines are converted to CID-keyed CFF. [Parse] reads a variable font at
// its default instance.
package subset
