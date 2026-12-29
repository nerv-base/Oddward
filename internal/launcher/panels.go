// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

var settingsTabTransition = &ui.Transition{
	Match:     settingsTabBarMatch{},
	Position:  true,
	Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.1}},
}

func (s *Shell) overlayMount() {
	sig := s.ensureSignals()
	s.wishLinkOverlayMount()
	ui.DynamicOn(func() state.Overlay {
		return sig.overlay.Get()
	}, func(ov state.Overlay) {
		if ov == state.NoOverlay {
			return
		}
		if ov == state.OverlayInstallPath {
			ui.Dynamic(func() {
				_ = sig.overlayContent.Get()
				s.installPathDialog()
			})
			return
		}
		if ov == state.UpdateDetails {
			s.updateDialogMount()
			return
		}
		if ov == state.OverlayPlayTime {
			s.playTimeDialogMount()
			return
		}
		s.overlaySheet(ov)
	})
}

func (s *Shell) overlaySheet(ov state.Overlay) {
	c := ui.Current()
	sig := s.ensureSignals()
	var title string
	width := sheetWidth
	align, leftInset := style.End, float32(sheetInset)
	enterPose, exitPose := style.X(sheetEnterDistance), style.X(sheetExitDistance)
	gameSettings := s.Model.GameSettingsVisible()
	cancelDownload := ov == state.ConfirmDownloadCancel
	centered := gameSettings || ov == state.LocateGame || cancelDownload
	switch ov {
	case state.Scenarios:
		align, leftInset = style.Start, railWidth+sheetInset
		enterPose, exitPose = style.X(-sheetEnterDistance), style.X(-sheetExitDistance)
	}
	switch ov {
	case state.NotificationCenter:
		title = Localize("通知中心")
	case state.Scenarios:
		title = Localize("状态预览")
	case state.ConfirmQuit:
		title = Localize("退出启动器？")
	case state.ConfirmDownloadCancel:
		title = Localize("取消当前任务？")
	case state.NewsDetails:
		title = Localize("官方公告")
	case state.GameSettings, state.LocateGame:
		if gameSettings {
			title = Localize("游戏设置")
		} else {
			title = Localize("定位游戏")
		}
	case state.LaunchNotice:
		title = Localize("首次启动确认")
	}
	shade := style.RGBA(5, 7, 14, .46)
	if centered {
		align, leftInset = style.Center, sheetInset

		shade = style.RGBA(5, 7, 14, .42)
	}
	ui.Overlay(func() {
		ui.Box().Key("modal-backdrop").Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Background(shade),
			style.Dynamic(func() style.Attr {
				prefs := c.Preferences()
				return style.Of(s.overlayBackdropMotionAttrs(prefs.HighContrast || prefs.ReduceTransparency)...)
			}),
		)

		wrapAttrs := []style.Attr{
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(align), style.Padding(sheetInset, sheetInset, sheetInset, leftInset),
		}
		if ov == state.NotificationCenter {
			wrapAttrs = append(wrapAttrs, style.Padding(noticeTop, noticeInset, noticeInset, noticeInset))
		}
		if centered {
			wrapAttrs = append(wrapAttrs, style.Align(style.Center))
			wrapAttrs = append(wrapAttrs, s.dialogMotionAttrs()...)
		} else {
			wrapAttrs = append(wrapAttrs, s.overlayPanelMotionAttrs(enterPose, exitPose)...)
		}
		wrap := ui.Row().Key("modal-panel-wrap").Style(wrapAttrs...).PassThrough(true).Modal()
		wrap.OverlayShortcut(0, ui.KeyEscape, func() {
			s.Dispatch(state.Event{Kind: state.Dismiss})
		})
		if ov == state.Scenarios {
			wrap.OverlayShortcut(0, ui.KeyF8, func() {
				if c.ShortcutRepeated() {
					return
				}
				s.Dispatch(state.Event{Kind: state.Dismiss})
			})
		}
		wrap.Children(func() {
			panelAttrs := []style.Attr{
				style.Padding(22, 24, 18, 24), style.Gap(sheetGap), style.Radius(sheetRadius), style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -2, Color: style.RGBA(0, 0, 0, .54)}),
			}
			switch {
			case ov == state.NotificationCenter:
				edge := hairline
				if c.Preferences().HighContrast {
					edge = paper
				}
				panelAttrs = append(panelAttrs, style.Width(noticeWidth), style.Height(style.Fill), style.Padding(0, noticePadding), style.Gap(0), style.BorderWidth(1), style.BorderColor(edge), style.Radius(20))
			case gameSettings && s.stationTheme():
				panelAttrs = append(panelAttrs,
					style.Width(func() style.Length { return style.Px(min(stationGameWidth, c.Size().Get().Width-96)) }),
					style.Height(func() style.Length { return style.Px(min(stationGameHeight, c.Size().Get().Height-72)) }),
				)
			case gameSettings:
				panelAttrs = append(panelAttrs,
					style.Width(func() style.Length { return style.Px(c.Size().Get().Width * gameSettingsWidthRatio) }),
					style.Height(func() style.Length { return style.Px(c.Size().Get().Height * gameSettingsHeightRatio) }),
				)
			case centered:
				panelAttrs = append(panelAttrs,
					style.Width(func() style.Length { return style.Px(min(locateGameDialogWidth, c.Size().Get().Width-2*sheetInset)) }),
					style.Height(func() style.Length { return style.Px(min(locateGameDialogHeight, c.Size().Get().Height-2*sheetInset)) }),
				)
			default:
				panelAttrs = append(panelAttrs, style.Width(width), style.Height(style.Fill))
			}
			panel := ui.Column().Key("panel").Style(panelAttrs...).Role(ui.RoleDialog).Label(title).
				Style(style.Background(albumBase)).
				OnPressOutside(func() {
					if !s.Model.Library.DialogOpen() {
						s.Dispatch(state.Event{Kind: state.Dismiss})
					}
				})

			panel.Children(func() {
				if ov == state.NotificationCenter {
					s.notificationDrawer()
					return
				}
				if gameSettings && s.stationTheme() {
					canvas("game-base").PassThrough(true).Style(stationSurface(s.tone()))
				}
				if !s.stationTheme() {
					ui.Box().Style(style.Position(style.Absolute), style.Left(-140), style.Top(-160), style.Width(360), style.Height(320), ui.GradientFill(ui.RadialGradient{Radius: 180, Stops: []ui.GradientStop{
						{Color: s.tone().Alpha(.14), At: 0}, {Color: style.Transparent, At: 1},
					}})).PassThrough(true)

				}
				heading := ui.Row().Style(style.Width(style.Fill), style.Height(44), style.Align(style.Center), style.Gap(12))
				heading.Children(func() {
					if gameSettings && s.stationTheme() {
						stationTitle(Localize("游戏管理"), s.toneText())
						ui.Box().Style(style.Grow(1))
					} else {
						ui.Text(title).Style(style.Grow(1), style.FontSize(22), style.FontWeight(700))
					}
					if gameSettings && s.stationTheme() {
						ui.Dynamic(func() {
							_ = sig.overlayContent.Get()
							if ov != state.GameSettings || s.Model.VoicePack.DetailsOpen {
								return
							}
							s.quietIconButton("game-network", Localize("下载与网络"), "\uE896", false).Style(style.Height(38), style.Padding(0, 24)).OnClick(func() {
								s.Dispatch(state.Event{Kind: state.Dismiss})
								s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
								s.selectSettingsSection(state.SettingsNetwork)
							})
						})
						s.iconButton("dismiss", Localize("关闭面板"), "\uE8BB", 34, func() { s.Dispatch(state.Event{Kind: state.Dismiss, Overlay: ov}) })
						return
					}
					s.iconButton("dismiss", Localize("关闭面板"), "\uE8BB", 32, func() { s.Dispatch(state.Event{Kind: state.Dismiss, Overlay: ov}) })
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .10)))
				switch ov {
				case state.LocateGame:
					if gameSettings {
						s.gameSettingsPanelMount()
					} else {
						s.managedLocationPanelMount()
					}
				case state.GameSettings:
					s.gameSettingsPanelMount()
				default:
					ui.Dynamic(func() {
						_ = sig.overlayContent.Get()
						switch s.Model.Overlay {
						case state.Scenarios:
							s.scenarioPanel()
							ui.Box().Style(style.Grow(1))
						case state.ConfirmQuit:
							s.quitPanel()
							ui.Box().Style(style.Grow(1))
						case state.ConfirmDownloadCancel:
							s.downloadCancelPanel()
						case state.NewsDetails:
							s.newsDetailsPanel()
						case state.LaunchNotice:
							s.managedNoticePanel()
							ui.Box().Style(style.Grow(1))
						}
					})
				}
				if gameSettings && s.stationTheme() {
					return
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					mono("ESC", 10).Style(style.Padding(2, 7), style.Radius(6), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10)), style.TextColor(muted))
					ui.Text(Localize("关闭当前面板")).Style(style.FontSize(12), style.TextColor(muted))
				})
			})
		})
	})
}

