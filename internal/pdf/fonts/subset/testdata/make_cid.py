"""Writes cid.otf, a CID-keyed CFF font, and named.otf, a name-keyed font with
the same outlines, metrics and character map.

cid.otf has three Font DICTs whose glyphs call global subroutines and local
subroutines of their own Font DICT; the local subroutine of each Font DICT at
the same index draws something different. CIDs differ from glyph indices.
Glyph 'a' declares hints. Each glyph draws a distinct pattern of bars, and the
subroutines draw rectangles on their right.

Run with fontTools: python make_cid.py
"""
from fontTools.fontBuilder import FontBuilder
from fontTools.misc.psCharStrings import T2CharString
from fontTools.cffLib import (
    FDArrayIndex, FDSelect, FontDict, GlobalSubrsIndex, PrivateDict, SubrsIndex,
)

BIAS = 107
chars = ['a', 'b', 'c', 'd', '汉', '字', 'e']
names = ['.notdef'] + ['g%d' % i for i in range(1, len(chars) + 1)]
cids = [0] + [100 + 7 * i for i in range(1, len(chars) + 1)]
fd_of = [0, 0, 0, 1, 1, 2, 2, 2]
nominal = [0, 500, 0]


def rect(w, h):
    """A rectangle from the current point, which it ends at."""
    return [w, 0, 'rlineto', 0, h, 'rlineto', -w, 0, 'rlineto', 0, -h, 'rlineto']


def program(k):
    """A base bar and k + 1 vertical bars, the last one taller. It ends at
    the bottom left corner of the last bar."""
    out = [50, 0, 'rmoveto'] + rect(400, 60)
    cx, cy = 50, 0
    for i in range(k + 1):
        x = 60 + 50 * i
        out += [x - cx, 60 - cy, 'rmoveto'] + rect(30, 650 if i == k else 300)
        cx, cy = x, 60
    return out, cx, cy


gsubrs = [
    # 0: a square, drawn by every glyph but .notdef.
    rect(60, 60) + ['return'],
]
# Local subroutine 0 of each Font DICT draws a different rectangle.
locals_ = [
    [rect(100, 30) + ['return']],
    [rect(30, 100) + ['return']],
    [rect(100, 100) + ['return']],
]


def charstring(gid, inline=False):
    fd = fd_of[gid]
    width = 600 if inline else 600 - nominal[fd]
    if gid == 0:
        return [width, 50, 0, 'rmoveto'] + rect(400, 700) + ['endchar']
    prog = [width]
    if gid == 1:
        prog += [0, 60, 'hstem', 'hintmask', bytes([0x80])]
    body, cx, cy = program(gid)
    prog += body
    # The subroutines draw at the top right and the middle right.
    prog += [480 - cx, 650 - cy, 'rmoveto']
    prog += gsubrs[0][:-1] if inline else [0 - BIAS, 'callgsubr']
    prog += [0, -400, 'rmoveto']
    prog += locals_[fd][0][:-1] if inline else [0 - BIAS, 'callsubr']
    return prog + ['endchar']


def build(cid_keyed):
    fb = FontBuilder(1000, isTTF=False)
    fb.font.recalcBBoxes = False
    order = ['cid%05d' % c if c else '.notdef' for c in cids] if cid_keyed else names
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap({ord(c): order[i + 1] for i, c in enumerate(chars)})
    css = {}
    for gid, name in enumerate(order):
        # The name-keyed font gets the same outlines without subroutines.
        css[name] = T2CharString(program=charstring(gid, inline=not cid_keyed))
    fb.setupCFF('CIDTest' if cid_keyed else 'NamedTest', {'FullName': 'CID Test'}, css, {})
    cff = fb.font['CFF '].cff
    top = cff.topDictIndex[0]
    if cid_keyed:
        g = GlobalSubrsIndex()
        for p in gsubrs:
            g.append(T2CharString(program=p))
        cff.GlobalSubrs = g
        top.GlobalSubrs = g
        top.ROS = ('Adobe', 'Identity', 0)
        top.CIDCount = max(cids) + 1
        fdarray = FDArrayIndex()
        for i in range(3):
            fdict = FontDict()
            fdict.setCFF2(False)
            pr = PrivateDict()
            pr.nominalWidthX = nominal[i]
            pr.defaultWidthX = 600
            s = SubrsIndex()
            for p in locals_[i]:
                s.append(T2CharString(program=p))
            pr.Subrs = s
            fdict.Private = pr
            fdict.FontMatrix = [0.001, 0, 0, 0.001, 0, 0]
            fdict.FontName = 'CIDTest-FD%d' % i
            fdarray.append(fdict)
        top.FDArray = fdarray
        sel = FDSelect()
        sel.format = 3
        sel.gidArray = list(fd_of)
        top.FDSelect = sel
        for gid, name in enumerate(order):
            cs = top.CharStrings[name]
            cs.private = fdarray[fd_of[gid]].Private
            cs.globalSubrs = g
        top.rawDict.pop('Private', None)
        if 'Private' in top.__dict__:
            del top.__dict__['Private']
    fb.setupHorizontalMetrics({n: (600, 0) for n in order})
    fb.setupHorizontalHeader(ascent=800, descent=-200)
    fb.setupNameTable({'familyName': 'CID Test' if cid_keyed else 'Named Test', 'styleName': 'Regular'})
    fb.setupOS2(sTypoAscender=800, usWinAscent=800, usWinDescent=200)
    fb.setupPost()
    fb.save('cid.otf' if cid_keyed else 'named.otf')


build(True)
build(False)
