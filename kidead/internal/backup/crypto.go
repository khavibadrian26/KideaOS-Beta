// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const (
	encMagic      = "KIDEAENC2" // 9 bytes
	pbkdf2SaltLen = 16
	baseNonceLen  = 12
	pbkdf2Rounds  = 100_000
	encChunkSize  = 64 * 1024
)

// pbkdf2SHA256 derives dkLen bytes using RFC 2898 PBKDF2-HMAC-SHA256 with Go stdlib only.
func pbkdf2SHA256(password, salt []byte, iter, dkLen int) []byte {
	prfLen := sha256.Size
	numBlocks := (dkLen + prfLen - 1) / prfLen
	var dk []byte
	var buf [4]byte

	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		binary.BigEndian.PutUint32(buf[:], uint32(block))
		mac.Write(buf[:])
		u := mac.Sum(nil)

		t := make([]byte, len(u))
		copy(t, u)

		for i := 2; i <= iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:dkLen]
}

func makeChunkNonce(baseNonce []byte, chunkIdx uint64) []byte {
	nonce := make([]byte, baseNonceLen)
	copy(nonce, baseNonce)
	var ctr [8]byte
	binary.BigEndian.PutUint64(ctr[:], chunkIdx)
	for i := 0; i < 8; i++ {
		nonce[4+i] ^= ctr[i]
	}
	return nonce
}

func makeChunkAAD(chunkIdx uint64, final bool) []byte {
	var aad [9]byte
	binary.BigEndian.PutUint64(aad[:8], chunkIdx)
	if final {
		aad[8] = 1
	}
	return aad[:]
}

// EncryptFile encrypts srcPath into dstPath using chunked AES-256-GCM authenticated encryption.
func EncryptFile(srcPath, dstPath, passphrase string) error {
	if passphrase == "" {
		return errors.New("kata sandi enkripsi backup tidak boleh kosong")
	}

	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()

	return stageBackupFile(dstPath, func(out *os.File) error {
		return encryptArchive(in, out, passphrase)
	})
}

func encryptArchive(in io.Reader, out io.Writer, passphrase string) error {
	salt := make([]byte, pbkdf2SaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return err
	}
	baseNonce := make([]byte, baseNonceLen)
	if _, err := io.ReadFull(rand.Reader, baseNonce); err != nil {
		return err
	}

	key := pbkdf2SHA256([]byte(passphrase), salt, pbkdf2Rounds, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	bw := bufio.NewWriterSize(out, 128*1024)

	// Write header: magic (9) | salt (16) | baseNonce (12) | chunkSize uint32 (4)
	if _, err := bw.Write([]byte(encMagic)); err != nil {
		return err
	}
	if _, err := bw.Write(salt); err != nil {
		return err
	}
	if _, err := bw.Write(baseNonce); err != nil {
		return err
	}
	var hdrLen [4]byte
	binary.BigEndian.PutUint32(hdrLen[:], uint32(encChunkSize))
	if _, err := bw.Write(hdrLen[:]); err != nil {
		return err
	}

	buf := make([]byte, encChunkSize)
	var chunkIdx uint64
	for {
		n, readErr := io.ReadFull(in, buf)
		isFinal := readErr == io.EOF || readErr == io.ErrUnexpectedEOF
		if readErr != nil && !isFinal {
			return readErr
		}
		if n == 0 && chunkIdx > 0 {
			// Empty trailing read after exact boundary: emit authenticated empty final frame.
			sealed := aead.Seal(nil, makeChunkNonce(baseNonce, chunkIdx), nil, makeChunkAAD(chunkIdx, true))
			var fLen [4]byte
			binary.BigEndian.PutUint32(fLen[:], uint32(len(sealed)))
			if _, err := bw.Write(fLen[:]); err != nil {
				return err
			}
			if _, err := bw.Write(sealed); err != nil {
				return err
			}
			break
		}

		sealed := aead.Seal(nil, makeChunkNonce(baseNonce, chunkIdx), buf[:n], makeChunkAAD(chunkIdx, isFinal))
		var fLen [4]byte
		binary.BigEndian.PutUint32(fLen[:], uint32(len(sealed)))
		if _, err := bw.Write(fLen[:]); err != nil {
			return err
		}
		if _, err := bw.Write(sealed); err != nil {
			return err
		}
		chunkIdx++
		if isFinal {
			break
		}
	}

	return bw.Flush()
}

// DecryptFile decrypts an AES-256-GCM archive created by EncryptFile and verifies integrity and final framing.
func DecryptFile(srcPath, dstPath, passphrase string) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()
	return stageBackupFile(dstPath, func(out *os.File) error {
		return decryptArchive(in, out, passphrase)
	})
}