// settingRow renders one labelled toggle inside a grouped settings sheet,
// preserving native LabelledBy caption activation and keyboard semantics.
func (s *Shell) settingRow(key, icon, label, description string, on, disabled bool, event state.EventKind) {
	var caption ui.Element
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14)).Children(func() {
		if icon != "" && !s.stationTheme() {
			ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.TextColor(muted.Alpha(.88))).PassThrough(true).Children(func() {
				glyph(icon, 15)
			})
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			caption = ui.Text(label).Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(paper))
			if s.stationTheme() {
				caption.Style(style.FontSize(16), style.FontWeight(650))
			}
			desc := ui.Text(description).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
			if s.stationTheme() {
				desc.Style(style.FontSize(13))
			}
		})
		s.preferenceSwitch(key, caption, on, disabled, event)
	})
}

// settingsSectionHeader renders an editorial section title directly on the
// atmospheric canvas above a settings pane.
func settingsSectionHeader(title, subtitle string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(4), style.Padding(0, 2, 2, 2)).Children(func() {
		ui.Text(title).Style(style.FontSize(23), style.FontWeight(700), style.TextColor(paper))
		ui.Text(subtitle).Style(style.FontSize(12.5), style.TextColor(muted), style.LineHeight(1.45))
	})
}

// 电台设置用分隔线分组，经典设置用实色卡片分组。
func (s *Shell) settingsGroupCard(key string, fn func()) {
	if s.stationTheme() {
		ui.Column().Key(key).Style(style.Width(style.Fill), style.Padding(12, 6), style.Gap(stationSettingGap)).Children(func() {
			if key != "general-card" {
				hairlineRule()
			}
			fn()
		})
		return
	}
	sectionCard(key).Style(style.Padding(20, 24), style.Gap(16)).Children(fn)
}

