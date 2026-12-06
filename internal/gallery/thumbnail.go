// SPDX-License-Identifier: GPL-3.0-or-later

package gallery

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/draw"
)

// Tiered thumbnail edges per PRD §13.1.
const (
	ThumbL0 = 128  // fast placeholder / small tiles
	ThumbL1 = 384  // main gallery grid
	ThumbL2 = 1024 // quick preview / initial viewer frame

	thumbMagic          = "ODGT"
	thumbFormatVersion  = 1
	thumbDecoderVersion = 1
	thumbHeaderSize     = 20 // magic(4) + fmtVer(1) + decVer(1) + edge(2) + w(2) + h(2) + savedAt(8)
	thumbMaxEdge        = 1536
	thumbMaxFileBytes   = thumbHeaderSize + 4*thumbMaxEdge*thumbMaxEdge
	thumbPruneEvery     = 64
	thumbClockSkew      = 24 * time.Hour
)

// ThumbCache is a content-addressed, disk-budgeted decoded RGBA thumbnail store.
// Keys are (sha256, edge, decoderVersion). Clearing or pruning the cache never
// touches original or archived photos.
type ThumbCache struct {
	dir string

	mu          sync.Mutex
	budgetBytes int64
	saves       int
	now         func() time.Time
	usageKnown  atomic.Bool
	usageBytes  atomic.Int64
	pruning     atomic.Bool
}

// NewThumbCache creates a disk thumbnail cache rooted at dir with budgetMB MiB.
// Returns nil when dir is empty.
func NewThumbCache(dir string, budgetMB int) *ThumbCache {
	if dir == "" {
		return nil
	}
	if budgetMB < MinThumbCacheMB {
		budgetMB = DefaultThumbCacheMB
	}
	return &ThumbCache{
		dir:         filepath.Clean(dir),
		budgetBytes: int64(budgetMB) << 20,
		now:         time.Now,
	}
}

// SetBudgetMB updates the disk cache eviction budget in MiB.
func (c *ThumbCache) SetBudgetMB(budgetMB int) {
	if c == nil {
		return
	}
	if budgetMB < MinThumbCacheMB {
		budgetMB = DefaultThumbCacheMB
	}
	if budgetMB > MaxThumbCacheMB {
		budgetMB = MaxThumbCacheMB
	}
	c.mu.Lock()
	c.budgetBytes = int64(budgetMB) << 20
	c.mu.Unlock()
}

func (c *ThumbCache) timestamp() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *ThumbCache) thumbPath(sha256Hex string, edge int) (string, error) {
	if !ValidSHA256Hex(sha256Hex) || edge <= 0 || edge > thumbMaxEdge {
		return "", ErrInvalidMedia
	}
	lower := strings.ToLower(sha256Hex)
	return filepath.Join(c.dir, lower[:2], fmt.Sprintf("%s-%d-v%d.odgt", lower, edge, thumbDecoderVersion)), nil
}

