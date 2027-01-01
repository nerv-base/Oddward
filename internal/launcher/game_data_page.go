// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/gamemedia"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/uitext"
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
	Image         func(string) *ui.Bitmap

	OnLoad      func()
	OnStatus    func()
	OnRelink    func()
	OnStartGame func()
}

var characterSelectorTransition = &ui.Transition{Pose: true, Animation: ui.Animation{Duration: selectorDuration, Ease: pageEaseOut}}

// 只在列表与档案之间切换时更换容器。图片到达、切装备和刷新数据均在原容器内更新。
func (s *Shell) gameDataPageMount() {
	sig := s.ensureSignals()
	first := true
	ui.DynamicOn(func() bool {
		_ = sig.gameData.Get()
		return s.Model.Station.Record.Open
	}, func(open bool) {
		key := "roster"
		if open {
			key = "profile"
		}
		content := canvas(key)
		if !first && s.Model.StationLayout() {
			s.subpageArrival(content, open)
		}
		first = false
		content.Children(func() {
			ui.Dynamic(func() {
				_ = sig.gameData.Get()
				_ = sig.tone.Get()
				s.gameDataPage(s.gameDataProjection())
				s.footer()
			})
		})
	})
}

func (s *Shell) gameDataPage(data gameDataPageData) {
	s.maskRole(&data.RoleID, &data.Role)
	c := ui.Current()
	toneText := s.toneText()
	r := s.Model.Station.Record
	if r.Open && data.Linked && !data.NeedsRelink && data.Role.Details != nil && r.RoleID == s.Model.CheckIn.RoleID {
		list := data.Role.Details.Characters
		if r.Character < len(list) && list[r.Character].ID == r.ID {
			s.characterRecord(list, data.Image)
			return
		}
	}
	surface := canvas("gamedata-surface")
	left, right, bodyTop := contentLeft, checkinInset, checkinBodyTop
	d := data.Role.Details
	album := s.Model.StationLayout() && c.Size().Get().Width >= 960 && d != nil && len(d.Characters) > 0 && data.Loaded && data.Linked && !data.NeedsRelink
	if s.Model.StationLayout() {
		left, right, bodyTop = stationLeft, stationInset, featureHeaderRule+24
	}
	surface.Children(func() {
		refresh := func() {
			if data.Loaded && data.Linked && !data.NeedsRelink {
				s.checkInQuietButton("gamedata-refresh", Localize("刷新"), data.StatusPhase == state.CheckStatusLoading).OnClick(func() { gameDataInvoke(data.OnStatus) })
			}
		}
		if s.Model.StationLayout() {
			s.stationHeader("gamedata-header", Localize("游戏数据"), func() { s.gameDataSourceLine(data) }, func() {
				if album {
					s.rosterActions(d.Characters)
				}
				refresh()
			})
		} else {
			ui.Column().Key("gamedata-header").Style(style.Position(style.Absolute), style.Left(left), style.Right(right), style.Top(checkinHeaderTop), style.Gap(5)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Text(Localize("游戏数据")).Style(style.FontSize(checkinTextTitle), style.FontWeight(700))
					ui.Box().Style(style.Grow(1))
					refresh()
				})
				s.gameDataSourceLine(data)
			})
		}
		ui.ScrollView().Key("gamedata-body").Style(style.Position(style.Absolute), style.Left(left), style.Right(right), style.Top(bodyTop), style.Bottom(checkinBottomInset)).Scrollbars(true).Children(func() {
			ui.Column().Key("gamedata-body-column").Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
				if !data.Loaded {
					s.gameDataLoadCard(data)
					return
				}
				if !data.Linked || data.NeedsRelink {
					s.gameDataAccountCard(data)
					return
				}
				if album {
					ui.Row().Style(style.Width(style.Fill), style.Gap(48), style.Align(style.Start)).Children(func() {
						ui.Column().Style(style.Grow(62), style.MinWidth(0), style.Basis(0)).Children(func() { s.gameDataCharactersCard(d.Characters, data.Role.CharCount, toneText, 3, data.Image) })
						ui.Column().Style(style.Grow(38), style.MinWidth(0), style.Basis(0), style.Gap(16)).Children(func() {
							s.gameDataRoleCard(data, toneText)
							s.gameDataExplorationAndAssetsSheet(d.Areas, d.RealEstate, d.Vehicle, toneText)
						})
					})
					ui.Text(Localize("角色数据来自塔吉多。空幕评分按异环工坊公开权重计算，满分 350。")).Style(style.FontSize(checkinTextCaption), style.TextColor(muted))
					return
				}
				s.gameDataRoleCard(data, toneText)
				if details := data.Role.Details; details != nil {
					hasLeft := len(details.Characters) > 0
					hasRight := len(details.Areas) > 0 || details.RealEstate.Total > 0 || details.Vehicle.Total > 0
					ui.DynamicOn(func() bool {
						return c.Size().Get().Width >= 960 && hasLeft && hasRight
					}, func(wide bool) {
						if wide {
							ui.Row().Key("gamedata-bento").Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Start)).Children(func() {
								ui.Column().Style(style.Grow(58), style.Basis(0), style.MinWidth(0)).Children(func() {
									s.gameDataCharactersCard(details.Characters, data.Role.CharCount, toneText, 2, data.Image)
								})
								ui.Column().Style(style.Grow(42), style.Basis(0), style.MinWidth(0)).Children(func() {
									s.gameDataExplorationAndAssetsSheet(details.Areas, details.RealEstate, details.Vehicle, toneText)
								})
							})
						} else {
							s.gameDataCharactersCard(details.Characters, data.Role.CharCount, toneText, 2, data.Image)
							s.gameDataExplorationAndAssetsSheet(details.Areas, details.RealEstate, details.Vehicle, toneText)
						}
					})
				}
				ui.Text(Localize("角色数据来自塔吉多。空幕评分按异环工坊公开权重计算，满分 350。")).
					Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.Padding(0, 4), style.LineHeight(1.5))
			})
		})
	})
}

