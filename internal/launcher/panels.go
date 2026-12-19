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
	s.gameDataCurtainDetailMount()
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
	}
	shade, tint := style.RGBA(5, 7, 14, .46), style.RGBA(12, 15, 26, .64)
	if centered {
		align, leftInset = style.Center, sheetInset
		enterPose, exitPose = style.Scale(0.96), style.Scale(0.97)
		shade, tint = style.RGBA(5, 7, 14, .42), style.RGBA(12, 15, 26, .62)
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
		if centered {
			wrapAttrs = append(wrapAttrs, style.Align(style.Center))
		}
		wrapAttrs = append(wrapAttrs, s.overlayPanelMotionAttrs(enterPose, exitPose)...)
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
						}
					})
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					mono("ESC", 10).Style(style.Padding(2, 7), style.Radius(6), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10)), style.TextColor(muted))
					ui.Text("关闭当前面板").Style(style.FontSize(12), style.TextColor(muted))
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
		if icon != "" {
			ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.TextColor(muted.Alpha(.88))).PassThrough(true).Children(func() {
				glyph(icon, 15)
			})
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			caption = ui.Text(label).Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(paper))
			ui.Text(description).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
		})
		s.preferenceSwitch(key, caption, on, disabled, event)
	})
}

// settingsSectionHeader renders an editorial section title directly on the
// atmospheric canvas above a settings pane.
func settingsSectionHeader(title, subtitle string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(4), style.Padding(0, 2, 2, 2)).Children(func() {
		ui.Text(title).Style(style.FontSize(20), style.FontWeight(700), style.TextColor(paper))
		ui.Text(subtitle).Style(style.FontSize(12.5), style.TextColor(muted), style.LineHeight(1.45))
	})
}

// settingsGroupCard wraps related settings inside one lightweight translucent plane.
func (s *Shell) settingsGroupCard(key string, fn func()) {
	s.glassCard(key).Style(style.Padding(20, 24), style.Gap(16)).Children(fn)
}

