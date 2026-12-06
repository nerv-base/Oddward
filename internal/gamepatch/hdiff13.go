// SPDX-License-Identifier: GPL-3.0-or-later
package gamepatch

// This decoder is independently implemented from the HDIFF13 wire format.
// Format inspection: HDiffPatch's public format and offline MIT reference.
// No reference implementation code or game data is included here.

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"sync"
)

const (
	maxSectionBuffer = 256 << 10
	oldBlockShift    = 16
	oldBlockSize     = 1 << oldBlockShift // 64 KiB
	oldCacheSlots    = 16                 // 1 MiB total across 16 block-aligned slots
	oldDirectCutover = 256 << 10
)

var (
	sectionBufPool = sync.Pool{New: func() any { b := make([]byte, maxSectionBuffer); return &b }}
	oldCachePool   = sync.Pool{New: func() any { b := make([]byte, oldCacheSlots*oldBlockSize); return &b }}
	ioBufPool      = sync.Pool{New: func() any { b := make([]byte, bufferSize); return &b }}
)

type section struct {
	src     io.ReaderAt
	offset  int64 // next unread file offset
	left    int64 // remaining logical bytes in section
	buf     []byte
	pooled  *[]byte
	r, w    int
	maxRead int
}

func newSection(f io.ReaderAt, offset, size int64) *section {
	bufSize := int(min(size, maxSectionBuffer))
	if bufSize < 16 {
		bufSize = 16
	}
	var buf []byte
	var pooled *[]byte
	if size >= 4096 {
		pooled = sectionBufPool.Get().(*[]byte)
		buf = (*pooled)[:bufSize]
	} else {
		buf = make([]byte, bufSize)
	}
	return &section{src: f, offset: offset, left: size, buf: buf, pooled: pooled, maxRead: bufSize}
}

func (s *section) release() {
	if s.pooled != nil {
		sectionBufPool.Put(s.pooled)
		s.pooled = nil
		s.buf = nil
	}
}

func (s *section) refill() error {
	unbuffered := s.left - int64(s.w-s.r)
	if unbuffered <= 0 {
		return fmt.Errorf("%w: truncated section", ErrCorruptPatch)
	}
	want := int(min(unbuffered, int64(s.maxRead)))
	n, err := s.src.ReadAt(s.buf[:want], s.offset)
	if n > 0 {
		s.offset += int64(n)
		s.r = 0
		s.w = n
		return nil
	}
	if err == nil {
		err = io.ErrUnexpectedEOF
	}
	return fmt.Errorf("%w: section read: %w", ErrCorruptPatch, err)
}

func (s *section) ReadByte() (byte, error) {
	if s.r < s.w {
		b := s.buf[s.r]
		s.r++
		s.left--
		return b, nil
	}
	if s.left == 0 {
		return 0, fmt.Errorf("%w: truncated section", ErrCorruptPatch)
	}
	if err := s.refill(); err != nil {
		return 0, err
	}
	b := s.buf[s.r]
	s.r++
	s.left--
	return b, nil
}

// peek returns up to n contiguous buffered bytes and advances the cursor.
func (s *section) peek(n int) ([]byte, error) {
	if int64(n) > s.left {
		return nil, fmt.Errorf("%w: section underflow", ErrCorruptPatch)
	}
	if s.r == s.w {
		if err := s.refill(); err != nil {
			return nil, err
		}
	}
	avail := min(n, s.w-s.r)
	out := s.buf[s.r : s.r+avail]
	s.r += avail
	s.left -= int64(avail)
	return out, nil
}

// skip discards n bytes from the section without copying into caller buffers.
func (s *section) skip(n int64) error {
	if n > s.left {
		return fmt.Errorf("%w: section underflow", ErrCorruptPatch)
	}
	buffered := int64(s.w - s.r)
	if n <= buffered {
		s.r += int(n)
		s.left -= n
		return nil
	}
	s.r, s.w = 0, 0
	s.offset += n - buffered
	s.left -= n
	return nil
}

func (s *section) read(p []byte) error {
	if int64(len(p)) > s.left {
		return fmt.Errorf("%w: section underflow", ErrCorruptPatch)
	}
	for len(p) > 0 {
		if s.r < s.w {
			n := copy(p, s.buf[s.r:s.w])
			s.r += n
			s.left -= int64(n)
			p = p[n:]
			continue
		}
		if len(p) >= s.maxRead {
			n, err := s.src.ReadAt(p, s.offset)
			if n > 0 {
				s.offset += int64(n)
				s.left -= int64(n)
				p = p[n:]
			}
			if len(p) == 0 {
				return nil
			}
			if err != nil {
				return fmt.Errorf("%w: section read: %w", ErrCorruptPatch, err)
			}
			if n == 0 {
				return fmt.Errorf("%w: section read: %w", ErrCorruptPatch, io.ErrUnexpectedEOF)
			}
			continue
		}
		if err := s.refill(); err != nil {
			return err
		}
	}
	return nil
}

