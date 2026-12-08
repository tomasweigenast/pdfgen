"""Build the caps test font testcaps.ttf.

Usage: python -I make_font.py outdir (needs fontTools)

The font has the glyphs P and p. Every OpenType caps feature (smcp, c2sc,
pcap, c2pc, unic and titl) swaps them for a box of a different size or
position, so each feature can be told apart in a rendered page. At a font size
of 10px one pixel is 100 font units and the baseline is 8px below the top of
the line box. The advances are 500 units, so "Pp" is 10px wide.
"""

import pathlib
import sys

from fontTools.feaLib.builder import addOpenTypeFeaturesFromString
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen

# A fixed date (2026-01-01, in seconds since 1904) keeps the output stable.
TIMESTAMP = 3850070400

# Glyph boxes as (left, bottom, right, top) in pixels at 10px.
BOXES = {
    'P': (1, 0, 4, 8),
    'p': (1, 0, 4, 4),
    'P.sc': (1, 0, 3, 2),
    'p.sc': (1, 0, 3, 3),
    'P.pc': (1, 0, 2, 1),
    'p.pc': (1, 0, 2, 3),
    'P.unic': (1, 0, 4, 6),
    'p.unic': (1, 0, 4, 5),
    'P.titl': (1, 2, 4, 8),
    'p.titl': (1, 1, 4, 3),
}
GLYPHS = ['.notdef', 'space'] + list(BOXES)

FEATURES = """
feature smcp { sub p by p.sc; } smcp;
feature c2sc { sub P by P.sc; } c2sc;
feature pcap { sub p by p.pc; } pcap;
feature c2pc { sub P by P.pc; } c2pc;
feature unic { sub P by P.unic; sub p by p.unic; } unic;
feature titl { sub P by P.titl; sub p by p.titl; } titl;
"""


def glyph(box):
    pen = TTGlyphPen(None)
    if box:
        left, bottom, right, top = (v * 100 for v in box)
        pen.moveTo((left, bottom))
        pen.lineTo((left, top))
        pen.lineTo((right, top))
        pen.lineTo((right, bottom))
        pen.closePath()
    return pen.glyph()


def main():
    out = pathlib.Path(sys.argv[1])
    out.mkdir(parents=True, exist_ok=True)
    fb = FontBuilder(1000, isTTF=True)
    fb.setupGlyphOrder(GLYPHS)
    fb.setupCharacterMap({0x20: 'space', 0x50: 'P', 0x70: 'p'})
    fb.setupGlyf({g: glyph(BOXES.get(g)) for g in GLYPHS})
    # The left side bearing must match the glyph's xMin or renderers shift it.
    fb.setupHorizontalMetrics({
        g: (250 if g == 'space' else 500, 100 * BOXES[g][0] if g in BOXES else 0) for g in GLYPHS})
    fb.setupHorizontalHeader(ascent=800, descent=-200)
    fb.setupNameTable({
        'familyName': 'TestCaps', 'styleName': 'Regular',
        'copyright': 'Copyright (c) 2026 Tomas Weigenast',
        'licenseDescription': 'MIT License',
    })
    fb.setupOS2(sTypoAscender=800, sTypoDescender=-200, usWinAscent=800, usWinDescent=200)
    fb.setupPost()
    fb.updateHead(created=TIMESTAMP, modified=TIMESTAMP)
    fb.font.recalcTimestamp = False
    addOpenTypeFeaturesFromString(fb.font, FEATURES)
    fb.save(str(out / 'testcaps.ttf'))


if __name__ == '__main__':
    main()