func decryptArchive(in io.Reader, out io.Writer, passphrase string) error {
	if passphrase == "" {
		return errors.New("kata sandi diperlukan untuk mendekripsi backup")
	}
	br := bufio.NewReaderSize(in, 128*1024)
	header := make([]byte, len(encMagic)+pbkdf2SaltLen+baseNonceLen+4)
	if _, err := io.ReadFull(br, header); err != nil {
		return fmt.Errorf("berkas terenkripsi rusak atau tidak lengkap: %w", err)
	}
	if string(header[:len(encMagic)]) != encMagic {
		return errors.New("format berkas enkripsi backup tidak dikenali")
	}
	salt := header[len(encMagic) : len(encMagic)+pbkdf2SaltLen]
	baseNonce := header[len(encMagic)+pbkdf2SaltLen : len(encMagic)+pbkdf2SaltLen+baseNonceLen]
	chunkSize := binary.BigEndian.Uint32(header[len(encMagic)+pbkdf2SaltLen+baseNonceLen:])
	if chunkSize == 0 || chunkSize > 4*1024*1024 {
		return errors.New("ukuran blok enkripsi tidak valid")
	}

	key := pbkdf2SHA256([]byte(passphrase), salt, pbkdf2Rounds, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	maxFrame := int(chunkSize) + aead.Overhead()
	var chunkIdx uint64
	var fLen [4]byte

	for {
		_, err := io.ReadFull(br, fLen[:])
		if err == io.EOF {
			return errors.New("berkas backup terenkripsi terpotong sebelum penanda akhir")
		}
		if err != nil {
			return fmt.Errorf("gagal membaca frame enkripsi: %w", err)
		}
		sz := int(binary.BigEndian.Uint32(fLen[:]))
		if sz < aead.Overhead() || sz > maxFrame {
			return errors.New("panjang frame backup terenkripsi tidak valid")
		}
		ct := make([]byte, sz)
		if _, err := io.ReadFull(br, ct); err != nil {
			return fmt.Errorf("frame terenkripsi terpotong: %w", err)
		}

		// Try non-final AAD first; if invalid, test final AAD and expect EOF immediately afterward.
		pt, decErr := aead.Open(nil, makeChunkNonce(baseNonce, chunkIdx), ct, makeChunkAAD(chunkIdx, false))
		isFinal := false
		if decErr != nil {
			pt, decErr = aead.Open(nil, makeChunkNonce(baseNonce, chunkIdx), ct, makeChunkAAD(chunkIdx, true))
			if decErr != nil {
				return errors.New("dekripsi gagal: kata sandi salah atau berkas telah dimodifikasi")
			}
			isFinal = true
		}

		if len(pt) > 0 {
			if _, werr := out.Write(pt); werr != nil {
				return werr
			}
		}
		chunkIdx++

		if isFinal {
			if _, trailingErr := br.ReadByte(); trailingErr != io.EOF {
				return errors.New("data tambahan tidak sah ditemukan setelah akhir berkas terenkripsi")
			}
			break
		}
	}

	return nil
}
