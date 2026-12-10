// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// gameDataPageData is a UI-thread projection of the same role summary the
// check-in page reads. It adds no request of its own: opening this page uses
// the check-in status path, and every action only dispatches an event.
type gameDataPageData struct {
	AccountID   string
	RoleID      string
	Linked      bool
	NeedsRelink bool
	Loaded      bool
	LoadFailure state.CheckInFailure

	StatusPhase   state.CheckInStatusPhase
	StatusFailure state.CheckInFailure
	Role          state.CheckInRole
	CanLaunch     bool

	OnLoad      func()
	OnStatus    func()
	OnRelink    func()
	OnStartGame func()
}

func (s *Shell) gameDataPage(data gameDataPageData) {
	c := ui.Current()
	toneText := s.toneText()
	surface := s.pageSurface("gamedata-surface", style.RGBA(8, 11, 20, .54))
	surface.Children(func() {
		s.pageAura()
		ui.Column().Key("gamedata-header").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(checkinInset), style.Top(checkinHeaderTop), style.Gap(6)).Children(func() {
			s.pageKicker("HETHEREAU DOSSIER")
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("游戏数据").Style(style.FontSize(checkinTextTitle), style.FontWeight(700), style.Grow(1))
				if data.Loaded && data.Linked && !data.NeedsRelink {
					s.checkInQuietButton("gamedata-refresh", "刷新", data.StatusPhase == state.CheckStatusLoading).
						Style(style.Height(36)).OnClick(func() { gameDataInvoke(data.OnStatus) })
				}
			})
			s.gameDataSourceLine(data)
		})
		ui.ScrollView().Key("gamedata-body").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(checkinInset), style.Top(checkinBodyTop), style.Bottom(checkinBottomInset)).Scrollbars(true).Children(func() {
			ui.Column().Key("gamedata-body-column").Style(style.Width(style.Fill), style.Gap(checkinBodyGap)).Children(func() {
				if !data.Loaded {
					s.gameDataLoadCard(data)
					return
				}
				if !data.Linked || data.NeedsRelink {
					s.gameDataAccountCard(data)
					return
				}
				s.gameDataRoleCard(data, toneText)
				if details := data.Role.Details; details != nil {
					hasLeft := len(details.Characters) > 0
					hasRight := len(details.Areas) > 0 || details.RealEstate.Total > 0 || details.Vehicle.Total > 0
					ui.DynamicOn(func() bool {
						return c.Size().Get().Width >= 980 && hasLeft && hasRight
					}, func(wide bool) {
						if wide {
							ui.Row().Key("gamedata-bento").Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Start)).Children(func() {
								ui.Column().Style(style.Grow(58), style.Basis(0), style.MinWidth(0)).Children(func() {
									s.gameDataCharactersCard(details.Characters, data.Role.CharCount, toneText, 3)
								})
								ui.Column().Style(style.Grow(42), style.Basis(0), style.MinWidth(0), style.Gap(16)).Children(func() {
									s.gameDataAreasCard(details.Areas, toneText, 1)
									s.gameDataCollectionsCard(details.RealEstate, details.Vehicle, toneText)
								})
							})
						} else {
							s.gameDataCharactersCard(details.Characters, data.Role.CharCount, toneText, 4)
							s.gameDataAreasCard(details.Areas, toneText, 2)
							s.gameDataCollectionsCard(details.RealEstate, details.Vehicle, toneText)
						}
					})
				}
			})
		})
	})
}

func (s *Shell) gameDataSourceLine(data gameDataPageData) {
	line := "未关联塔吉多"
	switch {
	case data.Linked && data.NeedsRelink:
		line = "塔吉多关联已失效"
	case data.Linked:
		line = "塔吉多"
		if data.Role.Name != "" {
			line += " · " + data.Role.Name
		} else if data.RoleID != "" {
			line += " · " + data.RoleID
		}
	case data.AccountID == "":
		line = "还没有已保存的游戏账号"
	}
	if data.Loaded && data.Linked && !data.NeedsRelink {
		fetched := s.checkInFetchedLine(checkInPageData{Role: data.Role, StatusPhase: data.StatusPhase})
		line += " · " + fetched
	}
	ui.Row().Key("gamedata-source").Style(style.Gap(checkinSpaceSM), style.Align(style.Center)).Children(func() {
		dot := muted
		if data.Linked && !data.NeedsRelink {
			dot = s.toneText()
		}
		ui.Box().Style(style.Width(checkinSourceDotSize), style.Height(checkinSourceDotSize), style.Radius(checkinSourceDotSize/2), style.Background(dot))
		ui.Text(line).Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(line)
	})
}