// Load reads a validated cached thumbnail for (sha256Hex, edge) or returns nil.
func (c *ThumbCache) Load(ctx context.Context, sha256Hex string, edge int) *image.RGBA {
	if c == nil || ctx.Err() != nil {
		return nil
	}
	path, err := c.thumbPath(sha256Hex, edge)
	if err != nil {
		return nil
	}
	if _, err := checkLocalPath(ctx, path, false, false); err != nil {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var hdr [thumbHeaderSize]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return nil
	}
	if string(hdr[0:4]) != thumbMagic || hdr[4] != thumbFormatVersion || hdr[5] != thumbDecoderVersion {
		return nil
	}
	storedEdge := int(binary.LittleEndian.Uint16(hdr[6:8]))
	w := int(binary.LittleEndian.Uint16(hdr[8:10]))
	h := int(binary.LittleEndian.Uint16(hdr[10:12]))
	savedUnix := int64(binary.LittleEndian.Uint64(hdr[12:20]))
	if storedEdge != edge || w <= 0 || h <= 0 || w > edge || h > edge {
		return nil
	}
	if time.Unix(savedUnix, 0).After(c.timestamp().Add(thumbClockSkew)) {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if _, err := io.ReadFull(f, out.Pix); err != nil {
		return nil
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n > 0 || (err != nil && err != io.EOF) {
		return nil
	}
	return out
}

// Save atomically writes a decoded thumbnail to disk and periodically prunes
// oldest files when disk usage exceeds the configured budget.
func (c *ThumbCache) Save(ctx context.Context, sha256Hex string, edge int, pixels *image.RGBA) error {
	if c == nil || pixels == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := c.thumbPath(sha256Hex, edge)
	if err != nil {
		return err
	}
	b := pixels.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w > edge || h > edge || pixels.Rect != image.Rect(0, 0, w, h) || pixels.Stride != 4*w || len(pixels.Pix) < 4*w*h {
		return errors.New("gallery: invalid thumbnail RGBA bounds")
	}

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if _, err := checkLocalPath(ctx, dir, true, false); err != nil {
		return err
	}

	var hdr [thumbHeaderSize]byte
	copy(hdr[0:4], thumbMagic)
	hdr[4] = thumbFormatVersion
	hdr[5] = thumbDecoderVersion
	binary.LittleEndian.PutUint16(hdr[6:8], uint16(edge))
	binary.LittleEndian.PutUint16(hdr[8:10], uint16(w))
	binary.LittleEndian.PutUint16(hdr[10:12], uint16(h))
	binary.LittleEndian.PutUint64(hdr[12:20], uint64(c.timestamp().Unix()))

	var prevSize int64
	if c.usageKnown.Load() {
		if st, serr := os.Lstat(target); serr == nil {
			prevSize = st.Size()
		}
	}

	stage, err := os.CreateTemp(dir, ".thumb-*.tmp")
	if err != nil {
		return err
	}
	stagePath := stage.Name()
	committed := false
	defer func() {
		_ = stage.Close()
		if !committed {
			_ = os.Remove(stagePath)
		}
	}()
	if _, err := stage.Write(hdr[:]); err != nil {
		return err
	}
	pixLen := 4 * w * h
	if _, err := stage.Write(pixels.Pix[:pixLen]); err != nil {
		return err
	}
	if err := stage.Close(); err != nil {
		return err
	}
	if err := replaceFileNoFlush(stagePath, target); err != nil {
		return err
	}
	committed = true
	if c.usageKnown.Load() {
		newSize := int64(thumbHeaderSize + pixLen)
		c.usageBytes.Add(newSize - prevSize)
	}

	c.mu.Lock()
	c.saves++
	shouldPrune := c.saves%thumbPruneEvery == 0
	budget := c.budgetBytes
	c.mu.Unlock()
	if shouldPrune && c.pruning.CompareAndSwap(false, true) {
		go func() {
			defer c.pruning.Store(false)
			_ = c.Prune(budget)
		}()
	}
	return nil
}

// LoadOrDecode returns a cached thumbnail when present, otherwise decodes and
// resizes sourcePath off the UI thread and stores the result in the disk cache.
func (c *ThumbCache) LoadOrDecode(ctx context.Context, sha256Hex, sourcePath string, edge int) (*image.RGBA, bool, error) {
	if pixels := c.Load(ctx, sha256Hex, edge); pixels != nil {
		return pixels, true, nil
	}
	pixels, err := DecodeScaled(ctx, sourcePath, edge)
	if err != nil {
		return nil, false, err
	}
	if c != nil && ValidSHA256Hex(sha256Hex) {
		_ = c.Save(ctx, sha256Hex, edge, pixels)
	}
	return pixels, false, nil
}

// UsageBytes returns the total bytes currently occupied by managed .odgt files.
// The initial scan populates an atomic counter so repeated LoadSnapshot queries
// do not walk 256 cache buckets on every search keystroke.
func (c *ThumbCache) UsageBytes() int64 {
	if c == nil {
		return 0
	}
	if c.usageKnown.Load() {
		if v := c.usageBytes.Load(); v >= 0 {
			return v
		}
	}
	var total int64
	_ = filepath.WalkDir(c.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".odgt") {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil {
			total += info.Size()
		}
		return nil
	})
	c.usageBytes.Store(total)
	c.usageKnown.Store(true)
	return total
}

// Prune deletes oldest managed thumbnail files until total size <= targetBytes.
func (c *ThumbCache) Prune(targetBytes int64) error {
	if c == nil {
		return nil
	}
	type item struct {
		path string
		size int64
		mod  time.Time
	}
	var files []item
	var total int64
	_ = filepath.WalkDir(c.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".odgt") {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil {
			files = append(files, item{path: path, size: info.Size(), mod: info.ModTime()})
			total += info.Size()
		}
		return nil
	})
	if total <= targetBytes {
		c.usageBytes.Store(total)
		c.usageKnown.Store(true)
		return nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	for _, f := range files {
		if total <= targetBytes {
			break
		}
		if err := os.Remove(f.path); err == nil {
			total -= f.size
		}
	}
	c.usageBytes.Store(total)
	c.usageKnown.Store(true)
	return nil
}

// Clear removes all managed thumbnail files without touching anything outside
// the thumbnail cache directory.
func (c *ThumbCache) Clear() error {
	if c == nil {
		return nil
	}
	if _, err := os.Lstat(c.dir); errors.Is(err, os.ErrNotExist) {
		c.usageBytes.Store(0)
		c.usageKnown.Store(true)
		return nil
	}
	if _, err := checkLocalPath(context.Background(), c.dir, true, false); err != nil {
		return err
	}
	err := filepath.WalkDir(c.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".odgt") || (strings.HasPrefix(d.Name(), ".thumb-") && strings.HasSuffix(d.Name(), ".tmp")) {
			_ = os.Remove(path)
		}
		return nil
	})
	c.usageBytes.Store(0)
	c.usageKnown.Store(true)
	return err
}

