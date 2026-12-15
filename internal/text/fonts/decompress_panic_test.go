package fonts

import (
	"strings"
	"testing"
)

// A WOFF decoder that panics on a malformed file makes Decompress fail
// instead of crashing the process.
func TestDecompressRecoversFromDecoderPanics(t *testing.T) {
	defer func(f, f2 func([]byte) ([]byte, error)) { parseWOFF, parseWOFF2 = f, f2 }(parseWOFF, parseWOFF2)
	boom := func([]byte) ([]byte, error) { panic("index out of range") }
	parseWOFF, parseWOFF2 = boom, boom
	for _, sig := range []string{"wOFF"} {
		data := append([]byte(sig), make([]byte, 60)...)
		if out, err := Decompress(data); err == nil || out != nil {
			t.Errorf("%s: Decompress = %d bytes, %v; want an error", sig, len(out), err)
		} else if !strings.Contains(err.Error(), "index out of range") {
			t.Errorf("%s: error %v does not come from the decoder", sig, err)
		}
	}
}
