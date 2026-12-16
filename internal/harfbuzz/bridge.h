#ifndef PDFGEN_HARFBUZZ_BRIDGE_H
#define PDFGEN_HARFBUZZ_BRIDGE_H

#include <stdint.h>
#include "hb/src/hb.h"
#include "hb/src/hb-ot.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
  uint32_t text, text_len, offset, len;
  uint32_t language, language_len;
  uint32_t features, feature_count;
  uint32_t direction, script, flags, cluster_level;
  uint32_t v_origins;
  uint32_t count;
} pdf_hb_run;

typedef struct {
  uint32_t id, cluster;
  int32_t x_advance, y_advance, x_offset, y_offset;
  uint32_t flags;
} pdf_hb_glyph;

hb_face_t *pdf_hb_face_create(const char *data, uint32_t len, uint32_t index);

hb_font_t *pdf_hb_font_create(hb_face_t *face, int32_t x_scale, int32_t y_scale,
                             const int32_t *coords, uint32_t coord_count);

hb_buffer_t *pdf_hb_buffer_create(void);

// Reports whether the face's cmap maps the code point to a glyph.
int pdf_hb_face_has_glyph(hb_face_t *face, uint32_t codepoint);

// Shapes runs[i] with fonts[i]. A nonnegative result is the total number of
// glyphs, including on overflow. A negative result indicates failure.
int64_t pdf_hb_shape(hb_font_t *const *fonts, hb_buffer_t *buffer,
                     const char *data, const hb_feature_t *features,
                     pdf_hb_run *runs, uint32_t run_count,
                     pdf_hb_glyph *dst, uint32_t capacity);

// Adds each glyph's top-to-bottom origin back to its offsets, undoing the
// subtraction HarfBuzz applies when it shapes vertical text.
void pdf_hb_add_v_origins(hb_font_t *font, pdf_hb_glyph *glyphs, uint32_t count);

hb_blob_t *pdf_hb_subset(hb_face_t *face, const uint32_t *glyphs,
                        uint32_t count, uint32_t flags, int instance,
                        const uint32_t *axis_tags, const float *axis_values,
                        uint32_t axis_count);

#ifdef __cplusplus
}
#endif
#endif
