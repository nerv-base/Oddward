// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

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
		s.overlaySheet(ov)
	})
}

func (s *Shell) overlaySheet(ov state.Overlay) {
	c := ui.Current()
	sig := s.ensureSignals()
	var title string
	width := sheetWidth
	align, leftInset, enterAttr := style.End, float32(sheetInset), style.X(sheetEnterDistance)
	gameSettings := s.Model.GameSettingsVisible()
	cancelDownload := ov == state.ConfirmDownloadCancel
	centered := gameSettings || ov == state.LocateGame || cancelDownload
	switch ov {
	case state.Scenarios, state.UpdateDetails:
		align, leftInset, enterAttr = style.Start, railWidth+sheetInset, style.X(-sheetEnterDistance)
	}
	switch ov {
	case state.Scenarios:
		title = "状态预览"
	case state.ConfirmQuit:
		title = "退出启动器？"
	case state.ConfirmDownloadCancel:
		title = "取消当前任务？"
	case state.NewsDetails:
		title = "官方公告"
	case state.GameSettings, state.LocateGame:
		if gameSettings {
			title = "游戏设置"
		} else {
			title = "定位游戏"
		}
	case state.LaunchNotice:
		title = "首次启动确认"
	case state.UpdateDetails:
		title = "Oddward 更新"
	}
	shade, tint := style.RGBA(5, 7, 14, .46), style.RGBA(12, 15, 26, .64)
	if centered {
		align, leftInset, enterAttr = style.Center, sheetInset, style.Y(sheetEnterDistance)
		shade, tint = style.RGBA(5, 7, 14, .42), style.RGBA(12, 15, 26, .62)
	}
	ui.Overlay(func() {
		backAttrs := []style.Attr{
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(align), style.Padding(sheetInset, sheetInset, sheetInset, leftInset), style.Background(shade),
		}
		if centered {
			backAttrs = append(backAttrs, style.Align(style.Center))
		}
		back := ui.Row().Key("modal-backdrop").Style(backAttrs...).Modal()
		back.Children(func() {
			panelAttrs := []style.Attr{
				style.Padding(22, 24, 18, 24), style.Gap(sheetGap), style.Radius(sheetRadius), style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -2, Color: style.RGBA(0, 0, 0, .54)}),
			}
			switch {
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
			if s.motion() {
				panelAttrs = append(panelAttrs,
					style.Enter(enterAttr),
					ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 220 * time.Millisecond}}),
				)
			}
			panel := ui.Column().Key("panel").Style(panelAttrs...).Role(ui.RoleDialog).Label(title).
				Material(liquidGlass{Tint: tint, Clarity: .26, Accent: s.toneText(), OpaqueFill: s.theme.Surface}).
				OnPressOutside(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })

			panel.Children(func() {
				// Soft art-derived ambient bloom in the sheet's upper corner.
				ui.Box().Style(style.Position(style.Absolute), style.Left(-140), style.Top(-160), style.Width(360), style.Height(320), ui.GradientFill(ui.RadialGradient{Radius: 180, Stops: []ui.GradientStop{
					{Color: s.tone().Alpha(.14), At: 0}, {Color: style.Transparent, At: 1},
				}})).PassThrough(true)

				ui.Row().Style(style.Height(44), style.Align(style.Center)).Children(func() {
					ui.Text(title).Style(style.Grow(1), style.FontSize(22), style.FontWeight(700))
					iconButton("dismiss", "关闭面板", "\uE8BB", 32, func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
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
						case state.UpdateDetails:
							s.updatePanel()
						}
					})
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					mono("ESC", 10).Style(style.Padding(2, 7), style.Radius(6), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10)), style.TextColor(muted))
					ui.Text("关闭当前面板").Style(style.FontSize(12), style.TextColor(muted))
				})
			})
			back.OverlayShortcut(0, ui.KeyEscape, func() {
				s.Dispatch(state.Event{Kind: state.Dismiss})
			})
			if ov == state.Scenarios {
				back.OverlayShortcut(0, ui.KeyF8, func() {
					if c.ShortcutRepeated() {
						return
					}
					s.Dispatch(state.Event{Kind: state.Dismiss})
				})
			}
		})
	})
}

