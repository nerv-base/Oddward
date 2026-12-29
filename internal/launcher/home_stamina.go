// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	homeStaminaWidth      float32 = 336
	homeStaminaHeight     float32 = 252
	homeStaminaInset      float32 = 16
	homeStaminaInner      float32 = homeStaminaWidth - 2*homeStaminaInset
	homeStaminaPillHeight float32 = 36
)

var staminaPopoverTransition = &ui.Transition{
	Pose:         true,
	Opacity:      true,
	Animation:    ui.Animation{Duration: 160 * time.Millisecond},
	ExitDuration: 120 * time.Millisecond,
}

// homeStaminaAvailable reports whether the live stamina pill should appear in
// the bottom-right Command Deck.
func (s *Shell) homeStaminaAvailable() (state.StaminaForecast, bool) {
	if s.Model.Station.HideEnergy || s.Model.Station.Privacy {
		return state.StaminaForecast{}, false
	}
	m := s.Model.CheckIn
	if !m.Linked || m.NeedsRelink || m.Role.StaminaMax <= 0 {
		return state.StaminaForecast{}, false
	}
	return state.ForecastStamina(m.Role, s.now)
}

// homeStaminaPillMount mounts the live telemetry pill and its daily-note
// popover stably so 1-second forecast ticks and manual refreshes update content
// in place without closing or re-animating the open popover.
func (s *Shell) homeStaminaPillMount() {
	sig := s.ensureSignals()
	ui.Watch(sig.staminaOpen.Get, func(open, _ bool) {
		s.staminaOpen = open
		if open && s.playtimeOpen {
			s.playtimeOpen = false
			syncBoolSignal(sig.playtimeOpen, false)
		}
	})
	toneText := s.toneText()
	anchor := ui.ButtonBase().Key("home-stamina-toggle").Label(Localize("查看体力与活跃度")).
		Tooltip(func() string {
			_ = sig.homeDock.Get()
			f, ok := s.homeStaminaAvailable()
			if !ok {
				return Localize("查看体力与活跃度")
			}
			status := Localize("已满")
			if !f.Full {
				status = Localize("约 ") + staminaWait(f.NextIn) + Localize("后 +1")
			}
			return fmt.Sprintf(Localize("本性像素 %d/%d · %s（点击展开完整便签）"), f.Current, f.Max, status)
		}).
		Style(
			style.Height(homeStaminaPillHeight), style.Padding(0, 12, 0, 5), style.Radius(homeStaminaPillHeight/2),
			style.Align(style.Center), style.Justify(style.Center),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -2, Color: style.RGBA(0, 0, 0, .30)}),
			style.Dynamic(func() style.Attr {
				if sig.staminaOpen.Get() {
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
			f, ok := s.homeStaminaAvailable()
			if !ok {
				return
			}
			shortStatus := Localize("已满")
			if !f.Full {
				shortStatus = staminaWait(f.NextIn) + " +1"
			}
			tText := s.toneText()
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).PassThrough(true).Children(func() {
				if s.StaminaIcon != nil {
					ui.Image(s.StaminaIcon).Fit(ui.Contain).Style(style.Width(20), style.Height(20)).PassThrough(true)
				} else {
					glyph("\uE9D8", 18)
				}
				ui.Row().Style(style.Gap(3), style.Align(style.Center)).PassThrough(true).Children(func() {
					mono(fmt.Sprintf("%d", f.Current), 13.5).Style(style.FontWeight(700), style.TextColor(paper))
					mono(fmt.Sprintf("/%d", f.Max), 11).Style(style.TextColor(muted))
				})
				if s.radioHome() {
					return
				}
				ui.Box().Style(style.Width(1), style.Height(12), style.Background(style.RGBA(255, 255, 255, .14))).PassThrough(true)
				statColor := tText
				if f.Full {
					statColor = wishPityGreen
				}
				ui.Text(shortStatus).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(statColor), style.SingleLine(true)).PassThrough(true)
			})
		})
	}).OnClick(func() {
		next := !sig.staminaOpen.Peek()
		s.staminaOpen = next
		sig.staminaOpen.Set(next)
	})

	ui.PopoverBase(anchor, sig.staminaOpen, func(panel ui.Element) {
		panelAttrs := []style.Attr{
			style.Width(homeStaminaWidth), style.Height(homeStaminaHeight),
			style.Padding(homeStaminaInset), style.Radius(24),
			style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 48, Spread: -2, Color: style.RGBA(0, 0, 0, .46)}),
		}
		if s.motion() {
			panelAttrs = append(panelAttrs,
				style.Enter(style.Y(10), style.Opacity(0)),
				style.Exit(style.Y(10), style.Opacity(0)),
				ui.Animate(staminaPopoverTransition),
			)
		}
		panel.Style(panelAttrs...).
			Style(style.Background(albumBase)).
			Label(func() string {
				_ = sig.homeDock.Get()
				f, ok := s.homeStaminaAvailable()
				if !ok {
					return Localize("体力和活跃度")
				}
				status := Localize("已满")
				if !f.Full {
					status = Localize("约 ") + staminaWait(f.NextIn) + Localize("后 +1")
				}
				return fmt.Sprintf(Localize("体力和活跃度，本性像素 %d/%d，%s"), f.Current, f.Max, status)
			})
		panel.Children(func() {
			ui.Dynamic(func() {
				_ = sig.homeDock.Get()
				f, ok := s.homeStaminaAvailable()
				if !ok {
					return
				}
				m := s.Model.CheckIn
				status := Localize("已满")
				if !f.Full {
					status = Localize("约 ") + staminaWait(f.NextIn) + Localize("后 +1")
				}
				ratio := float32(0)
				if f.Max > 0 {
					ratio = min(max(float32(f.Current)/float32(f.Max), 0), 1)
				}
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(10)).Children(func() {
					s.homeStaminaHeader(m.Role)
					s.homeStaminaMain(f, status, ratio)
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .09)))
					s.homeStaminaCity(m.Role)
					s.homeStaminaStats(m.Role)
				})
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.End, Offset: 10})
}

