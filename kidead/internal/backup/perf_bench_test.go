// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func makeBenchPayload(size int) []byte {
	pattern := []byte("KideaOS-Backup-Benchmark-Block-2026-0123456789ABCDEF-sample-payload\n")
	buf := make([]byte, size)
	for i := 0; i < size; i += len(pattern) {
		copy(buf[i:], pattern)
	}
	return buf
}

func BenchmarkNativeBackupAndRestore(b *testing.B) {
	srcDir := b.TempDir()
	const payloadSize = 4 << 20
	if err := os.WriteFile(filepath.Join(srcDir, "dataset.bin"), makeBenchPayload(payloadSize), 0o644); err != nil {
		b.Fatal(err)
	}
	var archive bytes.Buffer
	b.SetBytes(payloadSize)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		archive.Reset()
		if _, err := writeTarGzArchive(&archive, []namedDir{{Label: "Data", HostPath: srcDir}}, ""); err != nil {
			b.Fatal(err)
		}
		restoreDir := b.TempDir()
		if _, _, err := extractTarGz(bytes.NewReader(archive.Bytes()), restoreDir, false); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncryptAndDecryptArchive(b *testing.B) {
	const payloadSize = 4 << 20
	plain := makeBenchPayload(payloadSize)
	const pass = "BenchPassphrase#2026"
	var enc bytes.Buffer
	b.SetBytes(payloadSize)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		enc.Reset()
		if err := encryptArchive(bytes.NewReader(plain), &enc, pass); err != nil {
			b.Fatal(err)
		}
		if err := decryptArchive(bytes.NewReader(enc.Bytes()), io.Discard, pass); err != nil {
			b.Fatal(err)
		}
	}
}
