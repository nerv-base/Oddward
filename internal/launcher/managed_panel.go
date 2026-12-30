// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func (s *Shell) gameBasicInformation() {
	p := state.PresentDownload(s.Model)
	compact := s.stationTheme() && ui.Current().Size().Get().Width < stationCompactWidth
	pathInfo := func() {
		row := ui.Row().Key("current-game-path").Style(style.Width(style.Fill), style.Gap(downloadGap), style.Align(style.Center))
		if s.stationTheme() {
			row.Style(style.MaxWidth(stationCompactPath))
		}
		row.Children(func() {
			root := s.Model.Managed.Root
			path := root
			if path == "" {
				path = Localize("未选择目录")
			}
			if s.stationTheme() {
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(10), style.Align(style.Center), style.TextColor(paper)).Children(func() {
					glyph("\uE8B7", 18)
					ui.Text(path).Style(style.FontSize(15), style.Grow(1), style.MinWidth(0), style.SingleLine(true)).Tooltip(path)
				})
			} else {
				ui.Row().Key("game-path-value").Style(style.Grow(1), style.MinWidth(0), style.Height(downloadButtonHeight), style.Padding(0, 12), style.Align(style.Center), style.Radius(10), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10))).Tooltip(root).Children(func() {
					ui.Text(path).Style(style.Grow(1), style.MinWidth(0), style.FontSize(downloadBodySize), style.SingleLine(true))
				})
			}
			s.quietButton("locate-game", Localize("定位游戏"), s.Model.Library.Busy).Style(style.NoShrink(true), style.Height(downloadButtonHeight), style.Radius(10)).OnClick(func() {
				s.ManagedPathInput = root
				s.syncFormSignals()
				s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.LocateGame})
			})
		})
		if s.stationTheme() && s.Model.Managed.Root != "" {
			return
		}
		ui.Text(Localize("定位已有安装时只读检查游戏文件。")).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.LineHeight(1.5))
	}
	if s.stationTheme() {
		ui.Box().Style(style.Width(style.Fill), style.Height(stationCoverHeight), style.Overflow(style.Clip), style.Radius(18), ui.GradientFill(ui.LinearGradient{From: s.tone().Mix(bezel, .85), To: albumBase, Angle: 100})).Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Right(0), style.Top(0), style.Bottom(0), style.Width(style.Percent(42))).PassThrough(true).Children(func() {
				// 窄窗缩小唱片并右移，给路径与管理按钮留出独立的区域。
				if compact {
					cityDisc(-50, -15, stationCompactDisc, s.tone())
				} else {
					cityDisc(-74, -54, stationCoverDisc, s.tone())
				}

			})
			ui.Column().Style(style.Width(style.Percent(57)), style.Padding(16, 20), style.Gap(10)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(14)).Children(func() {
					ui.Text(Localize("异环")).Style(style.FontWeight(800), style.FontSize(32))
					mono(p.Current, 16).Style(style.TextColor(s.toneText()))
				})
				pathInfo()
				if root := s.Model.Managed.Root; root != "" {
					s.gamePanelActions(root, p)
				}
			})
		})
	} else {
		ui.Column().Style(style.Width(style.Fill), style.Padding(16, 18), style.Radius(16), style.Background(style.RGBA(255, 255, 255, .04)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Gap(10)).Children(func() {
			ui.Text(Localize("游戏")).Style(style.FontSize(gameSettingsHeadingSize), style.FontWeight(600))
			pathInfo()
		})
	}
	if root := s.Model.Managed.Root; root != "" {
		var version ui.Element
		if s.stationTheme() {
			version = ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(12, 0, 6, 0))
		} else {
			version = ui.Column().Style(style.Width(style.Fill), style.Padding(16, 18), style.Radius(16), style.Background(style.RGBA(255, 255, 255, .04)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Gap(10))
		}
		version.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(downloadGap), style.Align(style.Center)).Children(func() {
				if s.stationTheme() {
					stationSection(Localize("画质资源"), "disc", s.toneText())
					ui.Box().Style(style.Grow(1))
				} else {
					ui.Text(Localize("版本")).Style(style.FontSize(gameSettingsHeadingSize), style.FontWeight(600), style.Grow(1))
				}
				if p.BranchLabel != "" {
					ui.Text(Localize(state.GameEditionTitle(p.Branch))).Style(style.FontSize(downloadBodySize), style.TextColor(s.toneText()))
					s.quietButton("game-switch-edition", fmt.Sprintf(Localize("下载并切换到%s"), Localize(p.SwitchBranchLabel)), !p.CanSwitchBranch || s.Model.Library.Busy).Style(style.Height(downloadButtonHeight), style.Radius(editionButtonRadius), style.MinWidth(editionButtonWidth)).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.DownloadSwitchBranchRequest, Branch: p.SwitchBranchTarget})
					})
				}
			})
			current := p.Current
			if current == "" {
				current = Localize("尚未确认")
			}
			if !s.stationTheme() || p.Current == "" {
				s.settingLine(Localize("当前版本"), current)
			}
			if station := s.Model.Station; station.VerifiedUnix > 0 && state.SameManagedRoot(root, station.VerifiedRoot) {
				s.settingLine(Localize("上次校验通过"), time.Unix(station.VerifiedUnix, 0).Local().Format("2006-01-02 15:04"))
			}
			if p.OfferTagUpdate && p.Current == p.OfferVersion {
				s.settingLine(Localize("资源包"), Localize("有资源待补齐"))
			} else if p.OfferVersion != "" && p.Current != p.OfferVersion {
				s.settingLine(Localize("可更新到"), p.OfferVersion)
			}
			if !s.stationTheme() {
				hairlineRule()
				s.gamePanelActions(root, p)
			}

		})
	}
}

