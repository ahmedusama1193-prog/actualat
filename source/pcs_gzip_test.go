package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"testing"
)

// PCS بيبعت gzip من غير Content-Encoding: لازم يتقري
func TestPCSBodyGzip(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte(`{"data":[{"id":"x","name":"AL-Marsa"}]}`))
	zw.Close()
	resp := &http.Response{Body: io.NopCloser(bytes.NewReader(buf.Bytes()))}
	b, err := pcsBody(resp)
	if err != nil || string(b) != `{"data":[{"id":"x","name":"AL-Marsa"}]}` {
		t.Fatalf("got %q %v", b, err)
	}
	resp = &http.Response{Body: io.NopCloser(bytes.NewReader([]byte(`{"a":1}`)))}
	if b, _ := pcsBody(resp); string(b) != `{"a":1}` {
		t.Fatal("plain")
	}
}