// uintTag reads one tagged, most-significant-group-first base-128 integer.
// All offsets remain signed int64 so every subsequent bound check is safe.
func uintTag(s *section, bits uint) (int64, byte, error) {
	first, err := s.ReadByte()
	if err != nil {
		return 0, 0, err
	}
	payloadBits := 7 - bits
	value := int64(first & byte((1<<payloadBits)-1))
	tag := byte(0)
	if bits != 0 {
		tag = first >> (8 - bits)
	}
	more := first&(1<<payloadBits) != 0
	for groups := 1; more; groups++ {
		if groups >= 10 {
			return 0, 0, fmt.Errorf("%w: overlong integer", ErrCorruptPatch)
		}
		next, err := s.ReadByte()
		if err != nil {
			return 0, 0, err
		}
		low := int64(next & 127)
		if value > (math.MaxInt64-low)/128 {
			return 0, 0, fmt.Errorf("%w: integer overflow", ErrCorruptPatch)
		}
		value = value*128 + low
		more = next&128 != 0
	}
	return value, tag, nil
}
func uintValue(s *section) (int64, error) { v, _, err := uintTag(s, 0); return v, err }

type patchHeader struct {
	newSize, oldSize, coverCount int64
	offsets, sizes               [4]int64
}

func readHeader(f io.ReaderAt, size int64) (patchHeader, error) {
	var h patchHeader
	s := newSection(f, 0, size)
	defer s.release()
	var magic [9]byte
	if err := s.read(magic[:]); err != nil {
		return h, err
	}
	if string(magic[:]) != "HDIFF13&\x00" {
		return h, ErrUnsupportedPatch
	}
	for _, dest := range []*int64{&h.newSize, &h.oldSize, &h.coverCount} {
		v, err := uintValue(s)
		if err != nil {
			return h, err
		}
		*dest = v
	}
	for i := range h.sizes {
		v, err := uintValue(s)
		if err != nil {
			return h, err
		}
		h.sizes[i] = v
		c, err := uintValue(s)
		if err != nil {
			return h, err
		}
		if c != 0 {
			return h, fmt.Errorf("%w: section=%d compression=%d", ErrUnsupportedPatch, i, c)
		}
	}
	offset := size - s.left
	for i, n := range h.sizes {
		h.offsets[i] = offset
		if n > size-offset {
			return h, fmt.Errorf("%w: section=%d exceeds blob", ErrCorruptPatch, i)
		}
		offset += n
	}
	if offset != size || h.coverCount > h.sizes[0]/3 {
		return h, fmt.Errorf("%w: section lengths or cover count", ErrCorruptPatch)
	}
	return h, nil
}

// addBytesMod256 adds src into dst byte-wise modulo 256 using 64-bit SWAR
// parallel lane addition (8 bytes per iteration, zero cross-lane carry).
func addBytesMod256(dst, src []byte) {
	const (
		lo7 = 0x7f7f7f7f7f7f7f7f
		hi1 = 0x8080808080808080
	)
	n := len(src)
	i := 0
	for ; i+8 <= n; i += 8 {
		a := binary.LittleEndian.Uint64(dst[i:])
		b := binary.LittleEndian.Uint64(src[i:])
		sum := ((a & lo7) + (b & lo7)) ^ ((a ^ b) & hi1)
		binary.LittleEndian.PutUint64(dst[i:], sum)
	}
	for ; i < n; i++ {
		dst[i] += src[i]
	}
}

// addConstMod256 adds constant v to every byte of dst modulo 256 using 64-bit SWAR.
func addConstMod256(dst []byte, v byte) {
	const (
		lo7 = 0x7f7f7f7f7f7f7f7f
		hi1 = 0x8080808080808080
	)
	n := len(dst)
	i := 0
	if n >= 8 {
		b := uint64(v) * 0x0101010101010101
		bLo := b & lo7
		bHi := b & hi1
		for ; i+8 <= n; i += 8 {
			a := binary.LittleEndian.Uint64(dst[i:])
			sum := ((a & lo7) + bLo) ^ ((a & hi1) ^ bHi)
			binary.LittleEndian.PutUint64(dst[i:], sum)
		}
	}
	for ; i < n; i++ {
		dst[i] += v
	}
}

