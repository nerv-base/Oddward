// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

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

func (s *Shell) checkInQuietButton(c *ui.Context, key, label string, disabled bool) ui.Element {
	return s.quietButton(c, key, label, disabled).Height(38).Radius(19).Padding(0, 16)
}

func (s *Shell) checkInPage(c *ui.Context, data checkInPageData) {
	width, _ := c.Size()
	bento := width >= 980 && data.Loaded && data.Linked && !data.NeedsRelink
	surface := s.pageSurface(c, "feature-surface", ui.RGBA(8, 11, 20, .54))
	surface.Children(func() {
		s.pageAura(c)
		ui.Column(c.Key("checkin-header")).Absolute().Left(contentLeft).Right(checkinInset).Top(checkinHeaderTop).Gap(6).Children(func() {
			s.pageKicker(c, "DAILY CHECK-IN")
			ui.Text(c, "每日签到").FontSize(checkinTextTitle).FontWeight(700)
			s.checkInSourceLine(c, data)
		})
		ui.Scroll(c.Key("checkin-body")).Absolute().Left(contentLeft).Right(checkinInset).Top(checkinBodyTop).Bottom(checkinBottomInset).Scrollbars(true).Children(func() {
			if bento {
				// Zero-scroll asymmetric 2-column Hethereau Bento:
				// Left 42%: Tall Holographic Citizen Pass + 2x2 Resource Telemetry.
				// Right 58%: Twin Sculptural Game & Community Check-in Pass Cards.
				ui.Row(c.Key("checkin-bento")).FillWidth().Gap(18).AlignItems(ui.Stretch).Children(func() {
					ui.Column(c.Key("checkin-bento-left")).Grow(42).Basis(0).MinWidth(0).Children(func() {
						s.checkInCitizenPass(c, data)
					})
					ui.Column(c.Key("checkin-bento-right")).Grow(58).Basis(0).MinWidth(0).Gap(16).Children(func() {
						for k := 0; k < state.CheckInKinds; k++ {
							s.checkInTaskCard(c, data, state.CheckInKind(k))
						}
						ui.Row(c).FillWidth().Padding(10, 14).Radius(14).
							Background(ui.RGBA(255, 255, 255, .04)).Border(1, ui.RGBA(255, 255, 255, .08)).
							AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Box(c).Size(6, 6).Radius(3).Background(s.toneText()).PassThrough()
							ui.Text(c, "自动签到仅在主页点击「启动游戏」时触发，每项每日至多一次，不注册后台计划任务。").
								FontSize(12).TextColor(muted).SingleLine().Shrink(1)
						})
					})
				})
				return
			}
			ui.Column(c.Key("checkin-body-column")).FillWidth().Gap(checkinBodyGap).Children(func() {
				if !data.Loaded {
					s.checkInLoadingCard(c, data)
					return
				}
				s.checkInAccountCard(c, data)
				if !data.Linked {
					return
				}
				ui.Row(c.Key("checkin-tasks")).FillWidth().Gap(checkinCardGap).AlignItems(ui.Stretch).Children(func() {
					for k := 0; k < state.CheckInKinds; k++ {
						s.checkInTaskCard(c, data, state.CheckInKind(k))
					}
				})
				s.checkInStatusCard(c, data)
			})
		})
	})
}

