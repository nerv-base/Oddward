// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type syntheticGalleryDecoder struct {
	frames int
	cur    int
	closed bool
}

func (d *syntheticGalleryDecoder) Next() (ui.VideoFrame, error) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 9))
	c := color.RGBA{R: 40, G: 120, B: 200, A: 255}
	for y := 0; y < 9; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	d.cur++
	return ui.VideoFrame{Image: img, Duration: 100 * time.Millisecond}, nil
}

func (d *syntheticGalleryDecoder) Rewind() error {
	d.cur = 0
	return nil
}

func (d *syntheticGalleryDecoder) Duration() time.Duration {
	return time.Duration(d.frames) * 100 * time.Millisecond
}

func (d *syntheticGalleryDecoder) Close() error {
	d.closed = true
	return nil
}

func viewerTestAssets() []GalleryAsset {
	day := time.Date(2026, 12, 19, 20, 0, 0, 0, time.FixedZone("CST", 8*3600))
	return []GalleryAsset{
		{
			ID: 1, SHA256: "1111111111111111111111111111111111111111111111111111111111111111",
			MediaType: GalleryMediaImage, MIMEType: "image/png", ByteSize: 1024, Width: 1280, Height: 720,
			ModifiedAt: day, DisplayTime: day, FileName: "photo1.png",
			PrimaryPath: `D:\fake\photo1.png`, HasCached: true, Available: true,
		},
		{
			ID: 2, SHA256: "2222222222222222222222222222222222222222222222222222222222222222",
			MediaType: GalleryMediaVideo, MIMEType: "video/mp4", ByteSize: 2048, Width: 1920, Height: 1080,
			DurationMS: 5000, VideoCodec: "H.264", AudioCodec: "AAC",
			ModifiedAt: day.Add(-time.Minute), DisplayTime: day.Add(-time.Minute), FileName: "video1.mp4",
			PrimaryPath: `D:\fake\video1.mp4`, HasCached: true, Available: true,
		},
		{
			ID: 3, SHA256: "3333333333333333333333333333333333333333333333333333333333333333",
			MediaType: GalleryMediaVideo, MIMEType: "video/mp4", ByteSize: 4096, Width: 1920, Height: 1080,
			DurationMS: 3000, VideoCodec: "H.264", AudioCodec: "AAC",
			ModifiedAt: day.Add(-2 * time.Minute), DisplayTime: day.Add(-2 * time.Minute), FileName: "video2.mp4",
			PrimaryPath: `D:\fake\video2.mp4`, HasCached: true, Available: true,
		},
		{
			ID: 4, SHA256: "4444444444444444444444444444444444444444444444444444444444444444",
			MediaType: GalleryMediaImage, MIMEType: "image/png", ByteSize: 1024, Width: 1280, Height: 720,
			ModifiedAt: day.Add(-3 * time.Minute), DisplayTime: day.Add(-3 * time.Minute), FileName: "photo2.png",
			PrimaryPath: `D:\fake\photo2.png`, HasCached: true, Available: true,
		},
	}
}

func pressAcrossPlayheadTick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("missing control %q", label)
	}
	pt := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.MoveTo(pt)
	tt.Press(pt, 0)
	tt.Advance(120 * time.Millisecond) // crosses the 100ms playhead timer
	tt.Frame()
	tt.Release(pt)
	tt.Frame()
}

