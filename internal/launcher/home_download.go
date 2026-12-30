// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func (s *Shell) canPeekTransfer(primary state.Presentation) bool {
	m := s.Model
	return m.Overlay == state.NoOverlay && !primary.LocateExisting && !state.PresentDownload(m).ShowTransfer &&
		(primary.Task || m.Download.Phase != state.DownloadIdle && m.Download.Phase != state.DownloadDone || m.Download.Preload != state.PreloadStateUnavailable)
}

func (s *Shell) updateTransferPeek() {
	sig := s.ensureSignals()
	primary := state.Present(s.Model)
	canPeek := s.canPeekTransfer(primary)
	bounds := sig.dockEl.Bounds()
	onActions := sig.dockPtrInside && bounds.H > 0 && sig.dockPtrY >= bounds.H-s.dockHeight()
	if !canPeek || s.Model.HomeAccounts.Open || !sig.dockPtrInside {
		s.transferPeek = false
	} else if onActions {
		s.transferPeek = true
	}
	syncBoolSignal(sig.transferPeek, s.transferPeek)
}

// 保持右下角操作区挂载，避免计时和进度刷新关闭任务详情与体力便签。
func (s *Shell) dockHeight() float32 {
	if s.radioHome() {
		return stationLaunchHeight
	}
	return homeDockHeight
}