type rle struct {
	controls, codes *section
	remaining       int64
	kind, value     byte
}

func (r *rle) consume(data []byte, add bool) error {
	for len(data) > 0 {
		if r.remaining == 0 {
			n, kind, err := uintTag(r.controls, 2)
			if err != nil {
				return err
			}
			if n == math.MaxInt64 {
				return fmt.Errorf("%w: RLE length overflow", ErrCorruptPatch)
			}
			r.remaining = n + 1
			r.kind = kind
			r.value = 0
			if kind == 1 {
				r.value = 255
			}
			if kind == 2 {
				r.value, err = r.codes.ReadByte()
				if err != nil {
					return err
				}
			}
		}
		count := len(data)
		if int64(count) > r.remaining {
			count = int(r.remaining)
		}
		if r.kind == 3 {
			if !add {
				if err := r.codes.skip(int64(count)); err != nil {
					return err
				}
			} else {
				for pos := 0; pos < count; {
					chunk, err := r.codes.peek(count - pos)
					if err != nil {
						return err
					}
					addBytesMod256(data[pos:pos+len(chunk)], chunk)
					pos += len(chunk)
				}
			}
		} else if add && r.value != 0 {
			addConstMod256(data[:count], r.value)
		}
		data = data[count:]
		r.remaining -= int64(count)
	}
	return nil
}

type oldCacheTag struct {
	blk int64
	len int
}

// bufferedOld caches up to 1 MiB of the old file in 16 x 64 KiB block-aligned
// slots so back-jumping covers across multiple regions hit memory instead of
// thrashing a single sliding window.
type bufferedOld struct {
	src    io.ReaderAt
	size   int64
	pooled *[]byte
	data   []byte
	tags   [oldCacheSlots]oldCacheTag
}

func newBufferedOld(src io.ReaderAt, size int64) bufferedOld {
	b := bufferedOld{src: src, size: size}
	for i := range b.tags {
		b.tags[i].blk = -1
	}
	return b
}

func (b *bufferedOld) release() {
	if b.pooled != nil {
		oldCachePool.Put(b.pooled)
		b.pooled = nil
		b.data = nil
	}
}

