"""Writes hinted.otf: a CFF font whose glyphs declare stem hints, hint
masks and counter masks, and draw through local and global subroutines.

Run with fontTools: python make_hinted.py
"""
from fontTools.fontBuilder import FontBuilder
from fontTools.misc.psCharStrings import T2CharString
from fontTools.cffLib import SubrsIndex, GlobalSubrsIndex

BIAS = 107
glyphs = ['.notdef', 'a', 'b', 'c', 'd', 'e']
fb = FontBuilder(1000, isTTF=False)
fb.setupGlyphOrder(glyphs)
fb.setupCharacterMap({ord(g): g for g in glyphs[1:]})

square = [100, 100, 'rmoveto', 400, 0, 'rlineto', 0, 400, 'rlineto', -400, 0, 'rlineto', 'return']
notch = [150, 0, 'rmoveto', 0, 300, 'rlineto', 100, 0, 'rlineto', 0, -300, 'rlineto']
gsubrs = [square, [0 - BIAS, 'callgsubr', 'return']]
lsubrs = [
    [100, 50, 300, 50, 'hstemhm', 'return'],
    [1 - BIAS, 'callgsubr', 'return'],
    [100, 100, 'rmoveto', 300, 0, 'rlineto', 0, 300, 'rlineto', 'endchar'],
    ['cntrmask', bytes([0xC0]), 'return'],
    [0, 20, 'rlineto', 'return'],
    ['return'],
]
cs = {
    '.notdef': [500, 'endchar'],
    # Stems in a subroutine, then an implicit vstem before hintmask.
    'a': [600, 0 - BIAS, 'callsubr', 100, 400, 'hintmask', bytes([0xE0]),
          1 - BIAS, 'callsubr', 'endchar'],
    # hstem, vstem, a counter mask in a subroutine and nested calls.
    'b': [600, 10, 20, 'hstem', 30, 40, 'vstem', 3 - BIAS, 'callsubr',
          1 - BIAS, 'callgsubr', notch, 'endchar'],
    # endchar inside a subroutine.
    'c': [600, 100, 50, 'vstem', 2 - BIAS, 'callsubr'],
    # Plain hstemhm, then two hint masks around the contours.
    'd': [600, 100, 50, 300, 50, 'hstemhm', 'hintmask', bytes([0x80]),
          0 - BIAS, 'callgsubr', 'hintmask', bytes([0x40]), notch, 'endchar'],
    # Two subroutine indices pushed at once: the second call, to a
    # subroutine that leaves the stack alone, uses the first.
    'e': [600, 0, 0, 'rmoveto', 4 - BIAS, 5 - BIAS, 'callsubr', 'callsubr', 'endchar'],
}
flat = {}
for name, prog in cs.items():
    out = []
    for x in prog:
        out.extend(x if isinstance(x, list) else [x])
    flat[name] = out
fb.setupCFF('Hinted', {'FullName': 'Hinted'}, {k: T2CharString(program=v) for k, v in flat.items()}, {})
cff = fb.font['CFF '].cff
top = cff.topDictIndex[0]
gs = GlobalSubrsIndex()
for p in gsubrs:
    gs.append(T2CharString(program=p))
cff.GlobalSubrs = gs
ls = SubrsIndex()
for p in lsubrs:
    ls.append(T2CharString(program=p))
top.Private.Subrs = ls
for g in top.CharStrings.values():
    g.private = top.Private
    g.globalSubrs = gs
fb.setupHorizontalMetrics({g: (600 if g != '.notdef' else 500, 0) for g in glyphs})
fb.setupHorizontalHeader(ascent=800, descent=-200)
fb.setupNameTable({'familyName': 'Hinted', 'styleName': 'Regular'})
fb.setupOS2(sTypoAscender=800, usWinAscent=800, usWinDescent=200)
fb.setupPost()
fb.save('hinted.otf')
