package pdfgen

import "github.com/tomasweigenast/pdfgen/internal/images"

// Cache keeps in memory the images that renderings load, so that the
// renderings sharing it fetch and decode each image only once. Images are
// kept by URL and orientation, with the image options of the rendering
// that loaded them first. A Cache can be used by several renderings at the
// same time. Create one with NewCache.
type Cache struct {
	images *images.Cache
}

// NewCache returns an empty cache.
func NewCache() *Cache { return &Cache{images: images.NewCache()} }

// imageCache returns the cache of images to use, nil for a new cache.
func (c *Cache) imageCache() *images.Cache {
	if c == nil {
		return nil
	}
	return c.images
}
