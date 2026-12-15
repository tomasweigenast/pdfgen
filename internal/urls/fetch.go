package urls

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Fetcher retrieves the resources a document refers to.
//
// An implementation returns an error for a resource it cannot provide.
// Callers treat the error as non-fatal, warning and carrying on, unless
// IsFatal reports that it must stop the rendering. Implementations backing a
// custom scheme may call RegisterHierarchicalScheme so that relative
// references resolve against its URLs.
type Fetcher interface {
	Fetch(ctx context.Context, url string, headers http.Header) (*Response, error)
}

// Response is a fetched resource. The caller closes Body.
type Response struct {
	// URL is the address the content came from, after any redirects.
	URL string
	// Status is the HTTP status code, or 200 for other schemes.
	Status int
	Header http.Header
	// MIMEType is the media type without parameters, in lower case. It is
	// "text/plain" when the source does not say.
	MIMEType string
	// Encoding is the charset parameter of the content type, if any.
	Encoding string
	// RedirectedTo is set when at least one redirect was followed; it
	// holds the final URL, the same as URL.
	RedirectedTo string
	Body         io.ReadCloser
}

// FetchError reports that a resource could not be fetched. The document is
// rendered without it.
type FetchError struct {
	URL string
	Err error
}

func (e *FetchError) Error() string { return e.Err.Error() }
func (e *FetchError) Unwrap() error { return e.Err }

// FatalError reports a fetch failure that must stop the rendering, as
// requested with DefaultFetcher.FailOnErrors.
type FatalError struct {
	URL string
	Err error
}

func (e *FatalError) Error() string { return fmt.Sprintf("Error fetching %q", e.URL) }
func (e *FatalError) Unwrap() error { return e.Err }

// IsFatal reports whether err, or an error it wraps, stops the rendering.
func IsFatal(err error) bool {
	var fatal *FatalError
	return errors.As(err, &fatal)
}

// HTTPError is returned for an HTTP response whose status is not 2xx.
type HTTPError struct {
	Status int
	URL    string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("HTTP Error %d: %s", e.Status, http.StatusText(e.Status))
}

// UserAgent is the default value of the User-Agent request header.
const UserAgent = "pdfgen"

// DefaultFetcher fetches file:, http:, https: and data: URLs. Other schemes,
// FTP included, are rejected with an error.
type DefaultFetcher struct {
	// Timeout bounds connecting, waiting for the response headers and
	// each wait for more of the body, like a socket timeout: a body that
	// keeps arriving may take longer in total. Zero or less means no limit.
	Timeout time.Duration
	// TLSConfig configures HTTPS connections; nil uses the defaults.
	TLSConfig *tls.Config
	// Header holds request headers added to the defaults (User-Agent,
	// Accept and Accept-Encoding).
	Header http.Header
	// AllowedProtocols lists the schemes that may be fetched, compared
	// case-insensitively. Nil allows all of them; an empty slice, none.
	AllowedProtocols []string
	// AllowRedirects makes HTTP redirects be followed. Otherwise a
	// redirect is an error.
	AllowRedirects bool
	// FailOnErrors makes every error a *FatalError.
	FailOnErrors bool
	// BlockPrivateNetworks refuses HTTP connections to loopback, private,
	// link-local (such as the 169.254.169.254 metadata service), shared
	// (100.64.0.0/10), multicast and unspecified addresses, so that a
	// document cannot make the renderer reach the machine or network it
	// runs on. The check is made on the address being dialled, after name
	// resolution, so that it also holds for redirects and for names that
	// resolve differently from one lookup to the next. The proxy of the
	// environment (HTTP_PROXY, HTTPS_PROXY) is not used while it is set.
	// It does not restrict file: URLs; use AllowedProtocols for that.
	// NewDefaultFetcher sets it.
	BlockPrivateNetworks bool

	// maxDuration bounds the whole of an HTTP fetch, from the request to
	// the end of the body, whose bytes Timeout bounds only one wait at a
	// time. Zero means no limit.
	maxDuration time.Duration
	// proxy chooses the proxy of a request, like http.Transport.Proxy.
	// Nil uses the proxy of the environment, unless private networks
	// are blocked: then no proxy is used.
	proxy func(*http.Request) (*url.URL, error)
	// fileRoot, when set, is the only folder that file: URLs may name:
	// files outside it, also through symbolic links, are refused.
	fileRoot string

	once   sync.Once
	client *http.Client
}