// checkInCitizenPass fuses the linked role identity banner and the live 2x2
// resource telemetry into one tall holographic pass on widescreen viewports.
func (s *Shell) checkInCitizenPass(c *ui.Context, data checkInPageData) {
	toneText := s.toneText()
	card := checkInAuraCard(c, "checkin-account", s.tone()).Grow(1).Gap(14)
	card.Label("游戏账号与塔吉多关联")
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			s.roleAvatarBadge(c, data.Role.Name, 48)
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				role := data.RoleID
				if data.Role.Name != "" {
					role = data.Role.Name + " · " + data.RoleID
				}
				ui.Text(c, "角色 "+role).FontSize(16).FontWeight(700).TextColor(paper).SingleLine().Shrink(1)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Row(c).Height(20).Padding(0, 8).Radius(10).AlignItems(ui.Center).Gap(5).
						Background(toneText.Alpha(.16)).Border(1, toneText.Alpha(.42)).Children(func() {
						ui.Box(c).Size(5, 5).Radius(2.5).Background(toneText)
						ui.Text(c, "已关联塔吉多").FontSize(10.5).FontWeight(600).TextColor(toneText).SingleLine()
					})
					mono(c, "HETHEREAU // PASS", 9.5).LetterSpacing(1.2).TextColor(pureWhite.Alpha(.34)).PassThrough()
				})
			})
			s.checkInQuietButton(c, "checkin-refresh", "刷新状态", data.Loading).Height(34).Padding(0, 12).OnClick(func() { wishInvoke(data.OnRefresh) })
		})

		if data.Role.Server != "" || data.Role.Level > 0 {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				pill := func(text string, isMono bool) {
					ui.Row(c).Height(22).Padding(0, 9).Radius(11).AlignItems(ui.Center).
						Background(ui.RGBA(255, 255, 255, .06)).Border(1, ui.RGBA(255, 255, 255, .09)).Children(func() {
						if isMono {
							mono(c, text, 11).TextColor(paper.Alpha(.88))
						} else {
							ui.Text(c, text).FontSize(11).TextColor(muted).SingleLine()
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

		ui.Box(c).FillWidth().Height(1).PassThrough().LinearGradient(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: toneText.Alpha(.35), At: 0},
				{Color: pureWhite.Alpha(.10), At: .55},
				{Color: ui.Transparent, At: 1},
			},
		})

		// Integrated live Game Status / Telemetry block.
		ui.Column(c.Key("checkin-status")).Label("游戏信息").FillWidth().Grow(1).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "游戏信息").FontSize(14).FontWeight(700).TextColor(paper)
				ui.Box(c).Grow(1)
				ui.Text(c, s.checkInFetchedLine(data)).FontSize(11).TextColor(muted).SingleLine()
				s.checkInQuietButton(c, "checkin-status-refresh", "刷新", data.StatusPhase == state.CheckStatusLoading || !data.Linked).Height(30).Padding(0, 12).OnClick(func() { wishInvoke(data.OnStatus) })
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
				ui.Text(c, line).FontSize(12).TextColor(s.wishWarningColor()).LineHeight(1.5)
				if !haveRole {
					return
				}
			case state.CheckStatusReady:
				if !haveRole {
					return
				}
			default:
				ui.Text(c, "尚未读取游戏信息。点「刷新」从塔吉多获取当前数值。").FontSize(12.5).TextColor(muted)
				return
			}
			s.roleResourceGrid2x2(c, data.Role, toneText)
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
				ui.Row(c).FillWidth().Padding(7, 11).Radius(11).Background(ui.RGBA(255, 255, 255, .04)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, summary).FontSize(12).TextColor(paper.Alpha(.84)).SingleLine()
				})
			}
			ui.Box(c).Grow(1)
			ui.Text(c, "数值来自塔吉多；本性像素在首页显示恢复倒计时，备用体力与溢出数据未提供。").FontSize(11).TextColor(muted).LineHeight(1.45)
		})
	})
}

// checkInCard is the shared optical crystalline card on check-in and game data pages.
func checkInCard(c *ui.Context, key string) ui.Element {
	return checkInAuraCard(c, key, ui.Color{})
}

func checkInAuraCard(c *ui.Context, key string, aura ui.Color) ui.Element {
	return ui.Column(c.Key(key)).FillWidth().Radius(checkinCardRadius).Clip().
		Material(crystallineSurface{Aura: aura}).
		Shadow(0, 14, 34, -4, ui.RGBA(0, 0, 0, .30)).
		Padding(checkinCardPadding).Gap(checkinSpaceMD)
}

func (s *Shell) checkInSourceLine(c *ui.Context, data checkInPageData) {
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
	ui.Row(c.Key("checkin-source")).Gap(checkinSpaceSM).AlignItems(ui.Center).Children(func() {
		dot := muted
		if data.Linked {
			dot = toneText
		}
		ui.Box(c).Size(checkinSourceDotSize, checkinSourceDotSize).Radius(checkinSourceDotSize / 2).Background(dot)
		ui.Text(c, line).FontSize(checkinTextBody).TextColor(muted).SingleLine().Shrink(1).Tooltip(line)
		if data.LoadFailure != state.CheckInFailureNone {
			note := "上次读取失败：" + checkInFailureText(data.LoadFailure)
			ui.Text(c, "· "+note).FontSize(checkinTextCaption).TextColor(muted).SingleLine().Shrink(1).Tooltip(note)
		}
	})
}

