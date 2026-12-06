// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// homeDock is the floating Prismatic Liquid Glass launch console in the
// lower-right corner: a blown-glass jewel launch capsule paired with a crystal
// settings orb, plus an optional preload pill only while preload is relevant.
func (s *Shell) homeDock(c *ui.Context, primary state.Presentation) {
	m := s.Model
	p := state.PresentDownload(m)
	preload := state.PresentPreload(m)
	dock := ui.Column(c.Key("home-dock")).Absolute().Right(dockRight).Bottom(homeBottom).
		AlignItems(ui.End)
	canPeek := m.Overlay == state.NoOverlay && !primary.LocateExisting &&
		(primary.Task || m.Download.Phase != state.DownloadIdle && m.Download.Phase != state.DownloadDone || m.Download.Preload != state.PreloadStateUnavailable)
	if m.HomeAccounts.Open && m.Overlay == state.NoOverlay && c.Shortcut(0, ui.KeyEscape) {
		s.Dispatch(state.Event{Kind: state.HomeAccountsClose})
	}
	_, py, inside := dock.PointerPosition()
	bounds := dock.Bounds()
	onActions := inside && bounds.H > 0 && py >= bounds.H-homeDockHeight
	if !canPeek || m.HomeAccounts.Open || !inside {
		s.transferPeek = false
	} else if onActions {
		s.transferPeek = true
	}
	peeking := canPeek && s.transferPeek
	_, hasStamina := s.homeStaminaAvailable()
	hasAccounts := m.HomeAccounts.Count > 0 && !primary.LocateExisting
	dock.Children(func() {
		if peeking {
			s.homeTransferSummary(c, p)
			ui.Box(c).Height(homeDownloadGap + 2)
		} else if hasAccounts || hasStamina {
			if hasAccounts && m.HomeAccounts.Open {
				s.homeAccountsPopup(c)
				ui.Box(c).Height(homeDownloadGap)
			}
			// Unified Hethereau Telemetry & Account Ribbon directly above Launch Core.
			ui.Row(c.Key("home-command-telemetry")).AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
				if hasStamina {
					s.homeStaminaPill(c)
				}
				if hasAccounts {
					current := m.HomeAccounts.Accounts[0]
					for i := 0; i < int(m.HomeAccounts.Count); i++ {
						if m.HomeAccounts.Accounts[i].ID == m.HomeAccounts.Current {
							current = m.HomeAccounts.Accounts[i]
						}
					}
					s.homeAccountRow(c, current)
				}
			})
			ui.Box(c).Height(homeDownloadGap + 4)
		}
		ui.Row(c.Key("home-dock-actions")).Height(homeDockHeight).AlignItems(ui.Center).
			Gap(homePreloadChipGap).Children(func() {
			if preload.Visible {
				s.homePreloadChip(c, preload)
			}
			ui.Row(c.Key("home-dock-row")).Height(homeDockHeight).AlignItems(ui.Center).
				Gap(homeDockCompanionGap).Children(func() {
				s.homeDockPrimary(c, primary, p)
				s.homeDockIcon(c, "home-dock-game-settings", "游戏设置", "\uE713", func() {
					s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.GameSettings})
				})
			})
		})
	})
}

// homePreloadChip is the only preload surface on the home page. It carries its
// own percentage so a running preload never moves into the launch capsule.
func (s *Shell) homePreloadChip(c *ui.Context, p state.PreloadPresentation) {
	toneText := s.toneText()
	b := ui.ButtonBase(c.Key("home-preload")).Label(p.Label).Tooltip(p.Detail).
		Size(homePreloadChipWidth, homeDockHeight).Padding(0, 14).Gap(6).
		AlignItems(ui.Center).Justify(ui.Center).Radius(homeDockHeight/2).
		TextColor(paper).DimDisabled(true).Disabled(!p.Enabled).
		Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .26), Interactive: s.motion() && p.Enabled, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
		Shadow(0, 12, 30, -2, ui.RGBA(0, 0, 0, .30))
	if b.FocusVisible() {
		b.Border(1, toneText)
	}
	b.Children(func() {
		glyph(c, "\uE896", 14)
		ui.Text(c, p.Label).FontSize(downloadCaptionSize).FontWeight(600).SingleLine().PassThrough()
		if p.ShowBar {
			mono(c, fmt.Sprintf("%d%%", min(max(p.Percent, 0), 100)), 12).FontWeight(600).TextColor(toneText)
		}
	})
	if p.Enabled && p.Action != 0 {
		b.OnClick(func() { s.Dispatch(state.Event{Kind: p.Action}) })
	}
}