// NewDefaultFetcher returns a fetcher with a 10 second timeout that follows
// redirects, and whose HTTP fetches take at most DefaultMaxDuration.
func NewDefaultFetcher() *DefaultFetcher {
	return &DefaultFetcher{Timeout: 10 * time.Second, AllowRedirects: true, BlockPrivateNetworks: true, maxDuration: DefaultMaxDuration}
}

// DefaultMaxDuration is the longest an HTTP fetch of NewDefaultFetcher may
// take in total: a server that sends a byte now and then, each within
// Timeout, must not hold the rendering for hours. Resources of documents
// arrive in a few seconds even on slow links.
const DefaultMaxDuration = 60 * time.Second

// errFetchTooLong is returned when an HTTP fetch takes longer than its
// maximum duration.
var errFetchTooLong = errors.New("the fetch took too long")

// maxRedirects and maxRepeats bound a redirect chain and the number of times
// it may come back to the same URL.
const (
	maxRedirects = 10
	maxRepeats   = 4
)

// envProxy is the proxy of the environment. It is a variable only so that
// tests can replace it.
var envProxy = http.ProxyFromEnvironment

func (f *DefaultFetcher) httpClient() *http.Client {
	f.once.Do(func() {
		dialer := &net.Dialer{Timeout: f.Timeout}
		dial := dialer.DialContext
		proxy := f.proxy
		if f.BlockPrivateNetworks {
			// The check is made on the dialled address. Through a proxy,
			// that is the proxy's: the proxy of the environment is not
			// used, and a proxy set on the fetcher is trusted, the hosts
			// it is asked for being checked before the request instead.
			checked := *dialer
			checked.Control = func(_, address string, _ syscall.RawConn) error {
				return blockedAddress(address)
			}
			dial = checked.DialContext
			if proxy != nil {
				var proxies sync.Map
				explicit := proxy
				proxy = func(req *http.Request) (*url.URL, error) {
					u, err := explicit(req)
					if u == nil || err != nil {
						return u, err
					}
					if err := checkHost(req.Context(), req.URL); err != nil {
						return nil, err
					}
					proxies.Store(canonicalAddr(u), true)
					return u, nil
				}
				dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
					if _, ok := proxies.Load(addr); ok {
						return dialer.DialContext(ctx, network, addr)
					}
					return checked.DialContext(ctx, network, addr)
				}
			}
		} else if proxy == nil {
			proxy = func(req *http.Request) (*url.URL, error) { return envProxy(req) }
		}
		transport := &http.Transport{
			Proxy:                 proxy,
			DialContext:           dial,
			TLSClientConfig:       f.TLSConfig,
			TLSHandshakeTimeout:   f.Timeout,
			ResponseHeaderTimeout: f.Timeout,
			ForceAttemptHTTP2:     true,
			// A connection kept for the next request of a rendering keeps two
			// goroutines and a socket; the renderings close them when they end
			// (see CloseIdle), and this bounds how long a connection that
			// nothing closes may stay open.
			IdleConnTimeout: idleConnTimeout,
		}
		f.client = &http.Client{Transport: transport, CheckRedirect: f.checkRedirect}
	})
	return f.client
}

// idleConnTimeout is how long an unused HTTP connection stays open, the
// value of http.DefaultTransport.
const idleConnTimeout = 90 * time.Second

// CloseIdle closes the HTTP connections that f keeps open for later requests,
// when f is a *DefaultFetcher, so that a rendering leaves no connection, nor
// the goroutines that serve it, behind. The requests in progress are not
// affected, and later ones open new connections.
func CloseIdle(f Fetcher) {
	if d, ok := Unwrap(f).(*DefaultFetcher); ok && d != nil {
		d.httpClient().CloseIdleConnections()
	}
}

