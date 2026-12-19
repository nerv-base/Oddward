// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strings"
	"unicode/utf8"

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
	Image         func(string) *ui.Bitmap

	OnLoad          func()
	OnStatus        func()
	OnRelink        func()
	OnStartGame     func()
	OnCurtainDetail func(string)
}

func (s *Shell) gameDataPage(data gameDataPageData) {
	if ch, idx, all, ok := curtainDetailLookup(s.Model); ok {
		s.gameDataCharacterDetailPage(ch, idx, all)
		return
	}
	c := ui.Current()
	toneText := s.toneText()
	surface := canvas("gamedata-surface")
	surface.Children(func() {
		ui.Column().Key("gamedata-header").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(checkinInset), style.Top(checkinHeaderTop), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("游戏数据").Style(style.FontSize(checkinTextTitle), style.FontWeight(700), style.Grow(1))
				if data.Loaded && data.Linked && !data.NeedsRelink {
					s.checkInQuietButton("gamedata-refresh", "刷新", data.StatusPhase == state.CheckStatusLoading).
						OnClick(func() { gameDataInvoke(data.OnStatus) })
				}
			})
			s.gameDataSourceLine(data)
		})
		ui.ScrollView().Key("gamedata-body").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(checkinInset), style.Top(checkinBodyTop), style.Bottom(checkinBottomInset)).Scrollbars(true).Children(func() {
			ui.Column().Key("gamedata-body-column").Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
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
						return c.Size().Get().Width >= 960 && hasLeft && hasRight
					}, func(wide bool) {
						if wide {
							ui.Row().Key("gamedata-bento").Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Start)).Children(func() {
								ui.Column().Style(style.Grow(58), style.Basis(0), style.MinWidth(0)).Children(func() {
									s.gameDataCharactersCard(details.Characters, data.Role.CharCount, toneText, 2, data.Image, details.CurtainReady, data.OnCurtainDetail)
								})
								ui.Column().Style(style.Grow(42), style.Basis(0), style.MinWidth(0)).Children(func() {
									s.gameDataExplorationAndAssetsSheet(details.Areas, details.RealEstate, details.Vehicle, toneText)
								})
							})
						} else {
							s.gameDataCharactersCard(details.Characters, data.Role.CharCount, toneText, 2, data.Image, details.CurtainReady, data.OnCurtainDetail)
							s.gameDataExplorationAndAssetsSheet(details.Areas, details.RealEstate, details.Vehicle, toneText)
						}
					})
				}
				ui.Text("数值来自塔吉多与异环工坊权重；都市活力周重置未回填时按上限显示，空幕评分按公开权重计算，未提供的字段保持为空。").
					Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.Padding(0, 4), style.LineHeight(1.5))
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
	card := checkInCard("gamedata-load").Style(style.Padding(24))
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
	card := checkInCard("gamedata-account").Style(style.Padding(24), style.Gap(12))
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
	card := checkInAuraCard("gamedata-role", s.tone()).Style(style.Padding(16, 22), style.Gap(12))
	card.Label("角色概览")
	card.Children(func() {
		role := data.Role
		haveRole := role.RoleID != "" || role.Name != ""
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14)).Children(func() {
			s.roleAvatarBadge(role.Name, 44)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					name := role.Name
					if name == "" {
						name = data.RoleID
					}
					ui.Text(name).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
					ui.Text("角色概览").Style(style.FontSize(11.5), style.FontWeight(500), style.TextColor(muted), style.SingleLine(true))
				})
				var metaParts []string
				metaParts = append(metaParts, "UID "+data.RoleID)
				if role.Server != "" {
					metaParts = append(metaParts, role.Server)
				}
				if haveRole {
					metaParts = append(metaParts,
						fmt.Sprintf("角色等级 %d", role.Level),
						fmt.Sprintf("鉴别等级 %d", role.WorldLevel),
						fmt.Sprintf("登录 %d 天", role.LoginDays),
					)
					if role.CharCount > 0 {
						metaParts = append(metaParts, fmt.Sprintf("角色 %d", role.CharCount))
					}
					if role.AchievementTotal > 0 {
						metaParts = append(metaParts, fmt.Sprintf("成就 %d/%d", role.Achievement, role.AchievementTotal))
					}
				}
				meta := strings.Join(metaParts, " · ")
				ui.Text(meta).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(meta)
			})
			ui.Text(s.checkInFetchedLine(checkInPageData{Role: role, StatusPhase: data.StatusPhase})).
				Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.SingleLine(true))
		})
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

		accentHairline(toneText)
		s.roleResourceGrid(role, toneText)
		for _, note := range roleDataNotes(role) {
			ui.Text(note).Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.5))
		}
	})
}