func (s *Shell) gameDataSourceLine(data gameDataPageData) {
	line := Localize("未关联塔吉多")
	switch {
	case data.Linked && data.NeedsRelink:
		line = Localize("塔吉多关联已失效")
	case data.Linked:
		line = Localize("塔吉多")
		if data.Role.Name != "" {
			line += " · " + data.Role.Name
		} else if data.RoleID != "" {
			line += " · " + data.RoleID
		}
	case data.AccountID == "":
		line = Localize("还没有已保存的游戏账号")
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
	card := checkInCard("gamedata-load").Style(style.Padding(24))
	card.Children(func() {
		title, body := Localize("正在读取游戏数据"), Localize("读取完成后会显示角色、探索、房产和载具信息。")
		if data.LoadFailure != state.CheckInFailureNone {
			title, body = Localize("无法读取游戏数据"), checkInFailureText(data.LoadFailure)
		}
		ui.Text(title).Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
		ui.Text(body).Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
		if data.LoadFailure != state.CheckInFailureNone {
			s.checkInQuietButton("gamedata-load-retry", Localize("重试读取"), false).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnLoad) })
		}
	})
}

func (s *Shell) gameDataAccountCard(data gameDataPageData) {
	card := checkInCard("gamedata-account").Style(style.Padding(24), style.Gap(12))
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
			ui.Text(Localize("这条关联已失效，本地记录仍然保留；重新关联后才能读取游戏数据。")).
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			s.accentButton("gamedata-relink", Localize("重新关联")).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnRelink) })
		case data.AccountID == "":
			ui.Text(Localize("还没有已保存的游戏账号")).Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
			ui.Text(Localize("启动游戏并在登录窗口勾选「在此设备保存账号」，回来就能关联塔吉多。")).
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			if data.CanLaunch {
				s.accentButton("gamedata-start-game", Localize("启动游戏并保存账号")).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnStartGame) })
			}
		default:
			ui.Text(Localize("关联塔吉多后读取游戏数据")).Style(style.FontSize(checkinTextHelp), style.FontWeight(600))
			ui.Text(Localize("关联会复用已保存的游戏账号直接完成，无需短信；也可以改用短信登录。关联会顶掉手机上已登录的塔吉多。")).
				Style(style.FontSize(checkinTextBody), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
			s.accentButton("gamedata-relink", Localize("去关联塔吉多")).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnRelink) })
		}
	})
}

