package id3

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"music-manager/internal/core/safefs"
)

// CoverInfo содержит бинарные данные обложки и её MIME-тип.
type CoverInfo struct {
	MimeType string
	Data     []byte
}

// ReadTags считывает метаданные из MP3-файла с защитой от поврежденных фреймов.
func ReadTags(filePath string, relPath string) (*TrackTags, error) {
	return ReadTagsContext(context.Background(), filePath, relPath)
}

func ReadTagsContext(ctx context.Context, filePath, relPath string) (*TrackTags, error) {
	return readTagsAtPath(ctx, filePath, relPath, true)
}

// ReadMetadata reads ID3 tags without probing the MP3 audio stream.
func ReadMetadata(ctx context.Context, filePath, relPath string) (*TrackTags, error) {
	return readTagsAtPath(ctx, filePath, relPath, false)
}

func readTagsAtPath(ctx context.Context, filePath, relPath string, probeAudio bool) (*TrackTags, error) {
	file, err := safefs.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть файл '%s': %w", filePath, err)
	}
	defer file.Close()
	return readTagsFromFile(ctx, file, relPath, probeAudio)
}

// ReadTagsFromFile reads tags from an open MP3 positioned at the start.
func ReadTagsFromFile(file *os.File, relPath string) (*TrackTags, error) {
	return readTagsFromFile(context.Background(), file, relPath, true)
}

