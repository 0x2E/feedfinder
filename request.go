package feedfinder

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

// maxBodySize caps how much of a response body is read. Pages and feeds are
// untrusted remote input, and the default transport decompresses gzip
// transparently, so without a cap a small gzip bomb is read into memory in
// full. Real pages and feeds stay well below this.
const maxBodySize = 16 << 20

var errBodyTooLarge = fmt.Errorf("response body exceeds %d MiB limit", maxBodySize>>20)

// readBody reads at most maxBodySize bytes and fails rather than truncating,
// since a truncated page or feed would only produce a misleading parse error.
func readBody(r io.Reader) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(r, maxBodySize+1))
	if err != nil {
		return nil, err
	}
	if len(content) > maxBodySize {
		return nil, errBodyTooLarge
	}
	return content, nil
}

type transportOptionFunc func(transport *http.Transport)

func newClient(options ...transportOptionFunc) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true
	transport.ForceAttemptHTTP2 = true

	for _, optionFunc := range options {
		optionFunc(transport)
	}

	return &http.Client{
		Transport: transport,
		Timeout:   1 * time.Minute,
	}
}