func (s *Shell) gameDataRoleCard(data gameDataPageData, toneText style.Color) {
	var card ui.Element
	if s.Model.StationLayout() {
		card = ui.Column().Key("gamedata-role").Style(style.Width(style.Fill), style.Gap(18))
	} else {
		card = checkInCard("gamedata-role").Style(style.Padding(16, 22), style.Gap(12))
	}
	card.Label(Localize("角色概览"))
	card.Children(func() {
		role := data.Role
		haveRole := role.RoleID != "" || role.Name != ""
		var metaParts []string
		metaParts = append(metaParts, "UID "+data.RoleID)
		if role.Server != "" {
			metaParts = append(metaParts, role.Server)
		}
		if haveRole {
			metaParts = append(metaParts,
				fmt.Sprintf(Localize("角色等级 %d"), role.Level),
				fmt.Sprintf(Localize("鉴别等级 %d"), role.WorldLevel),
				fmt.Sprintf(Localize("登录 %d 天"), role.LoginDays),
			)
			if role.CharCount > 0 {
				metaParts = append(metaParts, fmt.Sprintf(Localize("角色 %d"), role.CharCount))
			}
			if role.AchievementTotal > 0 {
				metaParts = append(metaParts, fmt.Sprintf(Localize("成就 %d/%d"), role.Achievement, role.AchievementTotal))
			}
		}
		meta := strings.Join(metaParts, " · ")
		if s.Model.StationLayout() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
				stationSection(Localize("游戏信息"), "\uE8A5", toneText)
				ui.Text(metaParts[0]).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12), style.TextAlign(style.End), style.SingleLine(true), style.TextColor(muted)).Tooltip(meta)
			})
		} else {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14)).Children(func() {
				s.roleAvatarBadge(role.Name, 44)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
						name := role.Name
						if name == "" {
							name = data.RoleID
						}
						ui.Text(name).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
						ui.Text(Localize("角色概览")).Style(style.FontSize(11.5), style.FontWeight(500), style.TextColor(muted), style.SingleLine(true))
					})
					ui.Text(meta).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(meta)
				})
				ui.Text(s.checkInFetchedLine(checkInPageData{Role: role, StatusPhase: data.StatusPhase})).
					Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.SingleLine(true))
			})
		}
		switch data.StatusPhase {
		case state.CheckStatusFailed:
			reason := checkInFailureText(data.StatusFailure)
			if reason == "" {
				reason = Localize("请稍后再试")
			}
			line := Localize("读取游戏数据失败 · ") + reason
			if haveRole {
				line = Localize("刷新失败 · ") + reason + Localize("；下面仍是上次获取的数据。")
			}
			ui.Text(line).Style(style.FontSize(checkinTextBody), style.TextColor(s.wishWarningColor()), style.LineHeight(wishBodyLineHeight))
			if !haveRole {
				s.checkInQuietButton("gamedata-status-retry", Localize("重试"), false).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnStatus) })
				return
			}
		case state.CheckStatusLoading:
			if !haveRole {
				ui.Text(Localize("正在读取游戏数据…")).Style(style.FontSize(checkinTextBody), style.TextColor(muted))
				return
			}
		case state.CheckStatusReady:
			if !haveRole {
				return
			}
		default:
			if !haveRole {
				ui.Text(Localize("尚未读取游戏数据。点「刷新」从塔吉多获取。")).Style(style.FontSize(checkinTextBody), style.TextColor(muted))
				s.checkInQuietButton("gamedata-status-refresh", Localize("刷新"), false).Style(style.AlignSelf(style.Start)).OnClick(func() { gameDataInvoke(data.OnStatus) })
				return
			}
		}

		if s.Model.StationLayout() {
			s.roleResourceGrid2x2(role, toneText)
			if len(metaParts) > 1 {
				ui.Text(strings.Join(metaParts[1:], " · ")).Style(style.Width(style.Fill), style.FontSize(12), style.LineHeight(1.45), style.TextColor(muted))
			}
		} else {
			accentHairline(toneText)
			s.roleResourceGrid(role, toneText)
		}
		for _, note := range roleDataNotes(role) {
			ui.Text(note).Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.5))
		}
	})
}

