// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strconv"
	"strings"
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
		return Localize("社区签到"), Localize("塔吉多社区每日签到")
	}
	return Localize("游戏签到"), Localize("《异环》每日游戏签到")
}

func (s *Shell) checkInQuietButton(key, label string, disabled bool) ui.Element {
	return s.quietButton(key, label, disabled).Style(style.Height(36), style.Radius(18), style.Padding(0, 15))
}

// 仅处理展示副本，保留操作所需的原始身份和空状态。
func (s *Shell) maskRole(id *string, role *state.CheckInRole) {
	if !s.Model.Station.Privacy {
		return
	}
	if *id != "" {
		*id = "••••••"
	}
	if role.RoleID != "" {
		role.RoleID = "••••••"
	}
	if role.Name != "" {
		role.Name = Localize("当前角色")
	}
	role.Server = ""
	role.Avatar = nil
}

func (s *Shell) checkInPage(data checkInPageData) {
	s.maskRole(&data.RoleID, &data.Role)
	c := ui.Current()
	width := c.Size().Get().Width
	bento := width >= 960 && data.Loaded && data.Linked && !data.NeedsRelink
	surface := canvas("checkin-surface")
	left, right, bodyTop := contentLeft, checkinInset, checkinBodyTop
	if s.Model.StationLayout() {
		left, right, bodyTop = stationLeft, stationInset, featureHeaderRule+32
	}
	surface.Children(func() {
		refresh := func() {
			if data.Loaded && data.Linked {
				s.checkInQuietButton("checkin-refresh", Localize("刷新状态"), data.Loading).OnClick(func() { wishInvoke(data.OnRefresh) })
			}
		}
		if s.Model.StationLayout() {
			s.stationHeader("checkin-header", Localize("每日签到"), func() { s.checkInSourceLine(data) }, refresh)
		} else {
			ui.Column().Key("checkin-header").Style(style.Position(style.Absolute), style.Left(left), style.Right(right), style.Top(checkinHeaderTop), style.Gap(5)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
					ui.Text(Localize("每日签到")).Style(style.FontSize(checkinTextTitle), style.FontWeight(700))
					ui.Box().Style(style.Grow(1))
					refresh()
				})
				s.checkInSourceLine(data)
			})
		}
		ui.ScrollView().Key("checkin-body").Style(style.Position(style.Absolute), style.Left(left), style.Right(right), style.Top(bodyTop), style.Bottom(checkinBottomInset)).Scrollbars(true).Children(func() {
			if bento {
				// Clean asymmetric 2-plane composition:
				// Left 44%: Single-plane role identity + hairline-divided telemetry.
				// Right 56%: Unified daily check-in sheet + unboxed rule footnote.
				ui.Row().Key("checkin-bento").Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Start)).Children(func() {
					ui.Column().Key("checkin-bento-left").Style(style.Grow(44), style.Basis(0), style.MinWidth(0)).Children(func() {
						s.checkInCitizenPass(data)
					})
					ui.Column().Key("checkin-bento-right").Style(style.Grow(56), style.Basis(0), style.MinWidth(0), style.Gap(14)).Children(func() {
						s.checkInTasksSheet(data)
						s.checkInAutoNotice()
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
				s.checkInTasksSheet(data)
				s.checkInAutoNotice()
				s.checkInStatusCard(data)
			})
		})
	})
}

func (s *Shell) checkInAutoNotice() {
	ui.Row().Style(style.Width(style.Fill), style.Padding(0, 4), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Background(s.toneText().Alpha(.85))).PassThrough(true)
		ui.Text(Localize("自动签到仅在主页点击「启动游戏」时触发，每项每日至多一次，不注册后台计划任务。")).
			Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5), style.Grow(1), style.Shrink(1))
	})
}

