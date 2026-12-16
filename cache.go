package pdfgen

import (
	"os"
	"path/filepath"

	"github.com/tomasweigenast/pdfgen/internal/images"
)

// Cache keeps the images that renderings load, so that the renderings
// sharing it fetch and decode each image only once. Images are kept by URL,
// orientation and image options (OptimizeImages, JPEGQuality and DPI): a
// rendering asking for other image options loads its own copy. They are also
// kept by fetcher: a rendering gets an image only if it was loaded by the
// same fetcher, or by a DefaultFetcher with the same settings and headers,
// for a document allowed to load the same resources.
//
// A cache keeps its images until it is no longer referenced: its memory
// grows with the number of different images that the renderings sharing it
// load.
//
// A Cache can be shared by several renderings, including renderings running
// at the same time in different goroutines. Create one with NewCache, which
// keeps everything in memory, or NewDiskCache, which keeps the bytes of the
// images in files until the PDF is written.
type Cache struct {
	images *images.Cache
	disk   *images.DiskStore
	// dir is the folder given to NewDiskCache, holding the folder of disk.
	dir string
}

// CacheOption adjusts a Cache. This version defines none: the parameter of
// NewCache and NewDiskCache lets later versions add options, such as a
// bound on the memory of the cache, without changing their signatures.
type CacheOption func(*cacheConfig)

// cacheConfig collects the options of a cache.
type cacheConfig struct{}

func newCacheConfig(opts []CacheOption) *cacheConfig {
	c := &cacheConfig{}
	for _, o := range opts {
		if o != nil {
			o(c)
		}
	}
	return c
}

// NewCache returns an empty cache kept in memory.
func NewCache(o ...CacheOption) *Cache {
	_ = newCacheConfig(o)
	return &Cache{images: images.NewCache()}
}

// NewDiskCache returns an empty cache that writes the bytes of the images in
// files of a new folder inside dir, which is created if needed, and keeps the
// rest in memory. Images read unchanged from local files are not copied:
// their file is read again when the PDF is written. Call Close to remove the
// files.
//
// Each cache has a folder of its own, so that several caches can share dir,
// in this or in other processes, and a folder left by a cache that was not
// closed is never read: the images that it holds may have changed since.
func NewDiskCache(dir string, o ...CacheOption) (*Cache, error) {
	_ = newCacheConfig(o)
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// Only the owner reads what the cache holds: the decoded images of the
	// documents.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	own, err := os.MkdirTemp(dir, "pdfgen-cache-*")
	if err != nil {
		return nil, err
	}
	disk, err := images.NewDiskStore(own)
	if err != nil {
		_ = os.Remove(own)
		return nil, err
	}
	return &Cache{images: images.NewCacheWithStore(disk), disk: disk, dir: dir}, nil
}

// Close removes the files that the cache wrote, and its folders if they are
// left empty. Errors while removing them are ignored. Close does nothing for a
// memory cache, and can be called more than once. Renderings using the cache
// must not run during or after Close, and the documents rendered with a disk
// cache read the bytes of their images from its files when they are
// written: close the cache once they have been written.
func (c *Cache) Close() error {
	if c == nil || c.disk == nil {
		return nil
	}
	err := c.disk.Close()
	// Fails, as it should, while other caches keep their folders in it.
	_ = os.Remove(c.dir)
	return err
}

// imageCache returns the cache of images to use, nil for a new cache.
func (c *Cache) imageCache() *images.Cache {
	if c == nil {
		return nil
	}
	return c.images
}
