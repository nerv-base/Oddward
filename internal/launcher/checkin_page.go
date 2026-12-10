// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// checkInPageData is a UI-thread projection of the check-in state. It carries
// no credential and no callback result: every action only dispatches an event.
type checkInPageData struct {
	AccountID   string
	RoleID      string
	Linked      bool
	NeedsRelink bool
	Loading     bool
	Loaded      bool
	LoadFailure state.CheckInFailure

	Auto    [state.CheckInKinds]bool
	Busy    [state.CheckInKinds]bool
	Phase   [state.CheckInKinds]state.CheckInPhase
	Result  [state.CheckInKinds]state.CheckInResult
	Detail  [state.CheckInKinds]string
	Failure [state.CheckInKinds]state.CheckInFailure
	At      [state.CheckInKinds]time.Time
	Confirm [state.CheckInKinds]bool

	StatusPhase   state.CheckInStatusPhase
	StatusFailure state.CheckInFailure
	Role          state.CheckInRole

	Now       time.Time
	OnSign    func(state.CheckInKind)
	OnConfirm func(state.CheckInKind, bool)
	OnRefresh func()
	OnStatus  func()
	OnRelink  func()
}

func checkInKindTitle(k state.CheckInKind) (title, caption string) {
	if k == state.CheckCommunity {
		return "社区签到", "塔吉多社区每日签到"
	}
	return "游戏签到", "《异环》每日游戏签到"
}

func (s *Shell) checkInQuietButton(key, label string, disabled bool) ui.Element {
	return s.quietButton(key, label, disabled).Style(style.Height(38), style.Radius(19), style.Padding(0, 16))
}

func (s *Shell) checkInPage(data checkInPageData) {
	c := ui.Current()
	width := c.Size().Get().Width
	bento := width >= 980 && data.Loaded && data.Linked && !data.NeedsRelink
	surface := s.pageSurface("feature-surface", style.RGBA(8, 11, 20, .54))
	surface.Children(func() {
		s.pageAura()
		ui.Column().Key("checkin-header").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(checkinInset), style.Top(checkinHeaderTop), style.Gap(6)).Children(func() {
			s.pageKicker("DAILY CHECK-IN")
			ui.Text("每日签到").Style(style.FontSize(checkinTextTitle), style.FontWeight(700))
			s.checkInSourceLine(data)
		})
		ui.ScrollView().Key("checkin-body").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(checkinInset), style.Top(checkinBodyTop), style.Bottom(checkinBottomInset)).Scrollbars(true).Children(func() {
			if bento {
				// Zero-scroll asymmetric 2-column Hethereau Bento:
				// Left 42%: Tall Holographic Citizen Pass + 2x2 Resource Telemetry.
				// Right 58%: Twin Sculptural Game & Community Check-in Pass Cards.
				ui.Row().Key("checkin-bento").Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
					ui.Column().Key("checkin-bento-left").Style(style.Grow(42), style.Basis(0), style.MinWidth(0)).Children(func() {
						s.checkInCitizenPass(data)
					})
					ui.Column().Key("checkin-bento-right").Style(style.Grow(58), style.Basis(0), style.MinWidth(0), style.Gap(16)).Children(func() {
						for k := 0; k < state.CheckInKinds; k++ {
							s.checkInTaskCard(data, state.CheckInKind(k))
						}
						ui.Row().Style(style.Width(style.Fill), style.Padding(10, 14), style.Radius(14), style.Background(style.RGBA(255, 255, 255, .04)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08)), style.Align(style.Center), style.Gap(8)).Children(func() {
							ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(s.toneText())).PassThrough(true)
							ui.Text("自动签到仅在主页点击「启动游戏」时触发，每项每日至多一次，不注册后台计划任务。").
								Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true), style.Shrink(1))
						})
					})
				})
				return
			}
			ui.Column().Key("checkin-body-column").Style(style.Width(style.Fill), style.Gap(checkinBodyGap)).Children(func() {
				if !data.Loaded {
					s.checkInLoadingCard(data)
					return
				}
				s.checkInAccountCard(data)
				if !data.Linked {
					return
				}
				ui.Row().Key("checkin-tasks").Style(style.Width(style.Fill), style.Gap(checkinCardGap), style.Align(style.Stretch)).Children(func() {
					for k := 0; k < state.CheckInKinds; k++ {
						s.checkInTaskCard(data, state.CheckInKind(k))
					}
				})
				s.checkInStatusCard(data)
			})
		})
	})
}