func (s *Shell) checkInLoadingCard(c *ui.Context, data checkInPageData) {
	card := checkInCard(c, "checkin-loading")
	card.Children(func() {
		title, body := "正在读取塔吉多状态", "读取完成后会显示账号、今日签到结果和游戏信息。"
		if data.LoadFailure != state.CheckInFailureNone {
			title, body = "无法读取签到状态", checkInFailureText(data.LoadFailure)
		}
		ui.Text(c, title).FontSize(checkinTextHelp).FontWeight(600)
		ui.Text(c, body).FontSize(checkinTextBody).TextColor(muted).LineHeight(wishBodyLineHeight)
		if data.LoadFailure != state.CheckInFailureNone {
			s.checkInQuietButton(c, "checkin-retry", "重试读取", false).AlignSelf(ui.Start).OnClick(func() { wishInvoke(data.OnRefresh) })
		}
	})
}

func (s *Shell) checkInAccountCard(c *ui.Context, data checkInPageData) {
	toneText := s.toneText()
	if data.Linked && !data.NeedsRelink {
		// Holographic Hethereau Citizen Pass banner when linked and healthy.
		card := checkInAuraCard(c, "checkin-account", s.tone())
		card.Label("游戏账号与塔吉多关联")
		card.Padding(16, 20).Gap(0).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				s.roleAvatarBadge(c, data.Role.Name, 46)
				ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						role := data.RoleID
						if data.Role.Name != "" {
							role = data.Role.Name + " · " + data.RoleID
						}
						ui.Text(c, "角色 "+role).FontSize(16).FontWeight(700).TextColor(paper).SingleLine().Shrink(1)
						ui.Row(c).Height(22).Padding(0, 10).Radius(11).AlignItems(ui.Center).Gap(5).
							Background(toneText.Alpha(.16)).Border(1, toneText.Alpha(.42)).Children(func() {
							ui.Box(c).Size(6, 6).Radius(3).Background(toneText).Shadow(0, 0, 6, 0, toneText.Alpha(.75))
							ui.Text(c, "已关联塔吉多").FontSize(11).FontWeight(600).TextColor(toneText).SingleLine()
						})
					})
					if data.Role.Server != "" || data.Role.Level > 0 {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							badge := func(text string) {
								ui.Row(c).Height(20).Padding(0, 8).Radius(10).AlignItems(ui.Center).
									Background(ui.RGBA(255, 255, 255, .06)).Border(1, ui.RGBA(255, 255, 255, .09)).Children(func() {
									mono(c, text, 11).TextColor(paper.Alpha(.84))
								})
							}
							if data.Role.Level > 0 {
								badge(fmt.Sprintf("Lv.%d", data.Role.Level))
							}
							if data.Role.WorldLevel > 0 {
								badge(fmt.Sprintf("鉴别等级 %d", data.Role.WorldLevel))
							}
							if data.Role.Server != "" {
								ui.Row(c).Height(20).Padding(0, 8).Radius(10).AlignItems(ui.Center).
									Background(ui.RGBA(255, 255, 255, .06)).Border(1, ui.RGBA(255, 255, 255, .09)).Children(func() {
									ui.Text(c, data.Role.Server).FontSize(11).TextColor(muted).SingleLine()
								})
							}
						})
					}
				})
				mono(c, "HETHEREAU // PASS", 10).LetterSpacing(1.4).TextColor(pureWhite.Alpha(.34)).PassThrough()
				s.checkInQuietButton(c, "checkin-refresh", "刷新状态", data.Loading).OnClick(func() { wishInvoke(data.OnRefresh) })
			})
		})
		return
	}
	card := checkInCard(c, "checkin-account")
	card.Label("游戏账号与塔吉多关联")
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(checkinSpaceSM).Children(func() {
			dot := muted
			label := "未关联塔吉多"
			if data.Linked && data.NeedsRelink {
				dot = warning
				label = "塔吉多关联已失效"
			}
			ui.Box(c).Size(checkinSourceDotSize, checkinSourceDotSize).Radius(checkinSourceDotSize / 2).Background(dot)
			ui.Text(c, label).FontSize(checkinTextBody).TextColor(paper)
			ui.Box(c).Grow(1)
			if data.Linked {
				s.checkInQuietButton(c, "checkin-refresh", "刷新状态", data.Loading).OnClick(func() { wishInvoke(data.OnRefresh) })
			}
		})
		switch {
		case data.Linked:
			role := data.RoleID
			if data.Role.Name != "" {
				role = data.Role.Name + " · " + data.RoleID
			}
			ui.Text(c, "角色 "+role).FontSize(checkinTextHelp).FontWeight(600).SingleLine().Shrink(1)
			ui.Text(c, "这条关联已失效，本地记录仍然保留；重新关联后才能签到。").
				FontSize(checkinTextBody).TextColor(muted).LineHeight(wishBodyLineHeight)
			s.accentButton(c, "checkin-relink", "重新关联").Disabled(data.Loading).AlignSelf(ui.Start).OnClick(func() { wishInvoke(data.OnRelink) })
		case data.AccountID == "":
			ui.Text(c, "还没有已保存的游戏账号").FontSize(checkinTextHelp).FontWeight(600)
			ui.Text(c, "启动游戏并在登录窗口勾选「在此设备保存账号」，回来就能关联塔吉多。").
				FontSize(checkinTextBody).TextColor(muted).LineHeight(wishBodyLineHeight)
			if s.Model.NormalMode {
				s.accentButton(c, "checkin-start-game", "启动游戏并保存账号").AlignSelf(ui.Start).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.Navigate, Page: state.Home})
					s.Dispatch(state.Event{Kind: state.Primary})
				})
			}
		default:
			ui.Text(c, "关联塔吉多后即可签到").FontSize(checkinTextHelp).FontWeight(600)
			ui.Text(c, "关联会复用已保存的游戏账号直接完成，无需短信；也可以改用短信登录。关联会顶掉手机上已登录的塔吉多。").FontSize(checkinTextBody).TextColor(muted).LineHeight(wishBodyLineHeight)
			s.accentButton(c, "checkin-relink", "去关联塔吉多").AlignSelf(ui.Start).OnClick(func() { wishInvoke(data.OnRelink) })
		}
	})
}

