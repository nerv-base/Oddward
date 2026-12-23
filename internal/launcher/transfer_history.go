// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	transferWindow    = 30 * time.Second
	transferFreshness = 5 * time.Second
)

type speedSample struct {
	at   time.Time
	rate int64
}

// 每半秒保留最后一次实测值。折线只反映当前任务、当前阶段的速率。
type transferHistory struct {
	samples []speedSample
	expires time.Time
	stale   bool
}

func (h *transferHistory) observe(prev, next *state.DownloadState, pauseInGame bool) {
	if prev.Request != next.Request || prev.Kind != next.Kind || prev.Stage != next.Stage ||
		prev.Phase != next.Phase || next.Downloaded < prev.Downloaded || next.Rate <= 0 && next.ETA <= 0 {
		*h = transferHistory{}
	}
	if next.Kind == state.DownloadPreload && next.Stage == state.StageNetwork && next.GameRunning && pauseInGame {
		*h = transferHistory{stale: true}
		return
	}
	now := next.SampledAt
	if now.IsZero() || now == prev.SampledAt || next.Rate <= 0 && next.ETA <= 0 {
		return
	}
	h.expires = now.Add(transferFreshness)
	h.stale = false
	if next.Rate <= 0 {
		h.samples = h.samples[:0]
		return
	}
	sample := speedSample{now, next.Rate}
	if n := len(h.samples); n > 0 {
		last := h.samples[n-1]
		switch {
		case now.Before(last.at) || now.Sub(last.at) > 2*time.Second:
			h.samples = h.samples[:0]
		case now.UnixMilli()/500 == last.at.UnixMilli()/500:
			h.samples[n-1] = sample
			return
		}
	}
	for len(h.samples) > 0 && now.Sub(h.samples[0].at) > transferWindow {
		h.samples = h.samples[1:]
	}
	h.samples = append(h.samples, sample)
}

func (h *transferHistory) chart(accent style.Color) {
	samples := h.samples
	if len(samples) < 2 {
		return
	}
	title := Localize("近 30 秒速率")
	ui.Box().Role(ui.RoleGroup).Label(title).Tooltip(title).Style(
		style.Width(homeTransferChartWidth), style.Height(homeTransferChartHeight), style.MinWidth(0), style.Shrink(1),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 8 {
			return
		}
		var peak int64
		for _, sample := range samples {
			peak = max(peak, sample.rate)
		}
		end := samples[len(samples)-1].at
		var line ui.Path
		var x, y float32
		for i, sample := range samples {
			x = r.X + r.W - 3 - float32(end.Sub(sample.at).Seconds()/transferWindow.Seconds())*(r.W-6)
			y = r.Y + r.H - 3 - float32(sample.rate)/float32(peak)*(r.H-6)
			if i == 0 {
				line.MoveTo(x, y)
			} else {
				line.LineTo(x, y)
			}
		}
		p.StrokePath(&line, 1.6, accent)
		cityCircle(p, x, y, 2.6, accent)
	})
}
