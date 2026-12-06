// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strings"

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

func (s *Shell) gameDataPage(c *ui.Context, data gameDataPageData) {
	toneText := s.toneText()
	surface := s.pageSurface(c, "gamedata-surface", ui.RGBA(8, 11, 20, .54))
	surface.Children(func() {
		s.pageAura(c)
		ui.Column(c.Key("gamedata-header")).Absolute().Left(contentLeft).Right(checkinInset).Top(checkinHeaderTop).Gap(6).Children(func() {
			s.pageKicker(c, "HETHEREAU DOSSIER")
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "游戏数据").FontSize(checkinTextTitle).FontWeight(700).Grow(1)
				if data.Loaded && data.Linked && !data.NeedsRelink {
					s.checkInQuietButton(c, "gamedata-refresh", "刷新", data.StatusPhase == state.CheckStatusLoading).
						Height(36).OnClick(func() { gameDataInvoke(data.OnStatus) })
				}
			})
			s.gameDataSourceLine(c, data)
		})
		ui.Scroll(c.Key("gamedata-body")).Absolute().Left(contentLeft).Right(checkinInset).Top(checkinBodyTop).Bottom(checkinBottomInset).Scrollbars(true).Children(func() {
			ui.Column(c.Key("gamedata-body-column")).FillWidth().Gap(checkinBodyGap).Children(func() {
				if !data.Loaded {
					s.gameDataLoadCard(c, data)
					return
				}
				if !data.Linked || data.NeedsRelink {
					s.gameDataAccountCard(c, data)
					return
				}
				s.gameDataRoleCard(c, data, toneText)
				if details := data.Role.Details; details != nil {
					width, _ := c.Size()
					hasLeft := len(details.Characters) > 0
					hasRight := len(details.Areas) > 0 || details.RealEstate.Total > 0 || details.Vehicle.Total > 0
					if width >= 980 && hasLeft && hasRight {
						ui.Row(c.Key("gamedata-bento")).FillWidth().Gap(18).AlignItems(ui.Start).Children(func() {
							ui.Column(c).Grow(58).Basis(0).MinWidth(0).Children(func() {
								s.gameDataCharactersCard(c, details.Characters, data.Role.CharCount, toneText, 3)
							})
							ui.Column(c).Grow(42).Basis(0).MinWidth(0).Gap(16).Children(func() {
								s.gameDataAreasCard(c, details.Areas, toneText, 1)
								s.gameDataCollectionsCard(c, details.RealEstate, details.Vehicle, toneText)
							})
						})
					} else {
						s.gameDataCharactersCard(c, details.Characters, data.Role.CharCount, toneText, 4)
						s.gameDataAreasCard(c, details.Areas, toneText, 2)
						s.gameDataCollectionsCard(c, details.RealEstate, details.Vehicle, toneText)
					}
				}
			})
		})
	})
}

func (s *Shell) gameDataSourceLine(c *ui.Context, data gameDataPageData) {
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
	ui.Row(c.Key("gamedata-source")).Gap(checkinSpaceSM).AlignItems(ui.Center).Children(func() {
		dot := muted
		if data.Linked && !data.NeedsRelink {
			dot = s.toneText()
		}
		ui.Box(c).Size(checkinSourceDotSize, checkinSourceDotSize).Radius(checkinSourceDotSize / 2).Background(dot)
		ui.Text(c, line).FontSize(checkinTextBody).TextColor(muted).SingleLine().Shrink(1).Tooltip(line)
	})
}

func (s *Shell) gameDataLoadCard(c *ui.Context, data gameDataPageData) {
	card := checkInCard(c, "gamedata-load")
	card.Children(func() {
		title, body := "正在读取游戏数据", "读取完成后会显示角色、探索、房产和载具信息。"
		if data.LoadFailure != state.CheckInFailureNone {
			title, body = "无法读取游戏数据", checkInFailureText(data.LoadFailure)
		}
		ui.Text(c, title).FontSize(checkinTextHelp).FontWeight(600)
		ui.Text(c, body).FontSize(checkinTextBody).TextColor(muted).LineHeight(wishBodyLineHeight)
		if data.LoadFailure != state.CheckInFailureNone {
			s.checkInQuietButton(c, "gamedata-load-retry", "重试读取", false).AlignSelf(ui.Start).OnClick(func() { gameDataInvoke(data.OnLoad) })
		}
	})
}