func (s *Shell) roleAvatarBadge(c *ui.Context, roleName string, size float32) {
	initial := "?"
	if runes := []rune(roleName); len(runes) > 0 {
		initial = string(runes[0])
	}
	toneText := s.toneText()
	outer := size + 8
	wrap := ui.Box(c).Size(outer, outer).Justify(ui.Center).AlignItems(ui.Center)
	wrap.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if !pt.Preferences().HighContrast {
			paintAnomalyRingAccent(pt, r, toneText.Alpha(.70), pureWhite.Alpha(.92))
		}
	})
	wrap.Children(func() {
		if s.RoleAvatar != nil {
			ui.Box(c).Size(size, size).Radius(size / 2).Clip().Children(func() {
				ui.Image(c, s.RoleAvatar).Fill().Fit(ui.Cover).PassThrough().Label("角色头像")
			})
			return
		}
		ui.Box(c).Size(size, size).Radius(size/2).Background(s.tone()).Justify(ui.Center).AlignItems(ui.Center).
			Border(1, pureWhite.Alpha(.28)).Children(func() {
			ui.Text(c, initial).FontSize(size * .40).FontWeight(700).TextColor(s.onTone()).SingleLine()
		})
	})
}

func (s *Shell) checkInPhaseText(data checkInPageData, k state.CheckInKind) (string, ui.Color) {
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

func (s *Shell) checkInChip(c *ui.Context, text string, color ui.Color) {
	ui.Row(c).Height(checkinChipHeight).Padding(0, checkinChipPadding).Radius(checkinChipRadius).
		Background(color.Alpha(.15)).Border(checkinHairlineWidth, color.Alpha(.45)).AlignItems(ui.Center).Gap(6).
		Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(color).Shadow(0, 0, 8, 0, color.Alpha(.75))
			ui.Text(c, text).FontSize(checkinTextCaption).FontWeight(600).TextColor(color.Mix(pureWhite, .16)).SingleLine()
		})
}