// checkInCitizenPass fuses the linked role identity banner and the live 2x2
// resource telemetry into one tall holographic pass on widescreen viewports.
func (s *Shell) checkInCitizenPass(data checkInPageData) {
	toneText := s.toneText()
	card := checkInAuraCard("checkin-account", s.tone()).Style(style.Grow(1), style.Gap(14))
	card.Label("游戏账号与塔吉多关联")
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
			s.roleAvatarBadge(data.Role.Name, 48)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
				role := data.RoleID
				if data.Role.Name != "" {
					role = data.Role.Name + " · " + data.RoleID
				}
				ui.Text("角色 "+role).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
				ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
					ui.Row().Style(style.Height(20), style.Padding(0, 8), style.Radius(10), style.Align(style.Center), style.Gap(5), style.Background(toneText.Alpha(.16)), style.BorderWidth(1), style.BorderColor(toneText.Alpha(.42))).Children(func() {
						ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Background(toneText))
						ui.Text("已关联塔吉多").Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(toneText), style.SingleLine(true))
					})
					mono("HETHEREAU // PASS", 9.5).Style(style.LetterSpacing(1.2), style.TextColor(pureWhite.Alpha(.34))).PassThrough(true)
				})
			})
			s.checkInQuietButton("checkin-refresh", "刷新状态", data.Loading).Style(style.Height(34), style.Padding(0, 12)).OnClick(func() { wishInvoke(data.OnRefresh) })
		})

		if data.Role.Server != "" || data.Role.Level > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				pill := func(text string, isMono bool) {
					ui.Row().Style(style.Height(22), style.Padding(0, 9), style.Radius(11), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09))).Children(func() {
						if isMono {
							mono(text, 11).Style(style.TextColor(paper.Alpha(.88)))
						} else {
							ui.Text(text).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
						}
					})
				}
				if data.Role.Level > 0 {
					pill(fmt.Sprintf("Lv.%d", data.Role.Level), true)
				}
				if data.Role.WorldLevel > 0 {
					pill(fmt.Sprintf("鉴别等级 %d", data.Role.WorldLevel), true)
				}
				if data.Role.Server != "" {
					pill(data.Role.Server, false)
				}
				if data.Role.LoginDays > 0 {
					pill(fmt.Sprintf("登录 %d 天", data.Role.LoginDays), true)
				}
			})
		}

		ui.Box().Style(style.Width(style.Fill), style.Height(1), ui.GradientFill(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: toneText.Alpha(.35), At: 0},
				{Color: pureWhite.Alpha(.10), At: .55},
				{Color: style.Transparent, At: 1},
			},
		})).PassThrough(true)

		// Integrated live Game Status / Telemetry block.
		ui.Column().Key("checkin-status").Label("游戏信息").Style(style.Width(style.Fill), style.Grow(1), style.Gap(10)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text("游戏信息").Style(style.FontSize(14), style.FontWeight(700), style.TextColor(paper))
				ui.Box().Style(style.Grow(1))
				ui.Text(s.checkInFetchedLine(data)).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
				s.checkInQuietButton("checkin-status-refresh", "刷新", data.StatusPhase == state.CheckStatusLoading || !data.Linked).Style(style.Height(30), style.Padding(0, 12)).OnClick(func() { wishInvoke(data.OnStatus) })
			})
			haveRole := data.Role.RoleID != "" || data.Role.Name != ""
			switch data.StatusPhase {
			case state.CheckStatusFailed:
				reason := checkInFailureText(data.StatusFailure)
				if reason == "" {
					reason = "请稍后再试"
				}
				line := "读取游戏信息失败 · " + reason
				if haveRole {
					line = "刷新失败 · " + reason + "；下面仍是上次获取的数值。"
				}
				ui.Text(line).Style(style.FontSize(12), style.TextColor(s.wishWarningColor()), style.LineHeight(1.5))
				if !haveRole {
					return
				}
			case state.CheckStatusReady:
				if !haveRole {
					return
				}
			default:
				ui.Text("尚未读取游戏信息。点「刷新」从塔吉多获取当前数值。").Style(style.FontSize(12.5), style.TextColor(muted))
				return
			}
			s.roleResourceGrid2x2(data.Role, toneText)
			if data.Role.CharCount > 0 || data.Role.AchievementTotal > 0 {
				var summary string
				if data.Role.CharCount > 0 {
					summary = fmt.Sprintf("已收集角色 %d", data.Role.CharCount)
				}
				if data.Role.AchievementTotal > 0 {
					if summary != "" {
						summary += " · "
					}
					summary += fmt.Sprintf("成就 %d/%d", data.Role.Achievement, data.Role.AchievementTotal)
				}
				ui.Row().Style(style.Width(style.Fill), style.Padding(7, 11), style.Radius(11), style.Background(style.RGBA(255, 255, 255, .04)), style.Align(style.Center)).Children(func() {
					ui.Text(summary).Style(style.FontSize(12), style.TextColor(paper.Alpha(.84)), style.SingleLine(true))
				})
			}
			ui.Box().Style(style.Grow(1))
			ui.Text("数值来自塔吉多；本性像素在首页显示恢复倒计时，备用体力与溢出数据未提供。").Style(style.FontSize(11), style.TextColor(muted), style.LineHeight(1.45))
		})
	})
}

