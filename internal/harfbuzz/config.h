// Select the lean API options that preserve shaping, metrics and subsetting.
#define HB_DISABLE_DEPRECATED
#define HB_NO_ATEXIT
#define HB_NO_BUFFER_MESSAGE
#define HB_NO_BUFFER_SERIALIZE
#define HB_NO_BUFFER_VERIFY
#define HB_NO_DRAW
#define HB_NO_GETENV
#define HB_NO_MMAP
#define HB_NO_OPEN
#define HB_NO_OT_FETCH
#define HB_NO_PAINT
#define HB_NO_SETLOCALE
#define HB_NO_STYLE

// Use native synchronization, including HarfBuzz's Windows implementation.
#ifndef _WIN32
#define HAVE_PTHREAD 1
#endif
