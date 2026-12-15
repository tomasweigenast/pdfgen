package pdfgen

import "github.com/tomasweigenast/pdfgen/internal/text/fonts"

// FontConfiguration holds the fonts available to documents: the fonts
// installed on the system and those declared by @font-face rules. Share one
// between renderings to reuse the index of system fonts and the fonts
// already loaded; a zero Options makes a new one for each rendering.
//
// A FontConfiguration can be shared by renderings running at the same time
// in different goroutines, and by the writing of the documents rendered with
// it: they take turns to use it, as its fonts keep what they find and
// measure. To keep the memory of a batch low, share one configuration. For
// throughput, use a bounded pool of configurations of your own, so that
// renderings run in parallel, and budget the memory of each worker for its
// pages and resources as well as its fonts.
//
// A configuration keeps the @font-face fonts of the documents rendered with
// it, and what it finds and measures for them. Before a rendering, once that
// passes its limits (256 @font-face rules or 64 MiB of their fonts, 16384
// remembered faces and measures, 1024 sizes of a face), it forgets what it
// found and measured, and the @font-face fonts once no document rendered
// with it can still be written. A document can only rely on the @font-face
// fonts it declares: those of earlier documents may have been forgotten.
type FontConfiguration struct {
	config *fonts.FontConfiguration
}

// FontOption adjusts a FontConfiguration.
type FontOption func(*fontConfig)

// fontConfig collects the options of a font configuration.
type fontConfig struct {
	options []fonts.Option
}

// WithoutSystemFonts leaves the installed fonts out, so that documents can
// only use the fonts they declare with @font-face.
func WithoutSystemFonts() FontOption {
	return func(c *fontConfig) { c.options = append(c.options, fonts.WithoutSystemFonts()) }
}

// WithFontCacheDir sets the directory where the index of system fonts is
// kept between runs. The default is the pdfgen directory inside the user
// cache directory.
func WithFontCacheDir(dir string) FontOption {
	return func(c *fontConfig) { c.options = append(c.options, fonts.WithCacheDir(dir)) }
}

// NewFontConfiguration returns a configuration with the installed fonts.
// They are indexed the first time a document needs one.
func NewFontConfiguration(o ...FontOption) *FontConfiguration {
	c := &fontConfig{}
	for _, option := range o {
		if option != nil {
			option(c)
		}
	}
	return &FontConfiguration{config: fonts.NewFontConfiguration(c.options...)}
}
