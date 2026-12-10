// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func (s *Shell) canPeekTransfer(primary state.Presentation) bool {
	m := s.Model
	return m.Overlay == state.NoOverlay && !primary.LocateExisting &&
		(primary.Task || m.Download.Phase != state.DownloadIdle && m.Download.Phase != state.DownloadDone || m.Download.Preload != state.PreloadStateUnavailable)
}

func (s *Shell) updateTransferPeek() {
	sig := s.ensureSignals()
	primary := state.Present(s.Model)
	canPeek := s.canPeekTransfer(primary)
	bounds := sig.dockEl.Bounds()
	onActions := sig.dockPtrInside && bounds.H > 0 && sig.dockPtrY >= bounds.H-homeDockHeight
	if !canPeek || s.Model.HomeAccounts.Open || !sig.dockPtrInside {
		s.transferPeek = false
	} else if onActions {
		s.transferPeek = true
	}
	syncBoolSignal(sig.transferPeek, s.transferPeek)
}

// homeNormalDockMount mounts the floating Prismatic Liquid Glass launch console
// stably in the lower-right corner so hover peek and stamina popover stay alive
// across 1-second ticks and progress updates.
func (s *Shell) homeNormalDockMount() {
	sig := s.ensureSignals()

	ui.Shortcut(0, ui.KeyEscape, func() {
		if s.Model.HomeAccounts.Open && s.Model.Overlay == state.NoOverlay {
			s.Dispatch(state.Event{Kind: state.HomeAccountsClose})
		}
	})

	ui.Dynamic(func() {
		_ = sig.homeDock.Get()
		p := state.Present(s.Model)
		s.locateShown = s.Model.Page == state.Home && p.LocateExisting
		syncBoolSignal(sig.locateShown, s.locateShown)
		s.managedActionNote(p)
	})

	dock := ui.Column().Key("home-dock").
		Style(style.Position(style.Absolute), style.Right(dockRight), style.Bottom(homeBottom), style.Align(style.End)).
		Ref(&sig.dockEl).
		OnPointerMove(func(_, py float32) {
			sig.dockPtrInside = true
			sig.dockPtrY = py
			s.updateTransferPeek()
		}).
		OnHover(func(in bool) {
			sig.dockPtrInside = in
			if !in {
				s.transferPeek = false
				syncBoolSignal(sig.transferPeek, false)
			}
		})

	dock.Children(func() {
		// Upper slot: 0=none, 1=transfer peek summary, 2=telemetry & account ribbon.
		ui.DynamicOn(func() uint8 {
			_ = sig.homeDock.Get()
			peeking := sig.transferPeek.Get()
			primary := state.Present(s.Model)
			canPeek := s.canPeekTransfer(primary)
			if canPeek && peeking && !s.Model.HomeAccounts.Open {
				return 1
			}
			_, hasStamina := s.homeStaminaAvailable()
			hasAccounts := s.Model.HomeAccounts.Count > 0 && !primary.LocateExisting
			if hasAccounts || hasStamina {
				return 2
			}
			return 0
		}, func(mode uint8) {
			switch mode {
			case 1:
				ui.Dynamic(func() {
					_ = sig.homeDock.Get()
					s.homeTransferSummary(state.PresentDownload(s.Model))
					ui.Box().Style(style.Height(homeDownloadGap + 2))
				})
			case 2:
				ui.Dynamic(func() {
					_ = sig.homeDock.Get()
					m := s.Model
					primary := state.Present(m)
					hasAccounts := m.HomeAccounts.Count > 0 && !primary.LocateExisting
					if hasAccounts && m.HomeAccounts.Open {
						s.homeAccountsPopup()
						ui.Box().Style(style.Height(homeDownloadGap))
					}
				})
				// Unified Hethereau Telemetry & Account Ribbon directly above Launch Core.
				ui.Row().Key("home-command-telemetry").Style(style.Align(style.Center), style.Justify(style.End), style.Gap(8)).Children(func() {
					ui.DynamicOn(func() bool {
						_ = sig.homeDock.Get()
						_, ok := s.homeStaminaAvailable()
						if !ok && s.staminaOpen {
							s.staminaOpen = false
						}
						return ok
					}, func(hasStamina bool) {
						if hasStamina {
							s.homeStaminaPillMount()
						}
					})
					ui.Dynamic(func() {
						_ = sig.homeDock.Get()
						m := s.Model
						primary := state.Present(m)
						if m.HomeAccounts.Count > 0 && !primary.LocateExisting {
							current := m.HomeAccounts.Accounts[0]
							for i := 0; i < int(m.HomeAccounts.Count); i++ {
								if m.HomeAccounts.Accounts[i].ID == m.HomeAccounts.Current {
									current = m.HomeAccounts.Accounts[i]
								}
							}
							s.homeAccountRow(current)
						}
					})
				})
				ui.Box().Style(style.Height(homeDownloadGap + 4))
			}
		})

		ui.Dynamic(func() {
			_ = sig.homeDock.Get()
			primary := state.Present(s.Model)
			p := state.PresentDownload(s.Model)
			preload := state.PresentPreload(s.Model)
			ui.Row().Key("home-dock-actions").Style(style.Height(homeDockHeight), style.Align(style.Center), style.Gap(homePreloadChipGap)).Children(func() {
				if preload.Visible {
					s.homePreloadChip(preload)
				}
				ui.Row().Key("home-dock-row").Style(style.Height(homeDockHeight), style.Align(style.Center), style.Gap(homeDockCompanionGap)).Children(func() {
					s.homeDockPrimary(primary, p)
					s.homeDockIcon("home-dock-game-settings", "游戏设置", "\uE713", func() {
						s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.GameSettings})
					})
				})
			})
		})
	})

	ui.Dynamic(func() {
		_ = sig.homeDock.Get()
		s.footer()
	})
}

