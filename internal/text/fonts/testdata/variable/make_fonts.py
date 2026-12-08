"""Build the variable test fonts var-ital.ttf and var-slnt.ttf.

Usage: python -I make_fonts.py outdir (needs fontTools)

Both fonts have a wght axis (400 to 700) and named instances Regular, Bold,
Italic and Bold Italic. var-ital.ttf has an ital axis (0 to 1) and
var-slnt.ttf a slnt axis (-12 to 0). Bold adds 60 units to the advances of
the letters, the italic or slanted masters take 80 or 40 units off, so each
axis shows in the advances.
"""

import pathlib
import sys
import tempfile

from fontTools.designspaceLib import (
    AxisDescriptor, DesignSpaceDocument, InstanceDescriptor, SourceDescriptor)
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.varLib import build

GLYPHS = ['.notdef', 'space', 'A', 'B', 'a', 'b']
CMAP = {0x20: 'space', 0x41: 'A', 0x42: 'B', 0x61: 'a', 0x62: 'b'}
# A fixed date (2026-01-01, in seconds since 1904) keeps the output stable.
TIMESTAMP = 3850070400
BASE = {'.notdef': 500, 'space': 250, 'A': 600, 'B': 640, 'a': 520, 'b': 540}


def box(width, skew, weight):
    pen = TTGlyphPen(None)
    if width <= 250:
        return pen.glyph()
    left, right, top = 50, width - 50, 700
    stem = 80 + weight
    for x0, x1 in ((left, left + stem), (right - stem, right)):
        pen.moveTo((x0, 0))
        pen.lineTo((x0 + round(top * skew), top))
        pen.lineTo((x1 + round(top * skew), top))
        pen.lineTo((x1, 0))
        pen.closePath()
    return pen.glyph()


def master(family, style, advance_delta, skew, weight, path):
    fb = FontBuilder(1000, isTTF=True)
    fb.setupGlyphOrder(GLYPHS)
    fb.setupCharacterMap(CMAP)
    advances = {g: w + (0 if g in ('.notdef', 'space') else advance_delta) for g, w in BASE.items()}
    fb.setupGlyf({g: box(advances[g], skew, weight) for g in GLYPHS})
    fb.setupHorizontalMetrics({g: (advances[g], 50) for g in GLYPHS})
    fb.setupHorizontalHeader(ascent=800, descent=-200)
    fb.setupNameTable({
        'familyName': family, 'styleName': style,
        'copyright': 'Copyright (c) 2026 Tomas Weigenast',
        'licenseDescription': 'MIT License',
    })
    fb.setupOS2(sTypoAscender=800, sTypoDescender=-200, usWinAscent=800, usWinDescent=200)
    fb.setupPost()
    fb.updateHead(created=TIMESTAMP, modified=TIMESTAMP)
    fb.font.recalcTimestamp = False
    fb.save(path)


def variable(out, filename, family, axis, slanted, deltas):
    """axis is (tag, name, min, default, max); slanted is the italic value."""
    tag, name, lo, default, hi = axis
    doc = DesignSpaceDocument()
    for t, n, a, d, b in (('wght', 'Weight', 400, 400, 700), axis):
        ax = AxisDescriptor()
        ax.tag, ax.name, ax.minimum, ax.default, ax.maximum = t, n, a, d, b
        doc.addAxis(ax)
    masters = [
        ('Regular', 400, default, 0, 0, 0),
        ('Bold', 700, default, deltas['wght'], 0, 40),
        ('Italic', 400, slanted, deltas[tag], 0.2, 0),
        ('Bold Italic', 700, slanted, deltas['wght'] + deltas[tag], 0.2, 40),
    ]
    tmp = pathlib.Path(tempfile.mkdtemp())
    for style, w, v, delta, skew, weight in masters:
        path = tmp / f'{family}-{style.replace(" ", "")}.ttf'
        master(family, style, delta, skew, weight, str(path))
        src = SourceDescriptor()
        src.path = str(path)
        src.location = {'Weight': w, name: v}
        doc.addSource(src)
        inst = InstanceDescriptor()
        inst.familyName, inst.styleName = family, style
        inst.location = {'Weight': w, name: v}
        doc.addInstance(inst)
    font, _, _ = build(doc)
    font.recalcTimestamp = False
    font['head'].created = font['head'].modified = TIMESTAMP
    font.save(str(out / filename))


def main():
    out = pathlib.Path(sys.argv[1])
    out.mkdir(parents=True, exist_ok=True)
    variable(out, 'var-ital.ttf', 'VarItal', ('ital', 'Italic', 0, 0, 1), 1, {'wght': 60, 'ital': -80})
    variable(out, 'var-slnt.ttf', 'VarSlnt', ('slnt', 'Slant', -12, 0, 0), -12, {'wght': 60, 'slnt': -40})


if __name__ == '__main__':
    main()