func (s *Shell) checkInDetailLine(data checkInPageData, k state.CheckInKind) (string, ui.Color, bool) {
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

func (s *Shell) checkInTaskCard(c *ui.Context, data checkInPageData, k state.CheckInKind) {
	title, caption := checkInKindTitle(k)
	key, icon := "checkin-game", "\uE9D8"
	cardAura := s.tone()
	if k == state.CheckCommunity {
		key, icon = "checkin-community", "\uE787"
		cardAura = accentCompanion(s.tone())
	}
	iconTone := accentReadable(cardAura)
	card := checkInAuraCard(c, key, cardAura)
	card.Label(title).Height(checkinTaskHeight).Gap(10)
	card.Children(func() {
		// Whisper cropped orbital watermark anchored in the lower-right corner.
		ui.Box(c).Absolute().Right(-28).Bottom(-34).Size(118, 118).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
			if !pt.Preferences().HighContrast {
				paintAnomalyRingAccent(pt, r, cardAura.Alpha(.16), cardAura.Alpha(.32))
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Row(c).Size(38, 38).Radius(13).Justify(ui.Center).AlignItems(ui.Center).
				Background(cardAura.Alpha(.14)).Border(1, cardAura.Alpha(.34)).
				TextColor(iconTone).Children(func() {
				glyph(c, icon, 18)
			})
			ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(checkinTextHelp).FontWeight(700)
				ui.Text(c, caption).FontSize(checkinTextCaption).TextColor(muted)
			})
			text, color := s.checkInPhaseText(data, k)
			s.checkInChip(c, text, color)
		})
		detail, color, _ := s.checkInDetailLine(data, k)
		ui.Text(c, detail).FontSize(checkinTextBody).TextColor(color).LineHeight(1.55)
		ui.Box(c).Grow(1)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(checkinSpaceSM).Children(func() {
			label, disabled := s.checkInActionLabel(data, k)
			var button ui.Element
			if !disabled && data.Phase[k] != state.CheckInUnknown {
				button = s.accentButton(c, key+"-sign", label).Height(38).Radius(19).Padding(0, 18)
			} else {
				button = s.checkInQuietButton(c, key+"-sign", label, disabled)
			}
			switch {
			case data.Phase[k] == state.CheckInUnknown && data.Confirm[k]:
				button.OnClick(func() { checkInInvokeSign(data.OnSign, k) })
				cancel := s.checkInQuietButton(c, key+"-cancel", "取消", false)
				cancel.OnClick(func() { checkInInvokeConfirm(data.OnConfirm, k, false) })
			case data.Phase[k] == state.CheckInUnknown:
				button.OnClick(func() { checkInInvokeConfirm(data.OnConfirm, k, true) })
			default:
				button.OnClick(func() { checkInInvokeSign(data.OnSign, k) })
			}
			ui.Box(c).Grow(1)
			caption := ui.Text(c, "启动游戏时自动").FontSize(12).TextColor(muted).Label(title + " · 启动游戏时自动")
			s.preferenceSwitchFor(c, "checkin-auto-"+kindKey(k), caption, data.Auto[k], !data.Linked || data.NeedsRelink, func(on bool) state.Event {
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

func (s *Shell) checkInStatusCard(c *ui.Context, data checkInPageData) {
	toneText := s.toneText()
	card := checkInCard(c, "checkin-status").Gap(checkinStatusGap)
	card.Label("游戏信息")
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(checkinSpaceSM).Children(func() {
			ui.Text(c, "游戏信息").FontSize(checkinTextHelp).FontWeight(700)
			ui.Box(c).Grow(1)
			ui.Text(c, s.checkInFetchedLine(data)).FontSize(checkinTextCaption).TextColor(muted).SingleLine()
			s.checkInQuietButton(c, "checkin-status-refresh", "刷新", data.StatusPhase == state.CheckStatusLoading || !data.Linked).Height(34).OnClick(func() { wishInvoke(data.OnStatus) })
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
			ui.Text(c, line).FontSize(checkinTextBody).TextColor(s.wishWarningColor()).LineHeight(wishBodyLineHeight)
			if !haveRole {
				return
			}
		case state.CheckStatusReady:
			if !haveRole {
				return
			}
		default:
			ui.Text(c, "尚未读取游戏信息。点「刷新」从塔吉多获取当前数值。").FontSize(checkinTextBody).TextColor(muted)
			return
		}
		role := data.Role
		s.roleResourceGrid(c, role, toneText)
		secondary := fmt.Sprintf("角色等级 %d · 鉴别等级 %d · 登录 %d 天 · 角色 %d", role.Level, role.WorldLevel, role.LoginDays, role.CharCount)
		if role.Server != "" {
			secondary += " · " + role.Server
		}
		if role.AchievementTotal > 0 {
			secondary += fmt.Sprintf(" · 成就 %d/%d", role.Achievement, role.AchievementTotal)
		}
		ui.Row(c).FillWidth().Padding(8, 12).Radius(12).Background(ui.RGBA(255, 255, 255, .04)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, secondary).FontSize(checkinTextBody).TextColor(paper.Alpha(.84)).SingleLine().Shrink(1).Tooltip(secondary)
		})
		ui.Text(c, "数值来自塔吉多；本性像素在首页显示恢复倒计时，备用体力与溢出数据未提供。").FontSize(checkinTextCaption).TextColor(muted).LineHeight(1.5)
	})
}

func (s *Shell) roleResourceGrid(c *ui.Context, role state.CheckInRole, toneText ui.Color) {
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	tileBg := ui.RGBA(255, 255, 255, .048)
	if opaque {
		tileBg = s.theme.SurfaceHover
	}
	companion := accentReadable(accentCompanion(s.tone()))

	orbitalTile := func(label string, icon *ui.Bitmap, fallbackGlyph string, current, maxVal int, gaugeColor ui.Color) {
		ratio := float32(0)
		has := maxVal > 0
		if has {
			ratio = min(max(float32(current)/float32(maxVal), 0), 1)
		}
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Padding(12, 14).Radius(15).Clip().
			Background(tileBg).Border(1, ui.RGBA(255, 255, 255, .09)).AlignItems(ui.Center).Gap(12).Children(func() {
			// Glowing orbital ring meter wrapping the bundled official icon.
			ui.Row(c).Size(46, 46).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				paintOrbitalGauge(pt, r, ratio, 2.6, ui.RGBA(255, 255, 255, .12), gaugeColor, has && ratio > 0)
			}).Children(func() {
				if icon != nil {
					ui.Image(c, icon).Size(22, 22).Fit(ui.Contain).PassThrough()
				} else if fallbackGlyph != "" {
					ui.Box(c).TextColor(gaugeColor).Children(func() { glyph(c, fallbackGlyph, 16) })
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, label).FontSize(12).TextColor(muted).SingleLine()
				if has {
					ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
						mono(c, fmt.Sprintf("%d", current), 22).FontWeight(700).TextColor(paper)
						mono(c, fmt.Sprintf("/ %d", maxVal), 12).TextColor(muted)
					})
				} else {
					mono(c, "—", 22).FontWeight(700).TextColor(paper)
				}
			})
		})
	}

	segmentedTile := func(label, fallbackGlyph, bigVal, suffix string, filled, total int, gaugeColor ui.Color) {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(12, 14).Radius(15).Clip().
			Background(tileBg).Border(1, ui.RGBA(255, 255, 255, .09)).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).TextColor(gaugeColor).Children(func() { glyph(c, fallbackGlyph, 14) })
				ui.Text(c, label).FontSize(12).TextColor(muted).SingleLine()
			})
			ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
				mono(c, bigVal, 22).FontWeight(700).TextColor(paper)
				mono(c, suffix, 12).TextColor(muted)
			})
			segmentedGauge(c, filled, total, gaugeColor)
		})
	}

	dayCells := min(max(role.DayValue/25, 0), 4)
	if role.DayValue > 0 && dayCells == 0 {
		dayCells = 1
	}
	weekCells := min(max(role.WeekRemain, 0), 3)
	ui.Row(c).FillWidth().Gap(checkinStatGap).AlignItems(ui.Stretch).Children(func() {
		orbitalTile("本性像素", s.StaminaIcon, "\uE9D8", role.Stamina, role.StaminaMax, toneText)
		orbitalTile("都市活力", s.CityStaminaIcon, "\uE9D7", role.CityStamina, role.CityStaminaMax, companion)
		segmentedTile("今日活跃度", "\uE787", fmt.Sprintf("%d", role.DayValue), "/ 100", dayCells, 4, wishPityGreen)
		segmentedTile("周本剩余", "\uE895", fmt.Sprintf("%d", role.WeekRemain), "/ 3次", weekCells, 3, ui.Hex("#F5C451"))
	})
}