func (s *Shell) showAccountMenu() bool {
	m := s.Model
	return !m.Station.Privacy && (m.HomeAccounts.Count > 0 || s.stationTheme()) && !state.Present(m).LocateExisting
}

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
		Style(style.Position(style.Absolute), style.Right(dockRight), style.Bottom(func() style.Length {
			_ = sig.homeDock.Get()
			if s.radioHome() {
				return style.Px(stationDockBottom)
			}
			return style.Px(homeBottom)
		}), style.Align(style.End)).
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
		ui.Dynamic(func() {
			_ = sig.homeDock.Get()
			transfer := state.PresentDownload(s.Model)
			if transfer.ShowTransfer && !s.Model.HomeAccounts.Open {
				s.homeTransferSummary(transfer)
				ui.Box().Style(style.Height(12))
				return
			}
			p := state.PresentPreload(s.Model)
			if s.radioHome() && p.Visible && !s.Model.HomeAccounts.Open {
				ui.Row().Style(homeTransferSurface()...).Style(style.Align(style.Center), style.Gap(14)).Children(func() {
					ui.Box().Style(style.Width(42), style.Height(42), style.Align(style.Center), style.Justify(style.Center), style.Background(s.tone().Mix(bezel, .87)), style.TextColor(s.toneText()), style.Radius(21)).Children(func() { glyph("\uE896", 20) })
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
						title := Localize("预下载")
						v := s.Model.Download.PreloadVersion
						if p.Label == "预下载" {
							title = Localize("预下载已开放")
							v = state.PresentDownload(s.Model).PreloadOfferVersion
						}
						ui.Text(title).Style(style.FontSize(16), style.FontWeight(700), style.SingleLine(true)).Tooltip(title)
						if v != "" {
							mono(v, 14).Style(style.TextColor(s.toneText()))
						}
					})
					s.homePreloadChip(p)
				})
				ui.Box().Style(style.Height(12))
			}
		})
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
			hasPlayTime := s.homePlayTimeAvailable()
			hasAccounts := s.showAccountMenu()
			if hasAccounts || hasStamina || hasPlayTime {
				return 2
			}
			return 0
		}, func(mode uint8) {
			switch mode {
			case 1:
				peekWrap := ui.Column().Key("home-transfer-wrap").Style(s.popupTransitionAttrs()...)
				peekWrap.Children(func() {
					ui.Dynamic(func() {
						_ = sig.homeDock.Get()
						s.homeTransferSummary(state.PresentDownload(s.Model))
						ui.Box().Style(style.Height(homeDownloadGap + 2))
					})
				})
			case 2:
				ui.Show(func() bool {
					_ = sig.homeDock.Get()
					m := s.Model
					return s.showAccountMenu() && m.HomeAccounts.Open
				}, func() {
					accWrap := ui.Column().Key("home-accounts-wrap").Style(s.popupTransitionAttrs()...)
					accWrap.Children(func() {
						ui.Dynamic(func() {
							_ = sig.homeDock.Get()
							s.homeAccountsPopup()
							ui.Box().Style(style.Height(homeDownloadGap))
						})
					})
				})
				// Unified Hethereau Telemetry & Account Ribbon directly above Launch Core.
				ui.Row().Key("home-command-telemetry").Style(style.Align(style.Center), style.Justify(style.End), style.Gap(8)).Children(func() {
					ui.DynamicOn(func() bool {
						_ = sig.homeDock.Get()
						ok := s.homePlayTimeAvailable()
						if !ok && s.playtimeOpen {
							s.playtimeOpen = false
						}
						return ok
					}, func(hasPlayTime bool) {
						if hasPlayTime {
							s.homePlayTimePillMount()
						}
					})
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
						if s.showAccountMenu() {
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
			if game := s.Model.Managed; game.Phase == state.ManagedRunning && game.Error != "" {
				ui.Text(localizedFeedback(game.Error)).Key("close-game-error").Style(style.Width(actionWidth), style.Padding(8, 12), style.Radius(12), style.Background(albumBase), style.TextColor(warning), style.FontSize(13), style.LineHeight(1.5))
				ui.Box().Style(style.Height(homeDownloadGap))
			}
			height := s.dockHeight()
			ui.Row().Key("home-dock-actions").Style(style.Height(height), style.Align(style.Center), style.Gap(homePreloadChipGap)).Children(func() {
				if preload.Visible && !s.radioHome() && !p.ShowTransfer {
					s.homePreloadChip(preload)
				}
				ui.Row().Key("home-dock-row").Style(style.Height(height), style.Align(style.Center), style.Gap(homeDockCompanionGap)).Children(func() {
					s.homeDockPrimary(primary, p)
					s.homeDockIcon("home-dock-game-settings", Localize("游戏设置"), "\uE713", func() {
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

// 空闲时显示预下载入口，传输期间的操作交给进度卡。
func (s *Shell) homePreloadChip(p state.PreloadPresentation) {
	toneText := s.toneText()
	b := ui.ButtonBase().Key("home-preload").Label(Localize(p.Label)).Tooltip(versionDetail(p.Detail, p.DetailVersion)).
		Style(
			style.Width(homePreloadChipWidth), style.Height(homeDockHeight), style.Padding(0, 14), style.Gap(6),
			style.Align(style.Center), style.Justify(style.Center), style.Radius(homeDockHeight/2), style.TextColor(paper),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .30)}),
			style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))),
		).DimDisabled(true).Disabled(!p.Enabled).
		Style(style.Background(albumBase))

	if s.radioHome() {
		b.Style(style.Width(144), style.Height(38), style.Radius(10), style.Background(s.tone().Mix(bezel, .82)), style.TextColor(toneText))
	}
	b.Children(func() {
		if !s.radioHome() {
			glyph("\uE896", 14)
		}
		label := Localize(p.Label)
		if s.radioHome() && p.Label == "预下载" {
			label = Localize("开始预下载")
		}
		ui.Text(label).Style(style.FontSize(downloadCaptionSize), style.FontWeight(600), style.SingleLine(true)).PassThrough(true)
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
		Style(style.Background(albumBase))
	if s.radioHome() {
		b.Style(style.Width(stationLaunchHeight), style.Height(stationLaunchHeight), style.Radius(stationLaunchHeight/2), style.Background(albumBase), style.BorderWidth(1), style.BorderColor(hairline))
	}
	b.Style(style.Hover(style.Background(albumBase.Mix(paper, .09))), s.colorTransition())
	s.buttonGlyph(b, icon, gameSettingsIconSize)
	return b.OnClick(act)
}

var (
	launchTransition      = &ui.Transition{Shadow: true, Animation: ui.Animation{Duration: 180 * time.Millisecond}}
	radioLaunchTransition = &ui.Transition{Shadow: true, Pose: true, Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: pageEaseOut}}
)

func primaryTransition(radio bool) *ui.Transition {
	if radio {
		return radioLaunchTransition
	}
	return launchTransition
}

func (s *Shell) homeDockPrimary(p state.Presentation, d state.DownloadPresentation) {
	c := ui.Current()
	tone := s.tone()
	fg := s.onTone()
	toneText := s.toneText()

	prominent := p.Enabled && !p.Task

	attrs := []style.Attr{
		style.Width(homeDockPrimaryWidth), style.Height(homeDockHeight), style.Padding(0, 12), style.Gap(10),
		style.Align(style.Center), style.Justify(style.Center), style.Radius(homeDockHeight / 2), style.Overflow(style.Clip),
	}
	if s.radioHome() {
		attrs = append(attrs, style.Width(stationLaunchWidth), style.Height(stationLaunchHeight), style.Padding(0, 24, 0, 7), style.Radius(stationLaunchHeight/2))
	}
	if prominent {
		hoverShadow := style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -2, Color: tone.Alpha(.52)})
		attrs = append(attrs,
			style.TextColor(fg),
			style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 33, Spread: -2, Color: tone.Alpha(.15)}),
			style.Hover(hoverShadow),
			style.FocusVisible(style.Of(hoverShadow, style.BorderWidth(1.5), style.BorderColor(fg))),
		)
		if s.motion() {
			transition := primaryTransition(s.radioHome())
			if s.radioHome() {
				attrs = append(attrs, style.Pressed(style.Scale(launchPressScale)))
			}
			attrs = append(attrs, ui.Animate(transition))
		}
	} else {
		attrs = append(attrs,
			style.TextColor(paper),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -2, Color: style.RGBA(0, 0, 0, .34)}),
			style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))),
		)
	}
	hovered := ui.NewSignal(false)
	b := ui.ButtonBase().Key("home-dock-primary").Label(Localize(p.Primary)).Style(attrs...).DimDisabled(false).Disabled(!p.Enabled).
		OnHover(func(in bool) { hovered.Set(in) })
	if p.Detail != "" {
		b.Tooltip(versionDetail(p.Detail, p.DetailVersion))
	}
	if prominent {
		b.Draw(func(pt *ui.Painter, r ui.Rect) {
			fill := tone
			switch {
			case pt.Pressed():
				fill = tone.Mix(ink, .14)
			case pt.Hovered():
				fill = tone.Mix(pureWhite, .14)
			}

			pt.Fill(r, fill, r.H/2)
		})
	} else {
		b.Style(style.Background(albumBase))
	}

	if d.ShowTransfer && (p.Primary == "暂停下载" || p.Primary == "继续下载") {
		icon := "\uE769"
		if p.Primary == "继续下载" {
			icon = "\uE768"
		}
		b.Style(style.Background(tone.Mix(albumBase, .86)), style.TextColor(toneText), style.Justify(style.Center), style.Padding(0, 12),
			style.Hover(style.Background(tone.Mix(albumBase, .76))), s.colorTransition())
		b.Children(func() {
			glyph(icon, 18)
			ui.Text(Localize(p.Primary)).Style(style.FontSize(17), style.FontWeight(600), style.SingleLine(true)).PassThrough(true)
		})
	} else if s.Model.HasGameControl() {
		labelSize, timeSize := closeGameLabelSize, closeGameTimeSize
		if s.radioHome() {
			labelSize, timeSize = stationCloseGameLabelSize, stationCloseGameTimeSize
			b.Style(style.Padding(0, 12))
		}
		stopColor := fg
		if !p.Enabled {
			stopColor = muted
		}
		b.Children(func() {
			ui.Box().Style(style.Width(labelSize*.8), style.Height(labelSize*.8), style.Radius(3), style.Background(stopColor)).PassThrough(true)
			ui.Column().Style(style.Align(style.Center)).PassThrough(true).Children(func() {
				ui.Text(Localize(p.Primary)).Style(style.FontSize(labelSize), style.FontWeight(700), style.SingleLine(true))
				if since := s.Model.Download.GameSince; !since.IsZero() {
					mono(formatDuration(max(0, int64(c.Now().Sub(since).Seconds()))), timeSize)
				}
			})
		})
		// 捕获绘制时的会话，避免旧按钮回调在退出或重新启动后执行其他操作。
		token := s.Model.Managed.Request
		b.OnClick(func() { s.Dispatch(state.Event{Kind: state.ManagedRequestClose, Token: token}) })
		return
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
				ui.Text(Localize(p.Primary)).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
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
			if s.radioHome() && prominent && icon != "" {
				s.launchRecord(hovered, icon, tone, fg)
				size := float32(26)
				title := Localize(p.Primary)
				if len([]rune(title)) > 8 {
					size = 18
				}
				ui.Text(title).Style(style.Grow(1), style.MinWidth(0), style.FontWeight(700), style.FontSize(size), style.SingleLine(true), style.TextAlign(style.Center)).PassThrough(true)
				ui.Row().Style(style.Gap(-6)).PassThrough(true).Children(func() {
					glyph("\uE76C", 15)
					glyph("\uE76C", 15)
				})
				return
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
			ui.Text(Localize(p.Primary)).Style(labelAttrs...).PassThrough(true)
		})
	}
	b.OnClick(func() { s.Dispatch(state.Event{Kind: state.Primary}) })
}