func readTagsFromFile(ctx context.Context, file *os.File, relPath string, probeAudio bool) (*TrackTags, error) {
	if _, err := file.Stat(); err != nil {
		return nil, err
	}
	filePath := file.Name()
	fileName := filepath.Base(filePath)
	cleanName := strings.TrimSuffix(fileName, filepath.Ext(fileName))

	tags := &TrackTags{
		Path:         relPath,
		Title:        CleanTitle(cleanName, cleanName),
		TrackNumber:  1,
		TrackTotal:   1,
		DiscNumber:   1,
		DiscTotal:    1,
		LyricsStatus: checkLyrics(filePath),
	}

	header := make([]byte, 10)
	n, err := io.ReadFull(file, header)
	if err == nil && n == len(header) && string(header[:3]) == "ID3" {
		parseFrames(file, header[3], header[5], decodeSynchsafe(header[6:10]), tags, nil)
	}
	if probeAudio {
		probeMP3(ctx, file, tags)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Финальная очистка названия
	tags.Title = CleanTitle(tags.Title, cleanName)

	return tags, nil
}

// ReadCover извлекает фронтальную обложку (APIC type=3 или первую доступную).
func ReadCover(filePath string) (*CoverInfo, error) {
	file, err := safefs.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	header := make([]byte, 10)
	n, err := io.ReadFull(file, header)
	if err != nil || n < 10 || string(header[0:3]) != "ID3" {
		return nil, nil
	}

	version := header[3]
	flags := header[5]
	tagSize := decodeSynchsafe(header[6:10])

	var cover *CoverInfo
	tags := &TrackTags{}
	parseFrames(file, version, flags, tagSize, tags, func(ci *CoverInfo) {
		if cover == nil {
			cover = ci
		}
	})

	return cover, nil
}

// parseFrames последовательно читает и разбирает фреймы ID3v2 тега.
func parseFrames(file *os.File, version byte, flags byte, tagSize int, tags *TrackTags, onCover func(*CoverInfo)) {
	bytesRead := 0

	// Пропуск extended header
	if (flags & 0x40) != 0 {
		var extHdr [4]byte
		if _, err := io.ReadFull(file, extHdr[:]); err == nil {
			bytesRead += 4
			extSize := 0
			if version == 4 {
				extSize = decodeSynchsafe(extHdr[:])
				if extSize > 4 {
					file.Seek(int64(extSize-4), io.SeekCurrent)
					bytesRead += extSize - 4
				}
			} else {
				extSize = int(binary.BigEndian.Uint32(extHdr[:]))
				if extSize > 0 {
					file.Seek(int64(extSize), io.SeekCurrent)
					bytesRead += extSize
				}
			}
		}
	}

	for bytesRead+10 <= tagSize {
		var hdr [10]byte
		if _, err := io.ReadFull(file, hdr[:]); err != nil {
			break
		}
		bytesRead += 10

		if hdr[0] == 0 {
			// Достигнут ID3 padding
			break
		}

		frameID := string(hdr[0:4])
		if !isValidFrameID(frameID) {
			break
		}

		frameSize := 0
		if version == 4 {
			frameSize = decodeSynchsafe(hdr[4:8])
			// Эвристика: если старшие биты установлены, это обычный uint32
			if hdr[4]&0x80 != 0 || hdr[5]&0x80 != 0 || hdr[6]&0x80 != 0 || hdr[7]&0x80 != 0 {
				frameSize = int(binary.BigEndian.Uint32(hdr[4:8]))
			}
		} else {
			frameSize = int(binary.BigEndian.Uint32(hdr[4:8]))
		}

		if frameSize <= 0 || frameSize > 25*1024*1024 || bytesRead+frameSize > tagSize {
			break
		}

		// Обработка APIC (обложка)
		if frameID == "APIC" {
			tags.HasCover = true
			if onCover != nil {
				data := make([]byte, frameSize)
				if _, err := io.ReadFull(file, data); err == nil {
					ci := parseAPIC(data)
					if ci != nil {
						onCover(ci)
					}
				}
			} else {
				file.Seek(int64(frameSize), io.SeekCurrent)
			}
			bytesRead += frameSize
			continue
		}

		// Текстовые фреймы
		if isTextFrame(frameID) && frameSize <= 65536 {
			data := make([]byte, frameSize)
			if _, err := io.ReadFull(file, data); err == nil {
				applyFrame(frameID, data, tags)
			}
			bytesRead += frameSize
		} else {
			file.Seek(int64(frameSize), io.SeekCurrent)
			bytesRead += frameSize
		}
	}
}

// ReadRawFrames извлекает все существующие валидные фреймы из MP3-файла.
func ReadRawFrames(filePath string) ([]RawFrame, error) {
	file, err := safefs.Open(filePath)
	if err != nil { return nil, err }
	defer file.Close()
	var signature [3]byte
	n, readErr := file.ReadAt(signature[:], 0)
	if n < len(signature) || string(signature[:]) != "ID3" {
		if readErr != nil && !errors.Is(readErr, io.EOF) { return nil, readErr }
		return nil, nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil { return nil, err }
	var header [10]byte
	if _, err := io.ReadFull(file, header[:]); err != nil { return nil, fmt.Errorf("read ID3 header: %w", err) }
	version := header[3]
	if version != 3 && version != 4 { return nil, fmt.Errorf("unsupported ID3v2 version %d", version) }
	if header[5] != 0 { return nil, fmt.Errorf("unsupported ID3v2 header flags 0x%02x", header[5]) }
	for _, b := range header[6:10] { if b&0x80 != 0 { return nil, errors.New("invalid synchsafe ID3 tag size") } }
	tagSize := decodeSynchsafe(header[6:10])
	if tagSize < 0 || tagSize > 64*1024*1024 { return nil, fmt.Errorf("ID3 tag size out of range: %d", tagSize) }
	info, err := file.Stat()
	if err != nil { return nil, err }
	if int64(10+tagSize) > info.Size() { return nil, io.ErrUnexpectedEOF }
	tag := make([]byte, tagSize)
	if _, err := io.ReadFull(file, tag); err != nil { return nil, fmt.Errorf("read ID3 tag: %w", err) }
	var frames []RawFrame
	for offset := 0; offset < len(tag); {
		if tag[offset] == 0 {
			for _, b := range tag[offset:] { if b != 0 { return nil, errors.New("non-padding data follows ID3 padding") } }
			break
		}
		if len(tag)-offset < 10 { return nil, errors.New("truncated ID3 frame header") }
		hdr := tag[offset:offset+10]
		frameID := string(hdr[:4])
		if !isValidFrameID(frameID) { return nil, fmt.Errorf("unsupported ID3 frame identifier %q", frameID) }
		if hdr[8] != 0 || hdr[9] != 0 { return nil, fmt.Errorf("unsupported ID3 frame flags for %s", frameID) }
		var frameSize int
		if version == 4 {
			for _, b := range hdr[4:8] { if b&0x80 != 0 { return nil, fmt.Errorf("invalid synchsafe size for ID3 frame %s", frameID) } }
			frameSize = decodeSynchsafe(hdr[4:8])
		} else { frameSize = int(binary.BigEndian.Uint32(hdr[4:8])) }
		if frameSize <= 0 || frameSize > 25*1024*1024 || frameSize > len(tag)-offset-10 {
			return nil, fmt.Errorf("invalid or truncated ID3 frame %s size %d", frameID, frameSize)
		}
		data := append([]byte(nil), tag[offset+10:offset+10+frameSize]...)
		frames = append(frames, RawFrame{ID:frameID,Flags:[2]byte{hdr[8],hdr[9]},Data:data})
		offset += 10+frameSize
	}
	return frames,nil
}