// checkInCard is the shared optical crystalline card on check-in and game data pages.
func checkInCard(key string) ui.Element {
	return checkInAuraCard(key, style.Color{})
}

func checkInAuraCard(key string, aura style.Color) ui.Element {
	return ui.Column().Key(key).Style(style.Width(style.Fill), style.Radius(checkinCardRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -4, Color: style.RGBA(0, 0, 0, .30)}), style.Padding(checkinCardPadding), style.Gap(checkinSpaceMD)).Material(crystallineSurface{Aura: aura})

}

func (s *Shell) checkInSourceLine(data checkInPageData) {
	toneText := s.toneText()
	now := data.Now
	if now.IsZero() {
		now = s.now
	}
	line := "尚未关联塔吉多"
	switch {
	case data.Linked:
		line = ""
	case data.AccountID != "":
		line = "未关联塔吉多"
	}
	if data.Loaded {
		if line != "" {
			line += " · "
		}
		line += "今日 " + now.In(time.Local).Format("2006-01-02")
	}
	ui.Row().Key("checkin-source").Style(style.Gap(checkinSpaceSM), style.Align(style.Center)).Children(func() {
		dot := muted
		if data.Linked {
			dot = toneText
		}
		ui.Box().Style(style.Width(checkinSourceDotSize), style.Height(checkinSourceDotSize), style.Radius(checkinSourceDotSize/2), style.Background(dot))
		ui.Text(line).Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(line)
		if data.LoadFailure != state.CheckInFailureNone {
			note := "上次读取失败：" + checkInFailureText(data.LoadFailure)
			ui.Text("· "+note).Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(note)
		}
	})
}

func (s *Shell) checkInLoadingCard(data checkInPageData) {
	card := checkInCard("checkin-loading")
	card.Children(func() {
		title, body := "正在读取塔吉多状态", "读取完成后会显示账号、今日签到结果和游戏信息。"
		if data.LoadFailure != state.CheckInFailureNone {
			title, body = "无法读取签到状态", checkInFailureText(data.LoadFailure)
		}
		ui.Text(title).Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
		ui.Text(body).Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
		if data.LoadFailure != state.CheckInFailureNone {
			s.checkInQuietButton("checkin-retry", "重试读取", false).Style(style.AlignSelf(style.Start)).OnClick(func() { wishInvoke(data.OnRefresh) })
		}
	})
}