// homePreloadChip is the only preload surface on the home page. It carries its
// own percentage so a running preload never moves into the launch capsule.
func (s *Shell) homePreloadChip(p state.PreloadPresentation) {
	toneText := s.toneText()
	b := ui.ButtonBase().Key("home-preload").Label(p.Label).Tooltip(p.Detail).
		Style(
			style.Width(homePreloadChipWidth), style.Height(homeDockHeight), style.Padding(0, 14), style.Gap(6),
			style.Align(style.Center), style.Justify(style.Center), style.Radius(homeDockHeight/2), style.TextColor(paper),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .30)}),
			style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))),
		).DimDisabled(true).Disabled(!p.Enabled).
		Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .26), Interactive: s.motion() && p.Enabled, Accent: toneText, OpaqueFill: style.Hex("#161922")})

	b.Children(func() {
		glyph("\uE896", 14)
		ui.Text(p.Label).Style(style.FontSize(downloadCaptionSize), style.FontWeight(600), style.SingleLine(true)).PassThrough(true)
		if p.ShowBar {
			mono(fmt.Sprintf("%d%%", min(max(p.Percent, 0), 100)), 12).Style(style.FontWeight(600), style.TextColor(toneText))
		}
	})
	if p.Enabled && p.Action != 0 {
		b.OnClick(func() { s.Dispatch(state.Event{Kind: p.Action}) })
	}
}

func (s *Shell) homeDockIcon(key, label, icon string, act func()) ui.Element {
	toneText := s.toneText()
	b := ui.ButtonBase().Key(key).Label(label).Tooltip(label).
		Style(
			style.Width(homeDockHeight), style.Height(homeDockHeight),
			style.Align(style.Center), style.Justify(style.Center), style.Radius(homeDockHeight/2), style.TextColor(paper),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .32)}),
			style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))),
			style.Pressed(style.Opacity(.84)),
		).
		Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .26), Interactive: s.motion(), Accent: toneText, OpaqueFill: style.Hex("#161922")})
	return b.Children(func() { glyph(icon, gameSettingsIconSize) }).OnClick(act)
}

