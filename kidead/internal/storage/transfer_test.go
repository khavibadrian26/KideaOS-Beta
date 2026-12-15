// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransferFailureCleanup(t *testing.T) {
	m := NewManager(t.TempDir())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		ctx  context.Context
		size int64
		want error
	}{
		{t.Context(), 8, io.ErrUnexpectedEOF},
		{t.Context(), MaxUploadBytes + 1, ErrTooLarge},
		{ctx, -1, context.Canceled},
	} {
		_, err := m.Upload(tc.ctx, "/Media/test.bin", strings.NewReader("abc"), tc.size)
		if !errors.Is(err, tc.want) {
			t.Fatalf("got %v, want %v", err, tc.want)
		}
		entries, err := os.ReadDir(filepath.Join(m.RootDir(), "Media"))
		if err != nil || len(entries) != 0 {
			t.Fatalf("leftover files %v, err=%v", entries, err)
		}
	}
}

func TestTransferNameConflict(t *testing.T) {
	m := NewManager(t.TempDir())
	// Blokir pembacaan pertama sampai unggahan kedua selesai.
	r, w := io.Pipe()
	defer w.Close()
	defer r.Close()
	done := make(chan error, 1)
	go func() {
		_, err := m.Upload(t.Context(), "/Media/item", r, -1)
		r.CloseWithError(err)
		done <- err
	}()
	if _, err := io.WriteString(w, "partial"); err != nil {
		t.Fatal(err)
	}
	if _, items, err := m.ListDir("/Media"); err != nil || len(items) != 0 {
		t.Fatalf("partial upload visible: %v, %v", items, err)
	}
	if _, err := m.Upload(t.Context(), "/Media/item", strings.NewReader("complete"), 8); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if err := <-done; !errors.Is(err, os.ErrExist) {
		t.Fatalf("concurrent conflict: %v", err)
	}
	if data, err := m.ReadFile("/Media/item"); err != nil || data != "complete" {
		t.Fatalf("overwritten: %q, %v", data, err)
	}
}

func TestTransferPathAndEditor(t *testing.T) {
	m := NewManager(t.TempDir())
	for _, p := range []string{"", "/", "/Media/", "/../outside", "/Media/../outside", "/Media/..\\outside", "/Media/file:stream", "/Media/.kidea-upload-test", "/Media/n\nx"} {
		if _, err := m.Upload(t.Context(), p, strings.NewReader(""), 0); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("invalid path %q: %v", p, err)
		}
	}
	if _, _, err := m.OpenFile("/Media"); err == nil {
		t.Fatal("opened directory")
	}
	if result, err := m.Upload(t.Context(), "/empty", strings.NewReader(""), 0); err != nil || result.SizeBytes != 0 {
		t.Fatalf("empty upload: %+v, %v", result, err)
	}
	if err := m.WriteFile("/file.txt", strings.Repeat("a", MaxTextBytes)); err != nil {
		t.Fatal(err)
	}
	if err := m.WriteFile("/file.txt", strings.Repeat("a", MaxTextBytes+1)); !errors.Is(err, ErrNotText) {
		t.Fatal("oversize text saved", err)
	}
	for name, content := range map[string]string{"zero-byte": "a\x00b", "invalid": "\xff", "large": strings.Repeat("x", MaxTextBytes+1)} {
		if _, err := m.Upload(t.Context(), name, strings.NewReader(content), -1); err != nil {
			t.Fatal(err)
		}
		if _, err := m.ReadFile(name); !errors.Is(err, ErrNotText) {
			t.Errorf("editor read %s: %v", name, err)
		}
		if err := m.WriteFile(name, "truncated"); !errors.Is(err, ErrNotText) {
			t.Errorf("editor replaced %s: %v", name, err)
		}
	}
}

func TestTransferRejectsSymlink(t *testing.T) {
	m := NewManager(t.TempDir())
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(m.RootDir(), "shortcut")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := m.Upload(t.Context(), "/shortcut/file", strings.NewReader("x"), 1); !errors.Is(err, ErrInvalidPath) {
		t.Fatal(err)
	}
	if _, _, err := m.OpenFile("/shortcut/file"); !errors.Is(err, ErrInvalidPath) {
		t.Fatal(err)
	}
}
