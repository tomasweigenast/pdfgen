"""Writes subrs.otf: a CFF font whose glyphs call subroutines in ways a
subsetter must bound: 'a' calls a subroutine that calls itself, 'b' nests
calls deeper than the 10 levels charstrings allow, and 'c' fans out to a
few million calls within that depth. 'd' is a large glyph within the
limits of one glyph, 'e' computes with an arithmetic operator
'f' flattens to more than 64 KiB and 'g'
runs many operations that draw nothing.

Run with fontTools: python make_subrs.py
"""
from fontTools.fontBuilder import FontBuilder
from fontTools.misc.psCharStrings import T2CharString
from fontTools.cffLib import SubrsIndex, GlobalSubrsIndex

BIAS = 107
glyphs = ['.notdef', 'a', 'b', 'c', 'd', 'e', 'f', 'g']
fb = FontBuilder(1000, isTTF=False)
fb.font.recalcBBoxes = False
fb.setupGlyphOrder(glyphs)
fb.setupCharacterMap({ord(g): g for g in glyphs[1:]})

lsubrs = [[0 - BIAS, 'callsubr', 'return']]  # 0 calls itself
chain = len(lsubrs)
for i in range(12):  # chain .. chain+11, each calling the next
    lsubrs.append([chain + i + 1 - BIAS, 'callsubr', 'return'])
lsubrs.append([10, 0, 'rlineto', 'return'])
fan = len(lsubrs)
for i in range(8):  # fan .. fan+7, each calling the next eight times
    lsubrs.append([fan + i + 1 - BIAS, 'callsubr'] * 8 + ['return'])
lsubrs.append([1, 0, 'rlineto', 'return'])
big = len(lsubrs)  # about 7 KB of path, run three times by 'd'
lsubrs.append([30000.5, 0, 'rlineto'] * 1000 + ['return'])
quiet = len(lsubrs)
for i in range(4):  # quiet .. quiet+3, each calling the next eight times
    lsubrs.append([quiet + i + 1 - BIAS, 'callsubr'] * 8 + ['return'])
lsubrs.append(['return'])

cs = {
    '.notdef': [500, 'endchar'],
    'a': [600, 0, 0, 'rmoveto', 0 - BIAS, 'callsubr', 'endchar'],
    'b': [600, 0, 0, 'rmoveto', chain - BIAS, 'callsubr', 'endchar'],
    'c': [600, 0, 0, 'rmoveto', fan - BIAS, 'callsubr', 'endchar'],
    'd': [600, 0, 0, 'rmoveto'] + [big - BIAS, 'callsubr'] * 3 + ['endchar'],
    # An arithmetic operator, which flattening does not follow.
    'e': [600, 0, 0, 'rmoveto', 1, 2, 'add', 'drop', 300, 0, 'rlineto', 0, 300, 'rlineto', 'endchar'],
    # Longer than one glyph may be once flattened.
    'f': [600, 0, 0, 'rmoveto'] + [big - BIAS, 'callsubr'] * 10 + ['endchar'],
    # About 14000 operations that draw nothing.
    'g': [600, 0, 0, 'rmoveto', quiet - BIAS, 'callsubr', 'endchar'],
}
fb.setupCFF('Subrs', {'FullName': 'Subrs'}, {k: T2CharString(program=v) for k, v in cs.items()}, {})
top = fb.font['CFF '].cff.topDictIndex[0]
ls = SubrsIndex()
for p in lsubrs:
    ls.append(T2CharString(program=p))
top.Private.Subrs = ls
for g in top.CharStrings.values():
    g.private = top.Private
fb.setupHorizontalMetrics({g: (600, 0) for g in glyphs})
fb.setupHorizontalHeader(ascent=800, descent=-200)
fb.setupNameTable({'familyName': 'Subrs', 'styleName': 'Regular'})
fb.setupOS2(sTypoAscender=800, usWinAscent=800, usWinDescent=200)
fb.setupPost()
fb.save('subrs.otf')