func (s *Shell) launcherSettingsPageMount() {
	sig := s.ensureSignals()
	surface := canvas("launcher-settings")
	surface.Role(ui.RoleGroup).Label(Localize("启动器设置内容")).Children(func() {
		s.settingsWorkspace(sig)
	})
}

func (s *Shell) settingsWorkspace(sig *shellSignals) {
	ui.Dynamic(func() {
		_ = sig.settings.Get()
		ui.Row().Style(style.Position(style.Absolute), style.Left(stationLeft), style.Right(150), style.Top(stationHeadingTop), style.Height(stationHeadingHeight), style.Gap(14), style.Align(style.Center)).Children(func() {
			stationTitle(Localize("启动器设置"), s.toneText())

		})
	})
	ui.Box().Style(style.Position(style.Absolute), style.Left(stationLeft), style.Right(stationInset), style.Top(stationHeaderRule), style.Height(1), style.Background(hairline))
	ui.Row().Key("launcher-settings-center").Style(style.Position(style.Absolute), style.Top(launcherSettingsTop), style.Bottom(launcherSettingsInset), style.Left(stationLeft), style.Right(launcherSettingsInset), style.Justify(style.Center), style.Align(style.Stretch)).Children(func() {
		ui.Row().Key("launcher-settings-layout").Style(style.Grow(1), style.MaxWidth(1340), style.Height(style.Fill), style.Align(style.Stretch), style.Gap(launcherSettingsColumnGap)).Children(func() {
			ui.Dynamic(func() {
				_ = sig.settings.Get()
				s.launcherSettingsNav()
			})
			// Whisper vertical optical seam separating the open rail from the workspace.
			ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Margin(14, 0), ui.GradientFill(ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: style.Transparent, At: 0},
					{Color: pureWhite.Alpha(.10), At: .16},
					{Color: pureWhite.Alpha(.08), At: .84},
					{Color: style.Transparent, At: 1},
				},
			})).PassThrough(true)
			ui.ScrollView().Key("settings-content").Style(style.Grow(1), style.MinWidth(0), style.MaxWidth(launcherSettingsBodyWidth+310), style.Height(style.Fill)).Scrollbars(true).Children(func() {
				ui.Column().Key("settings-section").Style(style.Width(style.Fill), style.Padding(14, 6, 20, 0), style.Gap(launcherSettingsGap)).Children(func() {
					ui.DynamicOn(func() state.LauncherSettingsSection {
						_ = sig.settings.Get()
						return s.Model.SettingsSection
					}, func(section state.LauncherSettingsSection) {
						dir := ui.Untrack(sig.settingsSecDir.Get)
						secAttrs := []style.Attr{style.Width(style.Fill), style.Gap(launcherSettingsGap)}
						secAttrs = append(secAttrs, s.sectionTransitionAttrs(dir)...)
						ui.Column().Key("settings-section-pane").Style(secAttrs...).Children(func() {
							ui.Dynamic(func() {
								_ = sig.settings.Get()
								if s.Model.Station.SaveFailed {
									ui.Text(Localize("偏好保存失败，请检查数据目录后重试。")).Style(style.TextColor(warning))
								}
							})
							if section == state.SettingsNetwork {
								s.downloadSectionMount()

								return
							}
							ui.Dynamic(func() {
								_ = sig.settings.Get()
								switch section {
								case state.SettingsAppearance:
									s.appearanceSection()
								case state.SettingsFiles:
									s.filesSection()
								case state.SettingsNotifications:
									s.notificationSection()
								case state.SettingsAbout:
									s.aboutPanel()
								default:
									s.generalSection()
								}
							})
						})
					})
				})
			})
		})
	})
}

