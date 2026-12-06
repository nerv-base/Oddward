// SPDX-License-Identifier: GPL-3.0-or-later
package gamepatch

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func buildDeltaPatch(old []byte, coverSize int, backward bool) ([]byte, []byte) {
	n := len(old)
	out := make([]byte, n)
	var covers, controls, codes []byte
	prevOldEnd := int64(0)
	numCovers := n / coverSize
	for i := 0; i < numCovers; i++ {
		var oldPos int64
		if backward {
			// Alternate between front and back regions to exercise backward jumps.
			if i%2 == 0 {
				oldPos = int64((i / 2) * coverSize)
			} else {
				oldPos = int64(n - ((i/2)+1)*coverSize)
			}
		} else {
			oldPos = int64(i * coverSize)
		}
		diff := oldPos - prevOldEnd
		var sign byte
		var mag uint64
		if diff < 0 {
			sign = 1
			mag = uint64(-diff)
		} else {
			mag = uint64(diff)
		}
		covers = append(covers, packed(mag, 1, sign)...)
		covers = append(covers, packed(0, 0, 0)...) // gap = 0
		covers = append(covers, packed(uint64(coverSize), 0, 0)...)
		prevOldEnd = oldPos + int64(coverSize)

		// Mix RLE kind=3 (bytewise delta add) with RLE kind=0 (zero delta).
		deltaLen := coverSize / 2
		zeroLen := coverSize - deltaLen
		controls = append(controls, packed(uint64(deltaLen-1), 2, 3)...)
		controls = append(controls, packed(uint64(zeroLen-1), 2, 0)...)
		dstBase := i * coverSize
		for j := 0; j < deltaLen; j++ {
			d := byte((i + j*7 + 3) & 0xff)
			codes = append(codes, d)
			out[dstBase+j] = old[int(oldPos)+j] + d
		}
		for j := deltaLen; j < coverSize; j++ {
			out[dstBase+j] = old[int(oldPos)+j]
		}
	}
	patch := wire(uint64(n), uint64(n), uint64(numCovers), [4][]byte{covers, controls, codes, nil})
	return patch, out
}

func benchmarkHDIFF13(b *testing.B, size, coverSize int, backward bool) {
	old := make([]byte, size)
	for i := range old {
		old[i] = byte((i*31 + 17) & 0xff)
	}
	patch, want := buildDeltaPatch(old, coverSize, backward)
	dir := b.TempDir()
	oldPath := filepath.Join(dir, "old.pak")
	patchPath := filepath.Join(dir, "delta.patch")
	if err := os.WriteFile(oldPath, old, 0600); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(patchPath, patch, 0600); err != nil {
		b.Fatal(err)
	}
	opts := Options{
		OldPath:       oldPath,
		PatchPath:     patchPath,
		OldExpect:     object(old),
		PatchExpect:   object(patch),
		Expect:        object(want),
		OldVerified:   true,
		PatchVerified: true,
	}
	b.SetBytes(int64(size))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		opts.OutputPath = filepath.Join(dir, "out.pak")
		_ = os.Remove(opts.OutputPath)
		if err := Apply(context.Background(), opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkApplyHDIFF13_DeltaAdd_8MiB(b *testing.B) {
	benchmarkHDIFF13(b, 8<<20, 32<<10, false)
}

func BenchmarkApplyHDIFF13_BackJumpCovers_4MiB(b *testing.B) {
	benchmarkHDIFF13(b, 4<<20, 4<<10, true)
}
