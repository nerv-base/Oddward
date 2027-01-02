// SPDX-License-Identifier: GPL-3.0-or-later

package gameicon

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractPrefersLargestPNGIcon(t *testing.T) {
	pngSmall := testPNG(t, 64, 64)
	pngLarge := testPNG(t, 256, 256)
	tree := iconResourceTree([]testIconEntry{
		{width: 64, height: 64, bitCount: 32, id: 1, data: pngSmall},
		{width: 0, height: 0, bitCount: 32, id: 2, data: pngLarge},
		{width: 32, height: 32, bitCount: 32, id: 3, data: testPNG(t, 32, 32)},
	})
	icon, err := Extract(writeTestPE(t, false, tree))
	if err != nil {
		t.Fatal(err)
	}
	if icon.Width != 256 || icon.Height != 256 {
		t.Fatalf("icon size = %dx%d, want 256x256", icon.Width, icon.Height)
	}
	img, err := png.Decode(bytes.NewReader(icon.PNG))
	if err != nil {
		t.Fatalf("returned PNG is invalid: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("decoded PNG size = %v", img.Bounds())
	}
}

func TestExtractPE32PNGIcon(t *testing.T) {
	pngBytes := testPNG(t, 128, 128)
	tree := iconResourceTree([]testIconEntry{
		{width: 128, height: 128, bitCount: 32, id: 7, data: pngBytes},
	})
	icon, err := Extract(writeTestPE(t, true, tree))
	if err != nil {
		t.Fatal(err)
	}
	if icon.Width != 128 || icon.Height != 128 {
		t.Fatalf("icon size = %dx%d, want 128x128", icon.Width, icon.Height)
	}
	if _, err := png.Decode(bytes.NewReader(icon.PNG)); err != nil {
		t.Fatalf("returned PNG is invalid: %v", err)
	}
}

func TestExtract32BitDIBIcon(t *testing.T) {
	tree := iconResourceTree([]testIconEntry{
		{width: 2, height: 2, bitCount: 32, id: 1, data: testDIB32(2, 2)},
	})
	icon, err := Extract(writeTestPE(t, false, tree))
	if err != nil {
		t.Fatal(err)
	}
	if icon.Width != 2 || icon.Height != 2 {
		t.Fatalf("icon size = %dx%d, want 2x2", icon.Width, icon.Height)
	}
	img, err := png.Decode(bytes.NewReader(icon.PNG))
	if err != nil {
		t.Fatalf("returned PNG is invalid: %v", err)
	}
	check := func(x, y int, want color.NRGBA) {
		t.Helper()
		got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
		if got != want {
			t.Errorf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
		}
	}
	check(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	check(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	check(0, 1, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	check(1, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 128})
}

func TestExtractRejectsMalformedPE(t *testing.T) {
	valid := buildTestPE(t, false, iconResourceTree([]testIconEntry{
		{width: 16, height: 16, bitCount: 32, id: 1, data: testDIB32(2, 2)},
	}))
	truncatedDIB := testDIB32(2, 2)
	malformedGroup := groupIconResource([]testIconEntry{
		{width: 16, height: 16, bitCount: 32, id: 1, data: testDIB32(2, 2)},
	})
	malformedGroup = malformedGroup[:10]

	cases := map[string][]byte{
		"empty":          nil,
		"not PE":         []byte("not a portable executable"),
		"truncated DOS":  valid[:0x20],
		"truncated PE":   valid[:0x90],
		"truncated file": valid[:len(valid)-10],
		"bad DIB header": append(append([]byte{}, testDIB32(2, 2)...), 0)[:20],
	}
	// Corrupt the group icon resource to be truncated.
	badGroupTree := iconResourceTree([]testIconEntry{
		{width: 16, height: 16, bitCount: 32, id: 1, data: testDIB32(2, 2)},
	})
	badGroupTree.entries[0].dir.entries[0].dir.entries[0].data = malformedGroup
	cases["truncated group"] = buildTestPE(t, false, badGroupTree)

	truncatedDIBTree := iconResourceTree([]testIconEntry{
		{width: 2, height: 2, bitCount: 32, id: 1, data: truncatedDIB[:len(truncatedDIB)-8]},
	})
	cases["truncated DIB"] = buildTestPE(t, false, truncatedDIBTree)

	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.exe")
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Extract(path); err == nil {
				t.Fatal("Extract succeeded on malformed PE")
			}
		})
	}
}

func TestExtractFirstFallsBackAndReportsAllFailures(t *testing.T) {
	pngBytes := testPNG(t, 64, 64)
	valid := writeTestPE(t, false, iconResourceTree([]testIconEntry{
		{width: 64, height: 64, bitCount: 32, id: 1, data: pngBytes},
	}))
	bad := filepath.Join(t.TempDir(), "bad.exe")
	if err := os.WriteFile(bad, []byte("not a PE"), 0o600); err != nil {
		t.Fatal(err)
	}
	icon, err := ExtractFirst([]string{bad, valid})
	if err != nil {
		t.Fatal(err)
	}
	if icon.Width != 64 || icon.Height != 64 {
		t.Fatalf("fallback icon size = %dx%d, want 64x64", icon.Width, icon.Height)
	}
	if _, err := ExtractFirst([]string{bad, filepath.Join(t.TempDir(), "missing.exe")}); err == nil {
		t.Fatal("ExtractFirst succeeded when every candidate failed")
	}
}

func TestExtractRejectsBadResourceDirectoryBounds(t *testing.T) {
	valid := buildTestPE(t, false, iconResourceTree([]testIconEntry{
		{width: 16, height: 16, bitCount: 32, id: 1, data: testDIB32(2, 2)},
	}))
	// Point the resource data directory beyond the file.
	binary.LittleEndian.PutUint32(valid[0x98+112+2*8:], 0x7fffffff)
	path := filepath.Join(t.TempDir(), "bad-dir.exe")
	if err := os.WriteFile(path, valid, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Extract(path); err == nil {
		t.Fatal("Extract succeeded with out-of-range resource directory")
	}
}