func (s *Shell) gamePanelActions(root string, p state.DownloadPresentation) {
	padding := float32(16)
	if s.stationTheme() {
		padding = 8
	}
	ui.Row().Key("game-panel-actions").Style(style.Width(style.Fill), style.Gap(downloadGap)).Children(func() {
		s.quietIconButton("game-open-folder", Localize("打开安装文件夹"), "\uE8B7", s.OpenFolder == nil).
			Style(style.NoShrink(true), style.Padding(0, padding), style.Height(downloadButtonHeight), style.Radius(stationButtonRadius)).OnClick(func() {
			if s.OpenFolder != nil {
				s.OpenFolder(root)
			}
		})
		if p.CanVerify {
			s.quietIconButton("game-verify", Localize("重新校验"), "\uE72C", s.Model.Library.Busy).Style(style.NoShrink(true), style.Padding(0, padding), style.Height(downloadButtonHeight), style.Radius(stationButtonRadius)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.InstallVerifyRequest})
			})
		}
		if s.Model.Download.Preload != state.PreloadStateUnavailable || s.Model.Download.Phase != state.DownloadIdle {
			s.quietIconButton("game-preload", Localize("预下载管理"), "\uE896", false).Style(style.NoShrink(true), style.Padding(0, padding), style.Height(downloadButtonHeight), style.Radius(stationButtonRadius)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.Dismiss})
				s.openDownloadSettings()
			})
		}
	})
}

func (s *Shell) settingLine(label, value string) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text(label).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.NoShrink(true))
		mono(value, 13).Style(style.TextColor(paper), style.Grow(1), style.TextAlign(style.End))
	})
}

func (s *Shell) managedLocationPanelMount() {
	sig := s.ensureSignals()
	isLocked := func() bool {
		_ = sig.overlayContent.Get()
		p := s.Model.Managed
		return state.ManagedBusy(p.Phase) || state.ManagedActive(p.Phase)
	}
	ui.ScrollView().Key("managed-location").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Scrollbars(true).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(sheetGap)).Children(func() {
			ui.Text(Localize("选择已有的异环游戏")).Style(style.FontSize(17), style.FontWeight(600))
			ui.Text(Localize("只读检查已有安装，不移动、不修复、不重新下载游戏。")).Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.5))
			ui.Text(Localize("可选择游戏根目录、Client、WindowsNoEditor，或粘贴 HTGame.exe 的完整路径。")).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
			s.textField(sig.managedPath).
				Placeholder(Localize("选择或粘贴已有游戏目录")).
				ReadOnly(isLocked).
				Key("managed-game-path").Label(Localize("游戏目录")).
				Style(style.Width(style.Fill), style.Height(40), style.Padding(9, 12), style.Radius(12), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .14)), style.Background(style.RGBA(255, 255, 255, .05)), style.TextColor(paper), style.FontSize(13)).
				Disabled(isLocked).
				OnChange(func() {
					s.ManagedPathInput = sig.managedPath.Peek()
				})
			ui.Dynamic(func() {
				_ = sig.overlayContent.Get()
				p := s.Model.Managed
				locked := state.ManagedBusy(p.Phase) || state.ManagedActive(p.Phase)
				s.quietButton("managed-browse", Localize("浏览游戏目录"), locked).Style(style.Width(style.Fill), style.Radius(12)).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.ManagedBrowse})
				})
				if p.Root != "" {
					ui.Text(Localize("当前目录：")+p.Root).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true)).Tooltip(p.Root)
				}
				if p.Phase == state.ManagedLocating {
					ui.Text(Localize("正在只读检查所选目录…")).Style(style.FontSize(13), style.TextColor(paper))
				}
				ui.Text(Localize("结构检查不等于版本完整性或登录兼容性验证。仅保存目录记录。")).Style(style.FontSize(11), style.TextColor(muted), style.LineHeight(1.5))
				if p.Error != "" {
					ui.Text(localizedFeedback(p.Error)).Style(style.FontSize(12), style.TextColor(warning), style.LineHeight(1.5))
				}
			})
		})
	})
	ui.Dynamic(func() {
		_ = sig.overlayContent.Get()
		pathVal := sig.managedPath.Get()
		p := s.Model.Managed
		locked := state.ManagedBusy(p.Phase) || state.ManagedActive(p.Phase)
		ui.Row().Key("managed-location-actions").Style(style.Width(style.Fill), style.Gap(downloadGap)).Children(func() {
			s.quietButton("managed-location-back", Localize("返回"), false).Style(style.Grow(1), style.Height(downloadButtonHeight), style.Radius(stationButtonRadius)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.SettingsBack})
			})
			s.quietButton("managed-adopt", Localize("定位此目录"), locked || strings.TrimSpace(pathVal) == "").Style(style.Grow(1), style.Height(downloadButtonHeight), style.Radius(stationButtonRadius)).OnClick(func() {
				s.ManagedPathInput = sig.managedPath.Peek()
				s.Dispatch(state.Event{Kind: state.ManagedSelectPath, Path: strings.TrimSpace(s.ManagedPathInput)})
			})
		})
	})
}