func readExactBounded(f *os.File, hint, limit int64) ([]byte, error) {
	if hint > 0 && hint <= limit {
		buf := make([]byte, hint)
		n, err := io.ReadFull(f, buf)
		if err == nil {
			var extra [1]byte
			m, rerr := f.Read(extra[:])
			if m == 0 && rerr == io.EOF {
				return buf, nil
			}
			// File grew while reading: drain up to limit+1.
			out := make([]byte, len(buf), min(limit+1, int64(len(buf))*2))
			copy(out, buf)
			if m > 0 {
				out = append(out, extra[0])
			}
			rest, rerr2 := io.ReadAll(io.LimitReader(f, limit+1-int64(len(out))))
			if rerr2 != nil {
				return nil, rerr2
			}
			out = append(out, rest...)
			if int64(len(out)) > limit {
				return nil, ErrTooLarge
			}
			return out, nil
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return buf[:n], nil
		}
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, ErrTooLarge
	}
	return raw, nil
}

// DecodeScaled safely validates and decodes path into an upright RGBA image
// scaled to fit within maxEdge (0 preserves full original resolution).
func DecodeScaled(ctx context.Context, path string, maxEdge int) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	clean, err := checkLocalPath(ctx, path, false, false)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(clean)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := statOpenFile(f)
	if err != nil {
		return nil, err
	}
	if st.Reparse || st.IsDir {
		return nil, ErrUnsafePath
	}
	if st.Size <= 0 {
		return nil, ErrInvalidMedia
	}
	if st.Size > MaxImageBytes {
		return nil, ErrTooLarge
	}

	raw, err := readExactBounded(f, st.Size, MaxImageBytes)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	info, err := inspectBytes(raw, int64(len(raw)))
	if err != nil {
		return nil, err
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidMedia, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	// Downscale directly from the decoded image (YCbCr/NRGBA/RGBA) BEFORE
	// applying EXIF orientation using a zero-intermediate integer bilinear
	// scaler so we never allocate a full-resolution RGBA buffer or float64
	// kernel scratch slice.
	if maxEdge > 0 && (w > maxEdge || h > maxEdge) {
		dstW, dstH := maxEdge, maxEdge
		if w >= h {
			dstH = max(1, h*maxEdge/w)
		} else {
			dstW = max(1, w*maxEdge/h)
		}
		scaled := scaleDownToRGBA(img, dstW, dstH)
		return orientRGBA(scaled, info.Orientation), nil
	}
	return toRGBAWithOrientation(img, info.Orientation), nil
}