func (s *Shell) gameDataAccountCard(c *ui.Context, data gameDataPageData) {
	card := checkInCard(c, "gamedata-account")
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
		})
		switch {
		case data.Linked:
			role := data.RoleID
			if data.Role.Name != "" {
				role = data.Role.Name + " · " + data.RoleID
			}
			ui.Text(c, "角色 "+role).FontSize(checkinTextHelp).FontWeight(600).SingleLine().Shrink(1)
			ui.Text(c, "这条关联已失效，本地记录仍然保留；重新关联后才能读取游戏数据。").
				FontSize(checkinTextBody).TextColor(muted).LineHeight(wishBodyLineHeight)
			s.accentButton(c, "gamedata-relink", "重新关联").AlignSelf(ui.Start).OnClick(func() { gameDataInvoke(data.OnRelink) })
		case data.AccountID == "":
			ui.Text(c, "还没有已保存的游戏账号").FontSize(checkinTextHelp).FontWeight(600)
			ui.Text(c, "启动游戏并在登录窗口勾选「在此设备保存账号」，回来就能关联塔吉多。").
				FontSize(checkinTextBody).TextColor(muted).LineHeight(wishBodyLineHeight)
			if data.CanLaunch {
				s.accentButton(c, "gamedata-start-game", "启动游戏并保存账号").AlignSelf(ui.Start).OnClick(func() { gameDataInvoke(data.OnStartGame) })
			}
		default:
			ui.Text(c, "关联塔吉多后读取游戏数据").FontSize(checkinTextHelp).FontWeight(600)
			ui.Text(c, "关联会复用已保存的游戏账号直接完成，无需短信；也可以改用短信登录。关联会顶掉手机上已登录的塔吉多。").
				FontSize(checkinTextBody).TextColor(muted).LineHeight(wishBodyLineHeight)
			s.accentButton(c, "gamedata-relink", "去关联塔吉多").AlignSelf(ui.Start).OnClick(func() { gameDataInvoke(data.OnRelink) })
		}
	})
}

func (s *Shell) gameDataRoleCard(c *ui.Context, data gameDataPageData, toneText ui.Color) {
	card := checkInAuraCard(c, "gamedata-role", s.tone()).Gap(14)
	card.Label("角色概览")
	card.Children(func() {
		role := data.Role
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			s.roleAvatarBadge(c, role.Name, 46)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					name := role.Name
					if name == "" {
						name = data.RoleID
					}
					ui.Text(c, name).FontSize(18).FontWeight(700).TextColor(paper).SingleLine().Shrink(1)
					ui.Row(c).Height(20).Padding(0, 8).Radius(10).AlignItems(ui.Center).
						Background(ui.RGBA(255, 255, 255, .07)).Children(func() {
						ui.Text(c, "角色概览").FontSize(11).FontWeight(600).TextColor(muted).SingleLine()
					})
				})
				meta := "UID " + data.RoleID
				if role.Server != "" {
					meta += " · " + role.Server
				}
				ui.Text(c, meta).Font(monoFont).FontSize(12).TextColor(muted).SingleLine().Shrink(1)
			})
			ui.Text(c, s.checkInFetchedLine(checkInPageData{Role: role, StatusPhase: data.StatusPhase})).
				FontSize(checkinTextCaption).TextColor(muted).SingleLine()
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
			ui.Text(c, line).FontSize(checkinTextBody).TextColor(s.wishWarningColor()).LineHeight(wishBodyLineHeight)
			if !haveRole {
				s.checkInQuietButton(c, "gamedata-status-retry", "重试", false).AlignSelf(ui.Start).OnClick(func() { gameDataInvoke(data.OnStatus) })
				return
			}
		case state.CheckStatusLoading:
			if !haveRole {
				ui.Text(c, "正在读取游戏数据…").FontSize(checkinTextBody).TextColor(muted)
				return
			}
		case state.CheckStatusReady:
			if !haveRole {
				return
			}
		default:
			if !haveRole {
				ui.Text(c, "尚未读取游戏数据。点「刷新」从塔吉多获取。").FontSize(checkinTextBody).TextColor(muted)
				s.checkInQuietButton(c, "gamedata-status-refresh", "刷新", false).AlignSelf(ui.Start).OnClick(func() { gameDataInvoke(data.OnStatus) })
				return
			}
		}

		s.roleResourceGrid(c, role, toneText)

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
		ui.Row(c).FillWidth().Padding(8, 12).Radius(12).Background(ui.RGBA(255, 255, 255, .04)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, secondary).FontSize(checkinTextBody).TextColor(paper.Alpha(.84)).SingleLine().Shrink(1).Tooltip(secondary)
		})
		ui.Text(c, "数值来自塔吉多；未提供的字段显示为空，不做推算。").FontSize(checkinTextCaption).TextColor(muted).LineHeight(1.5)
	})
}

