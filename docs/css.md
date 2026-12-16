# Supported CSS

pdfgen supports CSS 2.1, the print modules (Paged Media, Generated Content, Fragmentation), Flexbox, Grid, Multi-column, Fonts 4, Text 3 and Colors 4/5. Beyond those, the items below. Declarations pdfgen cannot honor are ignored with a warning.

- **Grid:** `repeat(auto-fill, <fixed track list>)` and
  `repeat(auto-fit, <fixed track list>)` in `grid-template-columns` and
  `grid-template-rows`; `auto-fit` collapses the repeated tracks that hold no
  item, with their gaps. Line placement with named lines and occurrence counts
  (`name 2`, `name -1`, `span name 2`) and negative line numbers. `inline-grid`
  shrinks to the sum of its columns and aligns on the baseline of its first
  row. An axis keeps at most 10000 tracks.
- **Overflow:** `overflow-x`, `overflow-y` and the two-value `overflow`,
  including `clip`. In paged media `auto` and `scroll` clip like `hidden`.
- **Keywords and colors:** the `unset` keyword on every property, and
  `color-mix()` in `srgb`, `srgb-linear`, `oklab` and `oklch` (2 to 16 colors,
  nested at most 8 deep; other color spaces make the declaration invalid).
- **Intrinsic sizes:** `min-content`, `max-content`, `fit-content` and
  `fit-content(<length-percentage>)` for `width`, `min-width`, `max-width` and
  their logical forms. For `height` and its relatives they behave as `auto`.
  Tables, table cells and replaced elements treat them as `auto`.
- **Text wrapping:** `text-wrap`, `text-wrap-mode` and `text-wrap-style`.
  `balance` works on blocks of 2 to 10 lines; `stable` and `pretty` behave as
  `auto`. `white-space` also sets `text-wrap-mode`.
- **Text decoration:**
  - `text-shadow` lists of `<color>? && <length>{2,3}`, drawn under the text
    and its decorations, and under the text of the sibling text runs of the
    same box. Blur radii draw a Gaussian blur as vector soft masks, with no
    rasterizing; in PDF/A-1, PDF/X-1a and PDF/X-3, which forbid
    transparency, blurred shadows are drawn sharp and shadows with
    transparency are left out, with a warning. At most 32 shadows per list
    are drawn. Shadows of color glyphs are not drawn.
  - `text-emphasis` and its longhands: dot, circle, double-circle, triangle,
    sesame or a string character, over or under horizontal text. Marks take no
    line space, so add `line-height` or padding where they would overlap, and
    they are not extracted as text.
- **Effects:** `filter` lists of `blur()`, `drop-shadow()`, `brightness()`,
  `contrast()`, `grayscale()`, `invert()`, `opacity()`, `saturate()` and
  `sepia()`, applied in order to the composited element as vector groups,
  blend modes and soft masks, with nothing rasterized. `grayscale()`,
  `sepia()` and `saturate()` weigh the channels with the luminance of PDF
  blend modes, so their grays differ from browsers by a few levels.
  `hue-rotate()` is skipped with a warning, the rest of the list still
  applying. At most 16 functions of a list are drawn, and blurs nested in
  other blurs are left out (shadows drawn sharp) with a warning, as each blur
  makes readers paint its content up to 2048 times. `mask-image` layers
  (images, SVG, gradients, and `url(#id)` references to SVG `<mask>`
  elements of the document) composited by `mask-composite` (`add`,
  `subtract`, `intersect`, `exclude`), together with `mask-mode`,
  `mask-repeat`, `mask-position`, `mask-size`, `mask-origin`, `mask-clip`,
  the `mask` shorthand, `mask-border` and its longhands, and `mask-type` on
  `<mask>` elements. A `<mask>` reference draws its content over the border
  box with `maskUnits` and `maskContentUnits`; a reference to a missing
  element or to anything but a `<mask>` is a transparent layer, with a
  warning. At most 32 layers of a mask are drawn, a page holds at most 1024
  masks and effects nest at most 64 deep. `url()` filter references are
  ignored with a warning. Filters and masks are left out in PDF/A-1,
  PDF/X-1a and PDF/X-3.
- **Vertical writing:** `writing-mode: vertical-rl | vertical-lr` and
  `text-orientation: mixed | upright`, on the root element only (a different
  `writing-mode` on a descendant is ignored). Tables, flex, grid, floats and
  multi-column containers inside a vertical document are laid out
  horizontally and placed as an image, so they do not split across pages.
  Color glyphs are not drawn in vertical text.

```html
<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fill, 120px); gap: 8px }
  .badge { width: fit-content; color: color-mix(in oklab, red 30%, white) }
  h1 { text-wrap: balance; text-shadow: 1px 1px #0006; text-emphasis: filled dot }
  .stamp { filter: sepia(.8) drop-shadow(2px 2px 3px #0006); mask: linear-gradient(black, transparent), url(#holes) subtract }
</style>
```

## Not supported

These are not implemented. A declaration that uses them is ignored with a
warning, unless noted:

- **Vertical writing:** `writing-mode` on anything but the root element,
  `text-orientation: sideways`, `text-combine-upright`, and `text-emphasis`
  in vertical text. Tables, flex, grid, floats and columns in a vertical
  document are not split across pages.
- **Right-to-left layout:** text is bidirectional and tables follow
  `direction`, but flex, grid, floats, margins and positioning are not
  mirrored.
- **`<ruby>` and MathML:** ruby annotations take no space and `<math>` is not
  laid out.
- **Grid:** `subgrid` (the template is treated as empty).
- **SVG:** `<foreignObject>` draws nothing; `url()` references to SVG filters
  are ignored.
- **Text:** `text-wrap: pretty` behaves as `auto`; `initial-letter` is
  ignored; `balance` does not apply to blocks of more than 10 lines or to
  blocks with floats; bold and italic are not synthesized when a family lacks
  them.
- **Colors:** `color-mix()` outside `srgb`, `srgb-linear`, `oklab` and `oklch`;
  out-of-gamut colors are clipped per channel, not mapped.
- **Filters:** `hue-rotate()`. Blurs nested in other blurs are drawn sharp,
  and filters and masks are left out in PDF/A-1, PDF/X-1a and PDF/X-3, which
  forbid transparency.
- **Shadows:** `text-shadow` on color glyphs such as emoji is not drawn.
- **Intrinsic sizes:** `min-content`, `max-content` and `fit-content` on
  tables and replaced elements, `stretch`, and keywords in `flex-basis`.
- **Other:** `overflow-clip-margin` and `all`.
