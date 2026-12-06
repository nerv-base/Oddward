// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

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

// homeStaminaAvailable reports whether the live stamina pill should appear in
// the bottom-right Command Deck.
func (s *Shell) homeStaminaAvailable() (state.StaminaForecast, bool) {
	m := s.Model.CheckIn
	if !m.Linked || m.NeedsRelink || m.Role.StaminaMax <= 0 {
		return state.StaminaForecast{}, false
	}
	return state.ForecastStamina(m.Role, s.now)
}

// homeStaminaPill renders a live telemetry pill inside the bottom-right Command
// Deck showing a mini orbital ring around the official Stamina icon, exact
// current/max stamina figures, and recovery countdown at a glance. Clicking
// opens the full Prismatic Liquid Glass daily-note popover above the dock.
func (s *Shell) homeStaminaPill(c *ui.Context) {
	f, ok := s.homeStaminaAvailable()
	if !ok {
		s.staminaOpen = false
		return
	}
	m := s.Model.CheckIn
	status := "已满"
	shortStatus := "已满"
	if !f.Full {
		status = "约 " + staminaWait(f.NextIn) + "后 +1"
		shortStatus = staminaWait(f.NextIn) + " +1"
	}
	ratio := float32(0)
	if f.Max > 0 {
		ratio = min(max(float32(f.Current)/float32(f.Max), 0), 1)
	}
	toneText := s.toneText()
	rimTint := ui.Color{}
	if s.staminaOpen {
		rimTint = toneText.Alpha(.85)
	}
	anchor := ui.ButtonBase(c.Key("home-stamina-toggle")).Label("查看体力与活跃度").
		Tooltip(fmt.Sprintf("本性像素 %d/%d · %s（点击展开完整便签）", f.Current, f.Max, status)).
		Height(homeStaminaPillHeight).Padding(0, 12, 0, 5).Radius(homeStaminaPillHeight/2).
		AlignItems(ui.Center).Justify(ui.Center).
		Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .28), Interactive: s.motion(), RimTint: rimTint, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
		Shadow(0, 10, 26, -2, ui.RGBA(0, 0, 0, .30))
	anchor.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).PassThrough().Children(func() {
			// Mini glowing orbital ring gauge around the official bundled icon.
			ui.Row(c).Size(26, 26).AlignItems(ui.Center).Justify(ui.Center).PassThrough().DrawOver(func(pt *ui.Painter, r ui.Rect) {
				paintOrbitalGauge(pt, r, ratio, 2.0, ui.RGBA(255, 255, 255, .14), toneText, true)
			}).Children(func() {
				if s.StaminaIcon != nil {
					ui.Image(c, s.StaminaIcon).Size(15, 15).Fit(ui.Contain).PassThrough()
				} else {
					glyph(c, "\uE9D8", 13)
				}
			})
			ui.Row(c).Gap(3).AlignItems(ui.Center).PassThrough().Children(func() {
				mono(c, fmt.Sprintf("%d", f.Current), 13.5).FontWeight(700).TextColor(paper)
				mono(c, fmt.Sprintf("/%d", f.Max), 11).TextColor(muted)
			})
			ui.Box(c).Size(1, 12).Background(ui.RGBA(255, 255, 255, .14)).PassThrough()
			statColor := toneText
			if f.Full {
				statColor = wishPityGreen
			}
			ui.Text(c, shortStatus).FontSize(11).FontWeight(600).TextColor(statColor).SingleLine().PassThrough()
		})
	}).OnClick(func() {
		s.staminaOpen = !s.staminaOpen
	})
	if !s.staminaOpen {
		return
	}
	ui.PopoverBase(c, anchor, &s.staminaOpen, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorTopEnd, ui.AnchorBottomEnd).Margin(0, 0, 10, 0).
			Size(homeStaminaWidth, homeStaminaHeight).Padding(homeStaminaInset).Radius(24).
			Material(liquidGlass{Tint: ui.RGBA(12, 15, 26, .62), Clarity: .26, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
			Shadow(0, 20, 48, -2, ui.RGBA(0, 0, 0, .46)).
			Label(fmt.Sprintf("体力和活跃度，本性像素 %d/%d，%s", f.Current, f.Max, status))
		if s.motion() {
			panel.Transition(ui.ElementTransition{
				Duration:     160 * time.Millisecond,
				ExitDuration: 120 * time.Millisecond,
				Enter:        &ui.Motion{Y: 10, Opacity: 0},
				Exit:         &ui.Motion{Y: 10, Opacity: 0},
			})
		}
		panel.Children(func() {
			ui.Column(c).Fill().Gap(10).Children(func() {
				s.homeStaminaHeader(c, m.Role)
				s.homeStaminaMain(c, f, status, ratio)
				ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, .09))
				s.homeStaminaCity(c, m.Role)
				s.homeStaminaStats(c, m.Role)
			})
		})
	})
}

