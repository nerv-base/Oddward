// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type stagedArtworkProbe struct {
	posterFixture
	reads atomic.Int32
}

func (p *stagedArtworkProbe) CachedPoster() (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 16, 9)), nil
}
func (p *stagedArtworkProbe) CachedVideo() []byte { p.reads.Add(1); return nil }
func (p *stagedArtworkProbe) Refresh(context.Context) (BackgroundRefresh, error) {
	return BackgroundRefresh{}, nil
}

func TestStationDefersBackgroundVideo(t *testing.T) {
	for _, mode := range []string{"电台", "覆盖背景", "媒体预览", "静态"} {
		t.Run(mode, func(t *testing.T) {
			s := NewShell(settled(state.Ready))
			defer s.Dispose()
			s.Model.AccentFollow = mode == "静态"
			s.BackgroundOverride = mode == "覆盖背景"
			s.Model.MediaPreview = mode == "媒体预览"
			s.Model.Motion = mode != "静态"
			source := &stagedArtworkProbe{}
			s.BackgroundSource = source
			tt := ui.NewTester(s.View, 1024, 631)
			waitFor(t, tt, "静态背景", func() bool { return s.Poster != nil && s.backgroundOut == nil })
			if mode == "覆盖背景" {
				if source.reads.Load() != 1 {
					t.Fatal("显式背景未读取")
				}
				return
			}
			if source.reads.Load() != 0 {
				t.Fatal("提前读取了视频")
			}
			if mode != "电台" {
				return
			}
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.CheckIn})
			tt.Frame()
			if source.reads.Load() != 0 || s.backgroundOut != nil {
				t.Fatal("电台子页不应加载舞台下的视频")
			}
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.Home})
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			s.Dispatch(state.Event{Kind: state.ToggleAccentFollow})
			s.Dispatch(state.Event{Kind: state.Dismiss})
			waitFor(t, tt, "切换到主视觉", func() bool { return source.reads.Load() == 1 && s.backgroundOut == nil })
		})
	}
}

func TestReleaseImagesAreBoundedAndCleared(t *testing.T) {
	s := NewShell(settled(state.Ready))
	defer s.Dispose()
	s.Model.Overlay = state.UpdateDetails
	ui.NewTester(s.View, 1024, 631)
	for i := range 64 {
		s.SetUpdateNotesImage(fmt.Sprint(i), ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2))))
	}
	if n := len(s.updateNotesMedia.slots); n != updateImageCapacity || s.updateNotesMedia.slots["0"] != nil || s.updateNotesMedia.slots["63"] == nil {
		t.Errorf("缓存未受限 %d", n)
	}
	s.Dispatch(state.Event{Kind: state.Dismiss})
	if len(s.updateNotesMedia.slots) != 0 {
		t.Error("关闭公告后仍保留图片")
	}
}

func TestMarkdownWorkerDoesNotWriteSignals(t *testing.T) {
	s := NewShell(settled(state.Ready))
	defer s.Dispose()
	s.UpdateNotesBackend = &fakeUpdateNotes{imgBytes: solidCoverPNG(t, 4, 4, color.RGBA{G: 255, A: 255})}
	tt := ui.NewTester(s.View, 1024, 631)
	opts := s.updateMarkdownOptions(s.rx.uiCtx.Load(), 100)
	slot := s.updateNotesMedia.slot("inline")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := opts.LoadImage(ctx, "obsolete"); !errors.Is(err, context.Canceled) {
		t.Fatalf("文档已取消的图片仍被加载，返回 %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := opts.LoadImage(t.Context(), "inline")
		done <- err
	}()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if slot.sig.Peek() != nil || slot.statSig.Peek() != updateImgIdle {
		t.Error("工作线程直接写了图片信号")
	}
	tt.Frame()
	s.Dispose()
	if _, err := opts.LoadImage(t.Context(), "late"); err == nil || len(s.updateNotesMedia.slots) != 0 {
		t.Error("已释放的窗口接收了新图片")
	}
}
