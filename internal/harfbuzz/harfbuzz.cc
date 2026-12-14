//go:build cgo

// This amalgamation contains both the shaping engine and hb-subset.
#define HB_CONFIG_OVERRIDE_H "config.h"
#define HB_CONFIG_OVERRIDE_LAST_H "config-last.h"
#include "source_stamp.h"
#include "hb/src/harfbuzz-subset.cc"
