package images

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Getter loads the image at url, or returns nil when it cannot be loaded; the
// failure has been logged and the document is rendered without the image.
// forcedMIME, when set, replaces the media type the server announced. The
// error is non-nil only when fetching failures must stop the rendering.
type Getter func(url, forcedMIME string, orientation Orientation) (Image, error)

type cacheKey struct {
	url         string
	orientation Orientation
	variant     variant
	// fonts is set for SVG images, which are only shared by the renderings
	// that draw their text with the same font configuration: drawing them
	// changes their state, and they are drawn with that configuration
	// locked.
	fonts svgFonts
	// fetcher is the cache identity of the fetcher that loaded the image
	// (see urls.CacheIdentity): renderings share an image only if their
	// fetchers would load the same.
	fetcher any
}

// svgFonts is the font configuration of an SVG image, with the generation
// of its @font-face fonts (see fonts.FontConfiguration.Generation): an image
// may have registered fonts that a later generation forgot.
type svgFonts struct {
	config     *fonts.FontConfiguration
	generation uint64
}

// variant is the part of Options that changes how an image is stored.
type variant struct {
	optimize bool
	quality  int
	dpi      int
}

func (o Options) variant() variant { return variant{o.OptimizeImages, o.JPEGQuality, o.DPI} }

// Cache remembers loaded images, and the failures to load them, by URL,
// orientation and image options, and SVG images also by font configuration.
// The bytes of raster images are kept in a Store until they are written. The zero value is not usable; call NewCache
// or NewCacheWithStore.
type Cache struct {
	mu     sync.Mutex
	images map[cacheKey]Image
	// svgFonts gives, by key without font configuration, the configuration
	// of the SVG image kept for it: only the last one is kept, as renderings
	// often make a configuration of their own, and the images kept for the
	// configurations of earlier renderings, with these configurations, would
	// pile up in a cache shared by every rendering.
	svgFonts map[cacheKey]svgFonts
	store    Store
}

// NewCache returns an empty cache keeping the image bytes in memory.
func NewCache() *Cache { return NewCacheWithStore(NewMemoryStore()) }

// NewCacheWithStore returns an empty cache keeping the image bytes in store.
func NewCacheWithStore(store Store) *Cache {
	return &Cache{images: make(map[cacheKey]Image), svgFonts: make(map[cacheKey]svgFonts), store: store}
}

func (c *Cache) get(k cacheKey) (Image, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	img, ok := c.images[k]
	return img, ok
}

func (c *Cache) put(k cacheKey, img Image) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if k.fonts != (svgFonts{}) {
		shared := k
		shared.fonts = svgFonts{}
		if old, ok := c.svgFonts[shared]; ok && old != k.fonts {
			// The documents drawing the image keep it; the cache forgets
			// it, and its font configuration.
			stale := shared
			stale.fonts = old
			delete(c.images, stale)
		}
		c.svgFonts[shared] = k.fonts
	}
	c.images[k] = img
}

// NewGetter returns a Getter that fetches with fetcher and stores in cache,
// which is created when nil. opts shape how raster images are stored.
func NewGetter(ctx context.Context, fetcher urls.Fetcher, cache *Cache, opts Options) Getter {
	if cache == nil {
		cache = NewCache()
	}
	var owner svgFonts
	if opts.FontConfig != nil {
		owner = svgFonts{opts.FontConfig, opts.FontConfig.Generation()}
	}
	fetcherID := urls.CacheIdentity(fetcher)
	var getter Getter
	// bound keeps the SVG images that the getter returned, bound to the
	// rendering (see bind).
	var mu sync.Mutex
	bound := map[Image]Image{}
	// bind returns an SVG image drawn with the environment of this
	// rendering: the cache may hold an image parsed by another one, which
	// would otherwise load its images with the fetcher of that rendering,
	// log to its logger, and lay out its text with the fonts that later
	// renderings register.
	bind := func(img Image) Image {
		svg, ok := img.(svgImage)
		if !ok {
			return img
		}
		mu.Lock()
		defer mu.Unlock()
		if b, ok := bound[img]; ok {
			return b
		}
		env := SVGEnv{Context: ctx, Fetcher: fetcher, GetImage: getter, Shaper: opts.Shaper, Logger: opts.Logger}
		if opts.FontConfig != nil {
			env.FontConfig = opts.FontConfig.Snapshot()
		}
		b := svg.WithEnv(env)
		bound[img] = b
		return b
	}
	getter = func(url, forcedMIME string, orientation Orientation) (Image, error) {
		key := cacheKey{url, orientation, opts.variant(), svgFonts{}, fetcherID}
		if img, ok := cache.get(key); ok {
			// Without a font configuration the SVG images are cached
			// under this key too, and are bound all the same.
			return bind(img), nil
		}
		svgKey := key
		svgKey.fonts = owner
		if img, ok := cache.get(svgKey); ok {
			return bind(img), nil
		}
		env := SVGEnv{Context: ctx, Fetcher: fetcher, GetImage: getter, FontConfig: opts.FontConfig, Shaper: opts.Shaper, Logger: opts.Logger}
		img, err := load(env, cache.store, url, forcedMIME, orientation, opts)
		if err != nil {
			// A failing store or fetch stops the rendering and is not
			// cached: a later rendering may succeed.
			var se *storeError
			if urls.IsFatal(err) || errors.As(err, &se) {
				return nil, err
			}
			logging.Errorf(opts.Logger, "Failed to load image at %s: %s", logging.Repr(url), err)
			img = nil
		}
		if _, raster := img.(*Raster); img != nil && !raster {
			key = svgKey
		}
		cache.put(key, img)
		return bind(img), nil
	}
	return getter
}

