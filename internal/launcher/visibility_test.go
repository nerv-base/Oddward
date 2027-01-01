// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"image"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type resumableArtwork struct {
	stagedArtworkProbe
	refreshes atomic.Int32
}

func (p *resumableArtwork) Refresh(context.Context) (BackgroundRefresh, error) {
	p.refreshes.Add(1)
	return BackgroundRefresh{}, nil
}

func TestHiddenBackgroundReleasesAndReloadsCache(t *testing.T) {
	s := visibleVideoBoard(t)
	s.Model.Download.GameRunning = false
	s.Model.Station.HideNews = true
	source := &resumableArtwork{}
	s.BackgroundSource = source
	covered := false
	s.WindowOccluded = func() bool { return covered }
	tt := ui.NewTester(s.View, 1024, 631)
	waitFor(t, tt, "缓存海报", func() bool { return s.Poster != nil && s.backgroundOut == nil })
	poster, player := s.Poster, s.Player
	tt.SetWindowHidden(true)
	tt.Advance(3 * time.Second)
	tt.SetWindowHidden(false)
	tt.Advance(time.Minute)
	if s.Player != player || !player.Playing() || source.reads.Load() != 1 {
		t.Fatal("短暂隐藏不应重建播放器")
	}
	covered = true
	tt.Advance(time.Second)
	next, err := ui.NewVideoPlayer(&posterProbeDecoder{frame: image.NewRGBA(image.Rect(0, 0, 16, 9))})
	if err != nil {
		t.Fatal(err)
	}
	s.nextPlayer = next
	tt.Advance(time.Minute)
	if s.Player != nil || s.nextPlayer != nil || !player.Ended() || !next.Ended() || s.Poster != poster || source.reads.Load() != 1 {
		t.Fatal("持续遮挡应关闭正在播放和预载的播放器并保留海报")
	}
	covered = false
	tt.Advance(time.Second)
	waitFor(t, tt, "重新读取本地视频", func() bool { return source.reads.Load() == 2 && s.backgroundOut == nil })
	tt.Advance(time.Minute)
	if source.refreshes.Load() != 1 || source.reads.Load() != 2 || s.Poster != poster || s.Model.Media != state.MediaUnavailable {
		t.Fatal("缓存丢失后应回退海报，恢复时不应联网或反复重试")
	}
}

func TestHiddenBackgroundReleaseLifetime(t *testing.T) {
	for _, action := range []string{"切换照片", "销毁", "减少动态效果", "媒体预览"} {
		t.Run(action, func(t *testing.T) {
			s := visibleVideoBoard(t)
			source := &resumableArtwork{}
			s.BackgroundSource = source
			tt := ui.NewTester(s.View, 1024, 631)
			waitFor(t, tt, "海报", func() bool { return s.Poster != nil && s.backgroundOut == nil })
			if action == "媒体预览" {
				s.Model.MediaPreview = true
			}
			player := s.Player
			tt.SetWindowHidden(true)
			switch action {
			case "切换照片":
				s.applyCustomStaticBackgroundWithTone(image.NewRGBA(image.Rect(0, 0, 3, 2)), s.Accent)
			case "销毁":
				s.Dispose()
			case "减少动态效果":
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			}
			if action != "减少动态效果" && s.rx.sig.videoReleaseCancel != nil {
				t.Error("不应保留旧视频的延迟释放任务")
			}
			tt.Advance(11 * time.Second)
			tt.SetWindowHidden(false)
			tt.Frame()
			if action == "媒体预览" {
				if s.Player != player {
					t.Fatal("媒体预览影响了真实播放器")
				}
				return
			}
			if s.Player != nil || s.backgroundOut != nil || source.reads.Load() != 1 {
				t.Fatal("恢复后意外重新加载了旧视频")
			}
		})
	}
}

func visibleVideoBoard(t *testing.T) *Shell {
	t.Helper()
	s := rotationBoard()
	t.Cleanup(s.Dispose)
	s.Model.Download.GameRunning = true
	s.Model.Media = state.MediaPlaying
	p, err := ui.NewVideoPlayer(&posterProbeDecoder{frame: image.NewRGBA(image.Rect(0, 0, 16, 9))})
	if err != nil {
		t.Fatal(err)
	}
	s.Player = p.SetLoop(true)
	return s
}