func (s *Shell) checkInAccountCard(data checkInPageData) {
	toneText := s.toneText()
	if data.Linked && !data.NeedsRelink {
		// Holographic Hethereau Citizen Pass banner when linked and healthy.
		card := checkInAuraCard("checkin-account", s.tone())
		card.Label("游戏账号与塔吉多关联")
		card.Style(style.Padding(16, 20), style.Gap(0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14)).Children(func() {
				s.roleAvatarBadge(data.Role.Name, 46)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						role := data.RoleID
						if data.Role.Name != "" {
							role = data.Role.Name + " · " + data.RoleID
						}
						ui.Text("角色 "+role).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
						ui.Row().Style(style.Height(22), style.Padding(0, 10), style.Radius(11), style.Align(style.Center), style.Gap(5), style.Background(toneText.Alpha(.16)), style.BorderWidth(1), style.BorderColor(toneText.Alpha(.42))).Children(func() {
							ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(toneText), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 6, Spread: 0, Color: toneText.Alpha(.75)}))
							ui.Text("已关联塔吉多").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(toneText), style.SingleLine(true))
						})
					})
					if data.Role.Server != "" || data.Role.Level > 0 {
						ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
							badge := func(text string) {
								ui.Row().Style(style.Height(20), style.Padding(0, 8), style.Radius(10), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09))).Children(func() {
									mono(text, 11).Style(style.TextColor(paper.Alpha(.84)))
								})
							}
							if data.Role.Level > 0 {
								badge(fmt.Sprintf("Lv.%d", data.Role.Level))
							}
							if data.Role.WorldLevel > 0 {
								badge(fmt.Sprintf("鉴别等级 %d", data.Role.WorldLevel))
							}
							if data.Role.Server != "" {
								ui.Row().Style(style.Height(20), style.Padding(0, 8), style.Radius(10), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09))).Children(func() {
									ui.Text(data.Role.Server).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
								})
							}
						})
					}
				})
				mono("HETHEREAU // PASS", 10).Style(style.LetterSpacing(1.4), style.TextColor(pureWhite.Alpha(.34))).PassThrough(true)
				s.checkInQuietButton("checkin-refresh", "刷新状态", data.Loading).OnClick(func() { wishInvoke(data.OnRefresh) })
			})
		})
		return
	}
	card := checkInCard("checkin-account")
	card.Label("游戏账号与塔吉多关联")
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM)).Children(func() {
			dot := muted
			label := "未关联塔吉多"
			if data.Linked && data.NeedsRelink {
				dot = warning
				label = "塔吉多关联已失效"
			}
			ui.Box().Style(style.Width(checkinSourceDotSize), style.Height(checkinSourceDotSize), style.Radius(checkinSourceDotSize/2), style.Background(dot))
			ui.Text(label).Style(style.FontSize(checkinTextBody), style.TextColor(paper))
			ui.Box().Style(style.Grow(1))
			if data.Linked {
				s.checkInQuietButton("checkin-refresh", "刷新状态", data.Loading).OnClick(func() { wishInvoke(data.OnRefresh) })
			}
		})
		switch {
		case data.Linked:
			role := data.RoleID
			if data.Role.Name != "" {
				role = data.Role.Name + " · " + data.RoleID
			}
			ui.Text("角色 "+role).Style(style.FontSize(checkinTextHelp), style.FontWeight(600), style.SingleLine(true), style.Shrink(1))
			ui.Text("这条关联已失效，本地记录仍然保留；重新关联后才能签到。").
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			s.accentButton("checkin-relink", "重新关联").Disabled(data.Loading).Style(style.AlignSelf(style.Start)).OnClick(func() { wishInvoke(data.OnRelink) })
		case data.AccountID == "":
			ui.Text("还没有已保存的游戏账号").Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
			ui.Text("启动游戏并在登录窗口勾选「在此设备保存账号」，回来就能关联塔吉多。").
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			if s.Model.NormalMode {
				s.accentButton("checkin-start-game", "启动游戏并保存账号").Style(style.AlignSelf(style.Start)).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.Navigate, Page: state.Home})
					s.Dispatch(state.Event{Kind: state.Primary})
				})
			}
		default:
			ui.Text("关联塔吉多后即可签到").Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
			ui.Text("关联会复用已保存的游戏账号直接完成，无需短信；也可以改用短信登录。关联会顶掉手机上已登录的塔吉多。").Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			s.accentButton("checkin-relink", "去关联塔吉多").Style(style.AlignSelf(style.Start)).OnClick(func() { wishInvoke(data.OnRelink) })
		}
	})
}

func (s *Shell) roleAvatarBadge(roleName string, size float32) {
	initial := "?"
	if runes := []rune(roleName); len(runes) > 0 {
		initial = string(runes[0])
	}
	toneText := s.toneText()
	outer := size + 8
	wrap := ui.Box().Style(style.Width(outer), style.Height(outer), style.Justify(style.Center), style.Align(style.Center))
	wrap.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if !pt.Preferences().HighContrast {
			paintAnomalyRingAccent(pt, r, toneText.Alpha(.70), pureWhite.Alpha(.92))
		}
	})
	wrap.Children(func() {
		if s.RoleAvatar != nil {
			ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Overflow(style.Clip)).Children(func() {
				ui.Image(s.RoleAvatar).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true).Label("角色头像")
			})
			return
		}
		ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Background(s.tone()), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.28))).Children(func() {
			ui.Text(initial).Style(style.FontSize(size*.40), style.FontWeight(700), style.TextColor(s.onTone()), style.SingleLine(true))
		})
	})
}