// svgImage is an SVG image, which can be drawn with the environment of
// another rendering.
type svgImage interface {
	Image
	// WithEnv returns the image drawn with env, on a copy of the parsed
	// document of its own.
	WithEnv(env SVGEnv) Image
}

func load(env SVGEnv, store Store, url, forcedMIME string, orientation Orientation, opts Options) (Image, error) {
	resp, err := env.Fetcher.Fetch(env.Context, url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	// A response read from a local file lets unchanged images be read
	// again from that file when they are written.
	var localPath string
	var local os.FileInfo
	if f, ok := resp.Body.(urls.LocalFile); ok {
		var name string
		if name, local = f.LocalFile(); name != "" && local != nil {
			if abs, err := filepath.Abs(name); err == nil {
				localPath = abs
			}
		}
	} else if f, ok := resp.Body.(*os.File); ok {
		if abs, err := filepath.Abs(f.Name()); err == nil {
			localPath = abs
		}
		local, _ = f.Stat()
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	mime := forcedMIME
	if mime == "" {
		mime = resp.MIMEType
	}

	// A file announced as SVG is tried as SVG first; anything else is tried
	// as a bitmap first and as SVG only if that fails.
	var svgErr error
	if mime == "image/svg+xml" {
		var img Image
		if img, svgErr = decodeSVG(data, url, env); svgErr == nil {
			return img, nil
		}
	}
	raster, err := NewRaster(imageID(url, orientation, opts), data, orientation, opts)
	if err == nil {
		if err := raster.moveTo(store, localPath, local); err != nil {
			return nil, &storeError{err}
		}
		return raster, nil
	}
	if mime == "image/svg+xml" {
		return nil, svgErr
	}
	if img, svgErr := decodeSVG(data, url, env); svgErr == nil {
		return img, nil
	}
	return nil, err
}

// storeError reports that the bytes of an image could not be stored.
type storeError struct{ err error }

func (e *storeError) Error() string { return "store image data: " + e.err.Error() }
func (e *storeError) Unwrap() error { return e.err }

// SVGEnv is what an SVG image needs from the document that embeds it: the
// fetcher for the resources it references, the getter for its images and
// the font configuration for its text.
type SVGEnv struct {
	Context  context.Context
	Fetcher  urls.Fetcher
	GetImage Getter
	// FontConfig may be nil, the SVG text then using the system fonts.
	FontConfig *fonts.FontConfiguration
	// Shaper shapes the text; nil chooses the automatic shaper.
	Shaper shape.Shaper
	// Logger receives the messages of the rendering; nil means
	// logging.Logger.
	Logger *slog.Logger
}

// SVGDecoder makes an image from an SVG document found at url.
type SVGDecoder func(data []byte, url string, env SVGEnv) (Image, error)

// errNoSVG is returned for SVG documents when no decoder is registered.
var errNoSVG = errors.New("SVG images are not supported")

var decodeSVG SVGDecoder = func([]byte, string, SVGEnv) (Image, error) { return nil, errNoSVG }

// RegisterSVGDecoder sets the decoder of SVG images. The package that draws
// SVG documents registers itself, as it depends on this one.
func RegisterSVGDecoder(d SVGDecoder) { decodeSVG = d }

// imageID names an image after its URL, and after its orientation and image
// options when they differ from the defaults, so that each variant has its
// own XObject.
func imageID(url string, orientation Orientation, opts Options) string {
	key := url
	if orientation != OrientationFromImage {
		key = fmt.Sprintf("%s\x00%s", url, orientation)
	}
	if v := opts.variant(); v != (variant{}) {
		key = fmt.Sprintf("%s\x00%t,%d,%d", key, v.optimize, v.quality, v.dpi)
	}
	sum := md5.Sum([]byte(key))
	return hex.EncodeToString(sum[:])
}