func (s *Shell) homeDockPrimary(p state.Presentation, d state.DownloadPresentation) {
	c := ui.Current()
	tone := s.tone()
	fg := s.onTone()
	toneText := s.toneText()
	companion := accentCompanion(tone)
	prominent := p.Enabled && !p.Task

	attrs := []style.Attr{
		style.Width(homeDockPrimaryWidth), style.Height(homeDockHeight), style.Padding(0, 12), style.Gap(10),
		style.Align(style.Center), style.Justify(style.Center), style.Radius(homeDockHeight / 2), style.Overflow(style.Clip),
	}
	if prominent {
		hoverShadow := style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -2, Color: tone.Alpha(.52)})
		attrs = append(attrs,
			style.TextColor(fg),
			style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 33, Spread: -2, Color: tone.Alpha(.27)}),
			style.Hover(hoverShadow),
			style.FocusVisible(style.Of(hoverShadow, style.BorderWidth(1.5), style.BorderColor(fg))),
		)
		if s.motion() {
			attrs = append(attrs, ui.Animate(&ui.Transition{Shadow: true, Animation: ui.Animation{Duration: 180 * time.Millisecond}}))
		}
	} else {
		attrs = append(attrs,
			style.TextColor(paper),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -2, Color: style.RGBA(0, 0, 0, .34)}),
			style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))),
		)
	}
	hovered := ui.NewSignal(false)
	b := ui.ButtonBase().Key("home-dock-primary").Label(p.Primary).Style(attrs...).DimDisabled(false).Disabled(!p.Enabled).
		OnHover(func(in bool) { hovered.Set(in) })
	if p.Detail != "" {
		b.Tooltip(p.Detail)
	}
	if prominent {
		b.Draw(func(pt *ui.Painter, r ui.Rect) {
			fill, glow := tone, float32(.52)
			switch {
			case pt.Pressed():
				fill, glow = tone.Mix(ink, .14), .22
			case pt.Hovered():
				fill, glow = tone.Mix(pureWhite, .14), 1.0
			}
			paintJewelCapsule(pt, r, r.H/2, fill, companion, glow)
		})
	} else {
		b.Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .32), Clarity: .22, Interactive: s.motion() && p.Enabled, Accent: toneText, OpaqueFill: style.Hex("#161922")})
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
			ui.Row().Style(style.Width(homeDockBadgeSize), style.Height(homeDockBadgeSize), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
				paintOrbitalGauge(pt, r, float32(fraction), 2.3, style.RGBA(255, 255, 255, .15), toneText, true)
			}).Children(func() {
				mono(pct, 11).Style(style.FontWeight(700), style.TextColor(paper))
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).PassThrough(true).Children(func() {
				ui.DynamicOn(func() bool {
					return action != "" && (hovered.Get() || b.FocusVisible())
				}, func(showAction bool) {
					if showAction {
						ui.Text(action).Style(style.FontSize(downloadBodySize), style.FontWeight(600), style.SingleLine(true))
						return
					}
					ui.Text(p.Status).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
					if eta != "" {
						ui.Row().Style(style.Align(style.Center), style.Gap(3), style.TextColor(muted)).PassThrough(true).Children(func() {
							glyph("\uE895", 10)
							mono(eta, 11)
						})
					}
				})
			})
			switch p.Primary {
			case "暂停下载":
				glyph("\uE769", 13)
			case "继续下载":
				glyph("\uE768", 13)
			}
		})
	} else if p.Primary == "游戏运行中" && !s.Model.Download.GameSince.IsZero() {
		elapsed := c.Now().Sub(s.Model.Download.GameSince)
		if elapsed < 0 {
			elapsed = 0
		}
		b.Children(func() {
			// Concentric emerald orbital indicator while the game is live.
			ui.Box().Style(style.Width(18), style.Height(18)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Border(r, wishPityGreen.Alpha(.45), 1.2, 9)
				pt.Fill(ui.Rect{X: r.X + 5, Y: r.Y + 5, W: 8, H: 8}, wishPityGreen, 4)
			})
			ui.Column().PassThrough(true).Children(func() {
				ui.Text(p.Primary).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
				mono(formatDuration(int64(elapsed.Seconds())), 11).Style(style.TextColor(muted))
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
				medallionBg := style.RGBA(0, 0, 0, .20)
				ringCol := fg.Alpha(.55)
				if fg == ink {
					medallionBg = ink.Alpha(.14)
					ringCol = ink.Alpha(.55)
				}
				ui.Row().Style(style.Width(30), style.Height(30), style.Radius(15), style.Background(medallionBg), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).DrawOver(func(pt *ui.Painter, r ui.Rect) {
					paintAnomalyRingAccent(pt, r, ringCol, fg)
				}).Children(func() {
					glyph(icon, 13)
				})
			}
			labelAttrs := []style.Attr{style.FontSize(16), style.FontWeight(700), style.LetterSpacing(0.8), style.SingleLine(true)}
			if fg == pureWhite {
				labelAttrs = append(labelAttrs, ui.TextShadow(0, 1, 6, style.RGBA(0, 0, 0, .35)))
			}
			ui.Text(p.Primary).Style(labelAttrs...).PassThrough(true)
		})
	}
	b.OnClick(func() { s.Dispatch(state.Event{Kind: state.Primary}) })
}