func (s *Shell) managedNoticePanel() {
	ui.Column().Key("managed-notice").Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
		ui.Text(Localize("登录窗口随启动器提供")).Style(style.FontSize(17), style.FontWeight(600))
		ui.Text(Localize("启动器已内置国服原生登录流程和登录窗口，可使用已保存的账号或在登录窗口完成验证。")).Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))
		ui.Column().Style(style.Width(style.Fill), style.Padding(12, 14), style.Radius(14), style.Gap(6), style.Background(homeTransferNoteFill), style.BorderWidth(1), style.BorderColor(warning.Alpha(.30))).Children(func() {
			ui.Text(Localize("并非官方授权")).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(warning))
			ui.Text(Localize("账号限制或封禁风险")).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(warning))
			ui.Text(Localize("登录协议来自对官方组件的社区兼容性研究。来源和文件校验不等于官方授权，也不保证登录兼容。请在了解风险后继续。")).Style(style.FontSize(12), style.TextColor(paper.Alpha(.84)), style.LineHeight(1.6))
		})
		ui.Text(Localize("登录窗口独立处理账号、验证码与 token；Oddward 不明文保存密码或验证码，保存账号时凭据以系统保护加密落盘。取消不会启动或写入游戏。")).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.6))
		ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			s.quietButton("managed-decline", Localize("取消"), false).Style(style.Grow(1), style.Height(42), style.Radius(stationButtonRadius)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.Dismiss})
			})
			s.accentButton("managed-accept", Localize("同意并启动")).Style(style.Grow(1), style.Height(42), style.Radius(stationButtonRadius)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.ManagedAcceptLaunch})
			})
		})
	})
}

func (s *Shell) closeGamePanel() {
	token := s.Model.Managed.Request
	ui.Text(Localize("未保存的进度可能丢失。如果游戏在 5 秒内没有退出，启动器将强制结束本次游戏。")).
		Style(style.FontSize(downloadBodySize), style.TextColor(paper), style.LineHeight(1.6))
	ui.Box().Style(style.Grow(1))
	ui.Row().Style(style.Width(style.Fill), style.Gap(downloadGap), style.Justify(style.End)).Children(func() {
		s.quietButton("keep-game", Localize("取消"), false).Style(style.Height(downloadButtonHeight)).
			OnClick(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
		s.quietButton("confirm-close-game", Localize("确认关闭"), false).Style(style.Height(downloadButtonHeight), style.TextColor(warning)).
			OnClick(func() { s.Dispatch(state.Event{Kind: state.ManagedConfirmClose, Token: token}) })
	})
}

func (s *Shell) managedActionNote(presentation state.Presentation) {
	p := s.Model.Managed
	waiting := s.Model.Login.Phase == state.LoginWaiting
	preparing := p.Phase == state.ManagedPreparing || p.Phase == state.ManagedLocating
	showError := p.Error != "" && p.Phase != state.ManagedRunning
	if !showError && !waiting && !preparing {
		return
	}
	bottom := homeBottom + s.dockHeight() + 14
	if presentation.Progress {
		bottom += deckHeight + deckGap
	}
	ui.Column().Key("managed-status").Style(style.Position(style.Absolute), style.Right(dockRight), style.Bottom(bottom), style.Width(actionWidth), style.Gap(8), style.Align(style.End)).Children(func() {
		if showError {
			ui.Box().Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(12)).
				Style(style.Background(albumBase)).Children(func() {
				ui.Text(localizedFeedback(p.Error)).Style(style.FontSize(12), style.TextColor(warning), style.LineHeight(1.5))
			})
		}
		if waiting {
			s.quietButton("login-reopen", Localize("打开登录窗口"), false).Style(style.Height(32), style.Radius(stationButtonRadius), style.AlignSelf(style.End)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.LoginReopen})
			})
		}
		if preparing {
			s.quietButton("managed-cancel", Localize("取消准备"), false).Style(style.Height(32), style.Radius(stationButtonRadius), style.AlignSelf(style.End)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.ManagedCancel})
			})
		}
	})
}