func (s *Shell) homeDockIcon(c *ui.Context, key, label, icon string, act func()) ui.Element {
	toneText := s.toneText()
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(homeDockHeight, homeDockHeight).
		AlignItems(ui.Center).Justify(ui.Center).Radius(homeDockHeight/2).TextColor(paper).
		Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .26), Interactive: s.motion(), Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
		Shadow(0, 12, 30, -2, ui.RGBA(0, 0, 0, .32))
	if b.FocusVisible() {
		b.Border(1, toneText)
	}
	if b.Pressed() {
		b.Opacity(.84)
	}
	return b.Children(func() { glyph(c, icon, gameSettingsIconSize) }).OnClick(act)
}

func (s *Shell) homeDockPrimary(c *ui.Context, p state.Presentation, d state.DownloadPresentation) {
	tone := s.tone()
	fg := s.onTone()
	toneText := s.toneText()
	companion := accentCompanion(tone)
	b := ui.ButtonBase(c.Key("home-dock-primary")).Label(p.Primary).Size(homeDockPrimaryWidth, homeDockHeight).
		Padding(0, 12).Gap(10).AlignItems(ui.Center).Justify(ui.Center).DimDisabled(false).Disabled(!p.Enabled).
		Radius(homeDockHeight / 2).Clip()
	if p.Detail != "" {
		b.Tooltip(p.Detail)
	}
	prominent := p.Enabled && !p.Task
	if prominent {
		fill, glow := tone, float32(.52)
		switch {
		case b.Pressed():
			fill, glow = tone.Mix(ink, .14), .22
		case b.Hovered() || b.FocusVisible():
			fill, glow = tone.Mix(pureWhite, .14), 1.0
		}
		if s.motion() {
			fill = b.AnimateColor("dock-fill", fill, ui.Animation{Duration: 140 * time.Millisecond})
			glow = b.AnimateTo("dock-glow", glow, ui.Animation{Duration: 180 * time.Millisecond})
		}
		b.TextColor(fg).Draw(func(pt *ui.Painter, r ui.Rect) {
			paintJewelCapsule(pt, r, r.H/2, fill, companion, glow)
		})
		if glow > .01 {
			b.Shadow(0, 12+4*glow, 26+14*glow, -2, tone.Alpha(.52*glow))
		}
		if b.FocusVisible() {
			b.Border(1.5, fg)
		}
	} else {
		b.Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .32), Clarity: .22, Interactive: s.motion() && p.Enabled, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
			Shadow(0, 12, 32, -2, ui.RGBA(0, 0, 0, .34)).TextColor(paper)
		if b.FocusVisible() {
			b.Border(1, toneText)
		}
	}
	progress := (p.Task || s.Model.Download.Phase == state.DownloadRebuilding || s.Model.Download.Phase == state.DownloadCommitting) && d.ShowProgress
	eta := ""
	if progress {
		fraction := min(max(float64(d.Downloaded)/float64(d.Total), 0), 1)
		pct := fmt.Sprintf("%.0f%%", fraction*100)
		description := p.Status + " · " + pct
		if d.ShowETA {
			eta = formatDuration(d.ETA)
			description += " · 预计剩余 " + eta
		}
		b.Description(description)
		action := ""
		switch p.Primary {
		case "暂停下载":
			action = "暂停"
		case "继续下载":
			action = "继续"
		}
		showAction := action != "" && (b.Hovered() || b.FocusVisible())
		b.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			if fraction <= 0.005 || r.W <= 36 {
				return
			}
			// Luminous progress accent beam tracing the bottom interior lip.
			pad := float32(22)
			avail := r.W - 2*pad
			w := max(avail*float32(fraction), 8)
			pt.FillGradient(ui.Rect{X: r.X + pad, Y: r.Y + r.H - 3.5, W: w, H: 2.5}, ui.LinearGradient{
				Angle: 90,
				Stops: []ui.GradientStop{
					{Color: toneText.Alpha(.45), At: 0},
					{Color: toneText.Mix(pureWhite, .28), At: 1},
				},
			}, 1.25)
		})
		b.Children(func() {
			// Luminous orbital ring meter badge with glowing leading bead.
			ui.Row(c).Size(homeDockBadgeSize, homeDockBadgeSize).AlignItems(ui.Center).Justify(ui.Center).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				paintOrbitalGauge(pt, r, float32(fraction), 2.3, ui.RGBA(255, 255, 255, .15), toneText, true)
			}).Children(func() {
				mono(c, pct, 11).FontWeight(700).TextColor(paper)
			})
			ui.Column(c).Grow(1).MinWidth(0).PassThrough().Children(func() {
				if showAction {
					ui.Text(c, action).FontSize(downloadBodySize).FontWeight(600).SingleLine()
					return
				}
				ui.Text(c, p.Status).FontSize(13).FontWeight(600).SingleLine()
				if eta != "" {
					ui.Row(c).AlignItems(ui.Center).Gap(3).TextColor(muted).PassThrough().Children(func() {
						glyph(c, "\uE895", 10)
						mono(c, eta, 11)
					})
				}
			})
			switch p.Primary {
			case "暂停下载":
				glyph(c, "\uE769", 13)
			case "继续下载":
				glyph(c, "\uE768", 13)
			}
		})
	} else if p.Primary == "游戏运行中" && !s.Model.Download.GameSince.IsZero() {
		elapsed := c.Now().Sub(s.Model.Download.GameSince)
		if elapsed < 0 {
			elapsed = 0
		}
		b.Children(func() {
			// Concentric emerald orbital indicator while the game is live.
			ui.Box(c).Size(18, 18).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Stroke(r, wishPityGreen.Alpha(.45), 9, 1.2)
				pt.Fill(ui.Rect{X: r.X + 5, Y: r.Y + 5, W: 8, H: 8}, wishPityGreen, 4)
			})
			ui.Column(c).PassThrough().Children(func() {
				ui.Text(c, p.Primary).FontSize(13).FontWeight(600).SingleLine()
				mono(c, formatDuration(int64(elapsed.Seconds())), 11).TextColor(muted)
			})
		})
	} else {
		b.Children(func() {
			var icon string
			switch p.Primary {
			case "下载游戏", "更新游戏", "重试下载", "重试更新":
				icon = "\uE896"
			case "启动游戏", "重试启动":
				icon = "\uE768"
			}
			if icon != "" {
				// Signature "异环" orbital medallion framing the primary action glyph.
				medallionBg := ui.RGBA(0, 0, 0, .20)
				ringCol := fg.Alpha(.55)
				if fg == ink {
					medallionBg = ink.Alpha(.14)
					ringCol = ink.Alpha(.55)
				}
				ui.Row(c).Size(30, 30).Radius(15).Background(medallionBg).
					AlignItems(ui.Center).Justify(ui.Center).PassThrough().DrawOver(func(pt *ui.Painter, r ui.Rect) {
					paintAnomalyRingAccent(pt, r, ringCol, fg)
				}).Children(func() {
					glyph(c, icon, 13)
				})
			}
			label := ui.Text(c, p.Primary).FontSize(16).FontWeight(700).LetterSpacing(0.8).SingleLine().PassThrough()
			if fg == pureWhite {
				label.TextShadow(0, 1, 6, ui.RGBA(0, 0, 0, .35))
			}
		})
	}
	b.OnClick(func() { s.Dispatch(state.Event{Kind: state.Primary}) })
}