// 角色信息与实时资源共用一张签到票。
func (s *Shell) checkInCitizenPass(data checkInPageData) {
	toneText := s.toneText()
	var card ui.Element
	if s.Model.StationLayout() {
		card = ui.Column().Key("checkin-account").Style(style.Background(albumBase), style.Width(style.Fill), style.Radius(14), style.Overflow(style.Clip), style.Gap(16), style.Padding(0, 0, 20, 0))
	} else {
		card = checkInCard("checkin-account").Style(style.Padding(22, 24), style.Gap(16))
	}
	card.Label(Localize("游戏账号与塔吉多关联"))
	card.Children(func() {
		if s.Model.StationLayout() {
			s.citizenTicket(data)
		} else {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14)).Children(func() {
				s.roleAvatarBadge(data.Role.Name, 44)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					role := data.RoleID
					if data.Role.Name != "" {
						role = data.Role.Name + " · " + data.RoleID
					}
					ui.Text(Localize("角色 ")+role).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
					if meta := checkInRoleMetaLine(data.Role); meta != "" {
						ui.Text(meta).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(meta)
					} else {
						ui.Text(Localize("已关联塔吉多")).Style(style.FontSize(12), style.TextColor(toneText), style.SingleLine(true))
					}
				})
			})

		}
		accentHairline(toneText)
		status := ui.Column().Key("checkin-status").Label(Localize("游戏信息")).Style(style.Width(style.Fill), style.Gap(14))
		if s.Model.StationLayout() {
			status.Style(style.Padding(0, 22))
		}
		status.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Text(Localize("游戏信息")).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(paper))
				ui.Box().Style(style.Grow(1))
				ui.Text(s.checkInFetchedLine(data)).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
				s.checkInQuietButton("checkin-status-refresh", Localize("刷新"), data.StatusPhase == state.CheckStatusLoading || !data.Linked).
					Style(style.Height(28), style.Radius(14), style.Padding(0, 12)).OnClick(func() { wishInvoke(data.OnStatus) })
			})
			haveRole := data.Role.RoleID != "" || data.Role.Name != ""
			switch data.StatusPhase {
			case state.CheckStatusFailed:
				reason := checkInFailureText(data.StatusFailure)
				if reason == "" {
					reason = Localize("请稍后再试")
				}
				line := Localize("读取游戏信息失败 · ") + reason
				if haveRole {
					line = Localize("刷新失败 · ") + reason + Localize("；下面仍是上次获取的数值。")
				}
				ui.Text(line).Style(style.FontSize(12.5), style.TextColor(s.wishWarningColor()), style.LineHeight(1.5))
				if !haveRole {
					return
				}
			case state.CheckStatusReady:
				if !haveRole {
					return
				}
			default:
				ui.Text(Localize("尚未读取游戏信息。点「刷新」从塔吉多获取当前数值。")).Style(style.FontSize(12.5), style.TextColor(muted))
				return
			}
			s.roleResourceGrid2x2(data.Role, toneText)
			if data.Role.CharCount > 0 || data.Role.AchievementTotal > 0 {
				hairlineRule()
				var parts []string
				if data.Role.CharCount > 0 {
					parts = append(parts, fmt.Sprintf(Localize("已收集角色 %d"), data.Role.CharCount))
				}
				if data.Role.AchievementTotal > 0 {
					parts = append(parts, fmt.Sprintf(Localize("成就 %d/%d"), data.Role.Achievement, data.Role.AchievementTotal))
				}
				ui.Text(strings.Join(parts, " · ")).Style(style.FontSize(12.5), style.TextColor(paper.Alpha(.84)), style.SingleLine(true))
			}
			ui.Text(Localize("数值来自塔吉多；本性像素在首页显示恢复倒计时，备用体力与溢出数据未提供。")).
				Style(style.FontSize(11.5), style.TextColor(muted), style.LineHeight(1.5))
			for _, note := range roleDataNotes(data.Role) {
				ui.Text(note).Style(style.FontSize(11.5), style.TextColor(muted), style.LineHeight(1.5))
			}
		})
	})
}

func checkInRoleMetaLine(role state.CheckInRole) string {
	var parts []string
	if role.Level > 0 {
		parts = append(parts, fmt.Sprintf("Lv.%d", role.Level))
	}
	if role.WorldLevel > 0 {
		parts = append(parts, fmt.Sprintf(Localize("鉴别等级 %d"), role.WorldLevel))
	}
	if role.Server != "" {
		parts = append(parts, role.Server)
	}
	if role.LoginDays > 0 {
		parts = append(parts, fmt.Sprintf(Localize("登录 %d 天"), role.LoginDays))
	}
	return strings.Join(parts, " · ")
}