func (s *Shell) gameDataCharactersCard(c *ui.Context, characters []state.CheckInCharacter, total int, toneText ui.Color, perRow int) {
	if len(characters) == 0 {
		return
	}
	card := checkInCard(c, "gamedata-characters")
	card.Label("角色收集")
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(checkinSpaceSM).Children(func() {
			ui.Text(c, "角色收集").FontSize(checkinTextHelp).FontWeight(700)
			ui.Box(c).Grow(1)
			label := fmt.Sprintf("已读取 %d 名", len(characters))
			if total > len(characters) {
				label += fmt.Sprintf(" · 服务器报告共 %d 名", total)
			}
			ui.Row(c).Height(22).Padding(0, 10).Radius(11).AlignItems(ui.Center).
				Background(ui.RGBA(255, 255, 255, .06)).Children(func() {
				ui.Text(c, label).FontSize(11).TextColor(muted).SingleLine()
			})
		})
		s.gameDataGrid(c, len(characters), perRow, func(i int) {
			s.gameDataCharacterCard(c, characters[i], toneText)
		})
	})
}

func gameDataQualityColor(code string, fallback ui.Color) ui.Color {
	switch strings.ToUpper(code) {
	case "ITEM_QUALITY_ORANGE":
		return ui.Hex("#FFB84D")
	case "ITEM_QUALITY_PURPLE":
		return ui.Hex("#B98EFF")
	case "ITEM_QUALITY_BLUE":
		return ui.Hex("#66B8FF")
	case "ITEM_QUALITY_GREEN":
		return wishPityGreen
	}
	return fallback
}

func (s *Shell) gameDataCharacterCard(c *ui.Context, ch state.CheckInCharacter, toneText ui.Color) {
	qColor := gameDataQualityColor(ch.Quality, toneText)
	card := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(12, 14).Radius(15).Clip().
		Background(ui.RGBA(255, 255, 255, .048)).Border(1, qColor.Alpha(.22)).Gap(7)
	card.Label("角色 " + ch.Name)
	card.Children(func() {
		// Luminous quality top radial prism flare + glowing crown bar.
		ui.Box(c).Absolute().Left(0).Right(0).Top(0).Height(56).PassThrough().RadialGradient(ui.RadialGradient{
			Center: ui.Point{X: .5, Y: 0},
			Radius: 96,
			Stops: []ui.GradientStop{
				{Color: qColor.Alpha(.20), At: 0},
				{Color: ui.Transparent, At: 1},
			},
		})
		ui.Box(c).Absolute().Left(14).Right(14).Top(0).Height(2).Radius(1).Background(qColor.Alpha(.90)).PassThrough()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, ch.Name).FontSize(14).FontWeight(700).TextColor(paper).SingleLine().Grow(1).Shrink(1)
			if quality := gameDataQualityLabel(ch.Quality); quality != "" {
				ui.Row(c).Height(20).Padding(0, 7).Radius(10).AlignItems(ui.Center).
					Background(qColor.Alpha(.16)).Border(1, qColor.Alpha(.40)).Children(func() {
					mono(c, quality, 11).FontWeight(700).TextColor(qColor)
				})
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			if element := gameDataElementLabel(ch.ElementType); element != "" {
				s.gameDataChip(c, element, toneText)
			}
			if ch.Level > 0 {
				mono(c, fmt.Sprintf("Lv.%d", ch.Level), 12).FontWeight(600).TextColor(paper.Alpha(.88))
			}
			if ch.Awaken > 0 {
				ui.Text(c, fmt.Sprintf("觉醒 %d", ch.Awaken)).FontSize(11).TextColor(muted).SingleLine()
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
			ui.Text(c, strings.Join(parts, " · ")).FontSize(11).TextColor(muted).SingleLine()
		}
	})
}