func (f *DefaultFetcher) checkRedirect(req *http.Request, via []*http.Request) error {
	if !f.AllowRedirects {
		return http.ErrUseLastResponse
	}
	if !f.protocolAllowed(req.URL.Scheme) {
		return fmt.Errorf("redirect to a URI that uses a disallowed protocol: %s", req.URL)
	}
	prev := via[len(via)-1].URL
	if strings.EqualFold(prev.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("redirect from HTTPS to an insecure URI: %s", req.URL)
	}
	if origin(req.URL) != origin(via[0].URL) {
		// The headers of the caller are meant for the server it asked:
		// net/http forwards them all, credentials aside, to whatever host
		// a redirect names.
		custom, _ := req.Context().Value(customHeadersKey{}).([]string)
		for _, k := range custom {
			req.Header.Del(k)
		}
		setDefaultHeaders(req.Header)
	}
	target := req.URL.String()
	seen := map[string]int{target: 1}
	for _, r := range via[1:] {
		seen[r.URL.String()]++
	}
	if seen[target] >= maxRepeats || len(seen) >= maxRedirects {
		return errors.New("redirect error: infinite loop detected")
	}
	return nil
}

func (f *DefaultFetcher) protocolAllowed(scheme string) bool {
	return f.AllowedProtocols == nil || slices.ContainsFunc(f.AllowedProtocols, func(p string) bool {
		return strings.EqualFold(p, scheme)
	})
}

// blockedV4 lists the IPv4 ranges, besides loopback, private, link-local,
// multicast and unspecified, that are not public unicast: "this network"
// (RFC 1122), shared address space (RFC 6598), IETF protocol assignments
// (RFC 6890), benchmarking (RFC 2544) and reserved, broadcast included
// (RFC 1112).
var blockedV4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

var (
	// IPv6 ranges that carry an IPv4 address, which is what the packets
	// reach: NAT64 (RFC 6052, RFC 8215), 6to4 (RFC 3056) and IPv4-compatible
	// addresses (RFC 4291 §2.5.5.1).
	nat64     = netip.MustParsePrefix("64:ff9b::/96")
	nat64104  = netip.MustParsePrefix("64:ff9b:1::/48")
	sixToFour = netip.MustParsePrefix("2002::/16")
	v4Compat  = netip.MustParsePrefix("::/96")
	// Teredo (RFC 4380) hides its IPv4 server and client addresses, so it
	// is refused whole.
	teredo = netip.MustParsePrefix("2001::/32")
)

// embeddedIPv4 returns the IPv4 address that an IPv6 address of a
// translation or tunnelling range stands for.
func embeddedIPv4(ip netip.Addr) (netip.Addr, bool) {
	b := ip.As16()
	switch {
	case nat64.Contains(ip), nat64104.Contains(ip), v4Compat.Contains(ip) && !ip.IsUnspecified() && !ip.IsLoopback():
		return netip.AddrFrom4([4]byte(b[12:16])), true
	case sixToFour.Contains(ip):
		return netip.AddrFrom4([4]byte(b[2:6])), true
	}
	return netip.Addr{}, false
}

// blockedAddress returns an error when address, an IP and port as dialled,
// is not a public unicast address. IPv4 addresses mapped into or embedded
// in IPv6 are judged as IPv4.
func blockedAddress(address string) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("refusing to connect to %s: not an IP address", address)
	}
	ip := ap.Addr().Unmap()
	if v4, ok := embeddedIPv4(ip); ok {
		ip = v4
	}
	blocked := ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() ||
		ip.IsMulticast() || teredo.Contains(ip) ||
		slices.ContainsFunc(blockedV4, func(p netip.Prefix) bool { return p.Contains(ip) })
	if blocked {
		return fmt.Errorf("refusing to connect to %s: private network address", address)
	}
	return nil
}

// checkHost returns an error when the host of u is, or resolves to, an
// address that blockedAddress refuses. It is used for requests sent
// through a proxy, which resolves the name again: a name that resolves
// differently from one lookup to the next can still reach a private
// address through it.
func checkHost(ctx context.Context, u *url.URL) error {
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "80"
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return blockedAddress(netip.AddrPortFrom(ip, 0).String())
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if err := blockedAddress(net.JoinHostPort(ip.String(), port)); err != nil {
			return err
		}
	}
	return nil
}

