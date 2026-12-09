package client

import (
	"bytes"
	"compress/gzip"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadMaybeCompressedBodyRejectsOversizedGzipBomb(t *testing.T) {
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	chunk := bytes.Repeat([]byte("A"), 1<<20)
	for i := 0; i < 9; i++ {
		if _, err := zw.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/clients/v2/rpc", bytes.NewReader(compressed.Bytes()))
	req.Header.Set("Content-Encoding", "gzip")
	if _, err := readMaybeCompressedBody(req); !errors.Is(err, errAgentBodyTooLarge) {
		t.Fatalf("expected errAgentBodyTooLarge, got %v", err)
	}
}