func (s *Shell) gameDataCharactersCard(characters []state.CheckInCharacter, total int, toneText style.Color, perRow int, lookup func(string) *ui.Bitmap, curtainReady bool, onDetail func(string)) {
	if len(characters) == 0 {
		return
	}
	scored := 0
	for _, ch := range characters {
		if ch.CurtainScored {
			scored++
		}
	}
	card := checkInCard("gamedata-characters").Style(style.Padding(16, 22), style.Gap(10))
	card.Label("角色收集")
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(checkinSpaceSM)).Children(func() {
			ui.Text("角色收集").Style(style.FontSize(15), style.FontWeight(700))
			ui.Box().Style(style.Grow(1))
			label := fmt.Sprintf("已读取 %d 名", len(characters))
			if total > len(characters) {
				label += fmt.Sprintf(" · 服务器报告共 %d 名", total)
			}
			if curtainReady && scored > 0 {
				label += fmt.Sprintf(" · 空幕评分 %d 名", scored)
			}
			mono(label, 11.5).Style(style.TextColor(muted))
		})
		hairlineRule()
		for start := 0; start < len(characters); start += perRow {
			start := start
			if start > 0 {
				hairlineRule()
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Stretch)).Children(func() {
				for i := 0; i < perRow; i++ {
					if i > 0 {
						verticalHairline()
					}
					if start+i < len(characters) {
						s.gameDataCharacterEntry(characters[start+i], start+i, toneText, lookup, curtainReady, onDetail)
					} else {
						ui.Box().Style(style.Grow(1), style.Basis(0))
					}
				}
			})
		}
		if curtainReady {
			ui.Text("空幕评分 350 满分制，角色权重数据来源：异环工坊开放接口；未装备的角色不评分。").
				Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.4))
		} else {
			ui.Text("空幕评分暂不可用：未能获取角色装备或异环工坊权重。").
				Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.4))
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

// characterPortrait renders a character's cached official square portrait
// framed by a quality-tinted rim, falling back to a clean initial monogram when
// the image is unavailable.
func (s *Shell) characterPortrait(ch state.CheckInCharacter, img *ui.Bitmap, size, radius float32, key string) {
	c := ui.Current()
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	qColor := gameDataQualityColor(ch.Quality, s.toneText())
	bg := qColor.Alpha(.12)
	border := qColor.Alpha(.58)
	if opaque {
		bg = s.theme.Surface
		border = qColor
	}
	if img != nil {
		ui.Box().Style(
			style.Width(size), style.Height(size), style.NoShrink(true),
			style.Radius(radius), style.Overflow(style.Clip),
			style.Background(bg), style.BorderWidth(1.5), style.BorderColor(border),
		).Children(func() {
			ui.Image(img).Fit(ui.Contain).Key(key).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(ch.Name)
		})
		return
	}
	initial := "?"
	if r, _ := utf8.DecodeRuneInString(ch.Name); r != utf8.RuneError && ch.Name != "" {
		initial = string(r)
	}
	fontSize := max(size*0.39, 14)
	ui.Box().Key(key).Role(ui.RoleImage).Label(ch.Name+"，头像不可用").Style(
		style.Width(size), style.Height(size), style.NoShrink(true),
		style.Radius(radius), style.Overflow(style.Clip),
		style.Background(bg), style.BorderWidth(1.5), style.BorderColor(border),
		style.Justify(style.Center), style.Align(style.Center),
	).Children(func() {
		ui.Text(initial).Style(style.FontSize(fontSize), style.FontWeight(700), style.TextColor(qColor.Mix(pureWhite, .28)), style.SingleLine(true)).PassThrough(true)
	})
}

