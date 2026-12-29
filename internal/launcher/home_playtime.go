// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

var playTimePopoverTransition = &ui.Transition{
	Pose:         true,
	Opacity:      true,
	Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: pageEaseOut},
	ExitDuration: 140 * time.Millisecond,
	ExitEase:     ui.EaseOut,
}

// homePlayTimeAvailable reports whether the compact playtime pill should appear
// in the Home command deck's telemetry ribbon.
func (s *Shell) homePlayTimeAvailable() bool {
	if s.Model.Station.HideTime || s.Model.Station.Privacy {
		return false
	}
	if !s.Model.PlayTime.Loaded {
		return false
	}
	if s.Model.NormalMode && state.Present(s.Model).LocateExisting {
		return false
	}
	return true
}

// 每秒更新游玩时长，保持已打开的概览浮层挂载。
func (s *Shell) homePlayTimePillMount() {
	sig := s.ensureSignals()
	ui.Watch(sig.playtimeOpen.Get, func(open, _ bool) {
		s.playtimeOpen = open
		if open {
			if s.staminaOpen {
				s.staminaOpen = false
				syncBoolSignal(sig.staminaOpen, false)
			}
			if s.Model.HomeAccounts.Open {
				s.Dispatch(state.Event{Kind: state.HomeAccountsClose})
			}
		}
	})
	toneText := s.toneText()

	anchor := ui.ButtonBase().Key("home-playtime-toggle").Label(Localize("查看游戏时长")).
		Tooltip(func() string {
			_ = sig.homeDock.Get()
			sum, live := s.playTimeLiveSummary()
			if sum.ActiveRunning {
				return fmt.Sprintf(Localize("游戏运行中 · 本次 %s · 累计 %s（点击查看统计）"),
					state.FormatPlayTimeLive(live), state.FormatPlayTimeFull(sum.TotalDuration, Localize))
			}
			if sum.LaunchCount == 0 {
				return Localize("游戏时长 · 尚无记录（点击展开统计）")
			}
			return fmt.Sprintf(Localize("累计游玩 %s · 今日 %s（点击展开统计）"),
				state.FormatPlayTimeFull(sum.TotalDuration, Localize), state.FormatPlayTimeFull(sum.TodayDuration, Localize))
		}).
		Style(
			style.Height(homePlayTimePillHeight), style.Padding(0, 12, 0, 5), style.Radius(homePlayTimePillHeight/2),
			style.Align(style.Center), style.Justify(style.Center),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -2, Color: style.RGBA(0, 0, 0, .30)}),
			style.Dynamic(func() style.Attr {
				_ = sig.chrome.Get()
				return s.colorTransition()
			}),
			style.Dynamic(func() style.Attr {
				if sig.playtimeOpen.Get() {
					return style.Of(style.BorderWidth(1), style.BorderColor(s.toneText().Alpha(.85)))
				}
				return style.Attr{}
			}),
		)
	if s.radioHome() {
		anchor.Style(style.Radius(6), style.Padding(0, 5), style.Shadow(style.BoxShadow{}), style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))), style.Hover(style.Background(hairline)))
	} else {
		anchor.Style(style.Background(albumBase))
	}

	anchor.Children(func() {
		ui.Dynamic(func() {
			_ = sig.homeDock.Get()
			sum, live := s.playTimeLiveSummary()
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).PassThrough(true).Children(func() {
				iconColor := paper
				if sum.ActiveRunning {
					iconColor = wishPityGreen
				}
				ui.Box().Style(style.TextColor(iconColor)).Children(func() { glyph("\uE895", 18) })
				if sum.ActiveRunning {
					ui.Row().Style(style.Gap(5), style.Align(style.Center)).PassThrough(true).Children(func() {
						ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(wishPityGreen)).PassThrough(true)
						mono(state.FormatPlayTimeLive(live), 12.5).Style(style.FontWeight(700), style.TextColor(paper))
					})
				} else {
					mono(state.FormatPlayTimePill(sum.TotalDuration, Localize), 12.5).Style(style.FontWeight(700), style.TextColor(paper))
				}
			})
		})
	}).OnClick(func() {
		next := !sig.playtimeOpen.Peek()
		s.playtimeOpen = next
		sig.playtimeOpen.Set(next)
	})

	ui.PopoverBase(anchor, sig.playtimeOpen, func(panel ui.Element) {
		panelAttrs := []style.Attr{
			style.Width(homePlayTimeWidth), style.Height(homePlayTimeHeight),
			style.Padding(homePlayTimeInset), style.Radius(24),
			style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 48, Spread: -2, Color: style.RGBA(0, 0, 0, .46)}),
		}
		if s.motion() {
			panelAttrs = append(panelAttrs,
				style.Enter(style.Y(14), style.Scale(0.94), style.Opacity(0)),
				style.Exit(style.Y(10), style.Scale(0.96), style.Opacity(0)),
				ui.Animate(playTimePopoverTransition),
			)
		}
		panel.Style(panelAttrs...).
			Style(style.Background(albumBase)).
			Label(Localize("游戏时长概览"))
		panel.Children(func() {
			ui.Dynamic(func() {
				_ = sig.homeDock.Get()
				sum, live := s.playTimeLiveSummary()
				tText := s.toneText()
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(8)).Children(func() {
					s.homePlayTimePopoverHeader(sum, live, tText, sig)
					s.homePlayTimePopoverHero(sum, tText)
					s.homePlayTimePopoverTiles(sum)
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .09)))
					s.homePlayTimeMiniChart(tText)
					ui.Text(Localize("仅统计通过 Oddward 启动的会话")).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
				})
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.End, Offset: 10})
}

