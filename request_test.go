package feedfinder

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type repeatReader byte

func (r repeatReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r)
	}
	return len(p), nil
}

func TestReadBodyLimit(t *testing.T) {
	content, err := readBody(io.LimitReader(repeatReader('a'), maxBodySize))
	assert.NoError(t, err)
	assert.Len(t, content, maxBodySize)

	_, err = readBody(io.LimitReader(repeatReader('a'), maxBodySize+1))
	assert.ErrorIs(t, err, errBodyTooLarge)
}

// TestBodyLimitAppliesToDecompressedBytes guards against gzip bombs: the
// default transport decompresses transparently, so the cap must hold on the
// decoded stream, not the much smaller compressed transfer.
func TestBodyLimitAppliesToDecompressedBytes(t *testing.T) {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	require.NoError(t, err)
	_, err = io.CopyN(zw, repeatReader('a'), 4*maxBodySize)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	payload := buf.Bytes()
	require.Less(t, len(payload), maxBodySize)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	f := Finder{target: target, httpClient: newClient()}

	t.Run("page source", func(t *testing.T) {
		_, err := f.tryPageSource(context.Background())
		assert.ErrorIs(t, err, errBodyTooLarge)
	})
	t.Run("feed url", func(t *testing.T) {
		_, err := f.parseRSSUrl(context.Background(), server.URL+"/feed.xml")
		assert.ErrorIs(t, err, errBodyTooLarge)
	})
}

func TestYouTubeMatcherRejectsOversizedPage(t *testing.T) {
	target, err := url.Parse("http://www.youtube.com:1/@example")
	require.NoError(t, err)
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body:       io.NopCloser(repeatReader('a')), // endless body
			Request:    req,
		}, nil
	})}
	f := Finder{target: target, httpClient: client}

	_, err = f.youtubeMatcher(context.Background())
	assert.ErrorIs(t, err, errBodyTooLarge)
}