// scaleDownToRGBA resamples img into a dstW x dstH premultiplied RGBA image
// using integer fixed-point bilinear interpolation without allocating an
// intermediate float64 kernel buffer.
func scaleDownToRGBA(src image.Image, dstW, dstH int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || dstW <= 0 || dstH <= 0 {
		return dst
	}
	if dstW <= thumbMaxEdge {
		var x0Buf, x1Buf [thumbMaxEdge]int
		var wxBuf [thumbMaxEdge]uint32
		x0s, x1s, wxs := x0Buf[:dstW], x1Buf[:dstW], wxBuf[:dstW]
		maxX := int64(sw-1) << 16
		for x := 0; x < dstW; x++ {
			pos := ((int64(x)*2+1)*int64(sw)<<15)/int64(dstW) - (1 << 15)
			if pos < 0 {
				pos = 0
			} else if pos > maxX {
				pos = maxX
			}
			xi := int(pos >> 16)
			x0s[x] = xi
			if xi+1 < sw {
				x1s[x] = xi + 1
			} else {
				x1s[x] = xi
			}
			wxs[x] = uint32((pos >> 8) & 0xff)
		}
		maxY := int64(sh-1) << 16
		switch im := src.(type) {
		case *image.RGBA:
			sp, dp := im.Pix, dst.Pix
			ss, ds := im.Stride, dst.Stride
			for y := 0; y < dstH; y++ {
				pos := ((int64(y)*2+1)*int64(sh)<<15)/int64(dstH) - (1 << 15)
				if pos < 0 {
					pos = 0
				} else if pos > maxY {
					pos = maxY
				}
				y0 := int(pos >> 16)
				y1 := min(y0+1, sh-1)
				wy := uint32((pos >> 8) & 0xff)
				iy := 256 - wy
				row0 := y0 * ss
				row1 := y1 * ss
				dRow := y * ds
				for x := 0; x < dstW; x++ {
					wx := wxs[x]
					ix := 256 - wx
					w00, w10, w01, w11 := ix*iy, wx*iy, ix*wy, wx*wy
					i00 := row0 + x0s[x]*4
					i10 := row0 + x1s[x]*4
					i01 := row1 + x0s[x]*4
					i11 := row1 + x1s[x]*4
					di := dRow + x*4
					dp[di+0] = uint8((w00*uint32(sp[i00+0]) + w10*uint32(sp[i10+0]) + w01*uint32(sp[i01+0]) + w11*uint32(sp[i11+0]) + 32768) >> 16)
					dp[di+1] = uint8((w00*uint32(sp[i00+1]) + w10*uint32(sp[i10+1]) + w01*uint32(sp[i01+1]) + w11*uint32(sp[i11+1]) + 32768) >> 16)
					dp[di+2] = uint8((w00*uint32(sp[i00+2]) + w10*uint32(sp[i10+2]) + w01*uint32(sp[i01+2]) + w11*uint32(sp[i11+2]) + 32768) >> 16)
					dp[di+3] = uint8((w00*uint32(sp[i00+3]) + w10*uint32(sp[i10+3]) + w01*uint32(sp[i01+3]) + w11*uint32(sp[i11+3]) + 32768) >> 16)
				}
			}
			return dst
		case *image.NRGBA:
			sp, dp := im.Pix, dst.Pix
			ss, ds := im.Stride, dst.Stride
			for y := 0; y < dstH; y++ {
				pos := ((int64(y)*2+1)*int64(sh)<<15)/int64(dstH) - (1 << 15)
				if pos < 0 {
					pos = 0
				} else if pos > maxY {
					pos = maxY
				}
				y0 := int(pos >> 16)
				y1 := min(y0+1, sh-1)
				wy := uint32((pos >> 8) & 0xff)
				iy := 256 - wy
				row0 := y0 * ss
				row1 := y1 * ss
				dRow := y * ds
				for x := 0; x < dstW; x++ {
					wx := wxs[x]
					ix := 256 - wx
					w00, w10, w01, w11 := ix*iy, wx*iy, ix*wy, wx*wy
					i00 := row0 + x0s[x]*4
					i10 := row0 + x1s[x]*4
					i01 := row1 + x0s[x]*4
					i11 := row1 + x1s[x]*4
					di := dRow + x*4
					a00, a10, a01, a11 := uint32(sp[i00+3]), uint32(sp[i10+3]), uint32(sp[i01+3]), uint32(sp[i11+3])
					if (a00 & a10 & a01 & a11) == 255 {
						dp[di+0] = uint8((w00*uint32(sp[i00+0]) + w10*uint32(sp[i10+0]) + w01*uint32(sp[i01+0]) + w11*uint32(sp[i11+0]) + 32768) >> 16)
						dp[di+1] = uint8((w00*uint32(sp[i00+1]) + w10*uint32(sp[i10+1]) + w01*uint32(sp[i01+1]) + w11*uint32(sp[i11+1]) + 32768) >> 16)
						dp[di+2] = uint8((w00*uint32(sp[i00+2]) + w10*uint32(sp[i10+2]) + w01*uint32(sp[i01+2]) + w11*uint32(sp[i11+2]) + 32768) >> 16)
						dp[di+3] = 255
					} else {
						p00, p10, p01, p11 := w00*a00, w10*a10, w01*a01, w11*a11
						dp[di+0] = uint8((p00*uint32(sp[i00+0]) + p10*uint32(sp[i10+0]) + p01*uint32(sp[i01+0]) + p11*uint32(sp[i11+0]) + 32768*255) / (65536 * 255))
						dp[di+1] = uint8((p00*uint32(sp[i00+1]) + p10*uint32(sp[i10+1]) + p01*uint32(sp[i01+1]) + p11*uint32(sp[i11+1]) + 32768*255) / (65536 * 255))
						dp[di+2] = uint8((p00*uint32(sp[i00+2]) + p10*uint32(sp[i10+2]) + p01*uint32(sp[i01+2]) + p11*uint32(sp[i11+2]) + 32768*255) / (65536 * 255))
						dp[di+3] = uint8((p00 + p10 + p01 + p11 + 32768) >> 16)
					}
				}
			}
			return dst
		case *image.YCbCr:
			dp := dst.Pix
			ds := dst.Stride
			bx, by := b.Min.X, b.Min.Y
			for y := 0; y < dstH; y++ {
				pos := ((int64(y)*2+1)*int64(sh)<<15)/int64(dstH) - (1 << 15)
				if pos < 0 {
					pos = 0
				} else if pos > maxY {
					pos = maxY
				}
				y0 := by + int(pos>>16)
				y1 := by + min(int(pos>>16)+1, sh-1)
				wy := uint32((pos >> 8) & 0xff)
				iy := 256 - wy
				dRow := y * ds
				for x := 0; x < dstW; x++ {
					wx := wxs[x]
					ix := 256 - wx
					w00, w10, w01, w11 := ix*iy, wx*iy, ix*wy, wx*wy
					sx0, sx1 := bx+x0s[x], bx+x1s[x]
					yi00, ci00 := im.YOffset(sx0, y0), im.COffset(sx0, y0)
					yi10, ci10 := im.YOffset(sx1, y0), im.COffset(sx1, y0)
					yi01, ci01 := im.YOffset(sx0, y1), im.COffset(sx0, y1)
					yi11, ci11 := im.YOffset(sx1, y1), im.COffset(sx1, y1)
					r00, g00, b00 := color.YCbCrToRGB(im.Y[yi00], im.Cb[ci00], im.Cr[ci00])
					r10, g10, b10 := color.YCbCrToRGB(im.Y[yi10], im.Cb[ci10], im.Cr[ci10])
					r01, g01, b01 := color.YCbCrToRGB(im.Y[yi01], im.Cb[ci01], im.Cr[ci01])
					r11, g11, b11 := color.YCbCrToRGB(im.Y[yi11], im.Cb[ci11], im.Cr[ci11])
					di := dRow + x*4
					dp[di+0] = uint8((w00*uint32(r00) + w10*uint32(r10) + w01*uint32(r01) + w11*uint32(r11) + 32768) >> 16)
					dp[di+1] = uint8((w00*uint32(g00) + w10*uint32(g10) + w01*uint32(g01) + w11*uint32(g11) + 32768) >> 16)
					dp[di+2] = uint8((w00*uint32(b00) + w10*uint32(b10) + w01*uint32(b01) + w11*uint32(b11) + 32768) >> 16)
					dp[di+3] = 255
				}
			}
			return dst
		}
	}
	draw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

// ReadClipboardPNG returns verified PNG bytes suitable for Windows clipboard
// image writing. Already-valid upright PNGs are returned directly without
// re-encoding; other formats are decoded upright and encoded as PNG.
func ReadClipboardPNG(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	clean, err := checkLocalPath(ctx, path, false, false)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(clean)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := statOpenFile(f)
	if err != nil {
		return nil, err
	}
	if st.Reparse || st.IsDir {
		return nil, ErrUnsafePath
	}
	if st.Size <= 0 || st.Size > MaxImageBytes {
		return nil, ErrTooLarge
	}
	raw, err := readExactBounded(f, st.Size, MaxImageBytes)
	if err != nil {
		return nil, err
	}
	info, err := inspectBytes(raw, int64(len(raw)))
	if err != nil {
		return nil, err
	}
	if info.MIMEType == "image/png" {
		return raw, nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidMedia, err)
	}
	rgba := toRGBAWithOrientation(img, info.Orientation)
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&out, rgba); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func toRGBAWithOrientation(src image.Image, orient int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var rgba *image.RGBA
	if direct, ok := src.(*image.RGBA); ok && direct.Rect.Min == (image.Point{}) && direct.Stride == 4*w {
		rgba = direct
	} else {
		rgba = image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Copy(rgba, image.Point{}, src, b, draw.Src, nil)
	}
	return orientRGBA(rgba, orient)
}