func (s *Shell) gameDataCharactersCard(characters []state.CheckInCharacter, total int, toneText style.Color, perRow int, lookup func(string) *ui.Bitmap) {
	if len(characters) == 0 {
		return
	}
	var card ui.Element
	if perRow == 3 {
		card = ui.Column().Style(style.Width(style.Fill), style.Gap(16), style.Padding(4, 0))
	} else {
		card = checkInCard("gamedata-characters").Style(style.Padding(16, 22), style.Gap(10))
	}
	card.Label(Localize("角色收集"))
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM)).Children(func() {
			if perRow == 3 {
				stationSection(Localize("角色收集"), "disc", toneText)
			} else {
				ui.Text(Localize("角色收集")).Style(style.FontSize(15), style.FontWeight(700))
			}
			ui.Box().Style(style.Grow(1))
			label := fmt.Sprintf(Localize("已读取 %d 名"), len(characters))
			if total > len(characters) {
				label += fmt.Sprintf(Localize(" · 服务器报告共 %d 名"), total)
			}
			ui.Text(label).Style(style.FontSize(13), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(label)
		})
		if perRow != 3 {
			hairlineRule()
		}
		record := s.Model.Station.Record
		order := record.Order(characters)
		if perRow != 3 {
			s.rosterActions(characters)
		}
		if perRow == 3 && len(order) > 0 {
			idx := order[0]
			s.albumCharacter(characters[idx], idx, lookup, true)
			order = order[1:]
		}
		for start := 0; start < len(order); start += perRow {
			start := start
			if start > 0 {
				hairlineRule()
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Stretch)).Children(func() {
				for i := 0; i < perRow; i++ {
					if i > 0 && perRow != 3 {
						verticalHairline()
					}
					if start+i < len(order) {
						idx := order[start+i]
						if perRow == 3 {
							s.albumCharacter(characters[idx], idx, lookup, false)
						} else {
							s.gameDataCharacterEntry(characters[idx], idx, toneText, lookup)
						}
					} else {
						ui.Box().Style(style.Grow(1), style.Basis(0))
					}
				}
			})
		}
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