func (s *Shell) gameDataLoadCard(data gameDataPageData) {
	card := checkInCard("gamedata-load")
	card.Children(func() {
		title, body := "正在读取游戏数据", "读取完成后会显示角色、探索、房产和载具信息。"
		if data.LoadFailure != state.CheckInFailureNone {
			title, body = "无法读取游戏数据", checkInFailureText(data.LoadFailure)
		}
		ui.Text(title).Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
		ui.Text(body).Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
		if data.LoadFailure != state.CheckInFailureNone {
			s.checkInQuietButton("gamedata-load-retry", "重试读取", false).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnLoad) })
		}
	})
}

func (s *Shell) gameDataAccountCard(data gameDataPageData) {
	card := checkInCard("gamedata-account")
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
		})
		switch {
		case data.Linked:
			role := data.RoleID
			if data.Role.Name != "" {
				role = data.Role.Name + " · " + data.RoleID
			}
			ui.Text("角色 "+role).Style(style.FontSize(checkinTextHelp), style.FontWeight(600), style.SingleLine(true), style.Shrink(1))
			ui.Text("这条关联已失效，本地记录仍然保留；重新关联后才能读取游戏数据。").
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			s.accentButton("gamedata-relink", "重新关联").Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnRelink) })
		case data.AccountID == "":
			ui.Text("还没有已保存的游戏账号").Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
			ui.Text("启动游戏并在登录窗口勾选「在此设备保存账号」，回来就能关联塔吉多。").
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			if data.CanLaunch {
				s.accentButton("gamedata-start-game", "启动游戏并保存账号").Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnStartGame) })
			}
		default:
			ui.Text("关联塔吉多后读取游戏数据").Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
			ui.Text("关联会复用已保存的游戏账号直接完成，无需短信；也可以改用短信登录。关联会顶掉手机上已登录的塔吉多。").
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			s.accentButton("gamedata-relink", "去关联塔吉多").Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnRelink) })
		}
	})
}

func (s *Shell) gameDataRoleCard(data gameDataPageData, toneText style.Color) {
	card := checkInAuraCard("gamedata-role", s.tone()).Style(style.Gap(14))
	card.Label("角色概览")
	card.Children(func() {
		role := data.Role
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14)).Children(func() {
			s.roleAvatarBadge(role.Name, 46)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
					name := role.Name
					if name == "" {
						name = data.RoleID
					}
					ui.Text(name).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
					ui.Row().Style(style.Height(20), style.Padding(0, 8), style.Radius(10), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .07))).Children(func() {
						ui.Text("角色概览").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(muted), style.SingleLine(true))
					})
				})
				meta := "UID " + data.RoleID
				if role.Server != "" {
					meta += " · " + role.Server
				}
				ui.Text(meta).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(muted), style.SingleLine(true), style.Shrink(1))
			})
			ui.Text(s.checkInFetchedLine(checkInPageData{Role: role, StatusPhase: data.StatusPhase})).
				Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.SingleLine(true))
		})
		haveRole := role.RoleID != "" || role.Name != ""
		switch data.StatusPhase {
		case state.CheckStatusFailed:
			reason := checkInFailureText(data.StatusFailure)
			if reason == "" {
				reason = "请稍后再试"
			}
			line := "读取游戏数据失败 · " + reason
			if haveRole {
				line = "刷新失败 · " + reason + "；下面仍是上次获取的数据。"
			}
			ui.Text(line).Style(style.FontSize(checkinTextBody), style.TextColor(s.wishWarningColor()), style.LineHeight(wishBodyLineHeight))
			if !haveRole {
				s.checkInQuietButton("gamedata-status-retry", "重试", false).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnStatus) })
				return
			}
		case state.CheckStatusLoading:
			if !haveRole {
				ui.Text("正在读取游戏数据…").Style(style.FontSize(checkinTextBody), style.TextColor(muted))
				return
			}
		case state.CheckStatusReady:
			if !haveRole {
				return
			}
		default:
			if !haveRole {
				ui.Text("尚未读取游戏数据。点「刷新」从塔吉多获取。").Style(style.FontSize(checkinTextBody), style.TextColor(muted))
				s.checkInQuietButton("gamedata-status-refresh", "刷新", false).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnStatus) })
				return
			}
		}

		s.roleResourceGrid(role, toneText)

		// Crisp secondary badges strip.
		secondary := fmt.Sprintf("角色等级 %d · 鉴别等级 %d · 登录 %d 天", role.Level, role.WorldLevel, role.LoginDays)
		if role.CharCount > 0 {
			secondary += fmt.Sprintf(" · 角色 %d", role.CharCount)
		}
		if role.Server != "" {
			secondary += " · " + role.Server
		}
		if role.AchievementTotal > 0 {
			secondary += fmt.Sprintf(" · 成就 %d/%d", role.Achievement, role.AchievementTotal)
		}
		ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .04)), style.Align(style.Center)).Children(func() {
			ui.Text(secondary).Style(style.FontSize(checkinTextBody), style.TextColor(paper.Alpha(.84)), style.SingleLine(true), style.Shrink(1)).Tooltip(secondary)
		})
		ui.Text("数值来自塔吉多；未提供的字段显示为空，不做推算。").Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.5))
	})
}

