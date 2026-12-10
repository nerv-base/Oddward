// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// transfer returns the figures the active backend reported. Normal mode reads
// the managed component transfer, which reports bytes but no rate.
func (s *Shell) transfer() state.Transfer {
	if s.Model.NormalMode {
		return state.Transfer{Downloaded: s.Model.Managed.Downloaded, Total: s.Model.Managed.Total}
	}
	return s.Model.Transfer
}

// taskDeck floats a Liquid Glass card above the demo launch dock while a task
// runs so progress, rate, time left and size get their own room.
func (s *Shell) taskDeck(p state.Presentation) {
	if !p.Progress {
		return
	}
	toneText := s.toneText()
	value := float32(min(max(s.Model.Progress, 0), 1))
	x := s.transfer()
	paused := s.Model.Flow == state.Paused
	title := "下载进度"
	switch {
	case s.Model.NormalMode:
		title = "组件准备"
	case s.Model.Flow == state.Verifying:
		title = "校验进度"
	}
	fill := toneText
	if paused {
		fill = toneText.Mix(style.Hex("#8A8E97"), .55)
	}
	height := actionHeight
	if s.Model.NormalMode {
		height = homeDockHeight
	}
	deck := ui.Column().Key("task-deck").Style(style.Position(style.Absolute), style.Right(dockRight), style.Bottom(homeBottom+height+deckGap), style.Width(dockWidth), style.Height(deckHeight), style.Padding(14, 18, 14, 18), style.Gap(10), style.Radius(20), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: 0, Color: style.RGBA(0, 0, 0, .32)})).Material(liquidGlass{Tint: homeTransferTint, OpaqueFill: style.Hex("#161922")})

	deck.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(26), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(7), style.Height(7), style.Radius(3.5), style.Background(fill))
			ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(muted), style.Grow(1))
			mono(fmt.Sprintf("%.0f%%", s.Model.Progress*100), 22).Style(style.FontWeight(700), style.TextColor(paper))
		})
		// A semantic sibling avoids ButtonBase flattening its accessibility.
		ui.ProgressBar(s.Model.Progress).Key("task-progress").Label("任务进度").Style(style.Width(style.Fill), style.Height(4), style.MinHeight(4), style.Background(style.Transparent)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(r, style.RGBA(255, 255, 255, .12), 2)
			if value > 0 {
				pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: max(r.W*value, r.H), H: r.H}, fill, 2)
			}
		})
		ui.Row().Key("task-figures").Style(style.Width(style.Fill), style.Height(16), style.Gap(12)).Children(func() {
			figures := transferFigures(s.Model.Flow, x)
			if len(figures) == 0 {
				ui.Text(p.Detail).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true), style.Grow(1))
				return
			}
			for i, f := range figures {
				if i > 0 {
					ui.Box().Style(style.Grow(1))
				}
				mono(f, 11).Style(style.TextColor(muted))
			}
		})
	})
}

// transferFigures formats only reported values: the live rate and time left
// need a measured rate, the size needs a reported total.
func transferFigures(flow state.Flow, x state.Transfer) []string {
	var out []string
	if x.Total <= 0 {
		return out
	}
	switch {
	case flow == state.Paused:
		out = append(out, "已暂停")
	case x.Rate > 0:
		out = append(out, formatRate(x.Rate))
		if flow == state.Downloading {
			out = append(out, "剩余 "+formatDuration((x.Total-x.Downloaded)/x.Rate))
		}
	}
	return append(out, formatSize(x.Downloaded, x.Total))
}

func formatRate(rate int64) string {
	if rate >= 1<<30 {
		return fmt.Sprintf("%.1f GB/s", float64(rate)/(1<<30))
	}
	if rate >= 1<<20 {
		return fmt.Sprintf("%.1f MB/s", float64(rate)/(1<<20))
	}
	return fmt.Sprintf("%.0f KB/s", float64(rate)/(1<<10))
}

func formatDuration(seconds int64) string {
	h, m, s := seconds/3600, seconds/60%60, seconds%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func formatSize(done, total int64) string {
	if total >= 1<<30 {
		return fmt.Sprintf("%.1f / %.1f GB", float64(done)/(1<<30), float64(total)/(1<<30))
	}
	return fmt.Sprintf("%.0f / %.0f MB", float64(done)/(1<<20), float64(total)/(1<<20))
}
