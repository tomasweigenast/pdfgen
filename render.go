package pdfgen

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/svg"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Render lays out the document in pages. Invalid or unsupported content,
// such as a broken declaration or an image that cannot be loaded, is
// reported through the logging output and skipped. The error is fatal: the
// document cannot be rendered at all.
//
// Render is RenderContext with context.Background().
func (h *HTML) Render(opts Options) (*Document, error) {
	return h.RenderContext(context.Background(), opts)
}

// RenderContext is Render with a context. The resources are fetched with
// ctx, and the rendering stops once ctx is done, with an error for which
// errors.Is reports context.Canceled or context.DeadlineExceeded.
func (h *HTML) RenderContext(ctx context.Context, opts Options) (*Document, error) {
	doc, err := h.renderContext(ctx, opts)
	return doc, publicFatal(err)
}

func (h *HTML) renderContext(ctx context.Context, opts Options) (*Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}
	if h == nil || h.doc == nil {
		return nil, &uninitializedError{"render: the HTML has no document: make it with one of the HTML functions"}
	}
	if err := opts.validateRender(); err != nil {
		return nil, err
	}
	shaper, err := opts.shaper()
	if err != nil {
		return nil, err
	}
	defer closeIdle(h, opts.Stylesheets)
	fontConfig := opts.FontConfig
	if fontConfig == nil {
		fontConfig = NewFontConfiguration()
	}
	if fontConfig.config == nil {
		return nil, &uninitializedError{"render: font configuration without fonts: make it with NewFontConfiguration"}
	}
	// The faces of a font configuration cache what they find and measure, so
	// the renderings sharing one take turns, as do the writings of the
	// documents laid out with it. While it is held, the configuration reports
	// to the logger of the current rendering.
	fontConfig.config.Lock()
	defer fontConfig.config.Unlock()
	fontConfig.config.SetLogger(opts.Logger)
	// Forget the logger once the rendering ends, so a reused configuration
	// does not report to it.
	defer fontConfig.config.SetLogger(nil)
	// A configuration shared by the renderings of many documents would keep
	// the fonts and measures of each of them.
	fontConfig.config.Trim()
	// The resources of the rendering, and those its document fetches when
	// it is written, count against the limits of one document.
	budgeted := urls.WithFetchBudget(urls.ForSource(internalFetcher(h.fetcher), h.base), opts.Logger)
	fetcher := withContext(budgeted, ctx)
	env := &cascade.Environment{
		MediaType:    h.mediaType,
		Fetcher:      fetcher,
		FontConfig:   fontConfig.config,
		CounterStyle: opts.CounterStyle.registry(),

		ColorProfiles: &cascade.ColorProfiles{},
		Logger:        opts.Logger,
	}
	logging.Progressf("Step 2 - Fetching and parsing CSS")
	collector := targets.NewCollector()
	collector.Logger = opts.Logger
	cascadeOpts := cascade.Options{
		Environment:         env,
		PresentationalHints: opts.PresentationalHints,
		Targets:             collector,
		Forms:               opts.PDFForms,
	}
	for _, css := range h.uaStylesheets {
		sheet, err := css.stylesheet(ctx, env)
		if err != nil {
			return nil, fmt.Errorf("load user agent stylesheet: %w", err)
		}
		cascadeOpts.UAStylesheets = append(cascadeOpts.UAStylesheets, sheet)
	}
	if h.uaStylesheets != nil && opts.PDFForms {
		// The styles of form controls follow replaced user agent styles too.
		cascadeOpts.UAStylesheets = append(cascadeOpts.UAStylesheets, cascade.UAStylesheets(true)[1])
	}
	for _, css := range opts.Stylesheets {
		sheet, err := css.stylesheet(ctx, env)
		if err != nil {
			return nil, fmt.Errorf("load stylesheet: %w", err)
		}
		cascadeOpts.UserStylesheets = append(cascadeOpts.UserStylesheets, sheet)
	}
	styleFor, err := cascade.ComputeAll(h.doc, cascadeOpts)
	if err != nil {
		return nil, fmt.Errorf("compute styles: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}

	logging.Progressf("Step 4 - Creating formatting structure")
	getImage := images.NewGetter(ctx, fetcher, opts.Cache.imageCache(), images.Options{
		OptimizeImages: opts.OptimizeImages,
		JPEGQuality:    opts.jpegQuality(),
		DPI:            opts.DPI,
		FontConfig:     fontConfig.config,
		Shaper:         shaper,
		Logger:         opts.Logger,
	})
	builder := &boxes.Builder{
		StyleFor:     styleFor,
		GetImage:     getImage,
		InlineSVG:    svg.NewInlineLoader(ctx, fetcher, getImage, fontConfig.config, shaper, opts.Logger),
		Targets:      collector,
		CounterStyle: env.CounterStyle,
		Shaper:       shaper,
		Logger:       opts.Logger,
	}
	root, err := builder.Build(h.doc)
	if err != nil {
		return nil, fmt.Errorf("build boxes: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}

	logging.Progressf("Step 5 - Creating layout")
	layoutCtx := layout.NewContext(builder)
	layoutCtx.Cancel = ctx
	pages, err := layout.LayoutDocument(h.doc, root, layoutCtx, 0)
	if err != nil {
		return nil, fmt.Errorf("lay out document: %w", err)
	}
	pdfDoc := pdf.NewDocument(pages, h.doc.Metadata(opts.Logger))
	pdfDoc.ColorProfiles = env.ColorProfiles
	// The pages draw the text of their SVG images with the @font-face fonts
	// of the configuration, which it keeps while any of them can be drawn.
	for _, page := range pdfDoc.Pages {
		page.Fetcher = fetcher
		runtime.AddCleanup(page, func(release func()) { release() }, fontConfig.config.Hold())
	}
	doc := newDocument(pdfDoc)
	doc.fetcher = h.fetcher
	doc.budgeted = budgeted
	doc.logger = opts.Logger
	return doc, nil
}

// closeIdle closes the connections that the fetchers of a rendering of h with
// the stylesheets keep for later requests, with the goroutines serving them,
// so that nothing is left open when the rendering ends.
func closeIdle(h *HTML, stylesheets []*CSS) {
	closeIdleFetcher(h.fetcher)
	for _, css := range slices.Concat(h.uaStylesheets, stylesheets) {
		if css != nil {
			closeIdleFetcher(css.fetcher)
		}
	}
}

// WritePDF renders the document and writes it as a PDF file to w.
func (h *HTML) WritePDF(w io.Writer, opts Options) error {
	return h.WritePDFContext(context.Background(), w, opts)
}

// WritePDFContext is WritePDF with a context, which the rendering and the
// writing use as RenderContext and Document.WritePDFContext do.
func (h *HTML) WritePDFContext(ctx context.Context, w io.Writer, opts Options) error {
	doc, err := h.RenderContext(ctx, opts)
	if err != nil {
		return err
	}
	return doc.WritePDFContext(ctx, w, opts)
}

// WriteFile renders the document and writes it as a PDF file at path.
func (h *HTML) WriteFile(path string, opts Options) error {
	return h.WriteFileContext(context.Background(), path, opts)
}

// WriteFileContext is WriteFile with a context, which the rendering and the
// writing use as RenderContext and Document.WriteFileContext do.
func (h *HTML) WriteFileContext(ctx context.Context, path string, opts Options) error {
	doc, err := h.RenderContext(ctx, opts)
	if err != nil {
		return err
	}
	return doc.WriteFileContext(ctx, path, opts)
}