func (s *Shell) launcherSettingsNav() {
	section := s.Model.SettingsSection
	toneText := s.toneText()
	tabHeight, tabGap, iconSize, labelSize := launcherSettingsTabHeight, float32(3), float32(15.5), float32(14)
	station := s.stationTheme()
	if station {
		tabHeight, tabGap, iconSize, labelSize = stationTabHeight, 10, 21, 16
		if ui.Current().Size().Get().Height < 700 {
			tabHeight, tabGap = 46, 6
		}
	}
	ui.Column().Key("settings-nav").Style(style.Width(launcherSettingsNavWidth), style.Height(style.Fill), style.NoShrink(true), style.Padding(6, 0, 10, 0), style.Gap(20)).Children(func() {
		// 分区导航直接放在页面背景上。
		ui.Column().Key("settings-tabs").Style(style.Width(style.Fill), style.Gap(tabGap)).Role(ui.RoleTabList).Label(Localize("设置分类")).Orientation(ui.Vertical).FocusGroup(ui.Vertical).Children(func() {
			for _, tab := range []struct {
				label, icon string
				section     state.LauncherSettingsSection
			}{
				{Localize("常规"), "\uE713", state.SettingsGeneral},
				{Localize("外观"), "\uE790", state.SettingsAppearance},
				{Localize("下载与网络"), "\uE774", state.SettingsNetwork},
				{Localize("文件"), "\uE8B7", state.SettingsFiles},
				{Localize("通知"), "\uEA8F", state.SettingsNotifications},
				{Localize("关于"), "\uE946", state.SettingsAbout},
			} {
				item := tab.section
				selected := section == item
				attrs := []style.Attr{
					style.Width(style.Fill), style.Height(tabHeight), style.Padding(0, 14), style.Gap(11),
					style.Radius(12), style.Justify(style.Start), style.Align(style.Center),
				}
				if selected && station {
					attrs = append(attrs, style.TextColor(toneText))
				} else if selected {
					attrs = append(attrs,
						ui.GradientFill(ui.LinearGradient{
							Angle: 90,
							Stops: []ui.GradientStop{
								{Color: pureWhite.Alpha(.11), At: 0},
								{Color: pureWhite.Alpha(.04), At: .76},
								{Color: style.Transparent, At: 1},
							},
						}),
						style.TextColor(paper),
					)
				} else {
					hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .06)), style.TextColor(paper))
					attrs = append(attrs,
						style.Background(style.Transparent), style.TextColor(muted),
						style.Hover(hoverAttr), style.FocusVisible(hoverAttr),
					)
					if tr := s.colorTransition(); tr != (style.Attr{}) {
						attrs = append(attrs, tr)
					}
				}
				b := ui.ButtonBase().Key(tab.label).Label(tab.label).Role(ui.RoleTab).Checked(selected).Style(attrs...)
				b.Children(func() {
					if selected && station {
						canvas("section-selection").PassThrough(true).Style(style.Radius(12), style.Background(s.tone().Mix(bezel, .86)), s.indicatorMotion(sectionIndicator))
					}
					if selected && !station {
						barAttrs := []style.Attr{
							style.Position(style.Absolute), style.Left(2), style.Top((launcherSettingsTabHeight - 16) / 2), style.Width(3), style.Height(16), style.Radius(1.5),
							style.Background(toneText),
						}
						if s.motion() {
							barAttrs = append(barAttrs, ui.Animate(settingsTabTransition))
						}
						ui.Box().Key("settings-tab-indicator").Style(barAttrs...).PassThrough(true)
					}
					if tab.icon != "" {
						iconColor := muted
						if selected {
							iconColor = toneText
						}
						ui.Box().Style(style.TextColor(iconColor)).Children(func() { glyph(tab.icon, iconSize) })
					}
					weight := 500
					if selected {
						weight = 600
					}
					size := labelSize
					if len([]rune(tab.label)) >= 16 {
						size = 13
					}
					ui.Text(tab.label).Style(style.FontSize(size), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.FontWeight(style.Weight(weight))).Tooltip(tab.label)
					if selected && station && len([]rune(tab.label)) <= 16 {
						glyph("\uE76C", 16)
					}
				}).OnClick(func() { s.selectSettingsSection(item) })
			}
		})
		ui.Box().Style(style.Grow(1))
		// Quiet grounding signature anchoring the bottom of the open rail.
		ver := Localize("开发版本")
		if s.Model.Update.Current != "" {
			ver = "v" + s.Model.Update.Current
		}
		ui.Row().Style(style.Padding(0, 8), style.Align(style.Center), style.Gap(8)).PassThrough(true).Children(func() {
			ui.Icon(brandSymbol()).Style(style.Width(14), style.Height(14), style.TextColor(muted.Alpha(.72))).PassThrough(true)
			mono("ODDWARD", 10.5).Style(style.FontWeight(600), style.LetterSpacing(1.4), style.TextColor(muted.Alpha(.75)))
			ui.Text("·").Style(style.FontSize(11), style.TextColor(muted.Alpha(.50)))
			mono(ver, 10.5).Style(style.TextColor(muted.Alpha(.65)))
		})
	})
}

