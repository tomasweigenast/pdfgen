package images

import (
	"context"
	"testing"
)

func TestPreparedImagesEmbedTheSameData(t *testing.T) {
	resources := map[string]fakeResource{
		"a.png": {"image/png", readResource(t, "pattern.png"), nil},
		"b.png": {"image/png", readResource(t, "pattern.palette.png"), nil},
		"c.png": {"image/png", readResource(t, "logo_small.png"), nil},
	}
	for _, ratio := range []float64{1, 0.5} {
		for url := range resources {
			get := func() *Raster {
				f := &fakeFetcher{resources: resources}
				return getRaster(t, NewGetter(context.Background(), f, nil, Options{}), url)
			}
			want := writeEmbedded(t, embed(t, get(), false, ratio))
			prepared := get()
			if err := prepared.Prepare(nil, ratio); err != nil {
				t.Fatal(err)
			}
			if got := writeEmbedded(t, embed(t, prepared, false, ratio)); string(got) != string(want) {
				t.Errorf("%s at %g: the prepared image embeds other data", url, ratio)
			}
		}
	}
}
