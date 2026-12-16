//go:build cgo

#include "bridge.h"

#include <cstring>
#include "hb/src/hb.h"
#include "hb/src/hb-ot.h"
#include "hb/src/hb-subset.h"

hb_face_t *
pdf_hb_face_create(const char *data, uint32_t len, uint32_t index)
{
  hb_blob_t *blob = hb_blob_create_or_fail(data, len, HB_MEMORY_MODE_READONLY,
                                          nullptr, nullptr);
  if (!blob)
    return nullptr;

  hb_face_t *face = hb_face_create_or_fail(blob, index);
  hb_blob_destroy(blob);
  if (face)
    hb_face_make_immutable(face);
  return face;
}

hb_font_t *
pdf_hb_font_create(hb_face_t *face, int32_t x_scale, int32_t y_scale,
                   const int32_t *coords, uint32_t coord_count)
{
  hb_font_t *font = hb_font_create(face);
  if (font == hb_font_get_empty())
    return nullptr;

  hb_font_set_scale(font, x_scale, y_scale);
  if (coord_count)
  {
    hb_font_set_var_coords_normalized(font, coords, coord_count);
    unsigned int actual_count;
    const int *actual = hb_font_get_var_coords_normalized(font, &actual_count);
    if (actual_count != coord_count ||
        std::memcmp(actual, coords, coord_count * sizeof(*coords)) != 0)
    {
      hb_font_destroy(font);
      return nullptr;
    }
  }
  hb_font_make_immutable(font);
  return font;
}

hb_buffer_t *
pdf_hb_buffer_create()
{
  hb_buffer_t *buffer = hb_buffer_create();
  if (!hb_buffer_allocation_successful(buffer))
  {
    hb_buffer_destroy(buffer);
    return nullptr;
  }
  return buffer;
}

int
pdf_hb_face_has_glyph(hb_face_t *face, uint32_t codepoint)
{
  hb_font_t *font = hb_font_create(face);
  hb_codepoint_t glyph = 0;
  int ok = hb_font_get_nominal_glyph(font, codepoint, &glyph);
  hb_font_destroy(font);
  return ok;
}

int64_t
pdf_hb_shape(hb_font_t *const *fonts, hb_buffer_t *buffer,
             const char *data, const hb_feature_t *features,
             pdf_hb_run *runs, uint32_t run_count,
             pdf_hb_glyph *dst, uint32_t capacity)
{
  if (!data)
    data = "";

  uint64_t total = 0;
  for (uint32_t i = 0; i < run_count; ++i)
  {
    pdf_hb_run &run = runs[i];
    hb_font_t *font = fonts[i];
    hb_buffer_clear_contents(buffer);
    hb_buffer_set_direction(buffer, static_cast<hb_direction_t>(run.direction));
    hb_buffer_set_script(buffer, hb_script_from_iso15924_tag(run.script));
    hb_buffer_set_language(buffer, run.language_len
                           ? hb_language_from_string(data + run.language, run.language_len)
                           : hb_language_from_string("und", 3));
    hb_buffer_set_flags(buffer, static_cast<hb_buffer_flags_t>(run.flags));
    hb_buffer_set_cluster_level(buffer, static_cast<hb_buffer_cluster_level_t>(run.cluster_level));
    hb_buffer_add_utf8(buffer, data + run.text, run.text_len, run.offset, run.len);
    if (!run.script)
      hb_buffer_guess_segment_properties(buffer);

    const auto *run_features = run.feature_count ? features + run.features : nullptr;
    if (!hb_shape_full(font, buffer, run_features, run.feature_count, nullptr) ||
        !hb_buffer_allocation_successful(buffer))
      return -1;

    unsigned int count = hb_buffer_get_length(buffer);
    run.count = count;
    if (count && total + count <= capacity)
    {
      const auto *info = hb_buffer_get_glyph_infos(buffer, nullptr);
      const auto *pos = hb_buffer_get_glyph_positions(buffer, nullptr);
      if (!pos)
        return -1;
      for (unsigned int g = 0; g < count; ++g)
        dst[total + g] = {info[g].codepoint, info[g].cluster,
                         pos[g].x_advance, pos[g].y_advance,
                         pos[g].x_offset, pos[g].y_offset,
                         hb_glyph_info_get_glyph_flags(&info[g])};
      if (run.v_origins)
        pdf_hb_add_v_origins(font, dst + total, count);
    }
    total += count;
    if (total > INT32_MAX)
      return -1;
  }
  return static_cast<int64_t>(total);
}

