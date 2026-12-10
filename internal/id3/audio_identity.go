package id3

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"music-manager/internal/core/safefs"
)

// AudioIdentity identifies the encoded audio payload independently of ID3v2
// metadata. It is stable when tags are edited or the file is relocated.
func AudioIdentity(filePath string) (string, error) {
	file, err := safefs.Open(filePath)
	if err != nil { return "", err }
	defer file.Close()
	info, err := file.Stat()
	if err != nil { return "", err }
	var header [10]byte
	n, readErr := file.ReadAt(header[:], 0)
	offset := int64(0)
	if n >= 3 && string(header[:3]) == "ID3" {
		if n < len(header) { return "", fmt.Errorf("truncated ID3v2 header: %w", io.ErrUnexpectedEOF) }
		if header[3] < 2 || header[3] > 4 { return "", fmt.Errorf("unsupported ID3v2 version %d", header[3]) }
		for _, b := range header[6:10] {
			if b&0x80 != 0 { return "", errors.New("invalid synchsafe ID3 tag size") }
		}
		offset = int64(10 + decodeSynchsafe(header[6:10]))
		if header[3] == 4 && header[5]&0x10 != 0 { offset += 10 }
		if offset > info.Size() { return "", io.ErrUnexpectedEOF }
	} else if readErr != nil && !errors.Is(readErr, io.EOF) {
		return "", readErr
	}
	if offset >= info.Size() { return "", errors.New("audio payload is empty") }
	if _, err := file.Seek(offset, io.SeekStart); err != nil { return "", err }
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil { return "", err }
	return "audio-sha256-v1:" + hex.EncodeToString(hash.Sum(nil)), nil
}