// canonicalAddr returns the host:port that the transport dials for a proxy
// URL.
func canonicalAddr(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443", "socks5": "1080", "socks5h": "1080"}[u.Scheme]
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// Fetch implements Fetcher.
func (f *DefaultFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*Response, error) {
	resp, err := f.fetch(ctx, url, headers)
	if err != nil {
		if f.FailOnErrors {
			return nil, &FatalError{URL: url, Err: err}
		}
		return nil, &FetchError{URL: url, Err: err}
	}
	return resp, nil
}

func (f *DefaultFetcher) fetch(ctx context.Context, url string, headers http.Header) (*Response, error) {
	scheme := Scheme(url)
	if scheme == "" {
		return nil, fmt.Errorf("not an absolute URI: %s", url)
	}
	if !f.protocolAllowed(scheme) {
		return nil, fmt.Errorf("URI uses disallowed protocol: %s", url)
	}
	switch scheme {
	case "file":
		return fetchFile(url, f.fileRoot)
	case "data":
		return fetchData(url)
	case "http", "https":
		return f.fetchHTTP(ctx, IRIToURI(url), headers)
	case "ftp":
		return nil, fmt.Errorf("FTP is not supported: %s", url)
	}
	return nil, fmt.Errorf("unknown url type: %s", scheme)
}

func (f *DefaultFetcher) fetchHTTP(ctx context.Context, url string, headers http.Header) (*Response, error) {
	var cancel context.CancelFunc
	if f.maxDuration > 0 {
		ctx, cancel = context.WithTimeoutCause(ctx, f.maxDuration, errFetchTooLong)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	setDefaultHeaders(req.Header)
	var custom []string
	for _, h := range []http.Header{f.Header, headers} {
		for k, v := range h {
			k = http.CanonicalHeaderKey(k)
			req.Header[k] = slices.Clone(v)
			custom = append(custom, k)
		}
	}
	if len(custom) > 0 {
		req = req.WithContext(context.WithValue(req.Context(), customHeadersKey{}, custom))
	}

	resp, err := f.httpClient().Do(req)
	if err != nil {
		if errors.Is(context.Cause(ctx), errFetchTooLong) {
			err = errFetchTooLong
		}
		cancel()
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		cancel()
		return nil, &HTTPError{Status: resp.StatusCode, URL: url}
	}

	body := decodeBody(newIdleBody(ctx, resp.Body, f.Timeout, cancel), resp.Header.Get("Content-Encoding"))
	resp.Header.Del("Content-Encoding")
	out := &Response{
		URL:    resp.Request.URL.String(),
		Status: resp.StatusCode,
		Header: resp.Header,
		Body:   body,
	}
	out.MIMEType, out.Encoding = parseContentType(resp.Header.Get("Content-Type"))
	if out.URL != url {
		out.RedirectedTo = out.URL
	}
	return out, nil
}

// setDefaultHeaders sets the headers that every request carries unless the
// caller replaces them.
func setDefaultHeaders(h http.Header) {
	h.Set("User-Agent", UserAgent)
	h.Set("Accept", "*/*")
	h.Set("Accept-Encoding", "gzip")
}

// customHeadersKey is the context key of the names of the headers that the
// caller added to a request.
type customHeadersKey struct{}

// origin returns the scheme, host and port of an HTTP URL.
func origin(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(canonicalAddr(u))
}

// parseContentType splits a Content-Type value into its lower-cased media
// type, "text/plain" when absent or malformed, and its charset parameter.
func parseContentType(value string) (mimeType, charset string) {
	mt, params, err := mime.ParseMediaType(value)
	if err != nil || !strings.Contains(mt, "/") {
		return "text/plain", ""
	}
	return mt, params["charset"]
}

// errBodyTimeout is returned when no body bytes arrive within the timeout.
var errBodyTimeout = errors.New("timed out reading the response body")

// idleBody cancels the request when a read waits longer than timeout, so a
// server that stalls after the headers cannot hang the caller. Only the time
// spent inside Read counts: a caller may pause between reads for as long as
// it likes. Closing it releases the request.
type idleBody struct {
	// ctx is the context of the request, whose cause tells a fetch that
	// took too long from other cancellations.
	ctx     context.Context
	src     io.ReadCloser
	timeout time.Duration
	cancel  context.CancelFunc
	timer   *time.Timer

	mu      sync.Mutex
	reading bool
	expired bool
	// deadline is when the read in progress times out. A callback of the
	// timer that was armed for an earlier read and runs late finds it in
	// the future and does nothing.
	deadline time.Time
}

func newIdleBody(ctx context.Context, src io.ReadCloser, timeout time.Duration, cancel context.CancelFunc) *idleBody {
	b := &idleBody{ctx: ctx, src: src, timeout: timeout, cancel: cancel}
	if timeout > 0 {
		b.timer = time.AfterFunc(timeout, b.expire)
		b.timer.Stop()
	}
	return b
}

// expire cancels the request if a read is still waiting past its deadline;
// a timer that fires just after the read returned, or whose callback runs
// late into the next read, does nothing.
func (b *idleBody) expire() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.reading && !time.Now().Before(b.deadline) {
		b.expired = true
		b.cancel()
	}
}

func (b *idleBody) setReading(reading bool) {
	b.mu.Lock()
	b.reading = reading
	if reading {
		// Set before the timer is armed, so that it never fires before
		// the deadline.
		b.deadline = time.Now().Add(b.timeout)
	}
	b.mu.Unlock()
}

func (b *idleBody) Read(p []byte) (int, error) {
	if b.timer == nil {
		n, err := b.src.Read(p)
		return n, b.tooLong(err)
	}
	b.setReading(true)
	b.timer.Reset(b.timeout)
	n, err := b.src.Read(p)
	b.timer.Stop()
	b.setReading(false)
	if err != nil && err != io.EOF {
		b.mu.Lock()
		if b.expired {
			err = errBodyTimeout
		}
		b.mu.Unlock()
	}
	return n, b.tooLong(err)
}

// tooLong returns errFetchTooLong for a read error caused by the end of
// the time allowed for the whole fetch.
func (b *idleBody) tooLong(err error) error {
	if err != nil && err != io.EOF && b.ctx != nil && errors.Is(context.Cause(b.ctx), errFetchTooLong) {
		return errFetchTooLong
	}
	return err
}

func (b *idleBody) Close() error {
	if b.timer != nil {
		b.timer.Stop()
	}
	err := b.src.Close()
	b.cancel()
	return err
}

// maxDecodedBody bounds the size of an HTTP response body once its content
// coding is undone. It is a variable only so that tests can lower it.
// Deflate inflates up to about 1000 times, so without it a body of a few
// megabytes expands to gigabytes in memory, and a server can stream a body
// that never ends to a consumer that reads it whole. 256 MiB is far above
// any stylesheet, image or attachment a page uses.
var maxDecodedBody int64 = 256 << 20

var errBodyTooLarge = errors.New("response body is too large")

// decodeBody undoes a gzip content coding and bounds the size of the result
// by maxDecodedBody. Any other coding is left as is. The decoder starts
// reading on first use, so an empty body is not an error until it is read.
func decodeBody(body io.ReadCloser, coding string) io.ReadCloser {
	if coding == "gzip" {
		return &decodedBody{src: body, open: func(r io.Reader) (io.Reader, error) { return gzip.NewReader(r) }}
	}
	return &decodedBody{src: body, open: func(r io.Reader) (io.Reader, error) { return r, nil }}
}

type decodedBody struct {
	src  io.ReadCloser
	open func(io.Reader) (io.Reader, error)
	r    io.Reader
	err  error
	n    int64
}

func (d *decodedBody) Read(p []byte) (int, error) {
	if d.r == nil && d.err == nil {
		d.r, d.err = d.open(d.src)
		if d.err == io.EOF {
			d.err = io.ErrUnexpectedEOF
		}
	}
	if d.err != nil {
		return 0, d.err
	}
	n, err := d.r.Read(p)
	if d.n += int64(n); d.n > maxDecodedBody {
		n -= int(d.n - maxDecodedBody)
		d.n = maxDecodedBody
		d.err = errBodyTooLarge
		return n, d.err
	}
	return n, err
}

func (d *decodedBody) Close() error { return d.src.Close() }

func fetchFile(url, root string) (*Response, error) {
	u, err := split(url)
	if err != nil {
		return nil, err
	}
	if u.netloc != "" && !strings.EqualFold(u.netloc, "localhost") {
		return nil, fmt.Errorf("file URL has a remote host: %s", url)
	}
	path := Unquote(u.path)
	if runtime.GOOS == "windows" && len(path) >= 3 && path[0] == '/' && path[2] == ':' {
		path = path[1:]
	}
	path = filepath.FromSlash(path)
	if runtime.GOOS == "windows" && isUNCPath(path) {
		// Opening a share makes Windows authenticate to its host with the
		// user's credentials, which a document must not be able to trigger.
		return nil, fmt.Errorf("file URL names a network share: %s", url)
	}
	if root != "" {
		if path, err = confine(path, root); err != nil {
			return nil, err
		}
	}
	// The type is checked on the open descriptor: openFile never blocks, so
	// a FIFO without a writer cannot hang the rendering.
	file, err := openFile(path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	switch {
	case err != nil:
	case info.IsDir():
		err = fmt.Errorf("%s is a directory", path)
	case !info.Mode().IsRegular():
		// Devices, pipes and sockets may never end or block: a document
		// has no reason to read them.
		err = fmt.Errorf("%s is not a regular file", path)
	}
	if err == nil && info.Size() > maxDecodedBody {
		// Consumers read a body whole: a document must not make the
		// renderer load a disk image or a sparse file into memory.
		err = fmt.Errorf("%s is too large: %d bytes", path, info.Size())
	}
	if err != nil {
		file.Close()
		return nil, err
	}

	mimeType := "text/plain"
	if t := mime.TypeByExtension(filepath.Ext(path)); t != "" {
		mimeType, _, _ = strings.Cut(t, ";")
	}
	header := http.Header{}
	header.Set("Content-Type", mimeType)
	header.Set("Content-Length", fmt.Sprint(info.Size()))
	header.Set("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))
	body := &fileBody{decodedBody: decodedBody{src: file, open: func(r io.Reader) (io.Reader, error) { return r, nil }}, file: file, info: info}
	return &Response{URL: url, Status: http.StatusOK, Header: header, MIMEType: mimeType, Body: body}, nil
}

// fileBody is the body of a regular file, bounded like an HTTP body in case
// the file grows while it is read.
type fileBody struct {
	decodedBody
	file *os.File
	info os.FileInfo
}

func (b *fileBody) LocalFile() (string, os.FileInfo) { return b.file.Name(), b.info }

// confine returns the real path of path, with its symbolic links
// resolved, or an error if that is not inside the folder root. A link
// changed between this check and the opening of the file can still lead
// outside: the root guards against documents, not against writers of the
// folder.
func confine(path, root string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(realRoot, real); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%s is outside the allowed folder", path)
	}
	return real, nil
}

// isUNCPath reports whether a Windows path names a network share or a
// device namespace (\\server\share, \\?\..., \\.\..., \??\...), with either
// kind of slash.
func isUNCPath(path string) bool {
	p := strings.ReplaceAll(path, "/", `\`)
	// \??\ is passed through as an NT object path, where \??\UNC\ is a
	// share as well.
	return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, `\??\`)
}

// fetchData decodes a data: URL (RFC 2397). Percent escapes are decoded even
// in base64 payloads, and characters outside the base64 alphabet, such as
// line breaks, are ignored.
func fetchData(url string) (*Response, error) {
	rest := url[len("data:"):]
	mediaType, payload, ok := strings.Cut(rest, ",")
	if !ok {
		return nil, fmt.Errorf("malformed data URL: missing comma")
	}
	data := unquoteBytes(payload)
	if n := len(mediaType) - len(";base64"); n >= 0 && strings.EqualFold(mediaType[n:], ";base64") {
		mediaType = mediaType[:n]
		var err error
		if data, err = decodeBase64(data); err != nil {
			return nil, err
		}
	}
	if mediaType == "" {
		mediaType = "text/plain;charset=US-ASCII"
	}
	header := http.Header{}
	header.Set("Content-Type", mediaType)
	header.Set("Content-Length", fmt.Sprint(len(data)))
	mimeType, charset := parseContentType(mediaType)
	return &Response{
		URL:      url,
		Status:   http.StatusOK,
		Header:   header,
		MIMEType: mimeType,
		Encoding: charset,
		Body:     io.NopCloser(strings.NewReader(string(data))),
	}, nil
}

func decodeBase64(data []byte) ([]byte, error) {
	clean := make([]byte, 0, len(data))
	for _, c := range data {
		if isASCIILetter(c) || '0' <= c && c <= '9' || c == '+' || c == '/' {
			clean = append(clean, c)
		}
	}
	out := make([]byte, base64.RawStdEncoding.DecodedLen(len(clean)))
	n, err := base64.RawStdEncoding.Decode(out, clean)
	if err != nil {
		return nil, fmt.Errorf("malformed base64 data: %w", err)
	}
	return out[:n], nil
}

// LocalFile is implemented by the body of a file: URL fetched by a
// DefaultFetcher. It names the file and describes it as it was opened, so
// that a consumer can read it again later and check it did not change. A
// body that wraps others may implement it and return "" and nil when it is
// not a local file.
type LocalFile interface {
	LocalFile() (path string, info os.FileInfo)
}
