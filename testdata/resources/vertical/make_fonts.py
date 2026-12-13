"""Build the vertical text test fonts.

Usage: python -I make_fonts.py outdir (needs fontTools)

Every font has 1000 units per em, an ascender of 880 and a descender of -120,
and draws its glyphs as boxes, so that a rendered page tells upright glyphs
from rotated ones and horizontal forms from vertical ones:

- verttt.ttf: TrueType outlines, vhea and vmtx, and a vert feature only.
- vertcff.otf: CFF outlines, vhea, vmtx and VORG, and the vert and vrt2
  features. vrt2 has rotated forms of A, B and space, not of C.
- novert.ttf: TrueType outlines without vertical metrics or features.
- vorgtt.ttf: verttt.ttf with a VORG table, which only applies to CFF
  outlines and must be ignored.
"""

import pathlib
import sys

from fontTools.feaLib.builder import addOpenTypeFeaturesFromString
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.t2CharStringPen import T2CharStringPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import newTable

# A fixed date (2026-01-01, in seconds since 1904) keeps the output stable.
TIMESTAMP = 3850070400

ASCENT, DESCENT = 880, -120
# The center of the em box, which vertical forms are rotated about.
CX, CY = 500, (ASCENT + DESCENT) // 2

# Horizontal forms: (advance, boxes as (left, bottom, right, top)).
BASE = {
    'space': (300, []),
    'A': (600, [(250, 0, 350, 700)]),
    'B': (600, [(100, 0, 500, 100)]),
    'C': (600, [(100, 0, 200, 200)]),
    'uni3042': (1000, [(100, -70, 900, 730)]),  # あ
    'uni6F22': (1000, [(100, -70, 500, 730), (600, -70, 900, 330)]),  # 漢
    'uni3001': (1000, [(100, -100, 300, 100)]),  # 、
    'uni3002': (1000, [(100, -100, 350, 150)]),  # 。
    'uni300C': (1000, [(600, 300, 700, 800), (700, 700, 900, 800)]),  # 「
    'uni300D': (1000, [(300, -40, 400, 460), (100, -40, 300, 60)]),  # 」
    'uni30FC': (1000, [(100, 330, 900, 430)]),  # ー
}
CMAP = {
    0x20: 'space', 0x41: 'A', 0x42: 'B', 0x43: 'C', 0x3042: 'uni3042',
    0x6F22: 'uni6F22', 0x3001: 'uni3001', 0x3002: 'uni3002',
    0x300C: 'uni300C', 0x300D: 'uni300D', 0x30FC: 'uni30FC',
}
# Vertical advances of the glyphs; the rest have 1000.
VADVANCE = {'A': 800, 'B': 700, 'C': 700}

# Vertical forms of the punctuation: the comma and the full stop move to
# the top right corner, and the brackets and the prolonged sound mark turn.
VERT = ['uni3001', 'uni3002', 'uni300C', 'uni300D', 'uni30FC']
# Rotated forms for vrt2: the glyph turned clockwise, its advance becoming
# its height.
VRT2 = ['space', 'A', 'B']


def rotate_about_center(box):
    """Turns a box clockwise about the center of the em box."""
    l, b, r, t = box
    pts = [(CX + (y - CY), CY - (x - CX)) for x, y in ((l, b), (r, t))]
    xs, ys = [p[0] for p in pts], [p[1] for p in pts]
    return (min(xs), min(ys), max(xs), max(ys))


def move_to_corner(box):
    """Moves the small punctuation from the bottom left to the top right."""
    l, b, r, t = box
    return (1000 - r, ASCENT - 100 - (t - b), 1000 - l, ASCENT - 100)


def rotate_for_vrt2(box):
    """Turns a box clockwise so that its baseline faces left in a column."""
    l, b, r, t = box
    xs = (b - DESCENT, t - DESCENT)
    ys = (ASCENT - l, ASCENT - r)
    return (min(xs), min(ys), max(xs), max(ys))


def glyph_table():
    glyphs = {'.notdef': (500, [(50, 0, 450, 700)])}
    glyphs.update(BASE)
    for g in VERT:
        adv, boxes = BASE[g]
        move = move_to_corner if g in ('uni3001', 'uni3002') else rotate_about_center
        glyphs[g + '.vert'] = (adv, [move(b) for b in boxes])
    for g in VRT2:
        adv, boxes = BASE[g]
        glyphs[g + '.vrt2'] = (1000, [rotate_for_vrt2(b) for b in boxes])
    return glyphs


