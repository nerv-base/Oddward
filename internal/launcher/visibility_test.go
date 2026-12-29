// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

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
