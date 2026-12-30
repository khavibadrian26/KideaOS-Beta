// SPDX-License-Identifier: Apache-2.0

package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

var incompressibleExts = map[string]bool{
	".png":   true,
	".jpg":   true,
	".jpeg":  true,
	".webp":  true,
	".gif":   true,
	".woff":  true,
	".woff2": true,
	".ico":   true,
	".gz":    true,
	".zip":   true,
	".tar":   true,
	".zst":   true,
	".br":    true,
	".mp4":   true,
	".webm":  true,
}

func shouldCompressRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		return false
	}
	if !strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip") {
		return false
	}
	if r.Header.Get("Range") != "" {
		return false
	}
	p := r.URL.Path
	if p == "/api/storage/transfer" ||
		p == "/api/system/stream" ||
		p == "/api/apps/logs/stream" ||
		strings.HasSuffix(p, "/stream") ||
		strings.HasPrefix(p, "/app-proxy/") {
		return false
	}
	ext := strings.ToLower(path.Ext(p))
	if incompressibleExts[ext] {
		return false
	}
	return true
}

func isIncompressibleContentType(ct string) bool {
	low := strings.ToLower(ct)
	return strings.Contains(low, "text/event-stream") ||
		strings.Contains(low, "application/octet-stream") ||
		strings.Contains(low, "image/png") ||
		strings.Contains(low, "image/jpeg") ||
		strings.Contains(low, "image/webp") ||
		strings.Contains(low, "font/woff")
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	wroteHeader bool
	bypass      bool
}

func (g *gzipResponseWriter) decide(status int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	h := g.Header()
	if status == http.StatusNoContent ||
		status == http.StatusNotModified ||
		h.Get("Content-Encoding") != "" ||
		isIncompressibleContentType(h.Get("Content-Type")) {
		g.bypass = true
		return
	}
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	h.Add("Vary", "Accept-Encoding")
}

func (g *gzipResponseWriter) WriteHeader(status int) {
	g.decide(status)
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if !g.wroteHeader {
		g.decide(http.StatusOK)
	}
	if g.bypass {
		return g.ResponseWriter.Write(p)
	}
	if g.gz == nil {
		gw := gzipWriterPool.Get().(*gzip.Writer)
		gw.Reset(g.ResponseWriter)
		g.gz = gw
	}
	return g.gz.Write(p)
}

func (g *gzipResponseWriter) Flush() {
	if g.gz != nil {
		_ = g.gz.Flush()
	}
	if fl, ok := g.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipResponseWriter) Close() {
	if g.gz != nil {
		_ = g.gz.Close()
		gzipWriterPool.Put(g.gz)
		g.gz = nil
	}
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !shouldCompressRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{ResponseWriter: w}
		defer gw.Close()
		next.ServeHTTP(gw, r)
	})
}