func (s *Shell) gameSettingsPanelMount() {
	sig := s.ensureSignals()
	first := true
	ui.Column().Key("game-settings-body").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Role(ui.RoleGroup).Label(Localize("游戏设置内容")).Children(func() {
		ui.DynamicOn(func() uint8 {
			_ = sig.overlayContent.Get()
			if sig.overlay.Get() == state.LocateGame {
				return 1
			}
			if s.Model.VoicePack.DetailsOpen {
				return 2
			}
			return 0
		}, func(page uint8) {
			// 初次打开由外层弹窗负责入场，后续只切换内容区。
			content := ui.Column().Key(fmt.Sprintf("management-%d", page)).Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Gap(sheetGap))
			if !first {
				s.subpageArrival(content, page != 0)
			}
			first = false
			content.Children(func() { s.gameSettingsContent(page, sig) })
		})
	})
}

func (s *Shell) gameSettingsContent(page uint8, sig *shellSignals) {
	if page == 1 {
		s.managedLocationPanelMount()
		return
	}
	if page == 2 {
		s.quietIconButton("voicepack-back", Localize("返回"), "\uE72B", false).Style(style.AlignSelf(style.Start)).OnClick(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
		ui.ScrollView().Key("voice-settings").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Scrollbars(true).Children(func() {
			ui.Dynamic(func() { _ = sig.overlayContent.Get(); s.voicePackCard() })
		})
		return
	}
	ui.ScrollView().Key("game-settings-content").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Scrollbars(true).Children(func() {
		ui.Dynamic(func() {
			_ = sig.overlayContent.Get()
			ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, 4, 0), style.Gap(14)).Children(func() {
				if s.stationTheme() {
					ui.Box().Style(style.Height(1))
				}
				s.gameBasicInformation()
				if s.stationTheme() {
					s.voicePackCard()
					hairlineRule()
					s.libraryPanel()
				} else {
					s.libraryPanel()
					s.voicePackCard()
				}
			})
		})
	})
}

