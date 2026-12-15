package urls

import "encoding/base64"

func encodeBase64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// loopbackFetcher returns a default fetcher that may reach the test servers,
// which listen on the loopback address that NewDefaultFetcher refuses.
func loopbackFetcher() *DefaultFetcher {
	f := NewDefaultFetcher()
	f.BlockPrivateNetworks = false
	return f
}
