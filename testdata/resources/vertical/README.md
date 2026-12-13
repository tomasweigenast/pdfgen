# Vertical text test fonts

`verttt.ttf`, `vertcff.otf`, `novert.ttf` and `vorgtt.ttf` were made for this
repository with `make_fonts.py` (fontTools) and are distributed under the MIT
License of the repository (see `LICENSE` at the root). Regenerate them with
`python -I make_fonts.py .`.

They draw their glyphs as boxes, so that tests can tell upright glyphs from
rotated ones and horizontal forms from vertical ones. `make_fonts.py`
describes what each font has: vertical metrics, `VORG`, and the `vert` and
`vrt2` features.