// 用分隔线区分游戏与社区签到。
func (s *Shell) checkInTasksSheet(data checkInPageData) {
	var sheet ui.Element
	if s.Model.StationLayout() {
		ui.Row().Style(style.Padding(6, 24), style.Align(style.Center)).Children(func() {
			stationSection(Localize("今日签到"), "\uE787", s.toneText())
		})
		sheet = ui.Column().Style(style.Width(style.Fill), style.Gap(checkinSpaceSM))
	} else {
		sheet = checkInCard("checkin-tasks").Style(style.Padding(0), style.Gap(0))
	}
	sheet.Children(func() {
		for k := 0; k < state.CheckInKinds; k++ {
			if k > 0 {
				ui.Box().Style(style.Width(style.Fill), style.Padding(0, 24)).Children(func() {
					hairlineRule()
				})
			}
			s.checkInTaskRow(data, state.CheckInKind(k))
		}
	})
}

// 签到和游戏数据共用的卡片。
func checkInCard(key string) ui.Element {
	return ui.Column().Key(key).Style(style.Width(style.Fill), style.Radius(checkinCardRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -6, Color: style.RGBA(0, 0, 0, .20)}), style.Padding(checkinCardPadding), style.Gap(checkinSpaceMD)).Style(style.Background(albumBase))
}

func (s *Shell) checkInSourceLine(data checkInPageData) {
	toneText := s.toneText()
	now := data.Now
	if now.IsZero() {
		now = s.now
	}
	var parts []string
	switch {
	case data.Linked && data.NeedsRelink:
		parts = append(parts, Localize("塔吉多关联已失效"))
	case data.Linked:
		parts = append(parts, Localize("已关联塔吉多"))
	case data.AccountID != "":
		parts = append(parts, Localize("未关联塔吉多"))
	default:
		parts = append(parts, Localize("尚未关联塔吉多"))
	}
	if data.Loaded {
		parts = append(parts, Localize("今日 ")+now.In(time.Local).Format("2006-01-02"))
	}
	line := strings.Join(parts, " · ")
	ui.Row().Key("checkin-source").Style(style.Gap(checkinSpaceSM), style.Align(style.Center)).Children(func() {
		dot := muted
		if data.Linked && !data.NeedsRelink {
			dot = toneText
		} else if data.NeedsRelink {
			dot = warning
		}
		ui.Box().Style(style.Width(checkinSourceDotSize), style.Height(checkinSourceDotSize), style.Radius(checkinSourceDotSize/2), style.Background(dot))
		ui.Text(line).Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(line)
		if data.LoadFailure != state.CheckInFailureNone {
			note := Localize("上次读取失败：") + checkInFailureText(data.LoadFailure)
			ui.Text("· "+note).Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(note)
		}
	})
}

func (s *Shell) checkInLoadingCard(data checkInPageData) {
	card := checkInCard("checkin-loading").Style(style.Padding(24))
	card.Children(func() {
		title, body := Localize("正在读取塔吉多状态"), Localize("读取完成后会显示账号、今日签到结果和游戏信息。")
		if data.LoadFailure != state.CheckInFailureNone {
			title, body = Localize("无法读取签到状态"), checkInFailureText(data.LoadFailure)
		}
		ui.Text(title).Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
		ui.Text(body).Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
		if data.LoadFailure != state.CheckInFailureNone {
			s.checkInQuietButton("checkin-retry", Localize("重试读取"), false).Style(style.AlignSelf(style.Start)).OnClick(func() { wishInvoke(data.OnRefresh) })
		}
	})
}