func (s *Shell) checkInPhaseText(data checkInPageData, k state.CheckInKind) (string, style.Color) {
	warn := s.wishWarningColor()
	switch data.Phase[k] {
	case state.CheckInSigning:
		return "提交中", s.toneText()
	case state.CheckInDone:
		return "已完成", wishPityGreen
	case state.CheckInFailed:
		return "失败", warn
	case state.CheckInUnknown:
		return "待核实", warn
	case state.CheckInUnlinked:
		return "未关联", muted
	}
	if data.NeedsRelink {
		return "需重新关联", warn
	}
	return "未签到", muted
}

func (s *Shell) checkInChip(text string, color style.Color) {
	ui.Row().Style(style.Height(checkinChipHeight), style.Padding(0, checkinChipPadding), style.Radius(checkinChipRadius), style.Background(color.Alpha(.15)), style.BorderWidth(checkinHairlineWidth), style.BorderColor(color.Alpha(.45)), style.Align(style.Center), style.Gap(6)).
		Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(color), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 8, Spread: 0, Color: color.Alpha(.75)}))
			ui.Text(text).Style(style.FontSize(checkinTextCaption), style.FontWeight(600), style.TextColor(color.Mix(pureWhite, .16)), style.SingleLine(true))
		})
}

func (s *Shell) checkInDetailLine(data checkInPageData, k state.CheckInKind) (string, style.Color, bool) {
	warn := s.wishWarningColor()
	switch data.Phase[k] {
	case state.CheckInSigning:
		return "正在提交签到，请稍候…", paper, false
	case state.CheckInDone:
		detail := "今日签到已完成"
		if data.Detail[k] != "" {
			detail += " · " + data.Detail[k]
		}
		if !data.At[k].IsZero() {
			detail += " · " + data.At[k].In(time.Local).Format("15:04")
		}
		return detail, muted, false
	case state.CheckInFailed:
		detail := data.Detail[k]
		if detail == "" {
			detail = checkInFailureText(data.Failure[k])
		}
		if detail == "" {
			detail = "请稍后再试"
		}
		return detail, warn, true
	case state.CheckInUnknown:
		if data.Confirm[k] {
			return "上次结果未确认，再次提交可能重复记入；服务器确认前请先刷新状态。", warn, true
		}
		return "结果待核实：请求可能已经送达服务器。请稍后刷新状态确认，Oddward 不会自动重试。", warn, true
	case state.CheckInUnlinked:
		return "关联塔吉多后才能签到。", muted, false
	}
	if data.Detail[k] != "" {
		return "本地记录：" + data.Detail[k], muted, false
	}
	return "今日尚未签到。", muted, false
}

func (s *Shell) checkInActionLabel(data checkInPageData, k state.CheckInKind) (string, bool) {
	switch {
	case !data.Linked || data.NeedsRelink:
		return "签到", true
	case data.Busy[k]:
		return "签到中…", true
	case data.Phase[k] == state.CheckInSigning:
		return "签到中…", true
	case data.Phase[k] == state.CheckInDone:
		return "今日已签到", true
	case data.Phase[k] == state.CheckInUnknown && data.Confirm[k]:
		return "确认提交", false
	case data.Phase[k] == state.CheckInUnknown:
		return "重新提交", false
	}
	return "签到", false
}

