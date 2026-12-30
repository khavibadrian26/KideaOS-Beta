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

func fillChunkNonce(dst *[baseNonceLen]byte, baseNonce []byte, chunkIdx uint64) {
	copy(dst[:], baseNonce)
	var ctr [8]byte
	binary.BigEndian.PutUint64(ctr[:], chunkIdx)
	for i := 0; i < 8; i++ {
		dst[4+i] ^= ctr[i]
	}
}

func fillChunkAAD(dst *[9]byte, chunkIdx uint64, final bool) {
	binary.BigEndian.PutUint64(dst[:8], chunkIdx)
	if final {
		dst[8] = 1
	} else {
		dst[8] = 0
	}
}

func makeChunkNonce(baseNonce []byte, chunkIdx uint64) []byte {
	var nonce [baseNonceLen]byte
	fillChunkNonce(&nonce, baseNonce, chunkIdx)
	return nonce[:]
}

func makeChunkAAD(chunkIdx uint64, final bool) []byte {
	var aad [9]byte
	fillChunkAAD(&aad, chunkIdx, final)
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

	bw := bufio.NewWriterSize(out, 256*1024)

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
	sealedBuf := make([]byte, 0, encChunkSize+aead.Overhead())
	var nonce [baseNonceLen]byte
	var aad [9]byte
	var fLen [4]byte
	var chunkIdx uint64
	for {
		n, readErr := io.ReadFull(in, buf)
		isFinal := readErr == io.EOF || readErr == io.ErrUnexpectedEOF
		if readErr != nil && !isFinal {
			return readErr
		}
		if n == 0 && chunkIdx > 0 {
			// Empty trailing read after exact boundary: emit authenticated empty final frame.
			fillChunkNonce(&nonce, baseNonce, chunkIdx)
			fillChunkAAD(&aad, chunkIdx, true)
			sealed := aead.Seal(sealedBuf[:0], nonce[:], nil, aad[:])
			binary.BigEndian.PutUint32(fLen[:], uint32(len(sealed)))
			if _, err := bw.Write(fLen[:]); err != nil {
				return err
			}
			if _, err := bw.Write(sealed); err != nil {
				return err
			}
			break
		}

		fillChunkNonce(&nonce, baseNonce, chunkIdx)
		fillChunkAAD(&aad, chunkIdx, isFinal)
		sealed := aead.Seal(sealedBuf[:0], nonce[:], buf[:n], aad[:])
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
	br := bufio.NewReaderSize(in, 256*1024)
	bw := bufio.NewWriterSize(out, 256*1024)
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
	ctBuf := make([]byte, maxFrame)
	ptBuf := make([]byte, 0, int(chunkSize))
	var nonce [baseNonceLen]byte
	var aad [9]byte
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
		ct := ctBuf[:sz]
		if _, err := io.ReadFull(br, ct); err != nil {
			return fmt.Errorf("frame terenkripsi terpotong: %w", err)
		}

		// Try non-final AAD first; if invalid, test final AAD and expect EOF immediately afterward.
		fillChunkNonce(&nonce, baseNonce, chunkIdx)
		fillChunkAAD(&aad, chunkIdx, false)
		pt, decErr := aead.Open(ptBuf[:0], nonce[:], ct, aad[:])
		isFinal := false
		if decErr != nil {
			fillChunkAAD(&aad, chunkIdx, true)
			pt, decErr = aead.Open(ptBuf[:0], nonce[:], ct, aad[:])
			if decErr != nil {
				return errors.New("dekripsi gagal: kata sandi salah atau berkas telah dimodifikasi")
			}
			isFinal = true
		}

		if len(pt) > 0 {
			if _, werr := bw.Write(pt); werr != nil {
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

	return bw.Flush()
}