func (s *Shell) checkInAccountCard(data checkInPageData) {
	if data.Linked && !data.NeedsRelink {
		card := checkInCard("checkin-account").Style(style.Padding(18, 22))
		card.Label(Localize("游戏账号与塔吉多关联"))
		card.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14)).Children(func() {
				s.roleAvatarBadge(data.Role.Name, 44)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					role := data.RoleID
					if data.Role.Name != "" {
						role = data.Role.Name + " · " + data.RoleID
					}
					ui.Text(Localize("角色 ")+role).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
					if meta := checkInRoleMetaLine(data.Role); meta != "" {
						ui.Text(meta).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(muted), style.SingleLine(true), style.Shrink(1))
					}
				})
			})
		})
		return
	}
	card := checkInCard("checkin-account").Style(style.Padding(24), style.Gap(12))
	card.Label(Localize("游戏账号与塔吉多关联"))
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM)).Children(func() {
			dot := muted
			label := Localize("未关联塔吉多")
			if data.Linked && data.NeedsRelink {
				dot = warning
				label = Localize("塔吉多关联已失效")
			}
			ui.Box().Style(style.Width(checkinSourceDotSize), style.Height(checkinSourceDotSize), style.Radius(checkinSourceDotSize/2), style.Background(dot))
			ui.Text(label).Style(style.FontSize(checkinTextBody), style.TextColor(paper))
		})
		switch {
		case data.Linked:
			role := data.RoleID
			if data.Role.Name != "" {
				role = data.Role.Name + " · " + data.RoleID
			}
			ui.Text(Localize("角色 ")+role).Style(style.FontSize(checkinTextHelp), style.FontWeight(600), style.SingleLine(true), style.Shrink(1))
			ui.Text(Localize("这条关联已失效，本地记录仍然保留；重新关联后才能签到。")).
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			s.accentButton("checkin-relink", Localize("重新关联")).Disabled(data.Loading).Style(style.AlignSelf(style.Start)).OnClick(func() { wishInvoke(data.OnRelink) })
		case data.AccountID == "":
			ui.Text(Localize("还没有已保存的游戏账号")).Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
			ui.Text(Localize("启动游戏并在登录窗口勾选「在此设备保存账号」，回来就能关联塔吉多。")).
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			if s.Model.NormalMode {
				s.accentButton("checkin-start-game", Localize("启动游戏并保存账号")).Style(style.AlignSelf(style.Start)).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.Navigate, Page: state.Home})
					s.Dispatch(state.Event{Kind: state.Primary})
				})
			}
		default:
			ui.Text(Localize("关联塔吉多后即可签到")).Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
			ui.Text(Localize("关联会复用已保存的游戏账号直接完成，无需短信；也可以改用短信登录。关联会顶掉手机上已登录的塔吉多。")).Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			s.accentButton("checkin-relink", Localize("去关联塔吉多")).Style(style.AlignSelf(style.Start)).OnClick(func() { wishInvoke(data.OnRelink) })
		}
	})
}

func (s *Shell) roleAvatarBadge(roleName string, size float32) {
	initial := "?"
	if runes := []rune(roleName); len(runes) > 0 {
		initial = string(runes[0])
	}
	toneText := s.toneText()
	if s.RoleAvatar != nil && !s.Model.Station.Privacy {
		ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Overflow(style.Clip), style.BorderWidth(1.5), style.BorderColor(toneText.Alpha(.48))).Children(func() {
			ui.Image(s.RoleAvatar).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true).Label(Localize("角色头像"))
		})
		return
	}
	ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Background(s.tone()), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.24))).Children(func() {
		ui.Text(initial).Style(style.FontSize(size*.40), style.FontWeight(700), style.TextColor(s.onTone()), style.SingleLine(true))
	})
}

func (s *Shell) checkInPhaseText(data checkInPageData, k state.CheckInKind) (string, style.Color) {
	warn := s.wishWarningColor()
	switch data.Phase[k] {
	case state.CheckInSigning:
		return Localize("提交中"), s.toneText()
	case state.CheckInDone:
		return Localize("已完成"), wishPityGreen
	case state.CheckInFailed:
		return Localize("失败"), warn
	case state.CheckInUnknown:
		return Localize("待核实"), warn
	case state.CheckInUnlinked:
		return Localize("未关联"), muted
	}
	if data.NeedsRelink {
		return Localize("需重新关联"), warn
	}
	return Localize("未签到"), muted
}

// checkInStatusLabel renders a calm inline status dot + text without a nested pill box.
func checkInStatusLabel(text string, color style.Color) {
	ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(color)).PassThrough(true)
		ui.Text(text).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(color.Mix(pureWhite, .14)), style.SingleLine(true))
	})
}

// 旧记录保存了格式化的奖励，显示时只解析完整匹配的格式。
func checkInDetailText(source string) string {
	if reward, ok := strings.CutPrefix(source, "经验 +"); ok {
		exp, coins, found := strings.Cut(reward, " · 金币 +")
		x, errX := strconv.Atoi(exp)
		y, errY := strconv.Atoi(coins)
		if found && errX == nil && errY == nil && strconv.Itoa(x) == exp && strconv.Itoa(y) == coins {
			return fmt.Sprintf(Localize("经验 +%d · 金币 +%d"), x, y)
		}
	}
	if item, count, ok := strings.Cut(source, " ×"); ok {
		if _, err := strconv.ParseUint(count, 10, 64); err == nil {
			return Localize(item) + " ×" + count
		}
	}
	return Localize(source)
}