func (s *Shell) scenarioPanel() {
	toneText := s.toneText()
	ui.Column().Key("scenario-content").Style(style.Gap(10)).Children(func() {
		ui.Text(Localize("全部 MOCK · 内存演示，不联网、不修改游戏文件。")).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
		ui.Row().Style(style.Width(style.Fill), style.Height(30), style.Align(style.Center)).Children(func() {
			caption := ui.Text(Localize("冻结演示时钟")).Style(style.FontSize(14), style.Grow(1))
			s.preferenceSwitch("demo-clock", caption, s.Model.DemoPaused, false, state.ToggleDemoClock)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			s.quietButton("step-demo", Localize("单步完成"), !state.Active(s.Model.Flow)).Style(style.Height(32), style.Grow(1)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.StepDemo})
			})
			s.quietButton("fail-demo", Localize("模拟失败"), !state.Active(s.Model.Flow)).Style(style.Height(32), style.Grow(1)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.FailDemo})
			})
		})
		items := []struct {
			label string
			flow  state.Flow
		}{
			{Localize("准备就绪"), state.Ready}, {Localize("尚未安装"), state.NotInstalled}, {Localize("有可用更新"), state.UpdateAvailable},
			{Localize("正在下载"), state.Downloading}, {Localize("下载已暂停"), state.Paused}, {Localize("正在校验"), state.Verifying},
			{Localize("正在启动"), state.Launching}, {Localize("游戏运行中"), state.Running}, {Localize("连接失败"), state.Failed}, {Localize("重新检查"), state.Checking},
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
			for i := 0; i < len(items); i += 2 {
				ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					for _, item := range items[i : i+2] {
						row := item
						b := s.quietButton("scenario-"+row.label, row.label, false).Style(style.Grow(1), style.Basis(0), style.Height(32), style.Padding(0, 10))
						if row.flow == s.Model.Flow {
							b.Style(style.Background(s.tone().Alpha(.18)), style.BorderWidth(1), style.BorderColor(toneText.Alpha(.8)))
						}
						b.OnClick(func() { s.Dispatch(state.Event{Kind: state.SelectScenario, Flow: row.flow}) })
					}
				})
			}
		})
		ui.Text(Localize("媒体状态预览 · MOCK")).Style(style.FontSize(12), style.TextColor(muted))
		ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			for _, item := range []struct {
				label string
				state state.Media
			}{{Localize("媒体加载"), state.MediaLoading}, {Localize("媒体播放"), state.MediaPlaying}, {Localize("媒体暂停"), state.MediaPaused}, {Localize("媒体不可用"), state.MediaUnavailable}} {
				row := item
				b := s.quietButton("media-preview-"+row.label, row.label, false).Style(style.Grow(1), style.Basis(0), style.Height(30), style.Padding(0, 4))
				if s.Model.MediaPreview && s.Model.Media == row.state {
					b.Style(style.BorderWidth(1), style.BorderColor(toneText))
				}
				b.OnClick(func() { s.Dispatch(state.Event{Kind: state.SelectMediaState, Media: row.state}) })
			}
		})
		s.quietButton("reset-media-preview", Localize("退出媒体预览"), !s.Model.MediaPreview).Style(style.Width(style.Fill), style.Height(30)).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.ResetMediaPreview})
		})
	})
}