// gameDataCharacterEntry renders one borderless roster entry with the
// character's cached official square portrait (framed by a subtle quality rim)
// and falls back to a clean initial monogram when the image is unavailable.
func (s *Shell) gameDataCharacterEntry(ch state.CheckInCharacter, idx int, toneText style.Color, lookup func(string) *ui.Bitmap) {
	ch.Name = uitext.GameName(ch.ID, ch.Name)
	c := ui.Current()
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	qColor := gameDataQualityColor(ch.Quality, toneText)
	var img *ui.Bitmap
	if lookup != nil && ch.ID != "" {
		img = lookup(ch.ID)
	}
	iconKey := fmt.Sprintf("gamedata-char-icon-%d-%s", idx, ch.ID)
	bg := qColor.Alpha(.12)
	border := qColor.Alpha(.58)
	if opaque {
		bg = s.theme.Surface
		border = qColor
	}
	entry := ui.Row().Key(fmt.Sprintf("char-%d", idx)).Style(style.Hover(style.Background(paper.Alpha(.09))), style.Radius(9), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(3, 2), style.Align(style.Center), style.Gap(11))

	entry.Children(func() {
		if img != nil {
			ui.Box().Style(
				style.Width(gameDataAvatarSize), style.Height(gameDataAvatarSize), style.NoShrink(true),
				style.Radius(gameDataAvatarRadius), style.Overflow(style.Clip),
				style.Background(bg), style.BorderWidth(1.5), style.BorderColor(border),
			).Children(func() {
				ui.Image(img).Fit(ui.Contain).Key(iconKey).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(ch.Name)
			})
		} else {
			initial := "?"
			if r, _ := utf8.DecodeRuneInString(ch.Name); r != utf8.RuneError && ch.Name != "" {
				initial = string(r)
			}
			ui.Box().Key(iconKey).Role(ui.RoleImage).Label(ch.Name+Localize("，头像不可用")).Style(
				style.Width(gameDataAvatarSize), style.Height(gameDataAvatarSize), style.NoShrink(true),
				style.Radius(gameDataAvatarRadius), style.Overflow(style.Clip),
				style.Background(bg), style.BorderWidth(1.5), style.BorderColor(border),
				style.Justify(style.Center), style.Align(style.Center),
			).Children(func() {
				ui.Text(initial).Style(style.FontSize(15), style.FontWeight(700), style.TextColor(qColor.Mix(pureWhite, .28)), style.SingleLine(true)).PassThrough(true)
			})
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(7)).Children(func() {
				ui.Text(ch.Name).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
				if quality := gameDataQualityLabel(ch.Quality); quality != "" {
					mono(quality, 11.5).Style(style.FontWeight(700), style.TextColor(qColor))
				}
				if element := gameDataElementLabel(ch.ElementType); element != "" {
					ui.Text(element).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(toneText.Alpha(.86)), style.SingleLine(true))
				}
				ui.Box().Style(style.Grow(1))
				if ch.Level > 0 {
					mono(fmt.Sprintf("Lv.%d", ch.Level), 12.5).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.88)))
				}
			})
			var parts []string
			if ch.Awaken > 0 {
				parts = append(parts, fmt.Sprintf(Localize("觉醒 %d"), ch.Awaken))
			}
			if ch.MixLevel > 0 {
				parts = append(parts, fmt.Sprintf(Localize("共鸣 %d"), ch.MixLevel))
			}
			if ch.Likeability > 0 {
				parts = append(parts, fmt.Sprintf(Localize("好感 %d"), ch.Likeability))
			}
			if len(parts) > 0 {
				ui.Text(strings.Join(parts, " · ")).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
			}
			if score := ch.CurtainScoreText(Localize); score != "" {
				ui.Text(score).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
			}
		})
		ui.ButtonBase().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0), style.Background(style.Transparent), style.Radius(9), style.FocusVisible(style.Of(style.BorderColor(toneText), style.BorderWidth(1)))).Label(Localize("角色 ") + ch.Name).OnClick(func() { s.Dispatch(state.Event{Kind: state.StationOpen, StationIndex: idx}) })
	})
}

// 在同一块区域中展示探索、房产和载具。
func (s *Shell) gameDataExplorationAndAssetsSheet(areas []state.CheckInArea, realEstate, vehicle state.CheckInCollection, toneText style.Color) {
	hasAreas := len(areas) > 0
	hasCollections := realEstate.Total > 0 || vehicle.Total > 0
	if !hasAreas && !hasCollections {
		return
	}
	var sheet ui.Element
	if s.Model.StationLayout() {
		sheet = ui.Column().Key("gamedata-dossier-right").Style(style.Width(style.Fill), style.Gap(18))
	} else {
		sheet = checkInCard("gamedata-dossier-right").Style(style.Padding(16, 22), style.Gap(12))
	}
	sheet.Children(func() {
		if s.Model.StationLayout() {
			hairlineRule()
		}
		if hasAreas {
			ui.Column().Key("gamedata-areas").Label(Localize("区域探索")).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				if s.Model.StationLayout() {
					stationSection(Localize("区域探索"), "\uE9D7", toneText)
				} else {
					ui.Text(Localize("区域探索")).Style(style.FontSize(14.5), style.FontWeight(700))
				}
				for _, area := range areas {
					gameDataAreaRow(area, toneText)
				}
				ui.Text(Localize("进度来自塔吉多；尚未解锁的区域可能没有进度。")).
					Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.4))
			})
		}
		if hasAreas && hasCollections {
			hairlineRule()
		}
		if hasCollections {
			ui.Column().Key("gamedata-collections").Label(Localize("房产与载具")).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				ui.Text(Localize("房产与载具")).Style(style.FontSize(14.5), style.FontWeight(700))
				ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
					gameDataCollectionCell(Localize("房产"), realEstate, uitext.EstateName(realEstate.ShowID, realEstate.ShowName), toneText)
					verticalHairline()
					gameDataCollectionCell(Localize("载具"), vehicle, uitext.VehicleName(vehicle.ShowID, vehicle.ShowName), accentReadable(s.toneCompanion()))
				})
			})
		}
	})
}