func (s *Shell) checkInDetailLine(data checkInPageData, k state.CheckInKind) (string, style.Color, bool) {
	warn := s.wishWarningColor()
	switch data.Phase[k] {
	case state.CheckInSigning:
		return Localize("正在提交签到，请稍候…"), paper, false
	case state.CheckInDone:
		detail := Localize("今日签到已完成")
		if data.Detail[k] != "" {
			detail += " · " + checkInDetailText(data.Detail[k])
		}
		if !data.At[k].IsZero() {
			detail += " · " + data.At[k].In(time.Local).Format("15:04")
		}
		return detail, muted, false
	case state.CheckInFailed:
		detail := checkInDetailText(data.Detail[k])
		if detail == "" {
			detail = checkInFailureText(data.Failure[k])
		}
		if detail == "" {
			detail = Localize("请稍后再试")
		}
		return detail, warn, true
	case state.CheckInUnknown:
		if data.Confirm[k] {
			return Localize("上次结果未确认，再次提交可能重复记入；服务器确认前请先刷新状态。"), warn, true
		}
		return Localize("结果待核实：请求可能已经送达服务器。请稍后刷新状态确认，Oddward 不会自动重试。"), warn, true
	case state.CheckInUnlinked:
		return Localize("关联塔吉多后才能签到。"), muted, false
	}
	if data.Detail[k] != "" {
		return Localize("本地记录：") + checkInDetailText(data.Detail[k]), muted, false
	}
	return Localize("今日尚未签到。"), muted, false
}

func (s *Shell) checkInActionLabel(data checkInPageData, k state.CheckInKind) (string, bool) {
	switch {
	case !data.Linked || data.NeedsRelink:
		return Localize("签到"), true
	case data.Busy[k]:
		return Localize("签到中…"), true
	case data.Phase[k] == state.CheckInSigning:
		return Localize("签到中…"), true
	case data.Phase[k] == state.CheckInDone:
		return Localize("今日已签到"), true
	case data.Phase[k] == state.CheckInUnknown && data.Confirm[k]:
		return Localize("确认提交"), false
	case data.Phase[k] == state.CheckInUnknown:
		return Localize("重新提交"), false
	}
	return Localize("签到"), false
}

func (s *Shell) checkInTaskRow(data checkInPageData, k state.CheckInKind) {
	title, caption := checkInKindTitle(k)
	key, icon := "checkin-game", "\uE9D8"
	accent := s.toneText()
	if k == state.CheckCommunity {
		key, icon = "checkin-community", "\uE787"
		accent = accentReadable(s.toneCompanion())
	}
	ui.Column().Key(key).Label(title).Style(style.Width(style.Fill), style.Padding(22, 24), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Box().Style(style.Width(22), style.Height(22), style.Justify(style.Center), style.Align(style.Center), style.TextColor(accent)).PassThrough(true).Children(func() {
				glyph(icon, 17)
			})
			if s.Model.StationLayout() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
					ui.Text(title).Style(style.FontSize(20), style.FontWeight(700), headingTrim, style.TextColor(paper), style.SingleLine(true))
					ui.Text(caption).Style(style.FontSize(13), style.TextColor(muted), style.SingleLine(true)).Tooltip(caption)
				})
				s.checkInTaskButton(data, k, key)
				return
			}
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Text(title).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
				ui.Text(caption).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true), style.Shrink(1))
			})
			text, color := s.checkInPhaseText(data, k)
			checkInStatusLabel(text, color)
		})
		detail, color, _ := s.checkInDetailLine(data, k)
		ui.Text(detail).Style(style.FontSize(checkinTextBody), style.TextColor(color), style.LineHeight(1.55))
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM), style.Padding(4, 0, 0, 0)).Children(func() {
			if !s.Model.StationLayout() {
				s.checkInTaskButton(data, k, key)
			}
			autoLabel := ui.Text(Localize("启动游戏时自动")).Style(style.FontSize(13), style.Grow(1), style.TextColor(muted)).Label(title + Localize(" · 启动游戏时自动"))
			s.preferenceSwitchFor("checkin-auto-"+kindKey(k), autoLabel, data.Auto[k], !data.Linked || data.NeedsRelink, func(on bool) state.Event {
				return state.Event{Kind: state.CheckInAutoToggle, Check: state.CheckInPayload{Kind: k, Enabled: on}}
			})
		})
	})
}