func (s *Shell) gameDataCharactersCard(characters []state.CheckInCharacter, total int, toneText style.Color, perRow int) {
	if len(characters) == 0 {
		return
	}
	card := checkInCard("gamedata-characters")
	card.Label("角色收集")
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM)).Children(func() {
			ui.Text("角色收集").Style(style.FontSize(checkinTextHelp), style.FontWeight(700))
			ui.Box().Style(style.Grow(1))
			label := fmt.Sprintf("已读取 %d 名", len(characters))
			if total > len(characters) {
				label += fmt.Sprintf(" · 服务器报告共 %d 名", total)
			}
			ui.Row().Style(style.Height(22), style.Padding(0, 10), style.Radius(11), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .06))).Children(func() {
				ui.Text(label).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
			})
		})
		s.gameDataGrid(len(characters), perRow, func(i int) {
			s.gameDataCharacterCard(characters[i], toneText)
		})
	})
}

func gameDataQualityColor(code string, fallback style.Color) style.Color {
	switch strings.ToUpper(code) {
	case "ITEM_QUALITY_ORANGE":
		return style.Hex("#FFB84D")
	case "ITEM_QUALITY_PURPLE":
		return style.Hex("#B98EFF")
	case "ITEM_QUALITY_BLUE":
		return style.Hex("#66B8FF")
	case "ITEM_QUALITY_GREEN":
		return wishPityGreen
	}
	return fallback
}

func (s *Shell) gameDataCharacterCard(ch state.CheckInCharacter, toneText style.Color) {
	qColor := gameDataQualityColor(ch.Quality, toneText)
	card := ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(12, 14), style.Radius(15), style.Overflow(style.Clip), style.Background(style.RGBA(255, 255, 255, .048)), style.BorderWidth(1), style.BorderColor(qColor.Alpha(.22)), style.Gap(7))
	card.Label("角色 " + ch.Name)
	card.Children(func() {
		// Luminous quality top radial prism flare + glowing crown bar.
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Height(56), ui.GradientFill(ui.RadialGradient{
			Center: ui.Point{X: .5, Y: 0},
			Radius: 96,
			Stops: []ui.GradientStop{
				{Color: qColor.Alpha(.20), At: 0},
				{Color: style.Transparent, At: 1},
			},
		})).PassThrough(true)

		ui.Box().Style(style.Position(style.Absolute), style.Left(14), style.Right(14), style.Top(0), style.Height(2), style.Radius(1), style.Background(qColor.Alpha(.90))).PassThrough(true)
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
			ui.Text(ch.Name).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1))
			if quality := gameDataQualityLabel(ch.Quality); quality != "" {
				ui.Row().Style(style.Height(20), style.Padding(0, 7), style.Radius(10), style.Align(style.Center), style.Background(qColor.Alpha(.16)), style.BorderWidth(1), style.BorderColor(qColor.Alpha(.40))).Children(func() {
					mono(quality, 11).Style(style.FontWeight(700), style.TextColor(qColor))
				})
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
			if element := gameDataElementLabel(ch.ElementType); element != "" {
				s.gameDataChip(element, toneText)
			}
			if ch.Level > 0 {
				mono(fmt.Sprintf("Lv.%d", ch.Level), 12).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.88)))
			}
			if ch.Awaken > 0 {
				ui.Textf("觉醒 %d", ch.Awaken).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
			}
		})
		if ch.MixLevel > 0 || ch.Likeability > 0 {
			var parts []string
			if ch.MixLevel > 0 {
				parts = append(parts, fmt.Sprintf("共鸣 %d", ch.MixLevel))
			}
			if ch.Likeability > 0 {
				parts = append(parts, fmt.Sprintf("好感 %d", ch.Likeability))
			}
			ui.Text(strings.Join(parts, " · ")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
		}
	})
}

