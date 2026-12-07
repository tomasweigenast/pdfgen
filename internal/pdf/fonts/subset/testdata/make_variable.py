"""Writes variable.ttf, a TrueType variable font, and variable.otf, a CFF2
variable font, with the same design space and glyphs.

Axes: wght 100..900 (default 400, remapped by avar) and wdth 75..125
(default 100). Masters: the default, wght 100, wght 900, wdth 75, wght 900 with wdth
75, which gives a region on both axes, and an intermediate master at wght
650, which gives an intermediate region.

Glyphs:
  a  a rectangle whose width follows wght and wdth;
  b  a quadratic bowl whose top points move, so that most deltas are
     inferred;
  c  a composite of a and b whose offsets vary (TrueType only; the CFF2 font
     draws the two outlines);
  d  a bar that only the intermediate master moves;
  e  two nested rectangles, whose contours vary independently.
Advances follow the outlines, and the ascender changes with wght (MVAR).

variable-700.ttf and variable-700.otf are their static instances at wght
700, the latter with CFF outlines.

Run with fontTools: python make_variable.py
"""
from fontTools.designspaceLib import AxisDescriptor, DesignSpaceDocument, SourceDescriptor
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.t2CharStringPen import T2CharStringPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools import varLib

ORDER = ['.notdef', 'a', 'b', 'c', 'd', 'e']
CMAP = {ord(c): c for c in 'abcde'}
MASTERS = {
    # name: (wght, wdth)
    'default': (400, 100),
    'light': (100, 100),
    'bold': (900, 100),
    'condensed': (400, 75),
    'semibold': (650, 100),
    'boldcondensed': (900, 75),
}


def params(wght, wdth):
    weight = {100: -100, 400: 0, 650: 150, 900: 300}[wght]
    width = {75: -200, 100: 0}[wdth]
    bar = {650: 200}.get(wght, 0)
    if (wght, wdth) == (900, 75):
        # Not the sum of the bold and condensed deltas: a region on both
        # axes.
        width = -250
    return weight, width, bar


def rect(pen, x0, y0, x1, y1):
    pen.moveTo((x0, y0))
    pen.lineTo((x1, y0))
    pen.lineTo((x1, y1))
    pen.lineTo((x0, y1))
    pen.closePath()