// gameDataCharacterEntry renders one borderless roster entry with the
// character's cached official square portrait (framed by a subtle quality rim)
// and falls back to a clean initial monogram when the image is unavailable.
func (s *Shell) gameDataCharacterEntry(ch state.CheckInCharacter, idx int, toneText style.Color, lookup func(string) *ui.Bitmap, curtainReady bool, onDetail func(string)) {
	c := ui.Current()
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	qColor := gameDataQualityColor(ch.Quality, toneText)
	var img *ui.Bitmap
	if lookup != nil && ch.ID != "" {
		img = lookup(ch.ID)
	}
	iconKey := fmt.Sprintf("gamedata-char-icon-%d-%s", idx, ch.ID)
	entry := ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(5, 6), style.Align(style.Center), style.Gap(11), style.Radius(10))
	clickable := (curtainReady || len(ch.Properties) > 0 || ch.Fork.ID != "" || ch.Fork.Name != "") && onDetail != nil
	if clickable {
		hoverFill := style.RGBA(255, 255, 255, .055)
		pressFill := style.RGBA(255, 255, 255, .09)
		if opaque {
			hoverFill = s.theme.SurfaceHover
			pressFill = s.theme.SurfaceHover
		}
		entry.Style(
			style.Cursor(style.CursorPointer),
			style.Hover(style.Background(hoverFill)),
			style.FocusVisible(style.Of(style.Background(hoverFill), style.BorderWidth(1), style.BorderColor(toneText.Alpha(.65)))),
			style.Pressed(style.Background(pressFill)),
		).Role(ui.RoleButton).
			Label("查看 " + ch.Name + " 的空幕详情").OnClick(func() { onDetail(ch.ID) })
		if tr := s.colorTransition(); tr != (style.Attr{}) {
			entry.Style(tr)
		}
	} else {
		entry.Label("角色 " + ch.Name)
	}
	entry.Children(func() {
		s.characterPortrait(ch, img, gameDataAvatarSize, gameDataAvatarRadius, iconKey)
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
				parts = append(parts, fmt.Sprintf("觉醒 %d", ch.Awaken))
			}
			if ch.MixLevel > 0 {
				parts = append(parts, fmt.Sprintf("共鸣 %d", ch.MixLevel))
			}
			if ch.Likeability > 0 {
				parts = append(parts, fmt.Sprintf("好感 %d", ch.Likeability))
			}
			if len(parts) > 0 {
				ui.Text(strings.Join(parts, " · ")).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
			}
			if curtainReady {
				switch {
				case ch.CurtainScored:
					detail := fmt.Sprintf("空幕 %.1f · %s（卡带 %.1f / 驱动 %.1f）", ch.CurtainScore, ch.CurtainGrade, ch.CurtainCore, ch.CurtainPie)
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(5)).Children(func() {
						ui.Text("空幕").Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
						mono(fmt.Sprintf("%.1f", ch.CurtainScore), 12.5).Style(style.FontWeight(700), style.TextColor(paper)).Tooltip(detail)
						ui.Text(ch.CurtainGrade).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(gameDataCurtainGradeColor(ch.CurtainGrade, toneText)), style.SingleLine(true)).Tooltip(detail)
					})
				case ch.CurtainEquipped:
					ui.Text("空幕 未评分").Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true)).Tooltip("未获取到该角色的异环工坊权重")
				default:
					ui.Text("空幕 未装备").Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
				}
			}
		})
	})
}

func gameDataCurtainGradeColor(grade string, fallback style.Color) style.Color {
	switch strings.ToUpper(grade) {
	case "ACE", "SSS":
		return style.Hex("#FFB84D")
	case "SS", "S":
		return style.Hex("#FF9A62")
	case "A":
		return style.Hex("#C8A2FF")
	case "B":
		return style.Hex("#9BB8FF")
	case "C":
		return wishPityGreen
	case "D":
		return muted
	}
	return fallback
}

// gameDataExplorationAndAssetsSheet unites Areas + Real Estate & Vehicles inside
// one calm hairline-separated glass plane with zero nested boxes.
func (s *Shell) gameDataExplorationAndAssetsSheet(areas []state.CheckInArea, realEstate, vehicle state.CheckInCollection, toneText style.Color) {
	hasAreas := len(areas) > 0
	hasCollections := realEstate.Total > 0 || vehicle.Total > 0
	if !hasAreas && !hasCollections {
		return
	}
	sheet := checkInCard("gamedata-dossier-right").Style(style.Padding(16, 22), style.Gap(12))
	sheet.Children(func() {
		if hasAreas {
			ui.Column().Key("gamedata-areas").Label("区域探索").Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				ui.Text("区域探索").Style(style.FontSize(14.5), style.FontWeight(700))
				for _, area := range areas {
					gameDataAreaRow(area, toneText)
				}
				ui.Text("进度来自塔吉多；尚未解锁的区域可能没有进度。").
					Style(style.FontSize(checkinTextCaption), style.TextColor(muted), style.LineHeight(1.4))
			})
		}
		if hasAreas && hasCollections {
			hairlineRule()
		}
		if hasCollections {
			ui.Column().Key("gamedata-collections").Label("房产与载具").Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				ui.Text("房产与载具").Style(style.FontSize(14.5), style.FontWeight(700))
				ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Stretch)).Children(func() {
					gameDataCollectionCell("房产", realEstate, toneText)
					verticalHairline()
					gameDataCollectionCell("载具", vehicle, accentReadable(s.toneCompanion()))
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
			ui.Text(area.Name).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1))
			mono(countText, 11.5).Style(style.TextColor(muted))
			if pctText != "" {
				mono(pctText, 12).Style(style.FontWeight(700), style.TextColor(tone))
			}
		})
		progressTrack(ratio, 3.5, tone)
	})
}

func gameDataCollectionCell(label string, collection state.CheckInCollection, tone style.Color) {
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
		if collection.ShowName != "" {
			ui.Text("当前展示 "+collection.ShowName).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true)).Tooltip("当前展示 " + collection.ShowName)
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

func gameDataInvoke(fn func()) {
	if fn != nil {
		fn()
	}
}
