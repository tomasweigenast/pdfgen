package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestDeviceCMYKWithProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, "PP\nPP", `
		<style>
		  @color-profile device-cmyk {
		    src: url(cmyk.icc);
		    components: C, M, Y, K;
		  }
		  @page { size: 2px }
		  html, body { height: 100%; margin: 0 }
		  html { background: device-cmyk(0.8 0.6 0.4 0.2) }
		</style>
		<body>`)
}

func TestDeviceCMYKWithoutProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, "QQ\nQQ", `
		<style>
		  @page { size: 2px }
		  html, body { height: 100%; margin: 0 }
		  html { background: device-cmyk(0.8 0.6 0.4 0.2) }
		</style>
		<body>`)
}

func TestCustomCMYKWithProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, "PP\nPP", `
		<style>
		  @color-profile --custom-cmyk {
		    src: url(cmyk.icc);
		    components: C, M, Y, K;
		  }
		  @page { size: 2px }
		  html, body { height: 100%; margin: 0 }
		  html { background: color(--custom-cmyk 0.8 0.6 0.4 0.2) }
		</style>
		<body>`)
}

func TestCMYKImageWithoutProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, "QQ\nQQ", `
		<style>
		  @page { size: 2px }
		  img { display: block; }
		</style>
		<img src="cmyk_without_icc.jpg">`)
}

func TestCMYKImageWithExternalProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, "PP\nPP", `
		<style>
		  @color-profile device-cmyk {
		    src: url(cmyk.icc);
		    components: C, M, Y, K;
		  }
		  @page { size: 2px }
		  img { display: block; }
		</style>
		<img src="cmyk_without_icc.jpg">`)
}

func TestCMYKImageWithEmbeddedProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, "QQ\nQQ", `
		<style>
		  @page { size: 2px }
		  img { display: block; }
		</style>
		<img src="cmyk_with_icc.jpg">`)
}