// homeTransferSummary answers the hover question "what is it doing right now".
// It only displays backend-measured progress, throughput and remaining time,
// and keeps destructive cancellation accessible without dominating the card.
func (s *Shell) homeTransferSummary(c *ui.Context, p state.DownloadPresentation) {
	d := s.Model.Download
	toneText := s.toneText()
	isWarning := p.SpaceShort || p.Error != "" ||
		d.Phase == state.DownloadError || d.Phase == state.DownloadRecoveryRequired || d.Phase == state.DownloadStale ||
		d.Note == "disk-full" || d.Note == "disk-short" || d.Note == "official-running" || d.Note == "game-running" || d.Note == "login-running" || d.Note == "locked"
	dotColor := toneText
	switch {
	case isWarning:
		dotColor = warning
	case d.Phase == state.DownloadSuspended:
		dotColor = muted
	}
	card := ui.Column(c.Key("home-transfer-summary")).Role(ui.RoleGroup).Label("下载详情").
		Width(homeTransferWidth).
		Padding(homeTransferPaddingY, homeDockPopupInset, homeTransferPaddingY, homeDockPopupInset).
		Gap(homeTransferGap).Radius(homeDockPopupRadius).
		Material(liquidGlass{Tint: ui.RGBA(12, 15, 26, .54), Clarity: .26, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
		Shadow(0, 18, 42, -2, ui.RGBA(0, 0, 0, .40))
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Box(c).Size(homeTransferDotSize, homeTransferDotSize).Radius(homeTransferDotSize/2).
				Background(dotColor).Shadow(0, 0, 6, 0, dotColor.Alpha(.65)).PassThrough()
			ui.Text(c, p.StageText).Grow(1).MinWidth(0).FontSize(homeTransferTitleSize).FontWeight(600).
				TextColor(paper).SingleLine()
			if p.CanCancel {
				s.homeTransferCancelButton(c)
			}
		})
		if p.ShowRate || p.ShowETA {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if p.ShowRate {
					mono(c, formatRate(p.Rate), homeTransferSpeedSize).FontWeight(600).TextColor(paper)
				}
				ui.Box(c).Grow(1)
				if p.ShowETA {
					ui.Row(c).AlignItems(ui.Center).Gap(3).TextColor(muted).Children(func() {
						glyph(c, "\uE895", 11)
						mono(c, "剩 "+formatDuration(p.ETA), homeTransferMetaSize)
					})
				}
			})
		}
		if p.ShowProgress {
			fraction := min(max(float64(p.Downloaded)/float64(p.Total), 0), 1)
			barValue := float32(fraction)
			if s.motion() {
				barValue = card.AnimateTo("transfer-progress", barValue, ui.Animation{Duration: 180 * time.Millisecond})
			}
			barFill := toneText
			if d.Phase == state.DownloadSuspended {
				barFill = muted.Alpha(.72)
			}
			ui.Progress(c.Key("home-transfer-progress"), fraction).Label("当前阶段进度").
				FillWidth().Height(homeTransferBarHeight).MinHeight(homeTransferBarHeight).
				Background(ui.Transparent).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Fill(r, ui.RGBA(255, 255, 255, .12), homeTransferBarHeight/2)
				if barValue > 0 {
					w := max(r.W*barValue, r.H)
					pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, ui.LinearGradient{
						Angle: 90,
						Stops: []ui.GradientStop{
							{Color: barFill.Alpha(.85), At: 0},
							{Color: barFill.Mix(pureWhite, .24), At: 1},
						},
					}, homeTransferBarHeight/2)
				}
			})
			bytes := formatSize(p.Downloaded, p.Total)
			if d.Kind == state.DownloadInstall && d.Stage == state.StageNetwork {
				bytes = installSize(p.Downloaded) + " / " + installSize(p.Total)
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				mono(c, bytes, homeTransferMetaSize).TextColor(paper)
				ui.Box(c).Grow(1)
				if (d.Stage == state.StageVerify || d.Stage == state.StageApply || d.Stage == state.StageCommit) && p.FilesTotal > 0 {
					mono(c, fmt.Sprintf("%d / %d 文件", p.FilesDone, p.FilesTotal), homeTransferMetaSize).TextColor(muted)
				}
			})
		}
		if p.NextAction != "" {
			if isWarning {
				ui.Box(c).FillWidth().Padding(5, 8).Radius(7).
					Background(homeTransferNoteFill).Border(1, warning.Alpha(.28)).Children(func() {
					ui.Text(c, p.NextAction).FontSize(homeTransferMetaSize).MaxLines(2).TextColor(warning)
				})
			} else {
				ui.Text(c, p.NextAction).FontSize(homeTransferMetaSize).MaxLines(2).TextColor(muted)
			}
		}
	})
}

func (s *Shell) homeTransferCancelButton(c *ui.Context) {
	b := ui.ButtonBase(c.Key("home-download-cancel")).Label("取消任务").Tooltip("取消当前任务").
		Height(homeTransferCancelHeight).Padding(0, 7).Radius(homeTransferCancelRadius).
		Gap(3).AlignItems(ui.Center).Justify(ui.Center).TextColor(muted)
	fill := homeTransferCancelFill
	switch {
	case b.Pressed():
		fill = homeTransferCancelPress
		b.TextColor(homeTransferCancelText)
	case b.Hovered() || b.FocusVisible():
		fill = homeTransferCancelHover
		b.TextColor(homeTransferCancelText)
	}
	s.controlFill(b, fill)
	if b.FocusVisible() {
		b.Border(1, s.toneText())
	}
	b.Children(func() {
		glyph(c, "\uE8BB", 9)
		ui.Text(c, "取消任务").FontSize(homeTransferMetaSize).SingleLine().PassThrough()
	}).OnClick(s.confirmDownloadCancel)
}