// settingRow renders one labelled toggle inside a grouped settings card,
// preserving native LabelledBy caption activation and keyboard semantics.
func (s *Shell) settingRow(key, label, description string, on, disabled bool, event state.EventKind) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(32), style.Align(style.Center), style.Gap(12)).Children(func() {
			caption := ui.Text(label).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(paper), style.Grow(1))
			s.preferenceSwitch(key, caption, on, disabled, event)
		})
		ui.Text(description).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.55))
	})
}

// settingsGroupCard wraps related settings inside an elevated crystalline surface.
func (s *Shell) settingsGroupCard(key string, fn func()) {
	s.glassCard(key).Style(style.Padding(18, 22), style.Gap(14)).Children(fn)
}

func (s *Shell) launcherSettingsPageMount() {
	sig := s.ensureSignals()
	surface := s.pageSurface("launcher-settings", style.RGBA(8, 11, 20, .56))
	surface.Role(ui.RoleGroup).Label("启动器设置内容").Children(func() {
		s.pageAura()
		ui.Row().Key("launcher-settings-center").Style(style.Position(style.Absolute), style.Top(launcherSettingsTop), style.Bottom(launcherSettingsInset), style.Left(contentLeft), style.Right(launcherSettingsInset), style.Justify(style.Center), style.Align(style.Stretch)).Children(func() {
			ui.Row().Key("launcher-settings-layout").Style(style.Grow(1), style.MaxWidth(980), style.Height(style.Fill), style.Align(style.Start), style.Gap(launcherSettingsColumnGap)).Children(func() {
				ui.Dynamic(func() {
					_ = sig.settings.Get()
					s.launcherSettingsNav()
				})
				ui.ScrollView().Key("settings-content").Style(style.Grow(1), style.MinWidth(0), style.MaxWidth(launcherSettingsBodyWidth+60), style.Height(style.Fill)).Scrollbars(true).Children(func() {
					ui.Column().Key("settings-section").Style(style.Width(style.Fill), style.Padding(20, 4, 16, 0), style.Gap(launcherSettingsGap)).Children(func() {
						ui.DynamicOn(func() state.LauncherSettingsSection {
							_ = sig.settings.Get()
							return s.Model.SettingsSection
						}, func(section state.LauncherSettingsSection) {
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
	ui.Column().Key("settings-nav").Style(style.Width(launcherSettingsNavWidth), style.NoShrink(true), style.Gap(16)).Children(func() {
		ui.Column().Style(style.Gap(6)).Children(func() {
			s.pageKicker("PREFERENCES")
			ui.Text("启动器设置").Style(style.FontSize(launcherSettingsTitleSize), style.FontWeight(700))
			ui.Text("偏好、外观、网络与本地路径").Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
		})
		s.auraCard("settings-tabs-card", s.tone()).Style(style.Padding(8), style.Gap(4)).Children(func() {
			ui.Column().Key("settings-tabs").Style(style.Width(style.Fill), style.Gap(4)).Role(ui.RoleTabList).Label("设置分类").Orientation(ui.Vertical).FocusGroup(ui.Vertical).Children(func() {
				for _, tab := range []struct {
					label, icon string
					section     state.LauncherSettingsSection
				}{
					{"常规", "\uE713", state.SettingsGeneral},
					{"外观", "\uE790", state.SettingsAppearance},
					{"下载与网络", "\uE774", state.SettingsNetwork},
					{"文件", "\uE8B7", state.SettingsFiles},
					{"关于", "\uE946", state.SettingsAbout},
				} {
					item := tab.section
					selected := section == item
					attrs := []style.Attr{
						style.Width(style.Fill), style.Height(launcherSettingsTabHeight), style.Padding(0, 14), style.Gap(10),
						style.Radius(12), style.Justify(style.Start), style.Align(style.Center),
					}
					if selected {
						attrs = append(attrs,
							style.Background(style.RGBA(255, 255, 255, .14)), style.TextColor(paper),
							style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.18)),
						)
					} else {
						hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .07)), style.TextColor(paper))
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
						if selected {
							ui.Box().Style(style.Position(style.Absolute), style.Left(3), style.Top((launcherSettingsTabHeight-18)/2), style.Width(3), style.Height(18), style.Radius(1.5), style.Background(toneText), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 8, Spread: 0, Color: toneText.Alpha(.85)})).PassThrough(true)
						}
						if tab.icon != "" {
							iconColor := muted
							if selected {
								iconColor = toneText
							}
							ui.Box().Style(style.TextColor(iconColor)).Children(func() { glyph(tab.icon, 16) })
						}
						ui.Text(tab.label).Style(style.FontSize(14), style.FontWeight(500))
					}).OnClick(func() { s.selectSettingsSection(item) })
				}
			})
		})
	})
}

func (s *Shell) gameSettingsPanelMount() {
	sig := s.ensureSignals()
	ui.Column().Key("game-settings-body").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Role(ui.RoleGroup).Label("游戏设置内容").Children(func() {
		ui.DynamicOn(func() bool {
			return sig.overlay.Get() == state.LocateGame
		}, func(locating bool) {
			if locating {
				s.managedLocationPanelMount()
				return
			}
			ui.ScrollView().Key("game-settings-content").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Scrollbars(true).Children(func() {
				ui.Dynamic(func() {
					_ = sig.overlayContent.Get()
					ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
						s.gameBasicInformation()
					})
				})
			})
		})
	})
}

func (s *Shell) scenarioPanel() {
	toneText := s.toneText()
	ui.Column().Key("scenario-content").Style(style.Gap(10)).Children(func() {
		ui.Text("全部 MOCK · 内存演示，不联网、不修改游戏文件。").Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
		ui.Row().Style(style.Width(style.Fill), style.Height(30), style.Align(style.Center)).Children(func() {
			caption := ui.Text("冻结演示时钟").Style(style.FontSize(14), style.Grow(1))
			s.preferenceSwitch("demo-clock", caption, s.Model.DemoPaused, false, state.ToggleDemoClock)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			s.quietButton("step-demo", "单步完成", !state.Active(s.Model.Flow)).Style(style.Height(32), style.Grow(1)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.StepDemo})
			})
			s.quietButton("fail-demo", "模拟失败", !state.Active(s.Model.Flow)).Style(style.Height(32), style.Grow(1)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.FailDemo})
			})
		})
		items := []struct {
			label string
			flow  state.Flow
		}{
			{"准备就绪", state.Ready}, {"尚未安装", state.NotInstalled}, {"有可用更新", state.UpdateAvailable},
			{"正在下载", state.Downloading}, {"下载已暂停", state.Paused}, {"正在校验", state.Verifying},
			{"正在启动", state.Launching}, {"游戏运行中", state.Running}, {"连接失败", state.Failed}, {"重新检查", state.Checking},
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
		ui.Text("媒体状态预览 · MOCK").Style(style.FontSize(12), style.TextColor(muted))
		ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			for _, item := range []struct {
				label string
				state state.Media
			}{{"媒体加载", state.MediaLoading}, {"媒体播放", state.MediaPlaying}, {"媒体暂停", state.MediaPaused}, {"媒体不可用", state.MediaUnavailable}} {
				row := item
				b := s.quietButton("media-preview-"+row.label, row.label, false).Style(style.Grow(1), style.Basis(0), style.Height(30), style.Padding(0, 4))
				if s.Model.MediaPreview && s.Model.Media == row.state {
					b.Style(style.BorderWidth(1), style.BorderColor(toneText))
				}
				b.OnClick(func() { s.Dispatch(state.Event{Kind: state.SelectMediaState, Media: row.state}) })
			}
		})
		s.quietButton("reset-media-preview", "退出媒体预览", !s.Model.MediaPreview).Style(style.Width(style.Fill), style.Height(30)).OnClick(func() {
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
		title = "官方公告"
	}
	ui.Text(title).Style(style.FontSize(20), style.FontWeight(700), style.LineHeight(1.45))
	if date != "" {
		mono(date, 12).Style(style.TextColor(muted))
	}
	switch s.Model.Detail {
	case state.NewsPending:
		ui.Text("正在读取公告正文…").Style(style.FontSize(14), style.LineHeight(1.8), style.TextColor(muted))
	case state.NewsUnavailable:
		ui.Text("正文获取失败").Style(style.FontSize(14), style.TextColor(paper))
		if s.Model.DetailError != "" {
			ui.Text(s.Model.DetailError).Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(muted))
		}
		s.quietButton("detail-retry", "重新获取正文", false).Style(style.Width(style.Fill), style.Height(36)).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.DetailRequested, Index: item})
		})
	default:
		ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Radius(14), style.Padding(12, 14), style.Background(style.RGBA(255, 255, 255, .04)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08))).Children(func() {
			ui.ScrollView().Key("news-body").Style(style.Width(style.Fill), style.Height(style.Fill)).Scrollbars(true).Children(func() {
				ui.Text(s.Model.DetailBody).Style(style.FontSize(14), style.LineHeight(1.8))
			})
		})
	}
	if _, _, url, ok := s.Model.NewsRows.At(uint8(tab), uint8(item)); ok && url != "" && s.OpenURL != nil {
		s.quietButton("news-open-browser", "在浏览器打开原文", false).Style(style.Width(style.Fill), style.Height(40)).OnClick(func() { s.OpenURL(url) })
	}
	s.quietButton("return-from-news", "返回主页", false).Style(style.Width(style.Fill), style.Height(40)).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.Dismiss})
	})
}