// homeTransferSummary answers the hover question "what is it doing right now".
// It only displays backend-measured progress, throughput and remaining time,
// and keeps destructive cancellation accessible without dominating the card.
func (s *Shell) homeTransferSummary(p state.DownloadPresentation) {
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
	card := ui.Column().Key("home-transfer-summary").Role(ui.RoleGroup).Label("下载详情").
		Style(style.Width(homeTransferWidth), style.Padding(homeTransferPaddingY, homeDockPopupInset, homeTransferPaddingY, homeDockPopupInset), style.Gap(homeTransferGap), style.Radius(homeDockPopupRadius), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 42, Spread: -2, Color: style.RGBA(0, 0, 0, .40)})).Material(liquidGlass{Tint: style.RGBA(12, 15, 26, .54), Clarity: .26, Accent: toneText, OpaqueFill: style.Hex("#161922")})

	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(7)).Children(func() {
			ui.Box().Style(style.Width(homeTransferDotSize), style.Height(homeTransferDotSize), style.Radius(homeTransferDotSize/2), style.Background(dotColor), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 6, Spread: 0, Color: dotColor.Alpha(.65)})).PassThrough(true)
			ui.Text(p.StageText).Style(style.Grow(1), style.MinWidth(0), style.FontSize(homeTransferTitleSize), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true))
			if p.CanCancel {
				s.homeTransferCancelButton()
			}
		})
		if p.ShowRate || p.ShowETA {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
				if p.ShowRate {
					mono(formatRate(p.Rate), homeTransferSpeedSize).Style(style.FontWeight(600), style.TextColor(paper))
				}
				ui.Box().Style(style.Grow(1))
				if p.ShowETA {
					ui.Row().Style(style.Align(style.Center), style.Gap(3), style.TextColor(muted)).Children(func() {
						glyph("\uE895", 11)
						mono("剩 "+formatDuration(p.ETA), homeTransferMetaSize)
					})
				}
			})
		}
		if p.ShowProgress {
			fraction := min(max(float64(p.Downloaded)/float64(p.Total), 0), 1)
			barValue := float32(fraction)
			barFill := toneText
			if d.Phase == state.DownloadSuspended {
				barFill = muted.Alpha(.72)
			}
			ui.ProgressBar(fraction).Key("home-transfer-progress").Label("当前阶段进度").
				Style(style.Width(style.Fill), style.Height(homeTransferBarHeight), style.MinHeight(homeTransferBarHeight), style.Background(style.Transparent)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Fill(r, style.RGBA(255, 255, 255, .12), homeTransferBarHeight/2)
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
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				mono(bytes, homeTransferMetaSize).Style(style.TextColor(paper))
				ui.Box().Style(style.Grow(1))
				if (d.Stage == state.StageVerify || d.Stage == state.StageApply || d.Stage == state.StageCommit) && p.FilesTotal > 0 {
					mono(fmt.Sprintf("%d / %d 文件", p.FilesDone, p.FilesTotal), homeTransferMetaSize).Style(style.TextColor(muted))
				}
			})
		}
		if p.NextAction != "" {
			if isWarning {
				ui.Box().Style(style.Width(style.Fill), style.Padding(5, 8), style.Radius(7), style.Background(homeTransferNoteFill), style.BorderWidth(1), style.BorderColor(warning.Alpha(.28))).Children(func() {
					ui.Text(p.NextAction).Style(style.FontSize(homeTransferMetaSize), style.MaxLines(2), style.TextColor(warning))
				})
			} else {
				ui.Text(p.NextAction).Style(style.FontSize(homeTransferMetaSize), style.MaxLines(2), style.TextColor(muted))
			}
		}
	})
}

func (s *Shell) homeTransferCancelButton() {
	hoverAttr := style.Of(style.Background(homeTransferCancelHover), style.TextColor(homeTransferCancelText))
	pressAttr := style.Of(style.Background(homeTransferCancelPress), style.TextColor(homeTransferCancelText))
	attrs := []style.Attr{
		style.Height(homeTransferCancelHeight), style.Padding(0, 7), style.Radius(homeTransferCancelRadius), style.Gap(3),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(homeTransferCancelFill), style.TextColor(muted),
		style.Hover(hoverAttr),
		style.FocusVisible(style.Of(hoverAttr, style.BorderWidth(1), style.BorderColor(s.toneText()))),
		style.Pressed(pressAttr),
	}
	if tr := s.colorTransition(); tr != (style.Attr{}) {
		attrs = append(attrs, tr)
	}
	b := ui.ButtonBase().Key("home-download-cancel").Label("取消任务").Tooltip("取消当前任务").Style(attrs...)
	b.Children(func() {
		glyph("\uE8BB", 9)
		ui.Text("取消任务").Style(style.FontSize(homeTransferMetaSize), style.SingleLine(true)).PassThrough(true)
	}).OnClick(s.confirmDownloadCancel)
}
