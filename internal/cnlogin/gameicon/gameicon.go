// SPDX-License-Identifier: GPL-3.0-or-later

// Package gameicon extracts the application icon embedded in a Windows PE
// executable without loading the whole file into memory.
package gameicon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"sort"
)

const (
	maxHeaderSize       = 1 << 20
	maxOptionalHeader   = 4096
	maxSections         = 256
	maxResourceSize     = 64 << 20
	maxIconResourceSize = 8 << 20
	maxIconDimension    = 1024
	rtIcon              = 3
	rtGroupIcon         = 14
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// Icon is one extracted icon encoded as PNG.
type Icon struct {
	PNG    []byte
	Width  int
	Height int
}

// ExtractFirst returns the first icon extracted from paths. Missing files and
// files without a usable icon are skipped; an error is returned only when every
// candidate fails.
func ExtractFirst(paths []string) (Icon, error) {
	var lastErr error
	for _, path := range paths {
		if path == "" {
			continue
		}
		icon, err := Extract(path)
		if err == nil {
			return icon, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("gameicon: no candidate executable")
	}
	return Icon{}, lastErr
}

// Extract reads the largest icon from the RT_GROUP_ICON / RT_ICON resources of
// the PE32 or PE32+ executable at path and returns it as PNG bytes.
func Extract(path string) (Icon, error) {
	file, err := os.Open(path)
	if err != nil {
		return Icon{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Icon{}, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return Icon{}, errors.New("gameicon: executable is not a regular file")
	}
	p, err := openPE(file, info.Size())
	if err != nil {
		return Icon{}, err
	}
	return p.extractIcon()
}

type peSection struct {
	virtualAddress uint32
	rawSize        uint32
	rawPointer     uint32
}

type peFile struct {
	file         *os.File
	size         int64
	sections     []peSection
	resourceBase int64
	resourceSize uint64
}

type resEntry struct {
	id         uint32
	named      bool
	offsetData uint32
	subdir     bool
}

type groupEntry struct {
	width    int
	height   int
	bitCount uint16
	id       uint16
}

func openPE(file *os.File, size int64) (*peFile, error) {
	readExact := func(offset int64, length int) ([]byte, error) {
		if offset < 0 || length < 0 || int64(length) > size || offset > size-int64(length) {
			return nil, errors.New("gameicon: PE header out of bounds")
		}
		buf := make([]byte, length)
		if _, err := io.ReadFull(io.NewSectionReader(file, offset, int64(length)), buf); err != nil {
			return nil, err
		}
		return buf, nil
	}
	dos, err := readExact(0, 0x40)
	if err != nil {
		return nil, err
	}
	if dos[0] != 'M' || dos[1] != 'Z' {
		return nil, errors.New("gameicon: missing MZ header")
	}
	peOffset := int64(binary.LittleEndian.Uint32(dos[0x3c:]))
	if peOffset < 0x40 || peOffset > maxHeaderSize || peOffset > size-24 {
		return nil, errors.New("gameicon: invalid PE header offset")
	}
	coff, err := readExact(peOffset, 24)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(coff[:4], []byte("PE\x00\x00")) {
		return nil, errors.New("gameicon: missing PE signature")
	}
	numSections := int(binary.LittleEndian.Uint16(coff[6:]))
	optSize := int(binary.LittleEndian.Uint16(coff[20:]))
	if numSections <= 0 || numSections > maxSections || optSize < 2 || optSize > maxOptionalHeader {
		return nil, errors.New("gameicon: invalid COFF header")
	}
	opt, err := readExact(peOffset+24, optSize)
	if err != nil {
		return nil, err
	}
	magic := binary.LittleEndian.Uint16(opt[0:])
	var numberDirsOffset, dirOffset int
	switch magic {
	case 0x10b:
		numberDirsOffset, dirOffset = 92, 96
	case 0x20b:
		numberDirsOffset, dirOffset = 108, 112
	default:
		return nil, errors.New("gameicon: unsupported optional header magic")
	}
	if optSize < numberDirsOffset+4 || optSize < dirOffset+3*8 {
		return nil, errors.New("gameicon: optional header too small")
	}
	numberDirs := binary.LittleEndian.Uint32(opt[numberDirsOffset:])
	if numberDirs <= 2 {
		return nil, errors.New("gameicon: executable has no resource directory")
	}
	resourceRVA := binary.LittleEndian.Uint32(opt[dirOffset+2*8:])
	resourceSize := binary.LittleEndian.Uint32(opt[dirOffset+2*8+4:])
	if resourceRVA == 0 || resourceSize == 0 || resourceSize > maxResourceSize {
		return nil, errors.New("gameicon: invalid resource directory")
	}

	sectionOffset := peOffset + 24 + int64(optSize)
	sectionTable, err := readExact(sectionOffset, numSections*40)
	if err != nil {
		return nil, err
	}
	sections := make([]peSection, 0, numSections)
	for i := 0; i < numSections; i++ {
		raw := sectionTable[i*40:]
		section := peSection{
			virtualAddress: binary.LittleEndian.Uint32(raw[12:]),
			rawSize:        binary.LittleEndian.Uint32(raw[16:]),
			rawPointer:     binary.LittleEndian.Uint32(raw[20:]),
		}
		if section.rawSize == 0 {
			continue
		}
		if int64(section.rawPointer) > size || int64(section.rawSize) > size-int64(section.rawPointer) {
			return nil, errors.New("gameicon: section out of bounds")
		}
		sections = append(sections, section)
	}
	p := &peFile{file: file, size: size, sections: sections}
	base, err := p.rvaToOffset(resourceRVA, 0)
	if err != nil {
		return nil, err
	}
	resourceSpan := p.sectionRemaining(resourceRVA)
	if uint64(resourceSize) > resourceSpan || base > size-int64(resourceSize) {
		return nil, errors.New("gameicon: resource directory exceeds section bounds")
	}
	p.resourceBase = base
	p.resourceSize = uint64(resourceSize)
	return p, nil
}

func (p *peFile) rvaToOffset(rva uint32, need uint64) (int64, error) {
	off, remaining, ok := p.locateRVA(rva)
	if !ok || need > remaining {
		return 0, errors.New("gameicon: RVA outside PE sections")
	}
	return off, nil
}

func (p *peFile) locateRVA(rva uint32) (int64, uint64, bool) {
	for _, section := range p.sections {
		if rva < section.virtualAddress {
			continue
		}
		delta := uint64(rva - section.virtualAddress)
		if delta >= uint64(section.rawSize) {
			continue
		}
		remaining := uint64(section.rawSize) - delta
		offset := int64(section.rawPointer) + int64(delta)
		if offset < 0 || offset > p.size || remaining > uint64(p.size-offset) {
			return 0, 0, false
		}
		return offset, remaining, true
	}
	return 0, 0, false
}

func (p *peFile) sectionRemaining(rva uint32) uint64 {
	_, remaining, ok := p.locateRVA(rva)
	if !ok {
		return 0
	}
	return remaining
}

func (p *peFile) readAtOffset(offset int64, length int) ([]byte, error) {
	if offset < 0 || length < 0 || offset > p.size || int64(length) > p.size-offset {
		return nil, errors.New("gameicon: read out of bounds")
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(io.NewSectionReader(p.file, offset, int64(length)), buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func (p *peFile) resAt(offset uint32, length int) ([]byte, error) {
	if length < 0 || uint64(offset) > p.resourceSize || uint64(length) > p.resourceSize-uint64(offset) {
		return nil, errors.New("gameicon: resource offset out of bounds")
	}
	return p.readAtOffset(p.resourceBase+int64(offset), length)
}

func (p *peFile) readRVA(rva uint32, length int) ([]byte, error) {
	offset, err := p.rvaToOffset(rva, uint64(length))
	if err != nil {
		return nil, err
	}
	return p.readAtOffset(offset, length)
}

func (p *peFile) resDir(offset uint32) ([]resEntry, error) {
	header, err := p.resAt(offset, 16)
	if err != nil {
		return nil, err
	}
	named := int(binary.LittleEndian.Uint16(header[12:]))
	idCount := int(binary.LittleEndian.Uint16(header[14:]))
	count := named + idCount
	if count < 0 || count > 4096 {
		return nil, errors.New("gameicon: resource directory entry count out of bounds")
	}
	table, err := p.resAt(offset+16, count*8)
	if err != nil {
		return nil, err
	}
	entries := make([]resEntry, 0, count)
	for i := 0; i < count; i++ {
		raw := table[i*8:]
		nameOrID := binary.LittleEndian.Uint32(raw[0:])
		offsetData := binary.LittleEndian.Uint32(raw[4:])
		entry := resEntry{
			named:      nameOrID&0x80000000 != 0,
			subdir:     offsetData&0x80000000 != 0,
			offsetData: offsetData & 0x7fffffff,
		}
		if !entry.named {
			entry.id = nameOrID
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (p *peFile) resourceIDs(resourceType uint32) ([]uint32, error) {
	root, err := p.resDir(0)
	if err != nil {
		return nil, err
	}
	for _, entry := range root {
		if entry.named || entry.id != resourceType {
			continue
		}
		if !entry.subdir {
			return nil, errors.New("gameicon: resource type is not a directory")
		}
		children, err := p.resDir(entry.offsetData)
		if err != nil {
			return nil, err
		}
		ids := make([]uint32, 0, len(children))
		for _, child := range children {
			if !child.named {
				ids = append(ids, child.id)
			}
		}
		return ids, nil
	}
	return nil, fmt.Errorf("gameicon: resource type %d not found", resourceType)
}

func (p *peFile) resourceData(resourceType, id uint32) ([]byte, error) {
	root, err := p.resDir(0)
	if err != nil {
		return nil, err
	}
	var typeEntry *resEntry
	for i := range root {
		if !root[i].named && root[i].id == resourceType {
			typeEntry = &root[i]
			break
		}
	}
	if typeEntry == nil || !typeEntry.subdir {
		return nil, fmt.Errorf("gameicon: resource type %d not found", resourceType)
	}
	typeChildren, err := p.resDir(typeEntry.offsetData)
	if err != nil {
		return nil, err
	}
	var idEntry *resEntry
	for i := range typeChildren {
		if !typeChildren[i].named && typeChildren[i].id == id {
			idEntry = &typeChildren[i]
			break
		}
	}
	if idEntry == nil || !idEntry.subdir {
		return nil, fmt.Errorf("gameicon: resource %d/%d not found", resourceType, id)
	}
	langChildren, err := p.resDir(idEntry.offsetData)
	if err != nil {
		return nil, err
	}
	for _, lang := range langChildren {
		if lang.subdir {
			continue
		}
		dataEntry, err := p.resAt(lang.offsetData, 16)
		if err != nil {
			return nil, err
		}
		dataRVA := binary.LittleEndian.Uint32(dataEntry[0:])
		size := binary.LittleEndian.Uint32(dataEntry[4:])
		if size == 0 || size > maxIconResourceSize {
			return nil, errors.New("gameicon: icon resource size out of bounds")
		}
		return p.readRVA(dataRVA, int(size))
	}
	return nil, fmt.Errorf("gameicon: resource %d/%d has no language data", resourceType, id)
}

func (p *peFile) extractIcon() (Icon, error) {
	groupIDs, err := p.resourceIDs(rtGroupIcon)
	if err != nil {
		return Icon{}, err
	}
	var candidates []groupEntry
	seen := make(map[uint16]bool)
	for _, groupID := range groupIDs {
		data, err := p.resourceData(rtGroupIcon, groupID)
		if err != nil {
			return Icon{}, err
		}
		entries, err := parseGroupIcon(data)
		if err != nil {
			return Icon{}, err
		}
		for _, entry := range entries {
			if !seen[entry.id] {
				seen[entry.id] = true
				candidates = append(candidates, entry)
			}
		}
	}
	if len(candidates) == 0 {
		return Icon{}, errors.New("gameicon: no group icon entries")
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ai, aj := candidates[i].width*candidates[i].height, candidates[j].width*candidates[j].height
		if ai != aj {
			return ai > aj
		}
		if candidates[i].bitCount != candidates[j].bitCount {
			return candidates[i].bitCount > candidates[j].bitCount
		}
		return candidates[i].id < candidates[j].id
	})
	var firstErr error
	for _, candidate := range candidates {
		data, err := p.resourceData(rtIcon, uint32(candidate.id))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		icon, err := decodeIconResource(data)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		return icon, nil
	}
	if firstErr == nil {
		firstErr = errors.New("gameicon: no usable icon resource")
	}
	return Icon{}, firstErr
}

func parseGroupIcon(data []byte) ([]groupEntry, error) {
	if len(data) < 6 {
		return nil, errors.New("gameicon: truncated group icon directory")
	}
	if binary.LittleEndian.Uint16(data[2:]) != 1 {
		return nil, errors.New("gameicon: unsupported group icon type")
	}
	count := int(binary.LittleEndian.Uint16(data[4:]))
	if count <= 0 || count > 256 || 6+count*14 > len(data) {
		return nil, errors.New("gameicon: invalid group icon entry count")
	}
	entries := make([]groupEntry, 0, count)
	for i := 0; i < count; i++ {
		raw := data[6+i*14:]
		width := int(raw[0])
		height := int(raw[1])
		if width == 0 {
			width = 256
		}
		if height == 0 {
			height = 256
		}
		entries = append(entries, groupEntry{
			width:    width,
			height:   height,
			bitCount: binary.LittleEndian.Uint16(raw[6:]),
			id:       binary.LittleEndian.Uint16(raw[12:]),
		})
	}
	return entries, nil
}

func decodeIconResource(data []byte) (Icon, error) {
	if len(data) < 8 {
		return Icon{}, errors.New("gameicon: icon resource too short")
	}
	if bytes.Equal(data[:8], pngSignature) {
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return Icon{}, fmt.Errorf("gameicon: invalid PNG icon: %w", err)
		}
		if config.Width <= 0 || config.Height <= 0 || config.Width > maxIconDimension || config.Height > maxIconDimension {
			return Icon{}, errors.New("gameicon: PNG icon dimensions out of bounds")
		}
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			return Icon{}, fmt.Errorf("gameicon: invalid PNG icon: %w", err)
		}
		return Icon{PNG: append([]byte(nil), data...), Width: config.Width, Height: config.Height}, nil
	}
	img, width, height, err := decodeDIB(data)
	if err != nil {
		return Icon{}, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return Icon{}, err
	}
	return Icon{PNG: buf.Bytes(), Width: width, Height: height}, nil
}

func decodeDIB(data []byte) (*image.NRGBA, int, int, error) {
	if len(data) < 40 {
		return nil, 0, 0, errors.New("gameicon: truncated DIB header")
	}
	headerSize := int(binary.LittleEndian.Uint32(data[0:]))
	if headerSize < 40 || headerSize > len(data) || headerSize > 1024 {
		return nil, 0, 0, errors.New("gameicon: invalid DIB header size")
	}
	width := int(int32(binary.LittleEndian.Uint32(data[4:])))
	heightField := int(int32(binary.LittleEndian.Uint32(data[8:])))
	bitCount := int(binary.LittleEndian.Uint16(data[14:]))
	compression := binary.LittleEndian.Uint32(data[16:])
	if width <= 0 || width > maxIconDimension || heightField == 0 || compression != 0 {
		return nil, 0, 0, errors.New("gameicon: unsupported DIB geometry")
	}
	topDown := heightField < 0
	if topDown {
		heightField = -heightField
	}
	if heightField > maxIconDimension*2 || heightField%2 != 0 {
		return nil, 0, 0, errors.New("gameicon: invalid DIB icon height")
	}
	height := heightField / 2
	if height <= 0 || height > maxIconDimension {
		return nil, 0, 0, errors.New("gameicon: invalid DIB icon height")
	}
	switch bitCount {
	case 1, 4, 8, 24, 32:
	default:
		return nil, 0, 0, errors.New("gameicon: unsupported DIB bit depth")
	}

	var palette []color.NRGBA
	pixelOffset := headerSize
	if bitCount <= 8 {
		colors := int(binary.LittleEndian.Uint32(data[32:]))
		if colors == 0 {
			colors = 1 << bitCount
		}
		if colors <= 0 || colors > 256 || pixelOffset+colors*4 > len(data) {
			return nil, 0, 0, errors.New("gameicon: invalid DIB palette")
		}
		palette = make([]color.NRGBA, colors)
		raw := data[pixelOffset:]
		for i := 0; i < colors; i++ {
			palette[i] = color.NRGBA{R: raw[i*4+2], G: raw[i*4+1], B: raw[i*4], A: 255}
		}
		pixelOffset += colors * 4
	}

	rowStride := ((width*bitCount + 31) / 32) * 4
	xorSize := rowStride * height
	maskStride := ((width + 31) / 32) * 4
	maskSize := maskStride * height
	if pixelOffset > len(data) || xorSize < 0 || maskSize < 0 ||
		pixelOffset+xorSize > len(data) || maskSize > len(data)-(pixelOffset+xorSize) {
		return nil, 0, 0, errors.New("gameicon: truncated DIB pixel data")
	}
	maskOffset := pixelOffset + xorSize
	maskBit := func(x, y int) bool {
		row := y
		if !topDown {
			row = height - 1 - y
		}
		byteValue := data[maskOffset+row*maskStride+x/8]
		return byteValue&(0x80>>uint(x%8)) != 0
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	anyAlpha := false
	for y := 0; y < height; y++ {
		row := y
		if !topDown {
			row = height - 1 - y
		}
		rowData := data[pixelOffset+row*rowStride : pixelOffset+(row+1)*rowStride]
		for x := 0; x < width; x++ {
			var c color.NRGBA
			switch bitCount {
			case 32:
				c = color.NRGBA{R: rowData[x*4+2], G: rowData[x*4+1], B: rowData[x*4], A: rowData[x*4+3]}
				if c.A != 0 {
					anyAlpha = true
				}
			case 24:
				c = color.NRGBA{R: rowData[x*3+2], G: rowData[x*3+1], B: rowData[x*3], A: 255}
			default:
				bitOffset := x * bitCount
				shift := 8 - bitCount - bitOffset%8
				index := int(rowData[bitOffset/8]>>uint(shift)) & ((1 << bitCount) - 1)
				if index >= len(palette) {
					return nil, 0, 0, errors.New("gameicon: DIB palette index out of bounds")
				}
				c = palette[index]
			}
			if bitCount != 32 || !anyAlpha {
				// The AND mask applies until the 32-bit alpha channel proves
				// that any pixel uses real transparency. For 32-bit icons with
				// an all-zero alpha channel, keep pixels visible unless masked.
				if bitCount == 32 {
					if maskBit(x, y) {
						c.A = 0
					} else {
						c.A = 255
					}
				} else if maskBit(x, y) {
					c.A = 0
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	if bitCount == 32 && anyAlpha {
		// Re-walk only when alpha was discovered late; apply alpha channel and
		// ignore the legacy AND mask.
		for y := 0; y < height; y++ {
			row := y
			if !topDown {
				row = height - 1 - y
			}
			rowData := data[pixelOffset+row*rowStride : pixelOffset+(row+1)*rowStride]
			for x := 0; x < width; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: rowData[x*4+2], G: rowData[x*4+1], B: rowData[x*4], A: rowData[x*4+3]})
			}
		}
	}
	return img, width, height, nil
}