func gameDataAreaRow(area state.CheckInArea, tone style.Color) {
	ratio := float32(0)
	countText := "—"
	pctText := ""
	if area.Total > 0 {
		ratio = min(max(float32(area.Progress)/float32(area.Total), 0), 1)
		countText = fmt.Sprintf("%d / %d", area.Progress, area.Total)
		pctText = fmt.Sprintf("%.0f%%", ratio*100)
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(Localize(area.Name)).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1))
			mono(countText, 11.5).Style(style.TextColor(muted))
			if pctText != "" {
				mono(pctText, 12).Style(style.FontWeight(700), style.TextColor(tone))
			}
		})
		progressTrack(ratio, 3.5, tone)
	})
}

func gameDataCollectionCell(label string, collection state.CheckInCollection, name string, tone style.Color) {
	ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(0), style.Gap(5)).Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(muted), style.SingleLine(true))
		if collection.Total > 0 {
			ui.Row().Style(style.Align(style.End), style.Gap(4)).Children(func() {
				mono(fmt.Sprintf("%d", collection.Own), 20).Style(style.FontWeight(700), style.TextColor(paper))
				mono(fmt.Sprintf("/ %d", collection.Total), 11.5).Style(style.TextColor(muted), style.Padding(0, 0, 2, 0))
			})
			ratio := min(max(float32(collection.Own)/float32(collection.Total), 0), 1)
			progressTrack(ratio, 3.5, tone)
		} else {
			mono("—", 20).Style(style.FontWeight(700), style.TextColor(paper))
		}
		if name != "" {
			text := Localize("当前展示 ") + name
			ui.Text(text).Style(style.FontSize(11.5), style.TextColor(muted), style.Width(style.Fill), style.MaxLines(2)).Tooltip(text)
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
		return Localize("魂")
	case "CHARACTER_ELEMENT_TYPE_COSMOS":
		return Localize("光")
	case "CHARACTER_ELEMENT_TYPE_NATURE":
		return Localize("灵")
	case "CHARACTER_ELEMENT_TYPE_INCANTATION":
		return Localize("咒")
	case "CHARACTER_ELEMENT_TYPE_CHAOS":
		return Localize("暗")
	case "CHARACTER_ELEMENT_TYPE_LAKSHANA":
		return Localize("相")
	}
	return ""
}

func gameDataInvoke(fn func()) {
	if fn != nil {
		fn()
	}
}