def vertical_metrics(glyphs):
    metrics = {}
    for name, (_, boxes) in glyphs.items():
        base = name.split('.')[0]
        if name.endswith('.vrt2'):
            adv = BASE[base][0]
        else:
            adv = VADVANCE.get(base, 1000)
        top = max((b[3] for b in boxes), default=ASCENT)
        metrics[name] = (adv, ASCENT - top)
    return metrics


def tt_glyph(boxes):
    pen = TTGlyphPen(None)
    for l, b, r, t in boxes:
        pen.moveTo((l, b))
        pen.lineTo((l, t))
        pen.lineTo((r, t))
        pen.lineTo((r, b))
        pen.closePath()
    return pen.glyph()


def cff_glyph(adv, boxes):
    pen = T2CharStringPen(adv, None)
    for l, b, r, t in boxes:
        pen.moveTo((l, b))
        pen.lineTo((r, b))
        pen.lineTo((r, t))
        pen.lineTo((l, t))
        pen.closePath()
    return pen.getCharString()


def features(vrt2):
    lines = ['languagesystem DFLT dflt;', 'languagesystem latn dflt;',
             'languagesystem kana dflt;', 'languagesystem hani dflt;']
    vert = ' '.join(f'sub {g} by {g}.vert;' for g in VERT)
    lines.append(f'feature vert {{ {vert} }} vert;')
    if vrt2:
        rot = ' '.join(f'sub {g} by {g}.vrt2;' for g in VRT2)
        lines.append(f'feature vrt2 {{ {vert} {rot} }} vrt2;')
    return '\n'.join(lines)


def build(family, glyphs, cff=False, vertical=True, vrt2=False, vorg=False):
    order = ['.notdef'] + [g for g in glyphs if g != '.notdef']
    fb = FontBuilder(1000, isTTF=not cff)
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap(CMAP)
    if cff:
        fb.setupCFF(family, {'FullName': family},
                    {g: cff_glyph(*glyphs[g]) for g in order}, {})
    else:
        fb.setupGlyf({g: tt_glyph(glyphs[g][1]) for g in order})
    # The left side bearing must match the glyph's xMin or renderers shift it.
    fb.setupHorizontalMetrics({
        g: (glyphs[g][0], min((b[0] for b in glyphs[g][1]), default=0)) for g in order})
    fb.setupHorizontalHeader(ascent=ASCENT, descent=DESCENT)
    if vertical:
        fb.setupVerticalHeader(ascent=500, descent=-500)
        fb.setupVerticalMetrics(vertical_metrics(glyphs))
    fb.setupNameTable({
        'familyName': family, 'styleName': 'Regular',
        'copyright': 'Copyright (c) 2026 Tomas Weigenast',
        'licenseDescription': 'MIT License',
    })
    fb.setupOS2(sTypoAscender=ASCENT, sTypoDescender=DESCENT,
                usWinAscent=ASCENT, usWinDescent=-DESCENT)
    fb.setupPost()
    fb.updateHead(created=TIMESTAMP, modified=TIMESTAMP)
    fb.font.recalcTimestamp = False
    if vertical:
        addOpenTypeFeaturesFromString(fb.font, features(vrt2))
    if vorg:
        table = newTable('VORG')
        table.majorVersion, table.minorVersion = 1, 0
        # A default far from the ascender, so that using it shows.
        table.defaultVertOriginY = 300
        table.VOriginRecords = {}
        table.numVertOriginYMetrics = 0
        fb.font['VORG'] = table
    return fb.font


def main():
    out = pathlib.Path(sys.argv[1])
    out.mkdir(parents=True, exist_ok=True)
    glyphs = glyph_table()
    plain = {g: v for g, v in glyphs.items() if '.' not in g or g == '.notdef'}
    with_vert = {g: v for g, v in glyphs.items() if not g.endswith('.vrt2')}

    build('VertTT', with_vert).save(str(out / 'verttt.ttf'))
    cff = build('VertCFF', glyphs, cff=True, vrt2=True)
    table = newTable('VORG')
    table.majorVersion, table.minorVersion = 1, 0
    table.defaultVertOriginY = ASCENT
    # The vertical comma and full stop sit higher than the others.
    table.VOriginRecords = {'uni3001.vert': ASCENT + 50, 'uni3002.vert': ASCENT + 50}
    table.numVertOriginYMetrics = len(table.VOriginRecords)
    cff['VORG'] = table
    cff.save(str(out / 'vertcff.otf'))
    build('NoVert', plain, vertical=False).save(str(out / 'novert.ttf'))
    build('VorgTT', with_vert, vorg=True).save(str(out / 'vorgtt.ttf'))


if __name__ == '__main__':
    main()
