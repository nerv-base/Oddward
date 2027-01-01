// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// RefreshVisibility 将系统电源和会话通知转到窗口线程，关闭后丢弃迟到通知。
func (s *Shell) RefreshVisibility() {
	if c := s.rx.uiCtx.Load(); c != nil {
		c.Post(func() { s.checkVisibility(c) })
	}
}

func (s *Shell) checkVisibility(c *ui.Context) {
	if s.ctx.Err() != nil || c != s.rx.uiCtx.Load() {
		return
	}
	hidden := ui.Untrack(c.WindowHidden().Get)
	poll := !hidden && s.WindowOccluded != nil && s.needsVisibilityCheck()
	sig := s.rx.sig
	if !poll {
		cancelTimer(&sig.visibilityCancel)
	} else if sig.visibilityCancel == nil {
		sig.visibilityCancel = c.After(750*time.Millisecond, func() {
			sig.visibilityCancel = nil
			s.checkVisibility(c)
		})
	}
	suspended := hidden || poll && s.WindowOccluded()
	if suspended == s.rx.suspended {
		return
	}
	if !suspended {
		// 在解除合并前处理已过期的撤销和跨日时长，再一次性投影最新状态。
		s.refreshClock(c)
		if s.gallery.viewer.videoPlayer != nil {
			s.rx.pendingDirty |= dirtyGalleryViewer
		}
		if !s.transferHistory.expires.IsZero() && !s.now.Before(s.transferHistory.expires) {
			s.transferHistory = transferHistory{stale: true}
		}
		if s.Model.Bar == state.MediaBarLeaving {
			s.evaluateMediaBar(c)
		}
	}
	s.rx.suspended = suspended
	if suspended {
		s.scheduleVideoRelease(c)
	} else {
		cancelTimer(&sig.videoReleaseCancel)
		mask := s.rx.pendingDirty
		s.rx.pendingDirty = 0
		s.markDirty(mask)
		s.schedulePump()
	}
	s.syncMediaPlayState()
	s.rescheduleTimers()
}

func (s *Shell) needsVisibilityCheck() bool {
	video := s.backgroundVisible() && s.Model.Motion && s.motion() &&
		(s.Player != nil || s.nextPlayer != nil || s.BackgroundSource != nil || s.deferredVideo != noVideo || s.backgroundOut != nil)
	gallery := s.gallery.viewer.videoPlayer
	return video || s.canRotateBanners() || s.needsSecond() || gallery != nil && gallery.Playing() ||
		s.pending != nil && !s.Model.DemoPaused || !s.transferHistory.expires.IsZero() || s.Model.Bar == state.MediaBarLeaving
}

// 短暂切窗只暂停。持续不可见时关闭原生解码器，保留海报和可重读的来源。
func (s *Shell) scheduleVideoRelease(c *ui.Context) {
	if s.Model.MediaPreview || s.Player == nil && s.nextPlayer == nil {
		return
	}
	if s.activeBackground == nil && s.localVideoPath == "" {
		return
	}
	sig := s.rx.sig
	sig.videoReleaseCancel = c.After(10*time.Second, func() {
		sig.videoReleaseCancel = nil
		if !s.rx.suspended || s.ctx.Err() != nil || s.Model.MediaPreview {
			return
		}
		s.closeBackgroundPlayers()
		s.deferredVideo = cachedVideo
		s.markDirty(dirtyStage)
	})
}
