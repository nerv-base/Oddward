// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/gacha"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func BenchmarkHomeFrameRender(b *testing.B) {
	s := NewShell(settled(state.Ready))
	b.Cleanup(s.Dispose)
	s.Poster = ui.NewBitmap(paintBands(64, 36, band{1, color.RGBA{190, 140, 110, 255}}))
	s.Accent = style.Hex("#FF8A66")
	tt := ui.NewTester(s.View, 1280, 720)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkWishPageFrame_500Records(b *testing.B) {
	base := time.Date(2026, 11, 15, 4, 0, 0, 0, time.UTC)
	records := make([]gacha.Record, 500)
	pools := []gacha.Pool{gacha.Limited, gacha.Permanent, gacha.Weapon}
	for i := range records {
		records[i] = gacha.Record{
			Pool:   pools[i%3],
			ItemID: fmt.Sprintf("11%03d", i%40),
			At:     base.Add(-time.Duration(i) * time.Hour),
			Pity:   10 + (i % 70),
		}
	}
	archive := gacha.Archive{RoleID: "100012345", Records: records}
	stats := gacha.Statistics(archive)
	s := NewShell(settled(state.Ready))
	b.Cleanup(s.Dispose)
	s.Accent = style.Hex("#FF8A66")
	s.Model.Page = state.WishAnalysis
	s.wish.archive = archive
	s.wish.stats = stats
	s.Model.Wish.Phase = state.WishReady
	s.Model.Wish.RoleID = archive.RoleID

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(s.theme)
		s.wishPage(wishPageData{Archive: archive, Stats: stats})
	}, 1280, 720)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkGalleryCanvasQuilt_5000(b *testing.B) {
	assets := make([]GalleryAsset, 5000)
	base := time.Date(2026, 11, 24, 17, 0, 0, 0, time.UTC)
	for i := range assets {
		ts := base.Add(-time.Duration(i) * time.Minute)
		assets[i] = GalleryAsset{
			ID: int64(i + 1), SHA256: fmt.Sprintf("%064x", i+1),
			MIMEType: "image/png", ByteSize: 1_800_000, Width: 1280, Height: 720,
			ModifiedAt: ts, DisplayTime: ts, FileName: fmt.Sprintf("26_11_24_%05d.png", i),
			HasCached: true, Available: true, Favorited: i%17 == 0,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q := computeGalleryQuilt(assets)
		if len(q.tiles) != len(assets) {
			b.Fatalf("tiles=%d", len(q.tiles))
		}
	}
}

func BenchmarkGalleryCanvasPan_5000(b *testing.B) {
	assets := make([]GalleryAsset, 5000)
	base := time.Date(2026, 11, 24, 17, 0, 0, 0, time.UTC)
	for i := range assets {
		ts := base.Add(-time.Duration(i) * time.Minute)
		assets[i] = GalleryAsset{
			ID: int64(i + 1), SHA256: fmt.Sprintf("%064x", i+1),
			MIMEType: "image/png", ByteSize: 1_800_000, Width: 1280, Height: 720,
			ModifiedAt: ts, DisplayTime: ts, FileName: fmt.Sprintf("26_11_24_%05d.png", i),
			HasCached: true, Available: true, Favorited: i%17 == 0,
		}
	}
	s := NewShell(settled(state.Ready))
	b.Cleanup(s.Dispose)
	s.Model.Page = state.Gallery
	s.Model.Gallery.Initialized = true
	s.Model.Gallery.Phase = state.GalleryReady
	s.Model.Gallery.ViewMode = state.GalleryViewCanvas
	s.Model.Gallery.TotalCount = len(assets)
	s.Model.Gallery.FilteredCount = len(assets)
	s.gallery.assets = assets
	s.gallery.rowsRev++

	tt := ui.NewTester(s.View, 1280, 720)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Wheel(ui.Point{X: 640, Y: 400}, 0, 120, false, 0)
		tt.Frame()
	}
}

func BenchmarkReduceMediaBarActivity(b *testing.B) {
	m := settled(state.Ready)
	now := time.Now()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, _ = state.Reduce(m, state.Event{Kind: state.MediaBarActivity, Enabled: false, Focused: false, Now: now})
	}
}

func BenchmarkArtAccent_1080p(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for y := 0; y < 1080; y++ {
		row := y * img.Stride
		for x := 0; x < 1920; x++ {
			off := row + x*4
			img.Pix[off] = uint8((x * 255) / 1920)
			img.Pix[off+1] = uint8((y * 255) / 1080)
			img.Pix[off+2] = 180
			img.Pix[off+3] = 255
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := ArtAccent(img); !ok {
			b.Fatal("ArtAccent returned !ok")
		}
	}
}
