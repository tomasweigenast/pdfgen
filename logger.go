package pdfgen

import (
	"log/slog"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// SetLogger sends the messages of the renderings to l: warnings about
// invalid or unsupported content, which is skipped, errors, and debugging
// messages, at the levels that the handler of l accepts. A nil l discards
// them all. By default warnings and errors go to the standard error.
//
// The logger is shared by every rendering of the program that has no
// Options.Logger: set it once, before rendering. Its messages are not tied
// to the rendering that wrote them; give each rendering its own
// Options.Logger to keep them apart.
func SetLogger(l *slog.Logger) {
	var h slog.Handler
	if l != nil {
		h = l.Handler()
	}
	logging.SetHandler(h)
}
