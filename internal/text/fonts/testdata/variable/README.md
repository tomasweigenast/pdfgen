# Variable test fonts

`var-ital.ttf` and `var-slnt.ttf` were made for this repository with
`make_fonts.py` (fontTools) and are distributed under the MIT License of the
repository (see `LICENSE` at the root).

Both have a `wght` axis (400 to 700) and the named instances Regular, Bold,
Italic and Bold Italic. `var-ital.ttf` adds an `ital` axis (0 to 1) and
`var-slnt.ttf` a `slnt` axis (-12 to 0). Each axis changes the advances of
the letters `A`, `B`, `a` and `b`, so tests can tell which coordinates were
applied.
