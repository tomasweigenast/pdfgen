package pdfgen

import "github.com/tomasweigenast/pdfgen/internal/images"

// Cache keeps the images that renderings load, so that the renderings
// sharing it fetch and decode each image only once. Images are kept by URL,
// orientation and image options (OptimizeImages, JPEGQuality and DPI): a
// rendering asking for other image options loads its own copy.
//
// A Cache can be shared by several renderings, including renderings running
// at the same time in different goroutines. Create one with NewCache, which
// keeps everything in memory, or NewDiskCache, which keeps the bytes of the
// images in files until the PDF is written.
type Cache struct {
	images *images.Cache
	disk   *images.DiskStore
}

// NewCache returns an empty cache kept in memory.
func NewCache() *Cache { return &Cache{images: images.NewCache()} }

// NewDiskCache returns an empty cache that writes the bytes of the images in
// files of dir, created if needed, and keeps the rest in memory. Images read
// unchanged from local files are not copied: their file is read again when
// the PDF is written. Call Close to remove the files.
func NewDiskCache(dir string) (*Cache, error) {
	disk, err := images.NewDiskStore(dir)
	if err != nil {
		return nil, err
	}
	return &Cache{images: images.NewCacheWithStore(disk), disk: disk}, nil
}

// Close removes the files that the cache wrote, and its folder if it is left
// empty. Errors while removing them are ignored. Close does nothing for a
// memory cache, and can be called more than once. Renderings using the cache
// must not run during or after Close.
func (c *Cache) Close() error {
	if c == nil || c.disk == nil {
		return nil
	}
	return c.disk.Close()
}

// imageCache returns the cache of images to use, nil for a new cache.
func (c *Cache) imageCache() *images.Cache {
	if c == nil {
		return nil
	}
	return c.images
}