func (s *Shell) checkInTaskButton(data checkInPageData, k state.CheckInKind, key string) {
	label, disabled := s.checkInActionLabel(data, k)
	var button ui.Element
	if !disabled && data.Phase[k] != state.CheckInUnknown {
		button = s.accentButton(key+"-sign", label).Style(style.Height(36), style.Radius(18), style.Padding(0, 20))
	} else {
		button = s.checkInQuietButton(key+"-sign", label, disabled)
	}
	if s.Model.StationLayout() {
		button.Style(style.Radius(10), style.MinWidth(108), style.Height(38))
	}
	switch {
	case data.Phase[k] == state.CheckInUnknown && data.Confirm[k]:
		button.OnClick(func() { checkInInvokeSign(data.OnSign, k) })
		cancel := s.checkInQuietButton(key+"-cancel", Localize("取消"), false)
		cancel.OnClick(func() { checkInInvokeConfirm(data.OnConfirm, k, false) })
	case data.Phase[k] == state.CheckInUnknown:
		button.OnClick(func() { checkInInvokeConfirm(data.OnConfirm, k, true) })
	default:
		button.OnClick(func() { checkInInvokeSign(data.OnSign, k) })
	}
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
	card := checkInCard("checkin-status").Style(style.Padding(22, 24), style.Gap(14))
	card.Label(Localize("游戏信息"))
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM)).Children(func() {
			ui.Text(Localize("游戏信息")).Style(style.FontSize(checkinTextHelp), style.FontWeight(700))
			ui.Box().Style(style.Grow(1))
			ui.Text(s.checkInFetchedLine(data)).Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.SingleLine(true))
			s.checkInQuietButton("checkin-status-refresh", Localize("刷新"), data.StatusPhase == state.CheckStatusLoading || !data.Linked).
				Style(style.Height(30), style.Radius(15), style.Padding(0, 12)).OnClick(func() { wishInvoke(data.OnStatus) })
		})
		haveRole := data.Role.RoleID != "" || data.Role.Name != ""
		switch data.StatusPhase {
		case state.CheckStatusFailed:
			reason := checkInFailureText(data.StatusFailure)
			if reason == "" {
				reason = Localize("请稍后再试")
			}
			line := Localize("读取游戏信息失败 · ") + reason
			if haveRole {
				line = Localize("刷新失败 · ") + reason + Localize("；下面仍是上次获取的数值。")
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
			ui.Text(Localize("尚未读取游戏信息。点「刷新」从塔吉多获取当前数值。")).Style(style.FontSize(checkinTextBody), style.TextColor(muted))
			return
		}
		role := data.Role
		s.roleResourceGrid(role, toneText)
		hairlineRule()
		secondary := fmt.Sprintf(Localize("角色等级 %d · 鉴别等级 %d · 登录 %d 天 · 角色 %d"), role.Level, role.WorldLevel, role.LoginDays, role.CharCount)
		if role.Server != "" {
			secondary += " · " + role.Server
		}
		if role.AchievementTotal > 0 {
			secondary += fmt.Sprintf(Localize(" · 成就 %d/%d"), role.Achievement, role.AchievementTotal)
		}
		ui.Text(secondary).Style(style.FontSize(checkinTextBody), style.TextColor(paper.Alpha(.84)), style.SingleLine(true), style.Shrink(1)).Tooltip(secondary)
		ui.Text(Localize("数值来自塔吉多；本性像素在首页显示恢复倒计时，备用体力与溢出数据未提供。")).Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.5))
		for _, note := range roleDataNotes(role) {
			ui.Text(note).Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.5))
		}
	})
}

// roleDataNotes explains the two role-home fields whose raw values need
// correction or may be absent until the game save syncs.
func roleDataNotes(role state.CheckInRole) []string {
	var notes []string
	if role.CityStaminaAssumed {
		notes = append(notes, Localize("都市活力为周重置字段，服务端尚未回填，暂按上限显示。"))
	}
	if role.WeekRemainMissing {
		notes = append(notes, Localize("周本剩余来自游戏存档，当前尚未同步；完全退出游戏后刷新。"))
	}
	return notes
}