func (s *Shell) launcherSettingsPageMount() {
	sig := s.ensureSignals()
	surface := canvas("launcher-settings")
	surface.Role(ui.RoleGroup).Label("启动器设置内容").Children(func() {
		ui.Row().Key("launcher-settings-center").Style(style.Position(style.Absolute), style.Top(launcherSettingsTop), style.Bottom(launcherSettingsInset), style.Left(contentLeft), style.Right(launcherSettingsInset), style.Justify(style.Center), style.Align(style.Stretch)).Children(func() {
			ui.Row().Key("launcher-settings-layout").Style(style.Grow(1), style.MaxWidth(980), style.Height(style.Fill), style.Align(style.Stretch), style.Gap(launcherSettingsColumnGap)).Children(func() {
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
				ui.ScrollView().Key("settings-content").Style(style.Grow(1), style.MinWidth(0), style.MaxWidth(launcherSettingsBodyWidth+60), style.Height(style.Fill)).Scrollbars(true).Children(func() {
					ui.Column().Key("settings-section").Style(style.Width(style.Fill), style.Padding(6, 6, 20, 0), style.Gap(launcherSettingsGap)).Children(func() {
						ui.DynamicOn(func() state.LauncherSettingsSection {
							_ = sig.settings.Get()
							return s.Model.SettingsSection
						}, func(section state.LauncherSettingsSection) {
							dir := ui.Untrack(sig.settingsSecDir.Get)
							secAttrs := []style.Attr{style.Width(style.Fill), style.Gap(launcherSettingsGap)}
							secAttrs = append(secAttrs, s.sectionTransitionAttrs(dir)...)
							ui.Column().Key("settings-section-pane").Style(secAttrs...).Children(func() {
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
	})
}

func (s *Shell) launcherSettingsNav() {
	section := s.Model.SettingsSection
	toneText := s.toneText()
	ui.Column().Key("settings-nav").Style(style.Width(launcherSettingsNavWidth), style.Height(style.Fill), style.NoShrink(true), style.Padding(6, 0, 10, 0), style.Gap(20)).Children(func() {
		ui.Column().Style(style.Gap(5), style.Padding(0, 6)).Children(func() {
			ui.Text("启动器设置").Style(style.FontSize(launcherSettingsTitleSize), style.FontWeight(700))
			ui.Text("偏好、外观、网络与本地路径").Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
		})
		// Open, unboxed navigation rail resting directly on the atmospheric frosted backdrop.
		ui.Column().Key("settings-tabs").Style(style.Width(style.Fill), style.Gap(3)).Role(ui.RoleTabList).Label("设置分类").Orientation(ui.Vertical).FocusGroup(ui.Vertical).Children(func() {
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
					style.Width(style.Fill), style.Height(launcherSettingsTabHeight), style.Padding(0, 14), style.Gap(11),
					style.Radius(12), style.Justify(style.Start), style.Align(style.Center),
				}
				if selected {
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
					if selected {
						barAttrs := []style.Attr{
							style.Position(style.Absolute), style.Left(2), style.Top((launcherSettingsTabHeight - 16) / 2), style.Width(3), style.Height(16), style.Radius(1.5),
							style.Background(toneText),
						}
						if s.motion() {
							barAttrs = append(barAttrs, ui.Animate(&ui.Transition{
								Match:     settingsTabBarMatch{},
								Position:  true,
								Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.1}},
							}))
						}
						ui.Box().Key("settings-tab-indicator").Style(barAttrs...).PassThrough(true)
					}
					if tab.icon != "" {
						iconColor := muted
						if selected {
							iconColor = toneText
						}
						ui.Box().Style(style.TextColor(iconColor)).Children(func() { glyph(tab.icon, 15.5) })
					}
					weight := 500
					if selected {
						weight = 600
					}
					ui.Text(tab.label).Style(style.FontSize(14), style.FontWeight(style.Weight(weight)))
				}).OnClick(func() { s.selectSettingsSection(item) })
			}
		})
		ui.Box().Style(style.Grow(1))
		// Quiet grounding signature anchoring the bottom of the open rail.
		ver := "开发版本"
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
					ui.Column().Style(style.Width(style.Fill), style.Padding(0, 12, 4, 0), style.Gap(14)).Children(func() {
						s.gameBasicInformation()
						s.voicePackCard()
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
	detailURL := s.Model.DetailURL
	if detailURL == "" {
		if _, _, url, ok := s.Model.NewsRows.At(uint8(tab), uint8(item)); ok {
			detailURL = url
		}
	}
	if detailURL != "" && s.OpenURL != nil {
		s.quietButton("news-open-browser", "在浏览器打开原文", false).Style(style.Width(style.Fill), style.Height(40)).OnClick(func() { s.OpenURL(detailURL) })
	}
	s.quietButton("return-from-news", "返回主页", false).Style(style.Width(style.Fill), style.Height(40)).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.Dismiss})
	})
}

func (s *Shell) aboutPanel() {
	tone := s.tone()
	toneText := s.toneText()
	settingsSectionHeader("关于", "版本信息、更新日志与开源许可")
	s.auraCard("about-card", tone).Style(style.Padding(22, 24), style.Gap(18)).Children(func() {
		ui.Row().Key("about-identity").Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Center)).Children(func() {
			crest := ui.Box().Style(style.Width(58), style.Height(58), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true)
			crest.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				if !pt.Preferences().HighContrast {
					paintAnomalyRingAccent(pt, r, toneText.Alpha(.55), toneText)
				}
			})
			crest.Children(func() {
				ui.Icon(brandSymbol()).Style(style.Width(38), style.Height(38), style.TextColor(paper)).Label("Oddward 标志")
			})
			ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
				ui.Text("Oddward").Style(style.Font(monoFont), style.FontSize(26), style.FontWeight(700), style.LetterSpacing(1.0))
				ui.Text("《异环》非官方启动器").Style(style.FontSize(13), style.TextColor(muted))
			})
		})
		accentHairline(toneText)
		s.versionSetting()
	})
	s.settingsGroupCard("about-license-card", func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Text("许可与声明").Style(style.FontSize(14.5), style.FontWeight(600))
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				mono("GPL-3.0-or-later", 12).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.90)))
				ui.Text("·").Style(style.FontSize(12), style.TextColor(muted))
				mono("MyGo · MIT License", 12).Style(style.TextColor(muted))
			})
			ui.Text("游戏素材及塔吉多物品图标的版权归各自权利人所有。").Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(muted))
		})
		if s.OpenURL != nil {
			hairlineRule()
			links := []struct{ key, label, url string }{
				{"about-home", "项目主页", "https://github.com/nerv-base/Oddward"},
				{"about-issues", "问题反馈", "https://github.com/nerv-base/Oddward/issues"},
				{"about-releases", "更新记录", "https://github.com/nerv-base/Oddward/releases"},
			}
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				for _, link := range links {
					url := link.url
					s.quietButton(link.key, link.label+" ↗", false).Label(link.label).Style(style.Height(34), style.Radius(17), style.Padding(0, 14)).OnClick(func() { s.OpenURL(url) })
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
