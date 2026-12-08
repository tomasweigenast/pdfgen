// Package fuzzdoc turns fuzzer bytes into a small HTML and CSS document.
//
// Coverage-guided fuzzers mutate bytes, and a renderer fed raw bytes spends
// almost all of its time rejecting markup that never reaches layout. Generate
// instead reads the bytes as a sequence of grammar choices, so every input is
// a well-formed document whose structure the fuzzer still controls: a
// mutation of one byte changes one choice, not the whole parse.
//
// The grammar is split into feature groups (block and inline flow, floats,
// positioning, tables, flex, grid, columns, @page and margin boxes, counters
// and generated content, decoration and transforms, inline SVG, data: images)
// that callers enable with Feature flags, so a fuzzer for one layer can keep
// the documents focused on it. Values are chosen to be hostile on purpose:
// zero, negative and huge lengths, percentages above 100, calc() expressions
// and large spans. Config bounds the node count, the document length and the
// spans; lengths are not bounded, so huge values such as 1e30px reach the
// renderer on purpose.
//
// Generation is deterministic: the same bytes and Config always give the same
// document, so a crasher found by the fuzzer replays exactly. The package uses
// only the standard library and imports no other package of the module, so
// any layer may use it in its tests.
package fuzzdoc