func TestGalleryViewerStepsAcrossVideosWithActivePlayer(t *testing.T) {
	t.Run("keyboard_rapid_and_settled", func(t *testing.T) {
		s := NewShell(settled(state.Ready))
		t.Cleanup(s.Dispose)
		s.GalleryBackend = newFakeGalleryBackend(viewerTestAssets()...)
		s.WishLocation = time.FixedZone("CST", 8*3600)
		s.OpenGalleryVideo = func(string) (*ui.VideoPlayer, error) {
			return ui.NewVideoPlayer(&syntheticGalleryDecoder{frames: 50})
		}

		tt := ui.NewTester(s.View, 1280, 720)
		if clickFailed(tt, "相册") {
			t.Fatal("failed to open gallery")
		}
		settleGallery(t, tt, func() bool { return s.Model.Gallery.Phase == state.GalleryReady && len(s.gallery.assets) == 4 })
		tt.Frame()

		s.Dispatch(state.Event{Kind: state.GalleryOpenViewer, Gallery: state.GalleryPayload{AssetID: 1}})
		tt.Frame()

		// Rapid stepping without waiting for exit transition.
		for _, want := range []int64{2, 3, 4, 3, 2, 1} {
			key := ui.KeyRight
			if want < s.Model.Gallery.ViewerID {
				key = ui.KeyLeft
			}
			tt.Key(0, key)
			tt.Frame()
			if s.Model.Gallery.ViewerID != want {
				t.Fatalf("rapid key %v failed: got %d, want %d", key, s.Model.Gallery.ViewerID, want)
			}
		}

		// Settled stepping after video playhead timer runs multiple times.
		for _, step := range []struct {
			key  ui.Key
			want int64
		}{
			{ui.KeyRight, 2},
			{ui.KeyRight, 3},
			{ui.KeyRight, 4},
			{ui.KeyLeft, 3},
			{ui.KeyLeft, 2},
			{ui.KeyLeft, 1},
		} {
			tt.Key(0, step.key)
			tt.Advance(350 * time.Millisecond)
			tt.Frame()
			if s.Model.Gallery.ViewerID != step.want {
				t.Fatalf("settled key %v failed: got %d, want %d", step.key, s.Model.Gallery.ViewerID, step.want)
			}
		}
	})

	t.Run("controls_survive_playhead_tick", func(t *testing.T) {
		s := NewShell(settled(state.Ready))
		t.Cleanup(s.Dispose)
		s.GalleryBackend = newFakeGalleryBackend(viewerTestAssets()...)
		s.WishLocation = time.FixedZone("CST", 8*3600)
		s.OpenGalleryVideo = func(string) (*ui.VideoPlayer, error) {
			return ui.NewVideoPlayer(&syntheticGalleryDecoder{frames: 50})
		}

		tt := ui.NewTester(s.View, 1280, 720)
		if clickFailed(tt, "相册") {
			t.Fatal("failed to open gallery")
		}
		settleGallery(t, tt, func() bool { return s.Model.Gallery.Phase == state.GalleryReady && len(s.gallery.assets) == 4 })
		tt.Frame()

		s.Dispatch(state.Event{Kind: state.GalleryOpenViewer, Gallery: state.GalleryPayload{AssetID: 2}})
		tt.Frame()

		// Pressing mute/play/next/prev/close across the 100ms playhead tick must work.
		pressAcrossPlayheadTick(t, tt, "静音")
		if !s.gallery.viewer.videoMuted {
			t.Fatal("clicking 静音 across 100ms playhead tick did not mute video")
		}

		pressAcrossPlayheadTick(t, tt, "暂停视频")
		if s.gallery.viewer.videoPlayer.Playing() {
			t.Fatal("clicking 暂停视频 across 100ms playhead tick did not pause video")
		}
		if s.rx.sig.galleryVideoCancel != nil {
			t.Fatal("playhead timer must stop while video is paused")
		}

		tt.SetWindowHidden(true)
		tt.SetWindowHidden(false)
		if s.gallery.viewer.videoPlayer.Playing() {
			t.Fatal("恢复窗口时启动了手动暂停的视频")
		}

		// Resume playback so the playhead timer runs again before testing prev/next.
		if clickFailed(tt, "播放视频") {
			t.Fatal("failed to resume video playback")
		}
		tt.Frame()
		if !s.gallery.viewer.videoPlayer.Playing() || s.rx.sig.galleryVideoCancel == nil {
			t.Fatal("resuming playback must restart the playhead timer")
		}

		tt.SetWindowHidden(true)
		if s.rx.sig.galleryVideoCancel != nil {
			t.Fatal("隐藏后仍在更新播放进度")
		}
		tt.SetWindowHidden(false)
		if s.rx.sig.galleryVideoCancel == nil {
			t.Fatal("恢复窗口后未更新播放进度")
		}
		pressAcrossPlayheadTick(t, tt, "下一项")
		if s.Model.Gallery.ViewerID != 3 {
			t.Fatalf("clicking 下一项 across 100ms playhead tick failed: ViewerID=%d, want 3", s.Model.Gallery.ViewerID)
		}

		pressAcrossPlayheadTick(t, tt, "上一项")
		if s.Model.Gallery.ViewerID != 2 {
			t.Fatalf("clicking 上一项 across 100ms playhead tick failed: ViewerID=%d, want 2", s.Model.Gallery.ViewerID)
		}

		pressAcrossPlayheadTick(t, tt, "关闭查看器")
		if s.Model.Gallery.ViewerOpen {
			t.Fatal("clicking 关闭查看器 across 100ms playhead tick did not close viewer")
		}
	})
}
