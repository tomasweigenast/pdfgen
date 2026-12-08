# Caps test font

`testcaps.ttf` was made for this repository with `make_font.py` (fontTools)
and is distributed under the MIT License of the repository (see `LICENSE` at
the root). Regenerate it with `python -I make_font.py .`.

It has the glyphs `P` and `p`. The features `smcp`, `c2sc`, `pcap`, `c2pc`,
`unic` and `titl` each swap them for a box of a different size or position,
so tests can tell which `font-variant-caps` value reached the shaper.