// 入口和进度共用同一块实色底板，强调色留给阶段图标与进度。
func homeTransferSurface() []style.Attr {
	attrs := []style.Attr{
		style.Width(homeTransferWidth), style.Padding(homeTransferPaddingY, homeDockPopupInset),
		style.Radius(homeTransferRadius), style.Background(albumBase),
	}
	if ui.Current().Preferences().HighContrast {
		return append(attrs, style.BorderWidth(1), style.BorderColor(paper))
	}
	return append(attrs, style.Shadow(style.BoxShadow{Y: 10, Blur: 28, Spread: -4, Color: ink.Alpha(.38)}))
}

// 传输期间常驻，规划与错误等其他状态仍按需展开。
func (s *Shell) homeTransferSummary(p state.DownloadPresentation) {
	d := s.Model.Download
	toneText := s.toneText()
	isWarning := p.SpaceShort || p.Error != "" ||
		d.Phase == state.DownloadError || d.Phase == state.DownloadRecoveryRequired || d.Phase == state.DownloadStale ||
		d.Note == "disk-full" || d.Note == "memory-low" || d.Note == "disk-short" || d.Note == "official-running" || d.Note == "game-running" || d.Note == "login-running" || d.Note == "locked"
	stageColor := toneText
	switch {
	case isWarning:
		stageColor = warning
	case d.Phase == state.DownloadSuspended || p.PolicyPaused:
		stageColor = muted
	}
	card := ui.Column().Key("home-transfer-summary").Role(ui.RoleGroup).Label(Localize("下载详情")).
		Style(homeTransferSurface()...).Style(style.Gap(homeTransferGap))

	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Box().Style(style.TextColor(stageColor)).Children(func() { glyph("\uE896", 18) })
			ui.Text(Localize(p.StageText)).Style(style.Grow(1), style.MinWidth(0), style.FontSize(homeTransferTitleSize), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true)).Tooltip(Localize(p.StageText))
			// 进行中的任务由下载状态决定操作，游戏运行时空闲入口会隐藏。
			if p.Preloading && !p.PolicyPaused && (d.Phase == state.DownloadRunning || d.Phase == state.DownloadSuspended) {
				action, enabled := state.DownloadPause, p.CanPause
				label, verb, icon := "暂停预下载", "暂停", "\uE769"
				if d.Phase == state.DownloadSuspended {
					action, enabled = state.DownloadResume, p.CanResume
					label, verb, icon = "继续预下载", "继续", "\uE768"
				}
				s.quietIconButton("home-preload", Localize(verb), icon, !enabled).Label(Localize(label)).Tooltip(Localize(label)).
					Style(style.Height(30), style.Radius(10), style.Padding(0, 10), style.TextColor(toneText), style.Background(toneText.Mix(albumBase, .87))).
					OnClick(func() { s.Dispatch(state.Event{Kind: action}) })
			}
			if p.CanCancel && p.Preloading {
				s.iconButton("home-download-cancel", Localize("取消任务"), "\uE8BB", 30, s.confirmDownloadCancel).Tooltip(Localize("取消当前任务"))
			} else if p.CanCancel {
				s.homeTransferCancelButton()
			}
		})
		if !s.transferHistory.stale && (p.ShowRate || p.ShowETA) {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
				if p.ShowETA {
					ui.Text(Localize("剩余 ")).Style(style.Shrink(0), style.FontSize(homeTransferMetaSize), style.TextColor(muted), style.SingleLine(true))
					mono(formatDuration(p.ETA), homeTransferTimeSize).Style(style.Shrink(0), style.FontWeight(700), style.LetterSpacing(0), style.TextColor(toneText))
					ui.Box().Style(style.Grow(1))
				}
				if p.ShowRate {
					s.transferHistory.chart(toneText)
					mono(formatRate(p.Rate), homeTransferSpeedSize).Style(style.Shrink(0), style.LetterSpacing(0), style.FontWeight(600), style.TextColor(paper))
				}
			})
		}
		if p.ShowProgress {
			fraction := min(max(float64(p.Downloaded)/float64(p.Total), 0), 1)
			barValue := float32(fraction)
			barFill := toneText
			if d.Phase == state.DownloadSuspended || p.PolicyPaused {
				barFill = muted
			}
			ui.ProgressBar(fraction).Key("home-transfer-progress").Label(Localize("当前阶段进度")).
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
			if p.Total < 1<<20 || d.Kind == state.DownloadInstall && d.Stage == state.StageNetwork {
				bytes = installSize(p.Downloaded) + " / " + installSize(p.Total)
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				mono(fmt.Sprintf("%.1f%%", fraction*100), homeTransferSpeedSize).Style(style.FontWeight(600), style.LetterSpacing(0), style.TextColor(barFill))
				mono(bytes, homeTransferMetaSize).Style(style.LetterSpacing(0), style.TextColor(muted))
				ui.Box().Style(style.Grow(1))
				if (d.Stage == state.StageVerify || d.Stage == state.StageApply || d.Stage == state.StageCommit) && p.FilesTotal > 0 {
					mono(fmt.Sprintf(Localize("%d / %d 文件"), p.FilesDone, p.FilesTotal), homeTransferMetaSize).Style(style.TextColor(muted))
				} else if p.Preloading && d.PreloadVersion != "" {
					mono(d.PreloadVersion, homeTransferMetaSize).Style(style.TextColor(muted), style.MinWidth(0)).Tooltip(d.PreloadVersion)
				}
			})
		}
		if d.Stage == state.StageNetwork && d.RebuildFiles > 0 {
			ui.Text(rebuildSummary(d)).Style(style.FontSize(homeTransferMetaSize), style.TextColor(muted), style.SingleLine(true))
		}
		if p.NextAction != "" {
			if isWarning {
				ui.Box().Style(style.Width(style.Fill), style.Padding(5, 8), style.Radius(7), style.Background(homeTransferNoteFill), style.BorderWidth(1), style.BorderColor(warning.Alpha(.28))).Children(func() {
					ui.Text(Localize(p.NextAction)).Style(style.FontSize(homeTransferMetaSize), style.MaxLines(2), style.TextColor(warning))
				})
			} else {
				ui.Text(Localize(p.NextAction)).Style(style.FontSize(homeTransferMetaSize), style.MaxLines(2), style.TextColor(muted))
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
	b := ui.ButtonBase().Key("home-download-cancel").Label(Localize("取消任务")).Tooltip(Localize("取消当前任务")).Style(attrs...)
	b.Children(func() {
		glyph("\uE8BB", 9)
		ui.Text(Localize("取消任务")).Style(style.FontSize(homeTransferMetaSize), style.SingleLine(true)).PassThrough(true)
	}).OnClick(s.confirmDownloadCancel)
}

func (s *Shell) launchRecord(hovered *ui.Signal[bool], icon string, tone, fg style.Color) {
	angle := 0.0
	disc := ui.Box().Style(style.Width(62), style.Height(62), style.Align(style.Center), style.Justify(style.Center), style.TextColor(fg)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+r.W/2, r.Y+r.H/2
		cityCircle(p, x, y, 31, fg)
		for i := range 6 {
			cityRing(p, x, y, 28-float32(i)*2, 1, tone.Alpha(.25))
		}
		stationArc(p, x, y, 26, 2.6, angle+3.34, angle+4.46, tone.Alpha(.65))
		stationArc(p, x, y, 26, 2.6, angle+.2, angle+1.32, tone.Alpha(.65))
		cityCircle(p, x, y, 15, tone)
	})
	disc.Children(func() {
		glyph(icon, 19)
		if s.motion() {
			ui.DynamicOn(hovered.Get, func(over bool) {
				// 两束反光相隔半圈，移出时缩短余下的滑行。
				start := ui.Current().Now()
				from := math.Mod(angle, math.Pi)
				duration := launchTurnDuration
				if !over {
					if from == 0 {
						return
					}
					duration = popupExitDuration
				}
				ui.OnFrame(func(frame ui.Frame) bool {
					t := min(1, float64(frame.Now.Sub(start))/float64(duration))
					angle = math.Pi - (math.Pi-from)*(1-t)*(1-t)*(1-t)
					disc.Repaint()
					return t < 1
				})
			})
		}
	})
}

func rebuildSummary(d state.DownloadState) string {
	return fmt.Sprintf(Localize("已重建 %d/%d · %s"), d.RebuiltFiles, d.RebuildFiles, installSize(d.RebuiltBytes))
}