func checkVideoBoard(t *testing.T, s *Shell, visible bool) {
	t.Helper()
	sig := s.rx.sig
	if s.Player.Playing() != visible || (sig.secondCancel != nil) != visible || (sig.bannerRotateCancel != nil) != visible {
		t.Fatalf("可见=%t 播放=%t 秒表=%t 轮播=%t", visible, s.Player.Playing(), sig.secondCancel != nil, sig.bannerRotateCancel != nil)
	}
}

func TestHiddenWindowStopsViewWork(t *testing.T) {
	s := visibleVideoBoard(t)
	tt := ui.NewTester(s.View, 1024, 631)
	checkVideoBoard(t, s, true)
	tt.SetWindowHidden(true)
	checkVideoBoard(t, s, false)
	sig := s.rx.sig
	before, hero, dock, overlay := s.now, sig.homeHero.Peek(), sig.homeDock.Peek(), sig.overlayContent.Peek()
	var start, end runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&start)
	for range 30 {
		tt.Advance(time.Minute)
		s.markDirty(dirtyHomeDock | dirtyOverlay)
		s.rescheduleTimers()
	}
	runtime.GC()
	runtime.ReadMemStats(&end)
	t.Logf("隐藏 30 分钟 Go 堆 %d -> %d 字节", start.HeapAlloc, end.HeapAlloc)
	if end.HeapAlloc > start.HeapAlloc+8<<20 || sig.homeDock.Peek() != dock || sig.homeHero.Peek() != hero || sig.overlayContent.Peek() != overlay || s.Model.NewsIndex != 0 {
		t.Fatal("隐藏期间重建了界面或堆持续增长")
	}
	tt.SetWindowHidden(false)
	checkVideoBoard(t, s, true)
	if s.now.Sub(before) < 30*time.Minute || sig.homeDock.Peek() != dock+1 || sig.overlayContent.Peek() != overlay+1 {
		t.Fatalf("恢复未合并刷新 %v %d %d", s.now.Sub(before), sig.homeDock.Peek()-dock, sig.overlayContent.Peek()-overlay)
	}
	tt.Advance(newsBannerInterval + time.Millisecond)
	if s.Model.NewsIndex != 1 {
		t.Fatal("恢复后轮播未继续")
	}
}

func TestCoveredWindowRechecksActivationAndExposure(t *testing.T) {
	s := visibleVideoBoard(t)
	covered, calls := false, 0
	s.WindowOccluded = func() bool {
		calls++
		return covered
	}
	tt := ui.NewTester(s.View, 1024, 631)
	tt.SetWindowActive(false)
	checkVideoBoard(t, s, true)
	covered = true
	tt.Advance(time.Second)
	checkVideoBoard(t, s, false)
	covered = false
	tt.SetWindowActive(true)
	checkVideoBoard(t, s, true)
	covered = true
	tt.SetWindowActive(false)
	checkVideoBoard(t, s, false)
	covered = false
	tt.Advance(time.Second)
	checkVideoBoard(t, s, true)
	tt.SetWindowHidden(true)
	count := calls
	tt.Advance(time.Minute)
	if calls != count {
		t.Fatal("隐藏后仍在轮询")
	}
	tt.SetWindowHidden(false)
	s.Dispose()
	count = calls
	tt.Advance(time.Minute)
	if calls != count {
		t.Fatal("清理后仍在轮询")
	}
}

func TestNewsRotationOnlyRebuildsNews(t *testing.T) {
	for _, accent := range []bool{false, true} {
		s := rotationBoard()
		t.Cleanup(s.Dispose)
		s.Model.AccentFollow = accent
		tt := ui.NewTester(s.View, 1024, 631)
		hero, news := s.rx.sig.homeHero.Peek(), s.rx.sig.news.Peek()
		tt.Advance(newsBannerInterval + time.Millisecond)
		if s.Model.NewsIndex != 1 || (accent && !tt.HasText("官方推荐乙")) || s.rx.sig.news.Peek() != news+1 || s.rx.sig.homeHero.Peek() != hero {
			t.Errorf("轮播应只刷新公告，主视觉模式=%t", accent)
		}
		s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
		s.Dispatch(state.Event{Kind: state.StationNews})
		s.Dispatch(state.Event{Kind: state.Dismiss})
		tt.Advance(newsBannerInterval + time.Millisecond)
		_, shown := tt.Find("查看官方公告")
		if shown || !s.Model.Station.HideNews || s.rx.sig.bannerRotateCancel != nil || s.Model.NewsIndex != 1 || tt.HasText("官方推荐乙") {
			t.Errorf("隐藏公告后仍渲染或轮播，主视觉模式=%t", accent)
		}
	}
}