func (s *Shell) checkInTaskCard(data checkInPageData, k state.CheckInKind) {
	title, caption := checkInKindTitle(k)
	key, icon := "checkin-game", "\uE9D8"
	cardAura := s.tone()
	if k == state.CheckCommunity {
		key, icon = "checkin-community", "\uE787"
		cardAura = accentCompanion(s.tone())
	}
	iconTone := accentReadable(cardAura)
	card := checkInAuraCard(key, cardAura)
	card.Label(title).Style(style.Height(checkinTaskHeight), style.Gap(10))
	card.Children(func() {
		// Whisper cropped orbital watermark anchored in the lower-right corner.
		ui.Box().Style(style.Position(style.Absolute), style.Right(-28), style.Bottom(-34), style.Width(118), style.Height(118)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
			if !pt.Preferences().HighContrast {
				paintAnomalyRingAccent(pt, r, cardAura.Alpha(.16), cardAura.Alpha(.32))
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Row().Style(style.Width(38), style.Height(38), style.Radius(13), style.Justify(style.Center), style.Align(style.Center), style.Background(cardAura.Alpha(.14)), style.BorderWidth(1), style.BorderColor(cardAura.Alpha(.34)), style.TextColor(iconTone)).Children(func() {
				glyph(icon, 18)
			})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(2)).Children(func() {
				ui.Text(title).Style(style.FontSize(checkinTextHelp), style.FontWeight(700))
				ui.Text(caption).Style(style.FontSize(checkinTextCaption), style.TextColor(muted))
			})
			text, color := s.checkInPhaseText(data, k)
			s.checkInChip(text, color)
		})
		detail, color, _ := s.checkInDetailLine(data, k)
		ui.Text(detail).Style(style.FontSize(checkinTextBody), style.TextColor(color), style.LineHeight(1.55))
		ui.Box().Style(style.Grow(1))
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM)).Children(func() {
			label, disabled := s.checkInActionLabel(data, k)
			var button ui.Element
			if !disabled && data.Phase[k] != state.CheckInUnknown {
				button = s.accentButton(key+"-sign", label).Style(style.Height(38), style.Radius(19), style.Padding(0, 18))
			} else {
				button = s.checkInQuietButton(key+"-sign", label, disabled)
			}
			switch {
			case data.Phase[k] == state.CheckInUnknown && data.Confirm[k]:
				button.OnClick(func() { checkInInvokeSign(data.OnSign, k) })
				cancel := s.checkInQuietButton(key+"-cancel", "取消", false)
				cancel.OnClick(func() { checkInInvokeConfirm(data.OnConfirm, k, false) })
			case data.Phase[k] == state.CheckInUnknown:
				button.OnClick(func() { checkInInvokeConfirm(data.OnConfirm, k, true) })
			default:
				button.OnClick(func() { checkInInvokeSign(data.OnSign, k) })
			}
			ui.Box().Style(style.Grow(1))
			caption := ui.Text("启动游戏时自动").Style(style.FontSize(12), style.TextColor(muted)).Label(title + " · 启动游戏时自动")
			s.preferenceSwitchFor("checkin-auto-"+kindKey(k), caption, data.Auto[k], !data.Linked || data.NeedsRelink, func(on bool) state.Event {
				return state.Event{Kind: state.CheckInAutoToggle, Check: state.CheckInPayload{Kind: k, Enabled: on}}
			})
		})
	})
}

func checkInInvokeSign(fn func(state.CheckInKind), k state.CheckInKind) {
	if fn != nil {
		fn(k)
	}
}

func checkInInvokeConfirm(fn func(state.CheckInKind, bool), k state.CheckInKind, armed bool) {
	if fn != nil {
		fn(k, armed)
	}
}

func kindKey(k state.CheckInKind) string {
	if k == state.CheckCommunity {
		return "community"
	}
	return "game"
}

func (s *Shell) checkInStatusCard(data checkInPageData) {
	toneText := s.toneText()
	card := checkInCard("checkin-status").Style(style.Gap(checkinStatusGap))
	card.Label("游戏信息")
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM)).Children(func() {
			ui.Text("游戏信息").Style(style.FontSize(checkinTextHelp), style.FontWeight(700))
			ui.Box().Style(style.Grow(1))
			ui.Text(s.checkInFetchedLine(data)).Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.SingleLine(true))
			s.checkInQuietButton("checkin-status-refresh", "刷新", data.StatusPhase == state.CheckStatusLoading || !data.Linked).Style(style.Height(34)).OnClick(func() { wishInvoke(data.OnStatus) })
		})
		haveRole := data.Role.RoleID != "" || data.Role.Name != ""
		switch data.StatusPhase {
		case state.CheckStatusFailed:
			reason := checkInFailureText(data.StatusFailure)
			if reason == "" {
				reason = "请稍后再试"
			}
			line := "读取游戏信息失败 · " + reason
			if haveRole {
				line = "刷新失败 · " + reason + "；下面仍是上次获取的数值。"
			}
			ui.Text(line).Style(style.FontSize(checkinTextBody), style.TextColor(s.wishWarningColor()), style.LineHeight(wishBodyLineHeight))
			if !haveRole {
				return
			}
		case state.CheckStatusReady:
			if !haveRole {
				return
			}
		default:
			ui.Text("尚未读取游戏信息。点「刷新」从塔吉多获取当前数值。").Style(style.FontSize(checkinTextBody), style.TextColor(muted))
			return
		}
		role := data.Role
		s.roleResourceGrid(role, toneText)
		secondary := fmt.Sprintf("角色等级 %d · 鉴别等级 %d · 登录 %d 天 · 角色 %d", role.Level, role.WorldLevel, role.LoginDays, role.CharCount)
		if role.Server != "" {
			secondary += " · " + role.Server
		}
		if role.AchievementTotal > 0 {
			secondary += fmt.Sprintf(" · 成就 %d/%d", role.Achievement, role.AchievementTotal)
		}
		ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .04)), style.Align(style.Center)).Children(func() {
			ui.Text(secondary).Style(style.FontSize(checkinTextBody), style.TextColor(paper.Alpha(.84)), style.SingleLine(true), style.Shrink(1)).Tooltip(secondary)
		})
		ui.Text("数值来自塔吉多；本性像素在首页显示恢复倒计时，备用体力与溢出数据未提供。").Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.5))
	})
}