func orientRGBA(rgba *image.RGBA, orient int) *image.RGBA {
	if orient <= 1 || orient > 8 {
		return rgba
	}
	b := rgba.Bounds()
	w, h := b.Dx(), b.Dy()
	dstW, dstH := w, h
	if orient >= 5 && orient <= 8 {
		dstW, dstH = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	srcPix, dstPix := rgba.Pix, dst.Pix
	srcStride, dstStride := rgba.Stride, dst.Stride
	switch orient {
	case 2: // flip horizontal
		for y := 0; y < h; y++ {
			sRow, dRow := y*srcStride, y*dstStride
			for x := 0; x < w; x++ {
				si, di := sRow+x*4, dRow+(w-1-x)*4
				copy(dstPix[di:di+4], srcPix[si:si+4])
			}
		}
	case 3: // rotate 180
		for y := 0; y < h; y++ {
			sRow, dRow := y*srcStride, (h-1-y)*dstStride
			for x := 0; x < w; x++ {
				si, di := sRow+x*4, dRow+(w-1-x)*4
				copy(dstPix[di:di+4], srcPix[si:si+4])
			}
		}
	case 4: // flip vertical
		for y := 0; y < h; y++ {
			sRow, dRow := y*srcStride, (h-1-y)*dstStride
			copy(dstPix[dRow:dRow+w*4], srcPix[sRow:sRow+w*4])
		}
	case 5: // transpose
		for y := 0; y < h; y++ {
			sRow := y * srcStride
			for x := 0; x < w; x++ {
				si, di := sRow+x*4, x*dstStride+y*4
				copy(dstPix[di:di+4], srcPix[si:si+4])
			}
		}
	case 6: // rotate 90 CW
		for y := 0; y < h; y++ {
			sRow := y * srcStride
			dx := (h - 1 - y) * 4
			for x := 0; x < w; x++ {
				si, di := sRow+x*4, x*dstStride+dx
				copy(dstPix[di:di+4], srcPix[si:si+4])
			}
		}
	case 7: // transverse
		for y := 0; y < h; y++ {
			sRow := y * srcStride
			dx := (h - 1 - y) * 4
			for x := 0; x < w; x++ {
				si, di := sRow+x*4, (w-1-x)*dstStride+dx
				copy(dstPix[di:di+4], srcPix[si:si+4])
			}
		}
	case 8: // rotate 270 CW
		for y := 0; y < h; y++ {
			sRow := y * srcStride
			dx := y * 4
			for x := 0; x < w; x++ {
				si, di := sRow+x*4, (w-1-x)*dstStride+dx
				copy(dstPix[di:di+4], srcPix[si:si+4])
			}
		}
	}
	return dst
}
