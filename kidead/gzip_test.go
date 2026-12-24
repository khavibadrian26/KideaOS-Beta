// SPDX-License-Identifier: Apache-2.0

package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGzipMiddlewareCompressesJSONAndBypassesStreamsAndBinary(t *testing.T) {
	largeJSON := `{"apps":[` + strings.Repeat(`{"id":"demo-app","name":"Demo App","description":"Self-hosted application for KideaOS"},`, 80) + `{}]}`

	mux := http.NewServeMux()
	mux.HandleFunc("/api/apps", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, largeJSON)
	})
	mux.HandleFunc("/api/storage/transfer", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.WriteString(w, largeJSON)
	})
	mux.HandleFunc("/api/system/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: ok\n\n")
	})
	mux.HandleFunc("/app-proxy/demo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, largeJSON)
	})
	mux.HandleFunc("/assets/font.woff2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/woff2")
		_, _ = io.WriteString(w, "fake-woff2")
	})
	mux.HandleFunc("/api/empty", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := gzipMiddleware(mux)

	// 1. Large JSON response is compressed and round-trips identically.
	req := httptest.NewRequest(http.MethodGet, "/api/apps", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected Content-Encoding: gzip, got %q", rec.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("expected Vary: Accept-Encoding, got %q", rec.Header().Get("Vary"))
	}
	if rec.Body.Len() >= len(largeJSON)/2 {
		t.Fatalf("expected >50%% compression ratio, raw=%d gzip=%d", len(largeJSON), rec.Body.Len())
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil || string(plain) != largeJSON {
		t.Fatalf("decompressed JSON mismatch: err=%v len=%d", err, len(plain))
	}

	// 2. Bypass checks: transfer, SSE stream, app-proxy, Range request, .woff2, 204.
	bypasses := []struct {
		path  string
		rangeH string
	}{
		{"/api/storage/transfer", ""},
		{"/api/system/stream", ""},
		{"/app-proxy/demo", ""},
		{"/api/apps", "bytes=0-15"},
		{"/assets/font.woff2", ""},
		{"/api/empty", ""},
	}
	for _, tc := range bypasses {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.Header.Set("Accept-Encoding", "gzip")
		if tc.rangeH != "" {
			r.Header.Set("Range", tc.rangeH)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if ce := w.Header().Get("Content-Encoding"); ce != "" {
			t.Fatalf("expected no gzip for path=%s range=%s, got Content-Encoding=%q", tc.path, tc.rangeH, ce)
		}
	}

	// 3. No gzip when client does not advertise gzip support.
	reqNoGZ := httptest.NewRequest(http.MethodGet, "/api/apps", nil)
	recNoGZ := httptest.NewRecorder()
	handler.ServeHTTP(recNoGZ, reqNoGZ)
	if recNoGZ.Header().Get("Content-Encoding") != "" {
		t.Fatalf("must not compress without Accept-Encoding: gzip")
	}
}

func TestWriteJSONWithETagReturns304OnMatch(t *testing.T) {
	payload := map[string]any{
		"apps": []map[string]string{
			{"id": "memos", "name": "Memos", "desc": strings.Repeat("note-", 60)},
		},
	}
	h := gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSONWithETag(w, r, payload)
	}))

	// First request returns 200 with ETag and gzip encoding.
	req1 := httptest.NewRequest(http.MethodGet, "/api/apps", nil)
	req1.Header.Set("Accept-Encoding", "gzip")
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec1.Code)
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" || !strings.HasPrefix(etag, `"kidea-`) {
		t.Fatalf("unexpected ETag: %q", etag)
	}
	if rec1.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip encoding on 200, got %q", rec1.Header().Get("Content-Encoding"))
	}

	// Second request with matching If-None-Match returns 304 without body or gzip header.
	req2 := httptest.NewRequest(http.MethodGet, "/api/apps", nil)
	req2.Header.Set("Accept-Encoding", "gzip")
	req2.Header.Set("If-None-Match", "W/"+etag)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Fatalf("expected empty body on 304, got %d bytes", rec2.Body.Len())
	}
	if rec2.Header().Get("Content-Encoding") != "" {
		t.Fatalf("must not set Content-Encoding on 304, got %q", rec2.Header().Get("Content-Encoding"))
	}
}