func (s *Shell) gameDataChip(c *ui.Context, text string, tone ui.Color) {
	ui.Row(c).Height(20).Padding(0, 8).Radius(10).
		Background(tone.Alpha(.14)).Border(checkinHairlineWidth, tone.Alpha(.38)).AlignItems(ui.Center).
		Children(func() { ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(tone).SingleLine() })
}

func (s *Shell) gameDataAreasCard(c *ui.Context, areas []state.CheckInArea, toneText ui.Color, cols int) {
	if len(areas) == 0 {
		return
	}
	card := checkInCard(c, "gamedata-areas")
	card.Label("区域探索")
	card.Children(func() {
		ui.Text(c, "区域探索").FontSize(checkinTextHelp).FontWeight(700)
		for start := 0; start < len(areas); start += cols {
			start := start
			ui.Row(c).FillWidth().Gap(checkinStatGap).AlignItems(ui.Stretch).Children(func() {
				for i := 0; i < cols; i++ {
					if start+i < len(areas) {
						area := areas[start+i]
						s.checkInStat(c, area.Name, area.Progress, area.Total, toneText)
					} else {
						ui.Box(c).Grow(1).Basis(0)
					}
				}
			})
		}
		ui.Text(c, "进度来自塔吉多；尚未解锁的区域可能没有进度。").
			FontSize(checkinTextCaption).TextColor(muted).LineHeight(1.5)
	})
}

func (s *Shell) gameDataCollectionsCard(c *ui.Context, realEstate, vehicle state.CheckInCollection, toneText ui.Color) {
	if realEstate.Total == 0 && vehicle.Total == 0 {
		return
	}
	card := checkInCard(c, "gamedata-collections")
	card.Label("房产与载具")
	card.Children(func() {
		ui.Text(c, "房产与载具").FontSize(checkinTextHelp).FontWeight(700)
		ui.Row(c).FillWidth().Gap(checkinStatGap).AlignItems(ui.Stretch).Children(func() {
			gameDataCollection(c, "房产", realEstate, toneText)
			gameDataCollection(c, "载具", vehicle, toneText)
		})
	})
}

func gameDataCollection(c *ui.Context, label string, collection state.CheckInCollection, tone ui.Color) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(14, 16).Radius(14).
		Background(ui.RGBA(255, 255, 255, .045)).Border(1, ui.RGBA(255, 255, 255, .08)).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(paper).SingleLine().Grow(1)
			if collection.ShowName != "" {
				ui.Row(c).Height(20).Padding(0, 8).Radius(10).AlignItems(ui.Center).
					Background(ui.RGBA(255, 255, 255, .07)).Children(func() {
					ui.Text(c, "当前展示 "+collection.ShowName).FontSize(11).TextColor(muted).SingleLine()
				})
			}
		})
		text := "—"
		ratio := float32(0)
		if collection.Total > 0 {
			text = fmt.Sprintf("%d / %d", collection.Own, collection.Total)
			ratio = min(max(float32(collection.Own)/float32(collection.Total), 0), 1)
		}
		mono(c, text, 21).FontWeight(700).TextColor(paper)
		if collection.Total > 0 {
			progressTrack(c, ratio, checkinMeterHeight, tone)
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

func (s *Shell) gameDataGrid(c *ui.Context, count, perRow int, item func(int)) {
	for start := 0; start < count; start += perRow {
		start := start
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
			for i := 0; i < perRow; i++ {
				if start+i < count {
					item(start + i)
				} else {
					ui.Box(c).Grow(1).Basis(0)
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