func (s *Shell) homeStaminaHeader(role state.CheckInRole) {
	name := role.Name
	if name == "" {
		name = Localize("角色")
	}
	initial := "?"
	if runes := []rune(role.Name); len(runes) > 0 {
		initial = string(runes[0])
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
		toneText := s.toneText()
		avatarWrap := ui.Box().Style(style.Width(44), style.Height(44), style.Justify(style.Center), style.Align(style.Center))
		avatarWrap.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			if !pt.Preferences().HighContrast {
				paintAnomalyRingAccent(pt, r, toneText.Alpha(.65), pureWhite.Alpha(.90))
			}
		})
		avatarWrap.Children(func() {
			if s.RoleAvatar != nil {
				ui.Box().Style(style.Width(36), style.Height(36), style.Radius(18), style.Overflow(style.Clip)).Children(func() {
					ui.Image(s.RoleAvatar).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true).Label(Localize("角色头像"))
				})
			} else {
				ui.Box().Style(style.Width(36), style.Height(36), style.Radius(18), style.Background(s.tone()), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
					ui.Text(initial).Style(style.FontSize(15), style.FontWeight(700), style.TextColor(s.onTone()), style.SingleLine(true))
				})
			}
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(name).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
			meta := Localize("已保存的游戏账号")
			if role.Level > 0 && role.WorldLevel > 0 {
				meta = fmt.Sprintf(Localize("Lv.%d · 鉴别等级 %d"), role.Level, role.WorldLevel)
			} else if role.Level > 0 {
				meta = fmt.Sprintf("Lv.%d", role.Level)
			}
			ui.Text(meta).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true), style.Shrink(1))
		})
		s.homeStaminaRefresh()
	})
}

// homeStaminaRefresh is the card's manual read trigger. It only dispatches the
// same status event the check-in page uses; the backend still runs off-thread.
func (s *Shell) homeStaminaRefresh() {
	loading := s.Model.CheckIn.StatusPhase == state.CheckStatusLoading
	b := s.iconButton("home-stamina-refresh", Localize("刷新体力"), "\uE72C", 28, func() {
		s.Dispatch(state.Event{Kind: state.CheckInStatusRequested})
	})
	b.Disabled(loading)
	if loading {
		b.Tooltip(Localize("正在刷新体力"))
	}
}