// roleResourceGrid2x2 arranges the same four telemetry tiles in a 2x2 Bento
// matrix inside the left Citizen Pass column on the Check-in page.
func (s *Shell) roleResourceGrid2x2(c *ui.Context, role state.CheckInRole, toneText ui.Color) {
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	tileBg := ui.RGBA(255, 255, 255, .048)
	if opaque {
		tileBg = s.theme.SurfaceHover
	}
	companion := accentReadable(accentCompanion(s.tone()))
	orbitalTile := func(label string, icon *ui.Bitmap, fallbackGlyph string, current, maxVal int, gaugeColor ui.Color) {
		ratio := float32(0)
		has := maxVal > 0
		if has {
			ratio = min(max(float32(current)/float32(maxVal), 0), 1)
		}
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Padding(11, 12).Radius(14).Clip().
			Background(tileBg).Border(1, ui.RGBA(255, 255, 255, .09)).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Row(c).Size(42, 42).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				paintOrbitalGauge(pt, r, ratio, 2.4, ui.RGBA(255, 255, 255, .12), gaugeColor, has && ratio > 0)
			}).Children(func() {
				if icon != nil {
					ui.Image(c, icon).Size(20, 20).Fit(ui.Contain).PassThrough()
				} else if fallbackGlyph != "" {
					ui.Box(c).TextColor(gaugeColor).Children(func() { glyph(c, fallbackGlyph, 15) })
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, label).FontSize(11.5).TextColor(muted).SingleLine()
				if has {
					ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
						mono(c, fmt.Sprintf("%d", current), 19).FontWeight(700).TextColor(paper)
						mono(c, fmt.Sprintf("/ %d", maxVal), 11).TextColor(muted)
					})
				} else {
					mono(c, "—", 19).FontWeight(700).TextColor(paper)
				}
			})
		})
	}
	segmentedTile := func(label, fallbackGlyph, bigVal, suffix string, filled, total int, gaugeColor ui.Color) {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(11, 12).Radius(14).Clip().
			Background(tileBg).Border(1, ui.RGBA(255, 255, 255, .09)).Gap(7).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).TextColor(gaugeColor).Children(func() { glyph(c, fallbackGlyph, 13) })
				ui.Text(c, label).FontSize(11.5).TextColor(muted).SingleLine()
			})
			ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
				mono(c, bigVal, 19).FontWeight(700).TextColor(paper)
				mono(c, suffix, 11).TextColor(muted)
			})
			segmentedGauge(c, filled, total, gaugeColor)
		})
	}
	dayCells := min(max(role.DayValue/25, 0), 4)
	if role.DayValue > 0 && dayCells == 0 {
		dayCells = 1
	}
	weekCells := min(max(role.WeekRemain, 0), 3)
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(func() {
			orbitalTile("本性像素", s.StaminaIcon, "\uE9D8", role.Stamina, role.StaminaMax, toneText)
			orbitalTile("都市活力", s.CityStaminaIcon, "\uE9D7", role.CityStamina, role.CityStaminaMax, companion)
		})
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(func() {
			segmentedTile("今日活跃度", "\uE787", fmt.Sprintf("%d", role.DayValue), "/ 100", dayCells, 4, wishPityGreen)
			segmentedTile("周本剩余", "\uE895", fmt.Sprintf("%d", role.WeekRemain), "/ 3次", weekCells, 3, ui.Hex("#F5C451"))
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
func (s *Shell) checkInStat(c *ui.Context, label string, value, maxVal int, tone ui.Color) {
	text := "—"
	ratio := float32(0)
	pct := ""
	if maxVal > 0 {
		text = fmt.Sprintf("%d / %d", value, maxVal)
		ratio = min(max(float32(value)/float32(maxVal), 0), 1)
		pct = fmt.Sprintf("%.0f%%", ratio*100)
	}
	ui.Row(c).Grow(1).Basis(0).MinWidth(0).Padding(12, 14).Radius(15).
		Background(ui.RGBA(255, 255, 255, .048)).Border(1, ui.RGBA(255, 255, 255, .09)).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Row(c).Size(40, 40).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
			paintOrbitalGauge(pt, r, ratio, 2.4, ui.RGBA(255, 255, 255, .12), tone, maxVal > 0 && ratio > 0)
		}).Children(func() {
			if pct != "" {
				mono(c, pct, 10.5).FontWeight(700).TextColor(paper)
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(paper).SingleLine().Grow(1)
				mono(c, text, 12).FontWeight(600).TextColor(muted)
			})
			progressTrack(c, ratio, checkinMeterHeight, tone)
		})
	})
}