func TestSharedControlTransitions(t *testing.T) {
	s := rotationBoard()
	defer s.Dispose()
	colors := s.colorTransition()
	if colors != s.colorTransition() || s.pageTransitionAttrs(1)[2] != s.pageTransitionAttrs(-1)[2] {
		t.Error("相同过渡应复用指针")
	}
	for _, radio := range []bool{false, true} {
		tr := primaryTransition(radio)
		if tr != primaryTransition(radio) {
			t.Error("启动按钮重复分配过渡")
		}
	}
	if primaryTransition(true) == primaryTransition(false) || !primaryTransition(true).Pose || primaryTransition(false).Pose {
		t.Error("电台和主视觉应分别保留按压效果")
	}
}

func TestIdleWindowSkipsVisibilityPoll(t *testing.T) {
	s := rotationBoard()
	defer s.Dispose()
	s.Model.Station.HideNews = true
	s.Model.AccentFollow = false
	calls := 0
	s.WindowOccluded = func() bool {
		calls++
		return true
	}
	tt := ui.NewTester(s.View, 1024, 631)
	tt.Advance(time.Second)
	before := calls
	tt.Advance(time.Minute)
	if calls != before {
		t.Errorf("无动态内容时仍轮询了 %d 次", calls-before)
	}
}

func TestHiddenWindowResumesExpiredTimers(t *testing.T) {
	s := rotationBoard()
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	s.Model.PlayTime.UndoID = 1
	s.Model.PlayTime.UndoUntil = s.now.Add(10 * time.Second)
	s.transferHistory.expires = s.now.Add(5 * time.Second)
	s.Dispatch(state.Event{Kind: state.RevealMediaBar})
	s.Dispatch(state.Event{Kind: state.MediaBarActivity, Now: s.now})
	sig := s.rx.sig
	if sig.transferCancel == nil || sig.mediaBarCancel == nil || sig.secondCancel == nil {
		t.Fatal("未调度计时器")
	}
	tt.SetWindowHidden(true)
	if sig.transferCancel != nil || sig.mediaBarCancel != nil || sig.secondCancel != nil {
		t.Fatal("隐藏后计时器仍在运行")
	}
	tt.Advance(time.Minute)
	tt.SetWindowHidden(false)
	if !s.transferHistory.stale || s.Model.PlayTime.UndoID != 0 || s.Model.Bar == state.MediaBarLeaving {
		t.Fatal("恢复后到期状态未同步")
	}
}

func TestCoveredWindowChecksBeforeResumingMotion(t *testing.T) {
	s := visibleVideoBoard(t)
	s.Model.Download.GameRunning = false
	s.Model.Station.HideNews = true
	s.Model.Motion = false
	s.Model.Media = state.MediaPaused
	covered := true
	s.WindowOccluded = func() bool { return covered }
	tt := ui.NewTester(s.View, 1024, 631)
	tt.SetWindowActive(false)
	if s.rx.sig.visibilityCancel != nil || s.Player.Playing() {
		t.Fatal("静态空闲期间仍在轮询或播放")
	}
	s.Dispatch(state.Event{Kind: state.ToggleMotion})
	if s.Player.Playing() || !s.rx.suspended {
		t.Error("开启动态背景时未立即检查遮挡")
	}
	covered = false
	s.RefreshVisibility()
	tt.Frame()
	if !s.Player.Playing() {
		t.Fatal("收到可见通知后未继续播放")
	}
	covered = true
	s.RefreshVisibility()
	tt.Frame()
	if s.Player.Playing() {
		t.Fatal("收到不可见通知后仍在播放")
	}
}
