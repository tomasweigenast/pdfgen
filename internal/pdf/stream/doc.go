// Package stream builds PDF content streams (ISO 32000-1 chapter 8).
//
// [Content] holds the operators and their byte format. [Stream] adds the
// graphics-state tracking the renderer needs: it drops redundant color,
// alpha and font operators, tracks the transformation matrix, and registers
// graphics states, transparency groups, tiling patterns and shadings in the
// [Resources] it shares with the streams it creates.
//
// Fonts and images are not registered here: the code that owns them adds
// entries to Resources.Font and the XObject category.
//
// For tagged PDF (ISO 32000-1 §14.7 and §14.8), [Stream.Marked] and
// [Stream.Artifact] bracket drawing with marked-content sequences, and
// [Tags] records, page by page, the marked-content identifier given to each
// drawn element.
package stream