func (s *Shell) homePlayTimePopoverHeader(sum PlayTimeSummary, live time.Duration, toneText style.Color, sig *shellSignals) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Width(28), style.Height(28), style.Radius(14), style.Background(toneText.Alpha(.14)), style.BorderWidth(1), style.BorderColor(toneText.Alpha(.34)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if icon := lookupLauncherIcon("\uE895"); icon != nil {
				ui.Icon(icon).Style(style.FontSize(14), style.TextColor(toneText))
			}
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text(Localize("游戏时长")).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
			sub := fmt.Sprintf(Localize("共启动 %d 次"), sum.LaunchCount)
			subColor := muted
			if sum.ActiveRunning {
				sub = Localize("游玩中 · 本次 ") + state.FormatPlayTimeLive(live)
				subColor = wishPityGreen
			} else if sum.LaunchCount == 0 {
				sub = Localize("尚无记录")
			}
			ui.Text(sub).Style(style.FontSize(11), style.TextColor(subColor), style.SingleLine(true), style.Shrink(1))
		})
		detailAttrs := []style.Attr{
			style.Height(28), style.Padding(0, 10), style.Gap(4), style.Radius(14),
			style.Align(style.Center), style.Justify(style.Center),
			style.Background(style.RGBA(255, 255, 255, .08)),
			style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .14)),
			style.TextColor(paper),
			style.Hover(style.Of(style.Background(style.RGBA(255, 255, 255, .15)), style.BorderColor(toneText.Alpha(.65)))),
			style.FocusVisible(style.Of(style.Background(style.RGBA(255, 255, 255, .15)), style.BorderColor(toneText.Alpha(.85)))),
			style.Pressed(style.Background(style.RGBA(255, 255, 255, .20))),
		}
		if tr := s.colorTransition(); tr != (style.Attr{}) {
			detailAttrs = append(detailAttrs, tr)
		}
		detailBtn := ui.ButtonBase().Key("home-playtime-detail").Label(Localize("详细统计")).Tooltip(Localize("打开完整游戏时长统计面板")).Style(detailAttrs...)
		detailBtn.Children(func() {
			ui.Text(Localize("详细统计")).Style(style.FontSize(11.5), style.FontWeight(600), style.SingleLine(true)).PassThrough(true)
			if icon := lookupLauncherIcon("\uE76C"); icon != nil {
				ui.Icon(icon).Style(style.FontSize(11)).PassThrough(true)
			}
		}).OnClick(func() {
			s.playtimeOpen = false
			sig.playtimeOpen.Set(false)
			s.Dispatch(state.Event{Kind: state.PlayTimeOpen, Now: s.now})
		})
	})
}

func (s *Shell) homePlayTimePopoverHero(sum PlayTimeSummary, toneText style.Color) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(8)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(Localize("累计游玩")).Style(style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true))
			mono(state.FormatPlayTimeFull(sum.TotalDuration, Localize), 21).Style(style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
		})
		ui.Column().Style(style.Align(style.End), style.Gap(2)).Children(func() {
			ui.Text(Localize("上次游玩")).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
			ui.Text(formatPlayTimeRelative(sum.LastPlayedAt, sum.ActiveRunning, s.playTimeRefNow())).
				Style(style.FontSize(11), style.FontWeight(600), style.TextColor(toneText), style.SingleLine(true))
		})
	})
}

