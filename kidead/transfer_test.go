// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"kidead/internal/storage"
	"math/rand"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

const fixtureName = "uji #1 + foto 日本.bin"

type infiniteZeros struct{}

func (infiniteZeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func transferRequest(t *testing.T, base, method string, data io.Reader) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, base+"/api/storage/transfer?path="+url.QueryEscape("/Media/"+fixtureName), data)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	return req
}

func transferResponse(t *testing.T, client *http.Client, req *http.Request, status int) *http.Response {
	t.Helper()
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		defer res.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		t.Fatalf("%s: got %d, want %d, %s", req.Method, res.StatusCode, status, body)
	}
	return res
}

func checkTransferAccess(t *testing.T, client *http.Client, base string, status int) {
	for _, method := range []string{"GET", "HEAD", "PUT"} {
		transferResponse(t, client, transferRequest(t, base, method, nil), status).Body.Close()
	}
}

func uploadFixture(t *testing.T, client *http.Client, base string) storage.UploadResult {
	t.Helper()
	c := *client
	c.Timeout = 3 * time.Minute
	size := int64(4<<20 + 17)
	if os.Getenv("KIDEA_LARGE_TRANSFER") == "1" {
		size = 512<<20 + 17
	}
	bad := transferRequest(t, base, "PUT", strings.NewReader("invalid"))
	bad.Header.Set("Content-Type", "application/json")
	transferResponse(t, &c, bad, 415).Body.Close()

	hash := sha256.New()
	src := io.LimitReader(rand.New(rand.NewSource(42)), size)
	req := transferRequest(t, base, "PUT", io.TeeReader(src, hash))
	req.ContentLength = size
	res := transferResponse(t, &c, req, 201)
	defer res.Body.Close()
	var result storage.UploadResult
	if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.SizeBytes != size || result.Path != "/Media/"+fixtureName || result.SHA256 != hex.EncodeToString(hash.Sum(nil)) {
		t.Fatalf("upload mismatch: %+v", result)
	}
	conflict := transferRequest(t, base, "PUT", strings.NewReader("replacement"))
	transferResponse(t, &c, conflict, 409).Body.Close()
	return result
}

func verifyDownload(t *testing.T, client *http.Client, base string, want storage.UploadResult) {
	t.Helper()
	c := *client
	c.Timeout = 3 * time.Minute
	res := transferResponse(t, &c, transferRequest(t, base, "HEAD", nil), 200)
	res.Body.Close()
	disposition, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
	if err != nil || disposition != "attachment" || params["filename"] != fixtureName || res.ContentLength != want.SizeBytes {
		t.Fatalf("invalid download metadata: %v", res.Header)
	}
	req := transferRequest(t, base, "GET", nil)
	req.Header.Set("Range", "bytes=0-15")
	res = transferResponse(t, &c, req, 206)
	part, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || len(part) != 16 || res.Header.Get("Content-Range") != fmt.Sprintf("bytes 0-15/%d", want.SizeBytes) {
		t.Fatal("invalid range", res.Header, err)
	}
	res = transferResponse(t, &c, transferRequest(t, base, "GET", nil), 200)
	defer res.Body.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, res.Body)
	if err != nil || n != want.SizeBytes || hex.EncodeToString(hash.Sum(nil)) != want.SHA256 {
		t.Fatalf("download mismatch: %d bytes, %v", n, err)
	}
	t.Logf("HTTPS after restart: %d bytes, SHA-256 %s", n, want.SHA256)
}