func (s *Shell) homeStaminaHeader(c *ui.Context, role state.CheckInRole) {
	name := role.Name
	if name == "" {
		name = "角色"
	}
	initial := "?"
	if runes := []rune(role.Name); len(runes) > 0 {
		initial = string(runes[0])
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		toneText := s.toneText()
		avatarWrap := ui.Box(c).Size(44, 44).Justify(ui.Center).AlignItems(ui.Center)
		avatarWrap.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			if !pt.Preferences().HighContrast {
				paintAnomalyRingAccent(pt, r, toneText.Alpha(.65), pureWhite.Alpha(.90))
			}
		})
		avatarWrap.Children(func() {
			if s.RoleAvatar != nil {
				ui.Box(c).Size(36, 36).Radius(18).Clip().Children(func() {
					ui.Image(c, s.RoleAvatar).Fill().Fit(ui.Cover).PassThrough().Label("角色头像")
				})
			} else {
				ui.Box(c).Size(36, 36).Radius(18).Background(s.tone()).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					ui.Text(c, initial).FontSize(15).FontWeight(700).TextColor(s.onTone()).SingleLine()
				})
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(paper).SingleLine().Shrink(1)
			meta := "已保存的游戏账号"
			if role.Level > 0 && role.WorldLevel > 0 {
				meta = fmt.Sprintf("Lv.%d · 鉴别等级 %d", role.Level, role.WorldLevel)
			} else if role.Level > 0 {
				meta = fmt.Sprintf("Lv.%d", role.Level)
			}
			ui.Text(c, meta).FontSize(11).TextColor(muted).SingleLine().Shrink(1)
		})
		s.homeStaminaRefresh(c)
	})
}

// homeStaminaRefresh is the card's manual read trigger. It only dispatches the
// same status event the check-in page uses; the backend still runs off-thread.
func (s *Shell) homeStaminaRefresh(c *ui.Context) {
	loading := s.Model.CheckIn.StatusPhase == state.CheckStatusLoading
	b := iconButton(c, "home-stamina-refresh", "刷新体力", "\uE72C", 28, func() {
		s.Dispatch(state.Event{Kind: state.CheckInStatusRequested})
	})
	b.Disabled(loading)
	if loading {
		b.Tooltip("正在刷新体力")
	}
}

// setRoleAvatar decodes the portrait bytes delivered with a status snapshot.
// It runs on the UI thread, once per read, never per frame.
func (s *Shell) setRoleAvatar(avatar *state.CheckInAvatar) {
	if avatar == nil || len(avatar.PNG) == 0 {
		s.RoleAvatar = nil
		return
	}
	s.RoleAvatar = decodeBundledIcon(avatar.PNG)
}

func (s *Shell) homeStaminaMain(c *ui.Context, f state.StaminaForecast, status string, ratio float32) {
	toneText := s.toneText()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			if s.StaminaIcon != nil {
				ui.Image(c, s.StaminaIcon).Size(30, 30).Fit(ui.Contain).PassThrough()
			} else {
				ui.Icon(c, lookupLauncherIcon("\uE9D8")).FontSize(26).TextColor(toneText)
			}
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, "本性像素").FontSize(11).TextColor(muted).SingleLine()
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					mono(c, fmt.Sprintf("%d", f.Current), 24).FontWeight(700).TextColor(paper)
					mono(c, fmt.Sprintf("/ %d", f.Max), 12).TextColor(muted)
				})
			})
			ui.Box(c).Grow(1)
			ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
				ui.Text(c, status).FontSize(11).FontWeight(600).TextColor(toneText).SingleLine().Tooltip(status)
				if !f.Full {
					ui.Text(c, "回满 "+s.now.Add(f.FullIn).Local().Format("15:04")).
						FontSize(10).TextColor(muted).SingleLine()
				}
			})
		})
		progressTrack(c, ratio, 5, toneText)
	})
}

func (s *Shell) homeStaminaCity(c *ui.Context, role state.CheckInRole) {
	if role.CityStaminaMax <= 0 {
		return
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(6, 10).Radius(12).
		Background(ui.RGBA(255, 255, 255, .05)).Border(1, ui.RGBA(255, 255, 255, .07)).Children(func() {
		if s.CityStaminaIcon != nil {
			ui.Image(c, s.CityStaminaIcon).Size(20, 20).Fit(ui.Contain).PassThrough()
		} else {
			ui.Icon(c, lookupLauncherIcon("\uE9D7")).FontSize(18).TextColor(s.toneText())
		}
		ui.Column(c).Gap(1).Children(func() {
			ui.Text(c, "都市活力").FontSize(11).TextColor(muted).SingleLine()
			ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
				mono(c, fmt.Sprintf("%d", role.CityStamina), 14).FontWeight(700).TextColor(paper)
				mono(c, fmt.Sprintf("/ %d", role.CityStaminaMax), 11).TextColor(muted)
			})
		})
		ui.Box(c).Grow(1)
		ui.Text(c, "每周一 05:00 +5").FontSize(10).TextColor(muted).SingleLine()
	})
}

func (s *Shell) homeStaminaStats(c *ui.Context, role state.CheckInRole) {
	tile := func(title, val string) {
		ui.Column(c).Grow(1).Basis(0).Padding(8, 10).Radius(12).
			Background(ui.RGBA(255, 255, 255, .05)).Border(1, ui.RGBA(255, 255, 255, .07)).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(10).TextColor(muted).SingleLine()
			mono(c, val, 14).FontWeight(700).TextColor(paper)
		})
	}
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		tile("今日活跃度", fmt.Sprintf("%d / 100", role.DayValue))
		tile("周本剩余", fmt.Sprintf("%d / 3", role.WeekRemain))
	})
}

func staminaWait(d time.Duration) string {
	if d <= 0 {
		return "不到 1 秒"
	}
	sec := int(d.Seconds())
	if sec < 60 {
		return fmt.Sprintf("%d 秒", max(sec, 1))
	}
	return fmt.Sprintf("%d 分 %02d 秒", sec/60, sec%60)
}