void
pdf_hb_add_v_origins(hb_font_t *font, pdf_hb_glyph *glyphs, uint32_t count)
{
  for (uint32_t i = 0; i < count; ++i)
  {
    hb_position_t x = 0, y = 0;
    hb_font_get_glyph_origin_for_direction(font, glyphs[i].id, HB_DIRECTION_TTB, &x, &y);
    glyphs[i].x_offset += x;
    glyphs[i].y_offset += y;
  }
}

hb_blob_t *
pdf_hb_subset(hb_face_t *face, const uint32_t *glyphs, uint32_t count,
              uint32_t flags, int instance, const uint32_t *axis_tags,
              const float *axis_values, uint32_t axis_count)
{
  hb_subset_input_t *input = hb_subset_input_create_or_fail();
  if (!input)
    return nullptr;

  constexpr uint32_t keep_hinting = 1u << 0;
  constexpr uint32_t drop_layout = 1u << 1;
  constexpr uint32_t retain_gids = 1u << 2;
  constexpr uint32_t desubroutinize_cff = 1u << 3;
  constexpr uint32_t keep_notdef = 1u << 4;
  unsigned int hb_flags = 0;
  if (!(flags & keep_hinting)) hb_flags |= HB_SUBSET_FLAGS_NO_HINTING;
  if (flags & retain_gids) hb_flags |= HB_SUBSET_FLAGS_RETAIN_GIDS;
  if (flags & desubroutinize_cff) hb_flags |= HB_SUBSET_FLAGS_DESUBROUTINIZE;
  if (flags & keep_notdef) hb_flags |= HB_SUBSET_FLAGS_NOTDEF_OUTLINE;
  hb_subset_input_set_flags(input, hb_flags);

  auto *keep = hb_subset_input_glyph_set(input);
  auto *mapping = hb_subset_input_old_to_new_glyph_mapping(input);
  uint32_t next_gid = 1; // HarfBuzz reserves zero for .notdef.
  for (uint32_t i = 0; i < count; ++i)
  {
    uint32_t gid = glyphs[i];
    hb_set_add(keep, gid);
    if (gid && !(flags & retain_gids))
      hb_map_set(mapping, gid, next_gid++);
  }

  auto *drop = hb_subset_input_set(input, HB_SUBSET_SETS_DROP_TABLE_TAG);
  if (flags & drop_layout)
  {
    const hb_tag_t tags[] = {
      HB_TAG('G','S','U','B'), HB_TAG('G','P','O','S'), HB_TAG('G','D','E','F'),
      HB_TAG('B','A','S','E'), HB_TAG('J','S','T','F'), HB_TAG('M','A','T','H'),
      HB_TAG('m','o','r','x'), HB_TAG('m','o','r','t'), HB_TAG('k','e','r','x'),
      HB_TAG('k','e','r','n'), HB_TAG('t','r','a','k'), HB_TAG('a','n','k','r'),
      HB_TAG('f','e','a','t'), HB_TAG('l','c','a','r'), HB_TAG('o','p','b','d'),
      HB_TAG('p','r','o','p'), HB_TAG('b','s','l','n'), HB_TAG('j','u','s','t'),
      HB_TAG('S','i','l','f'), HB_TAG('G','l','a','t'), HB_TAG('G','l','o','c'),
      HB_TAG('F','e','a','t'), HB_TAG('S','i','l','l')
    };
    for (auto tag : tags)
      hb_set_add(drop, tag);
  }

  bool pinned = true;
  if (instance)
  {
    // Pin every axis to its default first, so that axes the caller does not
    // name keep their default value and the result has no variations.
    pinned = hb_subset_input_pin_all_axes_to_default(input, face);
    for (uint32_t i = 0; pinned && i < axis_count; ++i)
    {
      // An axis the face does not have is ignored, as when shaping.
      hb_ot_var_axis_info_t info;
      if (!hb_ot_var_find_axis_info(face, axis_tags[i], &info))
        continue;
      pinned = hb_subset_input_pin_axis_location(input, face, axis_tags[i], axis_values[i]);
    }
  }

  hb_face_t *subset = nullptr;
  if (pinned && hb_set_allocation_successful(keep) && hb_map_allocation_successful(mapping) &&
      hb_set_allocation_successful(drop))
    subset = hb_subset_or_fail(face, input);
  hb_subset_input_destroy(input);
  if (!subset)
    return nullptr;

  hb_blob_t *blob = hb_face_reference_blob(subset);
  hb_face_destroy(subset);
  if (hb_blob_get_length(blob) == 0)
  {
    hb_blob_destroy(blob);
    return nullptr;
  }
  return blob;
}