// roleResourceGrid renders 4 open hairline-divided telemetry columns on one plane
// (no nested sub-cards).
func (s *Shell) roleResourceGrid(role state.CheckInRole, toneText style.Color) {
	companion := accentReadable(s.toneCompanion())

	barMetric := func(label string, icon *ui.Bitmap, fallbackGlyph string, current, maxVal int, fill style.Color) {
		ratio := float32(0)
		has := maxVal > 0
		if has {
			ratio = min(max(float32(current)/float32(maxVal), 0), 1)
		}
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(4, 2), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
				if icon != nil {
					ui.Image(icon).Fit(ui.Contain).Style(style.Width(16), style.Height(16)).PassThrough(true)
				} else if fallbackGlyph != "" {
					ui.Box().Style(style.TextColor(fill)).Children(func() { glyph(fallbackGlyph, 13) })
				}
				ui.Text(label).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
			if has {
				ui.Row().Style(style.Align(style.End), style.Gap(4)).Children(func() {
					mono(fmt.Sprintf("%d", current), 24).Style(style.FontWeight(700), style.TextColor(paper))
					mono(fmt.Sprintf("/ %d", maxVal), 12).Style(style.TextColor(muted), style.Padding(0, 0, 3, 0))
				})
			} else {
				mono("—", 24).Style(style.FontWeight(700), style.TextColor(paper))
			}
			progressTrack(ratio, 3.5, fill)
		})
	}

	segMetric := func(label, fallbackGlyph, bigVal, suffix string, filled, total int, fill style.Color) {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(4, 2), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Box().Style(style.TextColor(fill)).Children(func() { glyph(fallbackGlyph, 13) })
				ui.Text(label).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
			ui.Row().Style(style.Align(style.End), style.Gap(4)).Children(func() {
				mono(bigVal, 24).Style(style.FontWeight(700), style.TextColor(paper))
				mono(suffix, 12).Style(style.TextColor(muted), style.Padding(0, 0, 3, 0))
			})
			segmentedGauge(filled, total, fill)
		})
	}

	weekCells := min(max(role.WeekRemain, 0), 3)
	weekValue := fmt.Sprintf("%d", role.WeekRemain)
	if role.WeekRemainMissing {
		weekCells = 0
		weekValue = "—"
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
		barMetric(Localize("本性像素"), s.StaminaIcon, "\uE9D8", role.Stamina, role.StaminaMax, toneText)
		verticalHairline()
		barMetric(Localize("都市活力"), s.CityStaminaIcon, "\uE9D7", role.CityStamina, role.CityStaminaMax, companion)
		verticalHairline()
		barMetric(Localize("今日活跃度"), nil, "\uE787", role.DayValue, 100, wishPityGreen)
		verticalHairline()
		segMetric(Localize("周本剩余"), "\uE895", weekValue, Localize("/ 3次"), weekCells, 3, style.Hex("#F5C451"))
	})
}

// roleResourceGrid2x2 arranges the four live telemetry items in an open 2x2
// matrix divided strictly by 1px hairlines — zero inner boxes.
func (s *Shell) roleResourceGrid2x2(role state.CheckInRole, toneText style.Color) {
	if s.Model.StationLayout() {
		ui.DynamicOn(compactStationWidth, func(compact bool) {
			s.stationResources(role, toneText, compact)
		})
		return
	}
	companion := accentReadable(s.toneCompanion())

	barCell := func(label string, icon *ui.Bitmap, fallbackGlyph string, current, maxVal int, fill style.Color) {
		ratio := float32(0)
		has := maxVal > 0
		if has {
			ratio = min(max(float32(current)/float32(maxVal), 0), 1)
		}
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(4, 2), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
				if icon != nil {
					ui.Image(icon).Fit(ui.Contain).Style(style.Width(17), style.Height(17)).PassThrough(true)
				} else if fallbackGlyph != "" {
					ui.Box().Style(style.TextColor(fill)).Children(func() { glyph(fallbackGlyph, 13) })
				}
				ui.Text(label).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
			if has {
				ui.Row().Style(style.Align(style.End), style.Gap(4)).Children(func() {
					mono(fmt.Sprintf("%d", current), 24).Style(style.FontWeight(700), style.TextColor(paper))
					mono(fmt.Sprintf("/ %d", maxVal), 12).Style(style.TextColor(muted), style.Padding(0, 0, 3, 0))
				})
			} else {
				mono("—", 24).Style(style.FontWeight(700), style.TextColor(paper))
			}
			progressTrack(ratio, 3.5, fill)
		})
	}

	segCell := func(label, fallbackGlyph, bigVal, suffix string, filled, total int, fill style.Color) {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(4, 2), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Box().Style(style.TextColor(fill)).Children(func() { glyph(fallbackGlyph, 13) })
				ui.Text(label).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
			ui.Row().Style(style.Align(style.End), style.Gap(4)).Children(func() {
				mono(bigVal, 24).Style(style.FontWeight(700), style.TextColor(paper))
				mono(suffix, 12).Style(style.TextColor(muted), style.Padding(0, 0, 3, 0))
			})
			segmentedGauge(filled, total, fill)
		})
	}

	weekCells := min(max(role.WeekRemain, 0), 3)
	weekValue := fmt.Sprintf("%d", role.WeekRemain)
	if role.WeekRemainMissing {
		weekCells = 0
		weekValue = "—"
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
			barCell(Localize("本性像素"), s.StaminaIcon, "\uE9D8", role.Stamina, role.StaminaMax, toneText)
			verticalHairline()
			barCell(Localize("都市活力"), s.CityStaminaIcon, "\uE9D7", role.CityStamina, role.CityStaminaMax, companion)
		})
		hairlineRule()
		ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
			barCell(Localize("今日活跃度"), nil, "\uE787", role.DayValue, 100, wishPityGreen)
			verticalHairline()
			segCell(Localize("周本剩余"), "\uE895", weekValue, Localize("/ 3次"), weekCells, 3, style.Hex("#F5C451"))
		})
	})
}