func (s *Shell) roleResourceGrid(role state.CheckInRole, toneText style.Color) {
	c := ui.Current()
	tileBg := func() style.Color {
		prefs := c.Preferences()
		if prefs.HighContrast || prefs.ReduceTransparency {
			return s.theme.SurfaceHover
		}
		return style.RGBA(255, 255, 255, .048)
	}
	companion := accentReadable(accentCompanion(s.tone()))

	orbitalTile := func(label string, icon *ui.Bitmap, fallbackGlyph string, current, maxVal int, gaugeColor style.Color) {
		ratio := float32(0)
		has := maxVal > 0
		if has {
			ratio = min(max(float32(current)/float32(maxVal), 0), 1)
		}
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(12, 14), style.Radius(15), style.Overflow(style.Clip), style.Background(tileBg), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Align(style.Center), style.Gap(12)).Children(func() {
			// Glowing orbital ring meter wrapping the bundled official icon.
			ui.Row().Style(style.Width(46), style.Height(46), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
				paintOrbitalGauge(pt, r, ratio, 2.6, style.RGBA(255, 255, 255, .12), gaugeColor, has && ratio > 0)
			}).Children(func() {
				if icon != nil {
					ui.Image(icon).Fit(ui.Contain).Style(style.Width(22), style.Height(22)).PassThrough(true)
				} else if fallbackGlyph != "" {
					ui.Box().Style(style.TextColor(gaugeColor)).Children(func() { glyph(fallbackGlyph, 16) })
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(label).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
				if has {
					ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
						mono(fmt.Sprintf("%d", current), 22).Style(style.FontWeight(700), style.TextColor(paper))
						mono(fmt.Sprintf("/ %d", maxVal), 12).Style(style.TextColor(muted))
					})
				} else {
					mono("—", 22).Style(style.FontWeight(700), style.TextColor(paper))
				}
			})
		})
	}

	segmentedTile := func(label, fallbackGlyph, bigVal, suffix string, filled, total int, gaugeColor style.Color) {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(12, 14), style.Radius(15), style.Overflow(style.Clip), style.Background(tileBg), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Box().Style(style.TextColor(gaugeColor)).Children(func() { glyph(fallbackGlyph, 14) })
				ui.Text(label).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
				mono(bigVal, 22).Style(style.FontWeight(700), style.TextColor(paper))
				mono(suffix, 12).Style(style.TextColor(muted))
			})
			segmentedGauge(filled, total, gaugeColor)
		})
	}

	dayCells := min(max(role.DayValue/25, 0), 4)
	if role.DayValue > 0 && dayCells == 0 {
		dayCells = 1
	}
	weekCells := min(max(role.WeekRemain, 0), 3)
	ui.Row().Style(style.Width(style.Fill), style.Gap(checkinStatGap), style.Align(style.Stretch)).Children(func() {
		orbitalTile("本性像素", s.StaminaIcon, "\uE9D8", role.Stamina, role.StaminaMax, toneText)
		orbitalTile("都市活力", s.CityStaminaIcon, "\uE9D7", role.CityStamina, role.CityStaminaMax, companion)
		segmentedTile("今日活跃度", "\uE787", fmt.Sprintf("%d", role.DayValue), "/ 100", dayCells, 4, wishPityGreen)
		segmentedTile("周本剩余", "\uE895", fmt.Sprintf("%d", role.WeekRemain), "/ 3次", weekCells, 3, style.Hex("#F5C451"))
	})
}