func (s *Shell) newsDetailsPanel() {
	tab, item := s.Model.NewsTab, s.Model.DetailItem
	if tab > 2 {
		tab = 0
	}
	if item > 2 {
		item = 0
	}
	title, date := s.Model.DetailTitle, s.Model.DetailDate
	if title == "" {
		title = Localize("官方公告")
	}
	ui.Text(title).Style(style.FontSize(20), style.FontWeight(700), style.LineHeight(1.45))
	if date != "" {
		mono(date, 12).Style(style.TextColor(muted))
	}
	switch s.Model.Detail {
	case state.NewsPending:
		ui.Text(Localize("正在读取公告正文…")).Style(style.FontSize(14), style.LineHeight(1.8), style.TextColor(muted))
	case state.NewsUnavailable:
		ui.Text(Localize("正文获取失败")).Style(style.FontSize(14), style.TextColor(paper))
		if s.Model.DetailError != "" {
			ui.Text(Localize(s.Model.DetailError)).Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(muted))
		}
		s.quietButton("detail-retry", Localize("重新获取正文"), false).Style(style.Width(style.Fill), style.Height(36)).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.DetailRequested, Index: item})
		})
	default:
		ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Radius(14), style.Padding(12, 14), style.Background(style.RGBA(255, 255, 255, .04)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08))).Children(func() {
			ui.ScrollView().Key("news-body").Style(style.Width(style.Fill), style.Height(style.Fill)).Scrollbars(true).Children(func() {
				ui.Text(s.Model.DetailBody).Style(style.FontSize(14), style.LineHeight(1.8))
			})
		})
	}
	detailURL := s.Model.DetailURL
	if detailURL == "" {
		if _, _, url, ok := s.Model.NewsRows.At(uint8(tab), uint8(item)); ok {
			detailURL = url
		}
	}
	if detailURL != "" && s.OpenURL != nil {
		s.quietButton("news-open-browser", Localize("在浏览器打开原文"), false).Style(style.Width(style.Fill), style.Height(40)).OnClick(func() { s.OpenURL(detailURL) })
	}
	s.quietButton("return-from-news", Localize("返回主页"), false).Style(style.Width(style.Fill), style.Height(40)).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.Dismiss})
	})
}