func (s *Shell) checkInFetchedLine(data checkInPageData) string {
	if data.Role.FetchedAt.IsZero() {
		return Localize("尚未获取")
	}
	stamp := data.Role.FetchedAt.In(time.Local).Format("01-02 15:04")
	switch data.StatusPhase {
	case state.CheckStatusReady:
		return Localize("获取于 ") + stamp
	case state.CheckStatusFailed:
		if data.Role.RoleID == "" && data.Role.Name == "" {
			return Localize("尚未获取")
		}
		return Localize("显示上次获取 ") + stamp
	}
	return Localize("尚未获取")
}

func (s *Shell) citizenTicket(data checkInPageData) {
	fg := s.onTone()
	ui.Row().Style(style.Width(style.Fill), style.Height(176), style.Padding(20), style.Align(style.Center), style.Background(s.tone()), style.Radius(12), style.TextColor(fg)).Draw(func(p *ui.Painter, r ui.Rect) {
		x := r.X + r.W - 148
		for y := r.Y + 10; y < r.Y+r.H-10; y += 9 {
			strokeSegment(p, x, y, x, y+4, 1, fg.Alpha(.52))
		}
		cityCircle(p, x, r.Y, 8, albumBase)
		cityCircle(p, x, r.Y+r.H, 8, albumBase)
	}).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Gap(8), style.Padding(0, 20, 0, 0)).Children(func() {
			ui.Text(Localize("海特洛市民凭证")).Style(style.FontWeight(700))
			ui.Box().Style(style.Grow(1))
			ui.Text(data.Role.Name).Style(style.FontSize(26), style.FontWeight(800), style.SingleLine(true))
			mono("UID  "+data.RoleID, 13).Style(style.TextColor(fg), style.SingleLine(true))
		})
		ui.Column().Style(style.Width(108), style.Height(108), style.Align(style.Center), style.Justify(style.Center), style.Gap(6), style.Rotate(-12), style.BorderWidth(3), style.BorderColor(fg), style.Radius(54)).Draw(func(p *ui.Painter, r ui.Rect) { cityRing(p, r.X+54, r.Y+54, 48, 1, fg) }).Children(func() {
			if !data.Role.FetchedAt.IsZero() {
				ui.Text(Localize("更新于")).Style(style.FontSize(11))
				mono(data.Role.FetchedAt.Local().Format("01.02"), 22).Style(style.FontWeight(800), style.TextColor(fg))
			} else {
				ui.Text(Localize("已关联"))
			}
			ui.Text(Localize("海特洛")).Style(style.FontSize(12), style.FontWeight(700))
		})
	})
	if meta := checkInRoleMetaLine(data.Role); meta != "" {
		ui.Text(meta).Style(style.Padding(0, 22), style.FontSize(13), style.SingleLine(true)).Tooltip(meta)
	}
}