func (b *bufferedOld) readAt(p []byte, offset int64) error {
	if len(p) == 0 {
		return nil
	}
	if len(p) >= oldDirectCutover {
		n, err := b.src.ReadAt(p, offset)
		if n == len(p) && (err == nil || err == io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		return io.ErrUnexpectedEOF
	}
	if b.data == nil {
		b.pooled = oldCachePool.Get().(*[]byte)
		b.data = *b.pooled
	}
	for len(p) > 0 {
		blk := offset >> oldBlockShift
		slot := int(blk & (oldCacheSlots - 1))
		base := slot << oldBlockShift
		inBlk := int(offset & (oldBlockSize - 1))
		if b.tags[slot].blk != blk {
			blkStart := blk << oldBlockShift
			want := int(min(int64(oldBlockSize), b.size-blkStart))
			if want <= 0 {
				return io.ErrUnexpectedEOF
			}
			n, err := b.src.ReadAt(b.data[base:base+want], blkStart)
			if n <= inBlk {
				if err != nil {
					return err
				}
				return io.ErrUnexpectedEOF
			}
			b.tags[slot] = oldCacheTag{blk: blk, len: n}
		}
		avail := b.tags[slot].len - inBlk
		if avail <= 0 {
			return io.ErrUnexpectedEOF
		}
		take := min(len(p), avail)
		copy(p[:take], b.data[base+inBlk:base+inBlk+take])
		p = p[take:]
		offset += int64(take)
	}
	return nil
}

func decode(ctx context.Context, old, patch io.ReaderAt, out io.Writer, h patchHeader, buffer []byte, report func(int64, int64)) (string, error) {
	sections := [4]*section{}
	for i := range sections {
		sections[i] = newSection(patch, h.offsets[i], h.sizes[i])
	}
	defer func() {
		for _, s := range sections {
			if s != nil {
				s.release()
			}
		}
	}()
	covers, literals := sections[0], sections[3]
	delta := rle{controls: sections[1], codes: sections[2]}
	oldSrc := newBufferedOld(old, h.oldSize)
	defer oldSrc.release()

	outHash := md5.New()
	var altPooled *[]byte
	var altBuf []byte
	curBuf := buffer
	outPos := 0
	written := int64(0)

	// Pipeline MD5 hashing + disk writes on a single background goroutine once
	// output exceeds one full buffer (1 MiB), keeping small files zero-goroutine.
	type flushReq struct {
		data    []byte
		written int64
	}
	var flushCh chan flushReq
	var flushDone chan error
	var pending bool
	var pendingWritten int64
	defer func() {
		if flushCh != nil {
			if pending {
				<-flushDone
			}
			close(flushCh)
		}
		if altPooled != nil {
			ioBufPool.Put(altPooled)
		}
	}()

	waitFlush := func() error {
		if !pending {
			return nil
		}
		err := <-flushDone
		pending = false
		if err != nil {
			return err
		}
		if report != nil {
			report(pendingWritten, h.newSize)
		}
		return ctx.Err()
	}

	flushBlock := func(final bool) error {
		if outPos == 0 {
			if final {
				return waitFlush()
			}
			return nil
		}
		if err := waitFlush(); err != nil {
			return err
		}
		chunk := curBuf[:outPos]
		totalAfter := written + int64(outPos)
		if final {
			outHash.Write(chunk)
			if err := writeFull(out, chunk); err != nil {
				return err
			}
			written = totalAfter
			outPos = 0
			if report != nil {
				report(written, h.newSize)
			}
			return ctx.Err()
		}
		if flushCh == nil {
			altPooled = ioBufPool.Get().(*[]byte)
			altBuf = *altPooled
			flushCh = make(chan flushReq, 1)
			flushDone = make(chan error, 1)
			go func() {
				for req := range flushCh {
					outHash.Write(req.data)
					flushDone <- writeFull(out, req.data)
				}
			}()
		}
		written = totalAfter
		pendingWritten = totalAfter
		pending = true
		flushCh <- flushReq{data: chunk, written: totalAfter}
		curBuf, altBuf = altBuf, curBuf
		outPos = 0
		return nil
	}

	// The delta stream spans ALL output bytes; literal deltas are consumed but
	// ignored. Old-file bytes receive unsigned byte addition modulo 256.
	transfer := func(offset, count int64, fromOld bool) error {
		if count < 0 || count > h.newSize-(written+int64(outPos)) {
			return fmt.Errorf("%w: output range exceeds newSize", ErrCorruptPatch)
		}
		for count > 0 {
			space := int64(len(curBuf) - outPos)
			n := min(space, count)
			block := curBuf[outPos : outPos+int(n)]
			if fromOld {
				if err := oldSrc.readAt(block, offset); err != nil {
					return err
				}
			} else if err := literals.read(block); err != nil {
				return err
			}
			if err := delta.consume(block, fromOld); err != nil {
				return err
			}
			outPos += int(n)
			offset += n
			count -= n
			if outPos == len(curBuf) {
				if err := flushBlock(false); err != nil {
					return err
				}
			}
		}
		return nil
	}

	oldEnd := int64(0)
	for i := int64(0); i < h.coverCount; i++ {
		if i&1023 == 0 {
			if err := ctx.Err(); err != nil {
				return "", err
			}
		}
		distance, sign, err := uintTag(covers, 1)
		if err != nil {
			return "", err
		}
		position := int64(0)
		if sign == 0 {
			if distance > h.oldSize-oldEnd {
				return "", fmt.Errorf("%w: cover=%d forward old offset", ErrCorruptPatch, i)
			}
			position = oldEnd + distance
		} else {
			if distance > oldEnd {
				return "", fmt.Errorf("%w: cover=%d negative old offset", ErrCorruptPatch, i)
			}
			position = oldEnd - distance
		}
		gap, err := uintValue(covers)
		if err != nil {
			return "", err
		}
		length, err := uintValue(covers)
		if err != nil {
			return "", err
		}
		if length > h.oldSize-position {
			return "", fmt.Errorf("%w: cover=%d old range", ErrCorruptPatch, i)
		}
		if err = transfer(0, gap, false); err != nil {
			return "", err
		}
		if err = transfer(position, length, true); err != nil {
			return "", err
		}
		oldEnd = position + length
	}
	if err := transfer(0, h.newSize-(written+int64(outPos)), false); err != nil {
		return "", err
	}
	if covers.left != 0 || literals.left != 0 || delta.controls.left != 0 || delta.codes.left != 0 || delta.remaining != 0 {
		return "", fmt.Errorf("%w: unconsumed sections or RLE run", ErrCorruptPatch)
	}
	if err := flushBlock(true); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(outHash.Sum(nil)), nil
}