func (s *Shell) homePlayTimePopoverTiles(sum PlayTimeSummary) {
	tile := func(title, val string) {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(7, 9), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08)), style.Gap(2)).Children(func() {
			ui.Text(title).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
			mono(val, 13).Style(style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
		})
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		tile(Localize("今日"), state.FormatPlayTimeShort(sum.TodayDuration))
		tile(Localize("本周"), state.FormatPlayTimeShort(sum.WeekDuration))
		tile(Localize("本月"), state.FormatPlayTimeShort(sum.MonthDuration))
	})
}

func (s *Shell) homePlayTimeMiniChart(toneText style.Color) {
	days := s.playTimeLiveDays(s.playtime.snapshot.Recent7)
	var weekTotal time.Duration
	var maxDur time.Duration
	for _, d := range days {
		weekTotal += d.Duration
		if d.Duration > maxDur {
			maxDur = d.Duration
		}
	}
	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Gap(5)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(Localize("近 7 天趋势")).Style(style.FontSize(10.5), style.TextColor(muted), style.Grow(1), style.SingleLine(true))
			mono(state.FormatPlayTimeShort(weekTotal), 11).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.84)))
		})
		chart := ui.Box().Key("home-playtime-mini-bars").Style(style.Width(style.Fill), style.Height(homePlayTimeChartH)).PassThrough(true)
		chart.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 8 {
				return
			}
			prefs := pt.Preferences()
			n := len(days)
			if n == 0 {
				n = 7
			}
			plotH := r.H - 4
			baseY := r.Y + plotH
			pt.Line(r.X, baseY, r.X+r.W, baseY, 1, style.RGBA(255, 255, 255, .10))

			slotW := r.W / float32(n)
			barW := min(max(slotW*0.44, 8), 22)
			for i := 0; i < n; i++ {
				cx := r.X + slotW*(float32(i)+0.5)
				bx := cx - barW/2
				var dur time.Duration
				if i < len(days) {
					dur = days[i].Duration
				}
				barH := float32(3)
				fill := style.RGBA(255, 255, 255, .10)
				if dur > 0 && maxDur > 0 {
					ratio := float32(dur) / float32(maxDur)
					barH = max(ratio*(plotH-6), 5)
					if i == n-1 {
						fill = toneText
					} else if prefs.HighContrast {
						fill = toneText.Alpha(.85)
					} else {
						fill = toneText.Alpha(.58)
					}
				}
				pt.Fill(ui.Rect{X: bx, Y: baseY - barH, W: barW, H: barH}, fill, min(barW/2, 4))
			}
		})
		// Crisp weekday labels under bars.
		ui.Row().Style(style.Width(style.Fill), style.Height(14), style.Align(style.Center)).PassThrough(true).Children(func() {
			n := len(days)
			if n == 0 {
				for _, lbl := range []string{Localize("一"), Localize("二"), Localize("三"), Localize("四"), Localize("五"), Localize("六"), Localize("日")} {
					ui.Row().Style(style.Grow(1), style.Basis(0), style.Justify(style.Center)).Children(func() {
						ui.Text(lbl).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
					})
				}
				return
			}
			for i, d := range days {
				lbl := weekdayShortCN(d.Weekday)
				col := muted
				if i == n-1 {
					lbl = Localize("今")
					col = toneText
				}
				ui.Row().Style(style.Grow(1), style.Basis(0), style.Justify(style.Center)).Children(func() {
					ui.Text(lbl).Style(style.FontSize(10), style.FontWeight(600), style.TextColor(col), style.SingleLine(true))
				})
			}
		})
	})
}

func weekdayShortCN(w time.Weekday) string {
	switch w {
	case time.Monday:
		return Localize("一")
	case time.Tuesday:
		return Localize("二")
	case time.Wednesday:
		return Localize("三")
	case time.Thursday:
		return Localize("四")
	case time.Friday:
		return Localize("五")
	case time.Saturday:
		return Localize("六")
	default:
		return Localize("日")
	}
}

func formatPlayTimeRelative(t time.Time, active bool, now time.Time) string {
	if active {
		return Localize("当前游玩中")
	}
	if t.IsZero() {
		return Localize("尚无记录")
	}
	if now.IsZero() {
		now = time.Now()
	}
	localT := t.Local()
	localNow := now.Local()
	y1, m1, d1 := localT.Date()
	y2, m2, d2 := localNow.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return Localize("今天 ") + localT.Format("15:04")
	}
	yest := localNow.AddDate(0, 0, -1)
	if y1 == yest.Year() && m1 == yest.Month() && d1 == yest.Day() {
		return Localize("昨天 ") + localT.Format("15:04")
	}
	if y1 == y2 {
		return localT.Format("01-02 15:04")
	}
	return localT.Format("2006-01-02")
}
