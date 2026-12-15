"""Builds gpos-featurevar.ttf from testdata/resources/roboto-flex/RobotoFlex-Subset.ttf.

The font gets two more GPOS lookups and a GPOS FeatureVariations table (GPOS
1.1) whose records add a lookup to the kern feature:

  wght normalized above 0.5 (wght >= 700): kern runs lookups 0 and 1
  opsz normalized above 0.5 (opsz >= 79):  kern runs lookups 0 and 2

Lookup 0 is the pair kerning of the source font. Lookup 1 is a single
adjustment that moves and widens A and V; lookup 2 narrows A. The first
matching record wins. fontTools keeps the lookups of the feature it
substitutes, so each record lists lookup 0 first.

Usage (fontTools 4.x):
  python3 build_gpos_featurevar.py ../../../../testdata/resources/roboto-flex/RobotoFlex-Subset.ttf gpos-featurevar.ttf
"""
import sys

from fontTools.otlLib import builder
from fontTools.ttLib import TTFont
from fontTools.varLib.featureVars import addFeatureVariationsRaw

src, dst = sys.argv[1:3]
font = TTFont(src)
gpos = font["GPOS"].table
glyphs = font.getReverseGlyphMap()

for values in (
    {
        "A": builder.buildValue({"XAdvance": 500, "XPlacement": 200}),
        "V": builder.buildValue({"XAdvance": -300, "XPlacement": -100}),
    },
    {"A": builder.buildValue({"XAdvance": -400})},
):
    gpos.LookupList.Lookup.append(builder.buildLookup(builder.buildSinglePos(values, glyphs)))
gpos.LookupList.LookupCount = len(gpos.LookupList.Lookup)

addFeatureVariationsRaw(
    font,
    gpos,
    [({"wght": (0.5, 1.0)}, [1]), ({"opsz": (0.5, 1.0)}, [2])],
    featureTag="kern",
)
font.save(dst)