func (s *Shell) albumCharacter(ch state.CheckInCharacter, idx int, lookup func(string) *ui.Bitmap, hero bool) {
	ch.Name = uitext.GameName(ch.ID, ch.Name)
	tone := s.toneText()
	height := stationThumbHeight
	if hero {
		height = stationHeroHeight
	}
	var art *ui.Bitmap
	if lookup != nil {
		if hero {
			art = lookup(gamemedia.DetailKey(ch.ID))
		}
		if art == nil {
			art = lookup(ch.ID)
		}
	}
	scoreLabel := ch.CurtainScoreText(Localize)
	if scoreLabel == "" {
		scoreLabel = Localize("未装备空幕")
	}
	score := scoreLabel
	if ch.CurtainScored {
		score = fmt.Sprintf("%.1f  %s", ch.CurtainScore, ch.CurtainGrade)
	}
	showArt := func() {
		if art == nil {
			ui.Box().Role(ui.RoleImage).Label(ch.Name+Localize("，头像不可用")).Style(
				style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.TextColor(muted),
			).Children(func() { glyph("\uE77B", gameDataAvatarSize) })
			return
		}
		artwork := ui.Image(art).Fit(ui.Contain).Label(ch.Name).Style(style.Width(style.Fill), style.Height(style.Fill))
		if s.motion() {
			artwork.Style(style.GroupHover(style.Scale(cardHoverScale)), style.GroupPressed(style.Scale(actionPressScale)),
				ui.Animate(characterSelectorTransition))
		}
	}
	content := func() {
		if hero {
			stationSleeve(tone, albumBlue, tone.Mix(albumBase, .87))

			ui.Box().Style(style.Position(style.Absolute), style.Right(0), style.Top(0), style.Bottom(0), style.Width(style.Percent(64))).PassThrough(true).Children(showArt)
			ui.Box().Style(style.Position(style.Absolute), style.Right(18), style.Bottom(16), style.Width(40), style.Height(40), style.Radius(20), style.Background(bezel.Alpha(.8)), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).Children(func() { glyph("", 20) })
			ui.Column().Style(style.Position(style.Absolute), style.Left(24), style.Top(20), style.Bottom(22), style.Width(style.Percent(45)), style.Gap(8)).PassThrough(true).Children(func() {
				mono(fmt.Sprintf("%s   /   %s   Lv.%d", gameDataQualityLabel(ch.Quality), gameDataElementLabel(ch.ElementType), ch.Level), 14)
				ui.Text(ch.Name).Style(style.FontSize(40), style.FontWeight(800), style.Skew(-10, 0), style.SingleLine(true)).Tooltip(ch.Name)
				ui.Box().Style(style.Grow(1))
				ui.Text(Localize("空幕评分")).Style(style.FontSize(13), style.TextColor(paper.Alpha(.8)))
				mono(score, 28).Label(scoreLabel).Style(style.LetterSpacing(-.5), style.FontWeight(800), style.TextColor(tone))
			})
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(7)).PassThrough(true).Children(func() {
			ui.Box().Style(style.Height(138), style.Width(style.Fill), ui.GradientFill(ui.LinearGradient{From: tone.Mix(albumBase, .84), To: albumBase, Angle: 150})).Children(showArt)
			ui.Row().Style(style.Width(style.Fill), style.Padding(0, 12), style.Align(style.Center)).Children(func() {
				ui.Text(ch.Name).Style(style.FontWeight(700), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
				mono(fmt.Sprintf("Lv.%d", ch.Level), 12)
			})
			if ch.CurtainScored {
				score = Localize("空幕  ") + score
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(0, 14)).Children(func() {
				ui.Text(score).Label(scoreLabel).Style(style.TextColor(tone), style.FontSize(13), style.Grow(1), style.MinWidth(0), style.SingleLine(true)).Tooltip(scoreLabel)
				glyph("\uE76C", 14)
			})
		})
	}

	// MyGo 将按钮子节点合并为单个无障碍节点，头像和评分需与点击层并列。
	card := ui.Box().Group().Style(style.Height(height), style.MinWidth(0), style.Radius(14), style.Overflow(style.Clip), style.Background(albumBase))
	if hero {
		card.Style(style.Width(style.Fill))
	} else {
		card.Style(style.Grow(1), style.Basis(0))
	}
	card.Children(func() {
		content()
		ui.ButtonBase().Label(Localize("角色 ")+ch.Name).Tooltip(ch.Name+"  "+scoreLabel).Style(
			style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
			style.Background(style.Transparent), style.Radius(14), s.colorTransition(),
			style.Hover(style.BorderWidth(1), style.BorderColor(tone)), style.FocusVisible(style.BorderWidth(2), style.BorderColor(tone)),
		).OnClick(func() { s.Dispatch(state.Event{Kind: state.StationOpen, StationIndex: idx}) })
	})
}

func (s *Shell) rosterActions(characters []state.CheckInCharacter) {
	record := s.Model.Station.Record
	ui.Row().Style(style.Gap(6)).Children(func() {
		s.stationOption(state.StationSort, 0, Localize("评分排序"), record.ByScore, false)
		label := Localize("全部属性")
		if record.Element != "" {
			label = gameDataElementLabel(record.Element)
		}
		i := record.NextElement(characters)
		s.stationOption(state.StationFilter, i, label+"  ›", record.Element != "", false)
	})
}