func (s *Shell) aboutPanel() {
	toneText := s.toneText()
	settingsSectionHeader(Localize("关于"), Localize("版本、使用统计、问题上报与开源许可"))
	sectionCard("about-card").Style(style.Padding(22, 24), style.Gap(18)).Children(func() {
		ui.Row().Key("about-identity").Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Center)).Children(func() {
			crest := ui.Box().Style(style.Width(58), style.Height(58), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true)
			crest.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				if !pt.Preferences().HighContrast {
					paintAnomalyRingAccent(pt, r, toneText.Alpha(.55), toneText)
				}
			})
			crest.Children(func() {
				ui.Icon(brandSymbol()).Style(style.Width(38), style.Height(38), style.TextColor(paper)).Label(Localize("Oddward 标志"))
			})
			ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
				ui.Text("Oddward").Style(style.Font(monoFont), style.FontSize(26), style.FontWeight(700), style.LetterSpacing(1.0))
				ui.Text(Localize("《异环》非官方启动器")).Style(style.FontSize(13), style.TextColor(muted))
			})
		})
		accentHairline(toneText)
		s.versionSetting()
	})
	s.diagnosticControls()
	s.settingsGroupCard("about-license-card", func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Text(Localize("许可与声明")).Style(style.FontSize(14.5), style.FontWeight(600))
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				mono("GPL-3.0-or-later", 12).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.90)))
				ui.Text("·").Style(style.FontSize(12), style.TextColor(muted))
				mono("MyGo · MIT License", 12).Style(style.TextColor(muted))
			})
			ui.Text(Localize("游戏素材及塔吉多物品图标的版权归各自权利人所有。")).Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(muted))
		})
		if s.OpenURL != nil {
			hairlineRule()
			links := []struct{ key, label, url string }{
				{"about-home", Localize("项目主页"), "https://github.com/nerv-base/Oddward"},
				{"about-issues", Localize("问题反馈"), "https://github.com/nerv-base/Oddward/issues"},
				{"about-releases", Localize("更新记录"), "https://github.com/nerv-base/Oddward/releases"},
			}
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				for _, link := range links {
					url := link.url
					s.quietButton(link.key, link.label+" ↗", false).Label(link.label).Style(style.Height(34), style.Radius(stationButtonRadius), style.Padding(0, 14)).OnClick(func() { s.OpenURL(url) })
				}
			})
		}
	})
}

func (s *Shell) quitPanel() {
	title, detail := Localize("当前演示流程尚未结束。"), Localize("退出将结束本次演示，进度不会保存。你的游戏文件不会被修改。")
	if s.Model.NormalMode {
		title, detail = Localize("当前启动流程尚未结束。"), Localize("退出只取消准备或停止观察，不终止已经创建的登录组件与游戏。")
	}
	ui.Text(title).Style(style.FontSize(17), style.FontWeight(600), style.Margin(6, 0, 0, 0))
	ui.Text(detail).Style(style.FontSize(13), style.LineHeight(1.75), style.TextColor(muted))
	ui.Box().Style(style.Height(10))
	s.accentButton("stay", Localize("继续留在这里")).Style(style.Height(44), style.Radius(stationButtonRadius), style.Width(style.Fill)).AutoFocus().OnClick(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
	exitLabel := Localize("退出演示")
	if s.Model.NormalMode {
		exitLabel = Localize("退出启动器")
	}
	s.quietButton("confirm-exit", exitLabel, false).Style(style.Height(42), style.Radius(stationButtonRadius), style.Width(style.Fill)).OnClick(func() { s.Dispatch(state.Event{Kind: state.ConfirmExit}) })
}

// 二级弹窗独占焦点，取消只关闭当前层。
func (s *Shell) secondaryDialog(title string, role ui.AccessRole, cancel func(), body func()) {
	ui.Overlay(func() {
		prefs := ui.Current().Preferences()
		canvas("secondary-shade").Style(style.Background(ink.Alpha(.72))).Style(s.overlayBackdropMotionAttrs(prefs.ReduceTransparency || prefs.HighContrast)...)
		wrap := canvas("secondary-wrap").Style(style.Align(style.Center), style.Justify(style.Center)).Style(s.dialogMotionAttrs()...).Modal()
		wrap.OverlayShortcut(0, ui.KeyEscape, cancel)
		wrap.Children(func() {
			ui.Column().Key("secondary-panel").Role(role).Label(title).Style(style.Width(stationModalWidth), style.Padding(26), style.Gap(18), style.Background(albumBase), style.Radius(sheetRadius), style.TextColor(paper)).Children(func() {
				ui.Text(title).Style(style.FontSize(21), style.FontWeight(700))
				hairlineRule()
				body()
			})
		})
	})
}

func (s *Shell) confirmActions(label string, cancel, confirm func()) {
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center), style.Gap(12)).Children(func() {
		s.quietButton("cancel-confirmation", Localize("取消"), false).Style(style.Background(bezel)).AutoFocus().OnClick(cancel)
		s.accentButton("accept-confirmation", label).OnClick(confirm)
	})
}