func (s *Shell) aboutPanel() {
	s.settingsGroupCard("about-card", func() {
		ui.Row().Key("about-identity").Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(64), style.Height(64), style.Radius(20), style.Justify(style.Center), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .14))).Children(func() {
				ui.Icon(brandSymbol()).Style(style.Width(launcherSettingsMarkSize), style.Height(launcherSettingsMarkSize), style.TextColor(paper)).Label("Oddward 标志")
			})
			ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
				ui.Text("Oddward").Style(style.Font(monoFont), style.FontSize(26), style.FontWeight(700))
				ui.Text("《异环》非官方启动器").Style(style.FontSize(13), style.TextColor(muted))
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .09)))
		s.versionSetting()
	})
	s.settingsGroupCard("about-license-card", func() {
		ui.Text("许可与声明").Style(style.FontSize(15), style.FontWeight(600))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Height(24), style.Padding(0, 10), style.Radius(12), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .07))).Children(func() {
				ui.Text("GPL-3.0-or-later").Style(style.FontSize(12), style.TextColor(paper), style.SingleLine(true))
			})
			ui.Row().Style(style.Height(24), style.Padding(0, 10), style.Radius(12), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .05))).Children(func() {
				ui.Text("MyGo · MIT License").Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
		})
		ui.Text("游戏素材及塔吉多物品图标的版权归各自权利人所有。").Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(muted))
		if s.OpenURL != nil {
			links := []struct{ key, label, url string }{
				{"about-home", "项目主页", "https://github.com/nerv-base/Oddward"},
				{"about-issues", "问题反馈", "https://github.com/nerv-base/Oddward/issues"},
				{"about-releases", "更新记录", "https://github.com/nerv-base/Oddward/releases"},
			}
			ui.Row().Style(style.Gap(8), style.Margin(2, 0, 0, 0)).Children(func() {
				for _, link := range links {
					url := link.url
					s.quietButton(link.key, link.label, false).Style(style.Height(34), style.Radius(17), style.Padding(0, 14)).OnClick(func() { s.OpenURL(url) })
				}
			})
		}
	})
}

func (s *Shell) quitPanel() {
	title, detail := "当前演示流程尚未结束。", "退出将结束本次演示，进度不会保存。你的游戏文件不会被修改。"
	if s.Model.NormalMode {
		title, detail = "当前启动流程尚未结束。", "退出只取消准备或停止观察，不终止已经创建的登录组件与游戏。"
	}
	ui.Text(title).Style(style.FontSize(17), style.FontWeight(600), style.Margin(6, 0, 0, 0))
	ui.Text(detail).Style(style.FontSize(13), style.LineHeight(1.75), style.TextColor(muted))
	ui.Box().Style(style.Height(10))
	s.accentButton("stay", "继续留在这里").Style(style.Height(44), style.Radius(22), style.Width(style.Fill)).AutoFocus().OnClick(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
	exitLabel := "退出演示"
	if s.Model.NormalMode {
		exitLabel = "退出启动器"
	}
	s.quietButton("confirm-exit", exitLabel, false).Style(style.Height(42), style.Radius(21), style.Width(style.Fill)).OnClick(func() { s.Dispatch(state.Event{Kind: state.ConfirmExit}) })
}