func (s *Shell) gameDataChip(text string, tone style.Color) {
	ui.Row().Style(style.Height(20), style.Padding(0, 8), style.Radius(10), style.Background(tone.Alpha(.14)), style.BorderWidth(checkinHairlineWidth), style.BorderColor(tone.Alpha(.38)), style.Align(style.Center)).
		Children(func() {
			ui.Text(text).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(tone), style.SingleLine(true))
		})
}

func (s *Shell) gameDataAreasCard(areas []state.CheckInArea, toneText style.Color, cols int) {
	if len(areas) == 0 {
		return
	}
	card := checkInCard("gamedata-areas")
	card.Label("区域探索")
	card.Children(func() {
		ui.Text("区域探索").Style(style.FontSize(checkinTextHelp), style.FontWeight(700))
		for start := 0; start < len(areas); start += cols {
			start := start
			ui.Row().Style(style.Width(style.Fill), style.Gap(checkinStatGap), style.Align(style.Stretch)).Children(func() {
				for i := 0; i < cols; i++ {
					if start+i < len(areas) {
						area := areas[start+i]
						s.checkInStat(area.Name, area.Progress, area.Total, toneText)
					} else {
						ui.Box().Style(style.Grow(1), style.Basis(0))
					}
				}
			})
		}
		ui.Text("进度来自塔吉多；尚未解锁的区域可能没有进度。").
			Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.5))
	})
}

func (s *Shell) gameDataCollectionsCard(realEstate, vehicle state.CheckInCollection, toneText style.Color) {
	if realEstate.Total == 0 && vehicle.Total == 0 {
		return
	}
	card := checkInCard("gamedata-collections")
	card.Label("房产与载具")
	card.Children(func() {
		ui.Text("房产与载具").Style(style.FontSize(checkinTextHelp), style.FontWeight(700))
		ui.Row().Style(style.Width(style.Fill), style.Gap(checkinStatGap), style.Align(style.Stretch)).Children(func() {
			gameDataCollection("房产", realEstate, toneText)
			gameDataCollection("载具", vehicle, toneText)
		})
	})
}

func gameDataCollection(label string, collection state.CheckInCollection, tone style.Color) {
	ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(14, 16), style.Radius(14), style.Background(style.RGBA(255, 255, 255, .045)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08)), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true), style.Grow(1))
			if collection.ShowName != "" {
				ui.Row().Style(style.Height(20), style.Padding(0, 8), style.Radius(10), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .07))).Children(func() {
					ui.Text("当前展示 "+collection.ShowName).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
				})
			}
		})
		text := "—"
		ratio := float32(0)
		if collection.Total > 0 {
			text = fmt.Sprintf("%d / %d", collection.Own, collection.Total)
			ratio = min(max(float32(collection.Own)/float32(collection.Total), 0), 1)
		}
		mono(text, 21).Style(style.FontWeight(700), style.TextColor(paper))
		if collection.Total > 0 {
			progressTrack(ratio, checkinMeterHeight, tone)
		}
	})
}

func gameDataQualityLabel(code string) string {
	switch strings.ToUpper(code) {
	case "ITEM_QUALITY_ORANGE":
		return "S"
	case "ITEM_QUALITY_PURPLE":
		return "A"
	case "ITEM_QUALITY_BLUE":
		return "B"
	case "ITEM_QUALITY_GREEN":
		return "C"
	case "ITEM_QUALITY_WHITE":
		return "N"
	}
	return ""
}

func gameDataElementLabel(code string) string {
	switch strings.ToUpper(code) {
	case "CHARACTER_ELEMENT_TYPE_PSYCHE":
		return "魂"
	case "CHARACTER_ELEMENT_TYPE_COSMOS":
		return "光"
	case "CHARACTER_ELEMENT_TYPE_NATURE":
		return "灵"
	case "CHARACTER_ELEMENT_TYPE_INCANTATION":
		return "咒"
	case "CHARACTER_ELEMENT_TYPE_CHAOS":
		return "暗"
	case "CHARACTER_ELEMENT_TYPE_LAKSHANA":
		return "相"
	}
	return ""
}

func (s *Shell) gameDataGrid(count, perRow int, item func(int)) {
	for start := 0; start < count; start += perRow {
		start := start
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Stretch)).Children(func() {
			for i := 0; i < perRow; i++ {
				if start+i < count {
					item(start + i)
				} else {
					ui.Box().Style(style.Grow(1), style.Basis(0))
				}
			}
		})
	}
}

func gameDataInvoke(fn func()) {
	if fn != nil {
		fn()
	}
}