def draw(name, pen, weight, width, bar, quadratic):
    if name == '.notdef':
        rect(pen, 50, 0, 450, 700)
    elif name == 'a':
        rect(pen, 50, 0, 450 + weight + width, 500)
    elif name == 'b':
        top = 700 + weight // 2
        pen.moveTo((100, 0))
        pen.lineTo((500 + width, 0))
        if quadratic:
            pen.qCurveTo((500 + width, top), (300, top))
            pen.qCurveTo((100, top), (100, 0))
        else:
            pen.curveTo((500 + width, top), (400, top), (300, top))
            pen.curveTo((200, top), (100, top), (100, 0))
        pen.closePath()
    elif name == 'd':
        rect(pen, 100, 0, 200, 600 + bar)
    elif name == 'e':
        rect(pen, 50, 0, 550 + weight, 600)
        rect(pen, 150, 100, 450, 500 - weight // 3)
    elif name == 'c' and not quadratic:
        draw('a', pen, weight, width, bar, quadratic)
        rect(pen, 600 + weight, 0, 1000 + weight + width, 300)


def advance(name, weight, width):
    return {
        '.notdef': 500, 'a': 500 + weight + width, 'b': 600 + width,
        'c': 1100 + weight + width, 'd': 300, 'e': 600 + weight,
    }[name]


def master(wght, wdth, ttf):
    weight, width, bar = params(wght, wdth)
    fb = FontBuilder(1000, isTTF=ttf)
    fb.setupGlyphOrder(ORDER)
    fb.setupCharacterMap(CMAP)
    metrics = {n: (advance(n, weight, width), 0) for n in ORDER}
    if ttf:
        glyphs = {}
        for name in ORDER:
            pen = TTGlyphPen(glyphs)
            if name == 'c':
                pen.addComponent('a', (1, 0, 0, 1, 0, 0))
                pen.addComponent('b', (1, 0, 0, 1, 600 + weight, -50 - weight // 4))
            else:
                draw(name, pen, weight, width, bar, True)
            glyphs[name] = pen.glyph()
        fb.setupGlyf(glyphs)
        for name, g in glyphs.items():
            g.recalcBounds(fb.font['glyf'])
            metrics[name] = (metrics[name][0], getattr(g, 'xMin', 0))
    else:
        charstrings = {}
        for name in ORDER:
            pen = T2CharStringPen(None, None, CFF2=True)
            draw(name, pen, weight, width, bar, False)
            charstrings[name] = pen.getCharString()
        fb.setupCFF2(charstrings)
    fb.setupHorizontalMetrics(metrics)
    fb.setupHorizontalHeader(ascent=800 + weight // 3, descent=-200)
    fb.setupNameTable({'familyName': 'Variable Test', 'styleName': 'Regular'})
    fb.setupOS2(sTypoAscender=800 + weight // 3, sTypoDescender=-200, usWinAscent=900, usWinDescent=200,
                sxHeight=500 + weight // 4, sCapHeight=700)
    fb.setupPost()
    return fb.font


def build(ttf, path):
    doc = DesignSpaceDocument()
    wght = AxisDescriptor()
    wght.tag, wght.name, wght.minimum, wght.default, wght.maximum = 'wght', 'Weight', 100, 400, 900
    wght.map = [(100, 100), (400, 400), (650, 700), (900, 900)]
    wdth = AxisDescriptor()
    wdth.tag, wdth.name, wdth.minimum, wdth.default, wdth.maximum = 'wdth', 'Width', 75, 100, 125
    doc.addAxis(wght)
    doc.addAxis(wdth)
    for name, (w, d) in MASTERS.items():
        src = SourceDescriptor()
        src.font = master(w, d, ttf)
        src.name = name
        # Source locations are in design (mapped) coordinates.
        src.location = {'Weight': {650: 700}.get(w, w), 'Width': d}
        doc.addSource(src)
    font, _, _ = varLib.build(doc)
    font.save(path)


build(True, 'variable.ttf')
build(False, 'variable.otf')


def add_cff2_structures(path):
    """Moves part of glyph a to a global subroutine and part of glyph e to a
    local one, gives glyph d an item variation data of its own (vsindex), and
    blends the BlueValues of the Private DICT, so that the font exercises the
    whole CFF2 charstring and DICT syntax."""
    from fontTools.cffLib import PrivateDict, SubrsIndex
    from fontTools.misc.psCharStrings import T2CharString
    from fontTools.ttLib import TTFont
    from fontTools.ttLib.tables import otTables as ot

    font = TTFont(path)
    cff = font['CFF2'].cff
    top = cff.topDictIndex[0]
    store = top.VarStore.otVarStore
    charstrings = top.CharStrings
    private = top.FDArray[0].Private

    def program(name):
        cs = charstrings[name]
        cs.decompile()
        return list(cs.program)

    def set_program(name, prog):
        cs = charstrings[name]
        cs.program = prog
        cs.bytecode = None

    gsubrs = cff.GlobalSubrs
    a = program('a')
    i = a.index('hmoveto') + 1
    gsubrs.append(T2CharString(program=a[i:], private=private, globalSubrs=gsubrs))
    set_program('a', a[:i] + [len(gsubrs) - 1 - 107, 'callgsubr'])

    e = program('e')
    i = e.index('rmoveto') + 1
    subrs = SubrsIndex()
    subrs.append(T2CharString(program=e[i:], private=private, globalSubrs=gsubrs))
    private.Subrs = subrs
    private.rawDict['Subrs'] = 0
    set_program('e', e[:i] + [len(subrs) - 1 - 107, 'callsubr'])

    # Glyph d grows with the region on both axes only.
    data = ot.VarData()
    data.VarRegionIndex = [4]
    data.VarRegionCount = 1
    data.Item = []
    data.ItemCount = 0
    data.NumShorts = 0
    store.VarData.append(data)
    store.VarDataCount = len(store.VarData)
    set_program('d', [1, 'vsindex', 100, 'hmoveto', 100, 600, 150, 1, 'blend', -100, 'hlineto'])

    private.BlueValues = [[-10, -5, 0, 0, 0, 0], [0, 0, 0, 0, 0, 0], [500, 0, 0, 0, 0, 0], [510, 0, 0, 0, 0, 0]]
    font.save(path)


add_cff2_structures('variable.otf')


def static_instances():
    from fontTools.ttLib import TTFont
    from fontTools.varLib.instancer import instantiateVariableFont
    for ext in ('ttf', 'otf'):
        font = instantiateVariableFont(TTFont('variable.' + ext), {'wght': 700}, static=True, downgradeCFF2=ext == 'otf')
        font.save('variable-700.' + ext)


static_instances()
