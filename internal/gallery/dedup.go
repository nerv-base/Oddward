// SPDX-License-Identifier: GPL-3.0-or-later

package gallery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

var galleryIOBufPool = sync.Pool{New: func() any { b := make([]byte, 256<<10); return &b }}

// ArchiveRelativePath returns the content-addressed path under the archive root:
// originals/<sha256[:2]>/<sha256><ext>.
func ArchiveRelativePath(sha256Hex, mimeType string) (string, error) {
	if !ValidSHA256Hex(sha256Hex) {
		return "", fmt.Errorf("%w: invalid sha256 digest", ErrInvalidMedia)
	}
	ext := ExtensionForMIME(mimeType)
	if ext == "" {
		return "", fmt.Errorf("%w: unsupported mime %q", ErrInvalidMedia, mimeType)
	}
	lower := strings.ToLower(sha256Hex)
	return path.Join("originals", lower[:2], lower+ext), nil
}

// ArchivePosterRelativePath returns the content-addressed video poster backup
// path under the archive root: posters/<sha256[:2]>/<sha256>.jpg.
func ArchivePosterRelativePath(sha256Hex string) (string, error) {
	if !ValidSHA256Hex(sha256Hex) {
		return "", fmt.Errorf("%w: invalid sha256 digest", ErrInvalidMedia)
	}
	lower := strings.ToLower(sha256Hex)
	return path.Join("posters", lower[:2], lower+".jpg"), nil
}

// ValidSHA256Hex checks that s is a 64-character lowercase hexadecimal digest.
func ValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// HashAndInspectFile opens path once, verifies it is a safe local regular file,
// validates its media header, streams its SHA256 digest, and verifies the file
// did not change while being read.
func HashAndInspectFile(ctx context.Context, path string) (info MediaInfo, digest string, st fileStat, err error) {
	if err = ctx.Err(); err != nil {
		return MediaInfo{}, "", fileStat{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return MediaInfo{}, "", fileStat{}, err
	}
	defer f.Close()

	before, err := statOpenFile(f)
	if err != nil {
		return MediaInfo{}, "", fileStat{}, err
	}
	if before.Reparse || before.IsDir {
		return MediaInfo{}, "", fileStat{}, ErrUnsafePath
	}
	if before.Size <= 0 {
		return MediaInfo{}, "", before, fmt.Errorf("%w: empty file", ErrInvalidMedia)
	}
	isVideo := IsVideoExtension(filepath.Ext(path))
	limit := MaxImageBytes
	if isVideo {
		limit = MaxVideoBytes
	}
	if before.Size > limit {
		return MediaInfo{}, "", before, fmt.Errorf("%w: %d bytes exceeds limit", ErrTooLarge, before.Size)
	}

	h := sha256.New()
	var inspectErr error
	var copied int64

	if isVideo {
		info, inspectErr = InspectMP4Reader(f, before.Size)
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return MediaInfo{}, "", before, err
		}
		bufPtr := galleryIOBufPool.Get().(*[]byte)
		buf := *bufPtr
		defer galleryIOBufPool.Put(bufPtr)
		for {
			if err := ctx.Err(); err != nil {
				return MediaInfo{}, "", before, err
			}
			nr, rerr := f.Read(buf)
			if nr > 0 {
				copied += int64(nr)
				if copied > limit {
					return MediaInfo{}, "", before, fmt.Errorf("%w: file grew past byte limit", ErrTooLarge)
				}
				_, _ = h.Write(buf[:nr])
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return MediaInfo{}, "", before, rerr
			}
		}
	} else {
		bufPtr := galleryIOBufPool.Get().(*[]byte)
		buf := *bufPtr
		defer galleryIOBufPool.Put(bufPtr)
		headerLimit := min(before.Size, int64(len(buf)))
		n, readErr := io.ReadFull(f, buf[:headerLimit])
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return MediaInfo{}, "", before, readErr
		}
		headerSlice := buf[:n]
		_, _ = h.Write(headerSlice)

		// Validate header directly from the pooled prefix without an extra 256 KiB copy.
		info, inspectErr = inspectBytes(headerSlice, before.Size)

		copied = int64(n)
		for {
			if err := ctx.Err(); err != nil {
				return MediaInfo{}, "", before, err
			}
			nr, rerr := f.Read(buf)
			if nr > 0 {
				copied += int64(nr)
				if copied > limit {
					return MediaInfo{}, "", before, fmt.Errorf("%w: file grew past byte limit", ErrTooLarge)
				}
				_, _ = h.Write(buf[:nr])
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return MediaInfo{}, "", before, rerr
			}
		}
	}

	after, err := statOpenFile(f)
	if err != nil {
		return MediaInfo{}, "", before, err
	}
	if after.Identity != before.Identity || after.Size != before.Size || !after.ModifiedAt.Equal(before.ModifiedAt) || copied != before.Size {
		return MediaInfo{}, "", after, ErrFileUnstable
	}
	digest = hex.EncodeToString(h.Sum(nil))
	if inspectErr != nil {
		mt := MediaImage
		if isVideo {
			mt = MediaVideo
		}
		return MediaInfo{MediaType: mt, MIMEType: "application/octet-stream", ByteSize: before.Size}, digest, after, inspectErr
	}
	if isVideo {
		info.PosterPath = FindVideoKeyFrame(path, after.ModifiedAt, info.DurationMS)
	}
	return info, digest, after, nil
}

// HashFile computes the streaming SHA256 digest of a regular file up to maxBytes.
func HashFile(ctx context.Context, path string, maxBytes int64) (string, int64, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	st, err := statOpenFile(f)
	if err != nil {
		return "", 0, err
	}
	if st.Reparse || st.IsDir {
		return "", 0, ErrUnsafePath
	}
	if maxBytes > 0 && st.Size > maxBytes {
		return "", st.Size, ErrTooLarge
	}
	h := sha256.New()
	bufPtr := galleryIOBufPool.Get().(*[]byte)
	buf := *bufPtr
	defer galleryIOBufPool.Put(bufPtr)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", 0, err
		}
		nr, rerr := f.Read(buf)
		if nr > 0 {
			total += int64(nr)
			if maxBytes > 0 && total > maxBytes {
				return "", total, ErrTooLarge
			}
			_, _ = h.Write(buf[:nr])
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", 0, rerr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), total, nil
}

type byteSliceReader struct {
	b []byte
	i int
}

func bytesReader(b []byte) *byteSliceReader { return &byteSliceReader{b: b} }

func (r *byteSliceReader) Read(p []byte) (int, error) {
	if r.i >= len(r.b) {
		return 0, io.EOF
	}
	n := copy(p, r.b[r.i:])
	r.i += n
	return n, nil
}