// setRoleAvatar decodes the portrait bytes delivered with a status snapshot.
// It runs on the UI thread, once per read, never per frame.
func (s *Shell) setRoleAvatar(avatar *state.CheckInAvatar) {
	if avatar == nil || len(avatar.PNG) == 0 {
		s.RoleAvatar = nil
	} else {
		s.RoleAvatar = decodeBundledIcon(avatar.PNG)
	}
	s.markDirty(dirtyHomeDock | dirtyCheckIn | dirtyGameData)
}

func (s *Shell) homeStaminaMain(f state.StaminaForecast, status string, ratio float32) {
	toneText := s.toneText()
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			if s.StaminaIcon != nil {
				ui.Image(s.StaminaIcon).Fit(ui.Contain).Style(style.Width(30), style.Height(30)).PassThrough(true)
			} else {
				ui.Icon(lookupLauncherIcon("\uE9D8")).Style(style.FontSize(26), style.TextColor(toneText))
			}
			ui.Column().Style(style.Gap(1)).Children(func() {
				ui.Text(Localize("本性像素")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
				ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
					mono(fmt.Sprintf("%d", f.Current), 24).Style(style.FontWeight(700), style.TextColor(paper))
					mono(fmt.Sprintf("/ %d", f.Max), 12).Style(style.TextColor(muted))
				})
			})
			ui.Box().Style(style.Grow(1))
			ui.Column().Style(style.Align(style.End), style.Gap(2)).Children(func() {
				ui.Text(status).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(toneText), style.SingleLine(true)).Tooltip(status)
				if !f.Full {
					ui.Text(Localize("回满 ")+s.now.Add(f.FullIn).Local().Format("15:04")).
						Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
				}
			})
		})
		progressTrack(ratio, 5, toneText)
	})
}

func (s *Shell) homeStaminaCity(role state.CheckInRole) {
	if role.CityStaminaMax <= 0 {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10), style.Padding(6, 10), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .07))).Children(func() {
		if s.CityStaminaIcon != nil {
			ui.Image(s.CityStaminaIcon).Fit(ui.Contain).Style(style.Width(20), style.Height(20)).PassThrough(true)
		} else {
			ui.Icon(lookupLauncherIcon("\uE9D7")).Style(style.FontSize(18), style.TextColor(s.toneText()))
		}
		ui.Column().Style(style.Gap(1)).Children(func() {
			ui.Text(Localize("都市活力")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
			ui.Row().Style(style.Align(style.Center), style.Gap(3)).Children(func() {
				mono(fmt.Sprintf("%d", role.CityStamina), 14).Style(style.FontWeight(700), style.TextColor(paper))
				mono(fmt.Sprintf("/ %d", role.CityStaminaMax), 11).Style(style.TextColor(muted))
			})
		})
		ui.Box().Style(style.Grow(1))
		note := Localize("每周一 05:00 回满")
		if role.CityStaminaAssumed {
			note = Localize("周重置 · 按满显示")
		}
		ui.Text(note).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true)).Tooltip(note)
	})
}

func (s *Shell) homeStaminaStats(role state.CheckInRole) {
	tile := func(title, val string) {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.Padding(8, 10), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .07)), style.Gap(2)).Children(func() {
			ui.Text(title).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
			mono(val, 14).Style(style.FontWeight(700), style.TextColor(paper))
		})
	}
	week := fmt.Sprintf("%d / 3", role.WeekRemain)
	if role.WeekRemainMissing {
		week = Localize("未同步")
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		tile(Localize("今日活跃度"), fmt.Sprintf("%d / 100", role.DayValue))
		tile(Localize("周本剩余"), week)
	})
}

func staminaWait(d time.Duration) string {
	if d <= 0 {
		return Localize("不到 1 秒")
	}
	sec := int(d.Seconds())
	if sec < 60 {
		return fmt.Sprintf(Localize("%d 秒"), max(sec, 1))
	}
	return fmt.Sprintf(Localize("%d 分 %02d 秒"), sec/60, sec%60)
}
