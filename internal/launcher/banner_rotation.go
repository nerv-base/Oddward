// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const newsBannerInterval = 6 * time.Second

type bannerRotation struct {
	module   ui.Element
	deadline time.Time
	request  uint64
	index    uint8
}

func (s *Shell) canRotateBanners() bool {
	return !s.Model.Station.HideNews && !s.newsCollapsed && s.Model.Page == state.Home && s.Model.Overlay == state.NoOverlay &&
		s.Model.News == state.NewsPresent && s.Model.NewsBanners.Count >= 2 && s.motion()
}

// rescheduleBannerRotation keeps a single timer aligned with the current cover's
// viewing interval. Pausing on hover, focus, reduced motion, or non-home pages
// cancels the timer and starts a fresh interval once resumed.
func (s *Shell) rescheduleBannerRotation(c *ui.Context) {
	sig := s.rx.sig
	if c == nil || sig == nil {
		return
	}
	r := &s.bannerRotation
	focused := r.module.Valid() && ui.Untrack(r.module.FocusWithin)
	if s.rx.suspended || !s.canRotateBanners() || sig.bannerHovered || focused {
		r.deadline = time.Time{}
		cancelTimer(&sig.bannerRotateCancel)
		return
	}
	now := c.Now()
	if r.deadline.IsZero() || r.request != s.Model.NewsRequest || r.index != s.Model.NewsIndex {
		r.deadline = now.Add(newsBannerInterval)
	} else if sig.bannerRotateCancel != nil && now.Before(r.deadline) {
		return
	} else if !now.Before(r.deadline) {
		s.now = now
		s.Dispatch(state.Event{Kind: state.AdvanceNewsBanner})
		s.syncBannerMedia()
		r.deadline = now.Add(newsBannerInterval)
	}
	r.request, r.index = s.Model.NewsRequest, s.Model.NewsIndex
	cancelTimer(&sig.bannerRotateCancel)
	delay := max(r.deadline.Sub(now), time.Millisecond)
	sig.bannerRotateCancel = c.After(delay, func() {
		sig.bannerRotateCancel = nil
		s.rescheduleBannerRotation(c)
	})
}