// roleResourceGrid2x2 arranges the same four telemetry tiles in a 2x2 Bento
// matrix inside the left Citizen Pass column on the Check-in page.
func (s *Shell) roleResourceGrid2x2(role state.CheckInRole, toneText style.Color) {
	c := ui.Current()
	tileBg := func() style.Color {
		prefs := c.Preferences()
		if prefs.HighContrast || prefs.ReduceTransparency {
			return s.theme.SurfaceHover
		}
		return style.RGBA(255, 255, 255, .048)
	}
	companion := accentReadable(accentCompanion(s.tone()))
	orbitalTile := func(label string, icon *ui.Bitmap, fallbackGlyph string, current, maxVal int, gaugeColor style.Color) {
		ratio := float32(0)
		has := maxVal > 0
		if has {
			ratio = min(max(float32(current)/float32(maxVal), 0), 1)
		}
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(11, 12), style.Radius(14), style.Overflow(style.Clip), style.Background(tileBg), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Row().Style(style.Width(42), style.Height(42), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
				paintOrbitalGauge(pt, r, ratio, 2.4, style.RGBA(255, 255, 255, .12), gaugeColor, has && ratio > 0)
			}).Children(func() {
				if icon != nil {
					ui.Image(icon).Fit(ui.Contain).Style(style.Width(20), style.Height(20)).PassThrough(true)
				} else if fallbackGlyph != "" {
					ui.Box().Style(style.TextColor(gaugeColor)).Children(func() { glyph(fallbackGlyph, 15) })
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(label).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
				if has {
					ui.Row().Style(style.Align(style.Center), style.Gap(3)).Children(func() {
						mono(fmt.Sprintf("%d", current), 19).Style(style.FontWeight(700), style.TextColor(paper))
						mono(fmt.Sprintf("/ %d", maxVal), 11).Style(style.TextColor(muted))
					})
				} else {
					mono("—", 19).Style(style.FontWeight(700), style.TextColor(paper))
				}
			})
		})
	}
	segmentedTile := func(label, fallbackGlyph, bigVal, suffix string, filled, total int, gaugeColor style.Color) {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(11, 12), style.Radius(14), style.Overflow(style.Clip), style.Background(tileBg), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Gap(7)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Box().Style(style.TextColor(gaugeColor)).Children(func() { glyph(fallbackGlyph, 13) })
				ui.Text(label).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(3)).Children(func() {
				mono(bigVal, 19).Style(style.FontWeight(700), style.TextColor(paper))
				mono(suffix, 11).Style(style.TextColor(muted))
			})
			segmentedGauge(filled, total, gaugeColor)
		})
	}
	dayCells := min(max(role.DayValue/25, 0), 4)
	if role.DayValue > 0 && dayCells == 0 {
		dayCells = 1
	}
	weekCells := min(max(role.WeekRemain, 0), 3)
	ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Stretch)).Children(func() {
			orbitalTile("本性像素", s.StaminaIcon, "\uE9D8", role.Stamina, role.StaminaMax, toneText)
			orbitalTile("都市活力", s.CityStaminaIcon, "\uE9D7", role.CityStamina, role.CityStaminaMax, companion)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Stretch)).Children(func() {
			segmentedTile("今日活跃度", "\uE787", fmt.Sprintf("%d", role.DayValue), "/ 100", dayCells, 4, wishPityGreen)
			segmentedTile("周本剩余", "\uE895", fmt.Sprintf("%d", role.WeekRemain), "/ 3次", weekCells, 3, style.Hex("#F5C451"))
		})
	})
}

func (s *Shell) checkInFetchedLine(data checkInPageData) string {
	if data.Role.FetchedAt.IsZero() {
		return "尚未获取"
	}
	stamp := data.Role.FetchedAt.In(time.Local).Format("01-02 15:04")
	switch data.StatusPhase {
	case state.CheckStatusReady:
		return "获取于 " + stamp
	case state.CheckStatusFailed:
		if data.Role.RoleID == "" && data.Role.Name == "" {
			return "尚未获取"
		}
		return "显示上次获取 " + stamp
	}
	return "尚未获取"
}

// checkInStat draws one exploration district tile with a mini orbital meter.
func (s *Shell) checkInStat(label string, value, maxVal int, tone style.Color) {
	text := "—"
	ratio := float32(0)
	pct := ""
	if maxVal > 0 {
		text = fmt.Sprintf("%d / %d", value, maxVal)
		ratio = min(max(float32(value)/float32(maxVal), 0), 1)
		pct = fmt.Sprintf("%.0f%%", ratio*100)
	}
	ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(12, 14), style.Radius(15), style.Background(style.RGBA(255, 255, 255, .048)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
			paintOrbitalGauge(pt, r, ratio, 2.4, style.RGBA(255, 255, 255, .12), tone, maxVal > 0 && ratio > 0)
		}).Children(func() {
			if pct != "" {
				mono(pct, 10.5).Style(style.FontWeight(700), style.TextColor(paper))
			}
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true), style.Grow(1))
				mono(text, 12).Style(style.FontWeight(600), style.TextColor(muted))
			})
			progressTrack(ratio, checkinMeterHeight, tone)
		})
	})
}
