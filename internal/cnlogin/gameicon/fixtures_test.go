// SPDX-License-Identifier: GPL-3.0-or-later

package gameicon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

type peResourceEntry struct {
	id   uint32
	dir  *peResourceDir
	data []byte
}

type peResourceDir struct {
	entries []peResourceEntry
}

const (
	testResourceRVA  = 0x1000
	testResourceFile = 0x200
)

func align4(buf []byte) []byte {
	for len(buf)%4 != 0 {
		buf = append(buf, 0)
	}
	return buf
}

func encodeResourceDir(buf []byte, dir *peResourceDir, rsrcRVA uint32) ([]byte, uint32) {
	buf = align4(buf)
	start := len(buf)
	header := make([]byte, 16+8*len(dir.entries))
	binary.LittleEndian.PutUint16(header[14:], uint16(len(dir.entries)))
	buf = append(buf, header...)
	for i, entry := range dir.entries {
		pos := start + 16 + 8*i
		binary.LittleEndian.PutUint32(buf[pos:], entry.id)
		if entry.dir != nil {
			childBuf, childOffset := encodeResourceDir(buf, entry.dir, rsrcRVA)
			buf = childBuf
			binary.LittleEndian.PutUint32(buf[pos+4:], childOffset|0x80000000)
			continue
		}
		buf = align4(buf)
		dataEntryOffset := uint32(len(buf))
		buf = append(buf, make([]byte, 16)...)
		buf = align4(buf)
		dataOffset := uint32(len(buf))
		buf = append(buf, entry.data...)
		binary.LittleEndian.PutUint32(buf[pos+4:], dataEntryOffset)
		binary.LittleEndian.PutUint32(buf[dataEntryOffset:], rsrcRVA+dataOffset)
		binary.LittleEndian.PutUint32(buf[dataEntryOffset+4:], uint32(len(entry.data)))
	}
	return buf, uint32(start)
}

func buildTestPE(t *testing.T, pe32 bool, rsrc *peResourceDir) []byte {
	t.Helper()
	resource, rootOffset := encodeResourceDir(nil, rsrc, testResourceRVA)
	if rootOffset != 0 {
		t.Fatalf("resource root offset = %d, want 0", rootOffset)
	}

	const peOffset = 0x80
	optSize := uint16(240)
	magic := uint16(0x20b)
	numberDirsOffset := 108
	dirOffset := 112
	if pe32 {
		optSize = 224
		magic = 0x10b
		numberDirsOffset = 92
		dirOffset = 96
	}
	headerLen := peOffset + 4 + 20 + int(optSize) + 40
	file := make([]byte, headerLen)
	copy(file, "MZ")
	binary.LittleEndian.PutUint32(file[0x3c:], peOffset)
	copy(file[peOffset:], "PE\x00\x00")
	coff := peOffset + 4
	machine := uint16(0x8664)
	if pe32 {
		machine = 0x14c
	}
	binary.LittleEndian.PutUint16(file[coff:], machine)
	binary.LittleEndian.PutUint16(file[coff+2:], 1)
	binary.LittleEndian.PutUint16(file[coff+16:], optSize)
	binary.LittleEndian.PutUint16(file[coff+18:], 0x22)
	opt := coff + 20
	binary.LittleEndian.PutUint16(file[opt:], magic)
	binary.LittleEndian.PutUint32(file[opt+numberDirsOffset:], 16)
	resourceDir := opt + dirOffset + 2*8
	binary.LittleEndian.PutUint32(file[resourceDir:], testResourceRVA)
	binary.LittleEndian.PutUint32(file[resourceDir+4:], uint32(len(resource)))
	section := opt + int(optSize)
	copy(file[section:], ".rsrc")
	binary.LittleEndian.PutUint32(file[section+8:], uint32(len(resource)))
	binary.LittleEndian.PutUint32(file[section+12:], testResourceRVA)
	binary.LittleEndian.PutUint32(file[section+16:], uint32(len(resource)))
	binary.LittleEndian.PutUint32(file[section+20:], testResourceFile)

	file = append(file, make([]byte, testResourceFile-len(file))...)
	file = append(file, resource...)
	return file
}

type testIconEntry struct {
	width, height uint16
	bitCount      uint16
	id            uint16
	data          []byte
}

func groupIconResource(entries []testIconEntry) []byte {
	buf := make([]byte, 6+14*len(entries))
	binary.LittleEndian.PutUint16(buf[2:], 1)
	binary.LittleEndian.PutUint16(buf[4:], uint16(len(entries)))
	for i, entry := range entries {
		pos := 6 + 14*i
		buf[pos] = byte(entry.width)
		buf[pos+1] = byte(entry.height)
		binary.LittleEndian.PutUint16(buf[pos+4:], 1)
		binary.LittleEndian.PutUint16(buf[pos+6:], entry.bitCount)
		binary.LittleEndian.PutUint32(buf[pos+8:], uint32(len(entry.data)))
		binary.LittleEndian.PutUint16(buf[pos+12:], entry.id)
	}
	return buf
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8((x * 37) % 256), G: uint8((y * 53) % 256), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testDIB32(w, h int) []byte {
	rowStride := w * 4
	xorSize := rowStride * h
	maskStride := ((w + 31) / 32) * 4
	maskSize := maskStride * h
	buf := make([]byte, 40+xorSize+maskSize)
	binary.LittleEndian.PutUint32(buf[0:], 40)
	binary.LittleEndian.PutUint32(buf[4:], uint32(w))
	binary.LittleEndian.PutUint32(buf[8:], uint32(h*2))
	binary.LittleEndian.PutUint16(buf[12:], 1)
	binary.LittleEndian.PutUint16(buf[14:], 32)
	binary.LittleEndian.PutUint32(buf[16:], 0)
	binary.LittleEndian.PutUint32(buf[20:], uint32(xorSize))
	// DIB rows are stored bottom-up.
	set := func(x, yFromTop int, c color.NRGBA) {
		offset := 40 + (h-1-yFromTop)*rowStride + x*4
		buf[offset] = c.B
		buf[offset+1] = c.G
		buf[offset+2] = c.R
		buf[offset+3] = c.A
	}
	array := [2][2]color.NRGBA{
		{{R: 255, G: 0, B: 0, A: 255}, {R: 0, G: 255, B: 0, A: 255}},
		{{R: 0, G: 0, B: 255, A: 255}, {R: 255, G: 255, B: 255, A: 128}},
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			set(x, y, array[y][x])
		}
	}
	return buf
}

func writeTestPE(t *testing.T, pe32 bool, rsrc *peResourceDir) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.exe")
	if err := os.WriteFile(path, buildTestPE(t, pe32, rsrc), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func iconResourceTree(entries []testIconEntry) *peResourceDir {
	icons := make([]peResourceEntry, 0, len(entries))
	for _, entry := range entries {
		icons = append(icons, peResourceEntry{
			id: uint32(entry.id),
			dir: &peResourceDir{entries: []peResourceEntry{{
				id:   0x409,
				data: entry.data,
			}}},
		})
	}
	group := groupIconResource(entries)
	return &peResourceDir{entries: []peResourceEntry{
		{id: 14, dir: &peResourceDir{entries: []peResourceEntry{{
			id:  1,
			dir: &peResourceDir{entries: []peResourceEntry{{id: 0x409, data: group}}},
		}}}},
		{id: 3, dir: &peResourceDir{entries: icons}},
	}}
}
