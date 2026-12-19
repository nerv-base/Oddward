// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/curtain"
	"github.com/nerv-base/Oddward/internal/gamemedia"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func curtainDetailLookup(m state.Model) (state.CheckInCharacter, int, []state.CheckInCharacter, bool) {
	if m.Page != state.GameData || m.Overlay != state.NoOverlay || m.CheckIn.CurtainDetailRoleID == "" {
		return state.CheckInCharacter{}, -1, nil, false
	}
	details := m.CheckIn.Role.Details
	if details == nil {
		return state.CheckInCharacter{}, -1, nil, false
	}
	for i, ch := range details.Characters {
		if ch.ID == m.CheckIn.CurtainDetailRoleID {
			return ch, i, details.Characters, true
		}
	}
	return state.CheckInCharacter{}, -1, nil, false
}

// gameDataCharacterDetailPage renders the full-canvas two-column vertical
// character showcase inside the Game Data page:
//   - Left pinned glass plane: official 712×448 character illustration,
//     equipped arc (弧盘) and single-column alternating-row combat stat table.
//   - Right glass plane: compact Empty Curtain score/grade header and a
//     unified 3-column open 1px-hairline grid (Cartridge first, followed by
//     all Drive Pieces) that fits a full 20-slot build (up to 9 pieces) cleanly
//     at 1280×720 without nested boxes.
func (s *Shell) gameDataCharacterDetailPage(ch state.CheckInCharacter, idx int, all []state.CheckInCharacter) {
	c := ui.Current()
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	tone := s.tone()
	toneText := s.toneText()
	companion := accentReadable(s.toneCompanion())
	core, pie, totalArea := curtainSplitItems(ch.CurtainItems)

	closeDetail := func() {
		s.Dispatch(state.Event{Kind: state.CurtainDetailClose})
	}
	stepCharacter := func(delta int) {
		if len(all) <= 1 {
			return
		}
		next := (idx + delta + len(all)) % len(all)
		s.Dispatch(state.Event{Kind: state.CurtainDetailOpen, CurtainRoleID: all[next].ID})
	}

	surface := canvas("chardetail-surface").Role(ui.RoleRegion).Label("角色详情 · " + ch.Name)
	surface.Children(func() {
		// Top editorial bar aligned with Game Data / Check-in / Wish headers.
		ui.Row().Key("chardetail-header").Style(
			style.Position(style.Absolute),
			style.Left(contentLeft), style.Right(checkinInset), style.Top(checkinHeaderTop-4),
			style.Align(style.Center), style.Gap(14),
		).Children(func() {
			s.charDetailBackButton(toneText, opaque, closeDetail)
			ui.Row().Style(style.Align(style.End), style.Gap(10), style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(ch.Name).Style(style.FontSize(checkinTextTitle), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1)).Tooltip(ch.Name)
				if quality := gameDataQualityLabel(ch.Quality); quality != "" {
					mono(quality, 14).Style(style.FontWeight(700), style.TextColor(gameDataQualityColor(ch.Quality, toneText)), style.Padding(0, 0, 4, 0))
				}
				if element := gameDataElementLabel(ch.ElementType); element != "" {
					ui.Text(element).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(toneText), style.SingleLine(true), style.Padding(0, 0, 4, 0))
				}
				var meta []string
				if ch.Level > 0 {
					meta = append(meta, fmt.Sprintf("Lv.%d", ch.Level))
				}
				if ch.Awaken > 0 {
					meta = append(meta, fmt.Sprintf("觉醒 %d", ch.Awaken))
				}
				if ch.MixLevel > 0 {
					meta = append(meta, fmt.Sprintf("共鸣 %d", ch.MixLevel))
				}
				if ch.Likeability > 0 {
					meta = append(meta, fmt.Sprintf("好感 %d", ch.Likeability))
				}
				if len(meta) > 0 {
					line := strings.Join(meta, " · ")
					ui.Text(line).Style(style.Font(monoFont), style.FontSize(12.5), style.TextColor(muted), style.SingleLine(true), style.Shrink(1), style.Padding(0, 0, 4, 4)).Tooltip(line)
				}
			})
			if len(all) > 1 {
				prev := all[(idx-1+len(all))%len(all)]
				next := all[(idx+1)%len(all)]
				ui.Row().Key("curtain-char-switcher").Style(style.Align(style.Center), style.Gap(4)).Children(func() {
					s.curtainNavIconButton("curtain-char-prev", "上一个角色", "上一个角色："+prev.Name, "\uE72B", toneText, opaque, func() { stepCharacter(-1) })
					mono(fmt.Sprintf("%d / %d", idx+1, len(all)), 12).Style(style.TextColor(muted), style.Padding(0, 6))
					s.curtainNavIconButton("curtain-char-next", "下一个角色", "下一个角色："+next.Name, "\uE76C", toneText, opaque, func() { stepCharacter(1) })
				})
			}
		})

		// Two-column vertical split stage (stacks cleanly on narrow windows).
		ui.Box().Key("chardetail-stage").Style(
			style.Position(style.Absolute),
			style.Left(contentLeft), style.Right(checkinInset), style.Top(checkinBodyTop-16), style.Bottom(checkinBottomInset-8),
		).Children(func() {
			ui.DynamicOn(func() int {
				w := c.Size().Get().Width
				if w >= 1060 {
					return 3
				}
				if w >= 860 {
					return 2
				}
				return 1
			}, func(cols int) {
				if cols >= 2 {
					ui.Row().Key("chardetail-split").Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(16), style.Align(style.Stretch)).Children(func() {
						// Left pinned vertical column: character illustration + arc + single-column stat table.
						ui.Box().Style(style.Width(charDetailLeftWidth), style.NoShrink(true), style.Height(style.Fill)).Children(func() {
							s.charDetailLeftPlane(ch, tone, toneText, opaque, true)
						})
						// Right vertical column: compact score strip + unified 3-column Empty Curtain grid.
						ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
							s.charDetailRightPlane(ch, core, pie, totalArea, len(all) > 1, cols, toneText, companion, opaque, true)
						})
					})
					return
				}
				// Narrow window fallback: single scroll view with character plane above curtain plane.
				ui.ScrollView().Key("chardetail-narrow-scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).Scrollbars(true).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(14), style.Padding(0, 4, 4, 0)).Children(func() {
						s.charDetailLeftPlane(ch, tone, toneText, opaque, false)
						s.charDetailRightPlane(ch, core, pie, totalArea, len(all) > 1, 1, toneText, companion, opaque, false)
					})
				})
			})
		})
	})
}

func (s *Shell) charDetailBackButton(toneText style.Color, opaque bool, onBack func()) {
	bg := style.RGBA(255, 255, 255, .06)
	bd := style.RGBA(255, 255, 255, .12)
	hoverBg := style.RGBA(255, 255, 255, .13)
	if opaque {
		bg = s.theme.Surface
		bd = muted
		hoverBg = s.theme.SurfaceHover
	}
	attrs := []style.Attr{
		style.Height(34), style.Radius(17), style.Padding(0, 13, 0, 10),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(bg), style.BorderWidth(1), style.BorderColor(bd),
		style.TextColor(paper), style.Cursor(style.CursorPointer),
		style.Hover(style.Of(style.Background(hoverBg), style.BorderColor(toneText.Alpha(.68)))),
		style.FocusVisible(style.Of(style.Background(hoverBg), style.BorderColor(toneText.Alpha(.80)))),
	}
	if tr := s.colorTransition(); tr != (style.Attr{}) {
		attrs = append(attrs, tr)
	}
	ui.ButtonBase().Key("curtain-detail-close").Label("返回").Tooltip("返回游戏数据 (Esc)").Style(attrs...).OnClick(onBack).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(5)).PassThrough(true).Children(func() {
			glyph("\uE72B", 11)
			ui.Text("返回").Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true))
		})
	})
}

// charDetailLeftPlane renders the tall left character column: full-width
// official character illustration at the top, followed by hairline-divided
// equipped arc (弧盘) and a clean single-column alternating-row stat table.
func (s *Shell) charDetailLeftPlane(ch state.CheckInCharacter, tone, toneText style.Color, opaque, fillHeight bool) {
	card := checkInAuraCard("chardetail-hero", tone).Style(style.Padding(0), style.Gap(0))
	if fillHeight {
		card.Style(style.Height(style.Fill))
	}
	card.Children(func() {
		s.charDetailBannerArt(ch, toneText, opaque)
		ui.Box().Style(style.Width(style.Fill), style.Padding(0, 18)).Children(func() {
			accentHairline(toneText)
		})
		body := func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(12, 18, 14, 18), style.Gap(10)).Children(func() {
				s.charDetailArcAndStats(ch, toneText, opaque)
			})
		}
		if fillHeight {
			ui.ScrollView().Key("chardetail-left-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Scrollbars(true).Children(body)
		} else {
			body()
		}
	})
}

// charDetailBannerArt floats the official 712×448 transparent character detail
// illustration cleanly at the top of the left vertical column with a soft
// quality-tinted studio glow, falling back to the square portrait offline.
func (s *Shell) charDetailBannerArt(ch state.CheckInCharacter, toneText style.Color, opaque bool) {
	qColor := gameDataQualityColor(ch.Quality, toneText)
	var detailImg *ui.Bitmap
	if dk := gamemedia.DetailKey(ch.ID); dk != "" {
		detailImg = s.wishIcon(dk)
	}
	stage := ui.Box().Key("chardetail-banner-"+ch.ID).Style(
		style.Width(style.Fill), style.Height(charDetailBannerHeight), style.NoShrink(true),
		style.Overflow(style.Clip), style.Justify(style.Center), style.Align(style.Center),
	)
	stage.Children(func() {
		if !opaque {
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(16), style.Top(-26), style.Width(364), style.Height(270),
				ui.GradientFill(ui.RadialGradient{
					Radius: 184,
					Stops: []ui.GradientStop{
						{Color: qColor.Alpha(.20), At: 0},
						{Color: qColor.Alpha(.05), At: .56},
						{Color: style.Transparent, At: 1},
					},
				}),
			).PassThrough(true)
		}
		if detailImg != nil {
			ui.Image(detailImg).Fit(ui.Contain).Key("chardetail-banner-img-"+ch.ID).
				Style(style.Width(style.Fill), style.Height(style.Fill)).Label(ch.Name)
			return
		}
		// Graceful fallback when wide illustration is unavailable or loading.
		ui.Row().Style(style.Align(style.Center), style.Gap(16), style.Padding(0, 24)).Children(func() {
			s.characterPortrait(ch, s.wishIcon(ch.ID), 76, 16, "chardetail-fallback-avatar-"+ch.ID)
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.Text(ch.Name).Style(style.FontSize(22), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
				if el := gameDataElementLabel(ch.ElementType); el != "" {
					ui.Text(el+"属性").Style(style.FontSize(12), style.TextColor(toneText.Alpha(.85)), style.SingleLine(true))
				}
			})
		})
	})
}

func (s *Shell) charDetailArcAndStats(ch state.CheckInCharacter, toneText style.Color, opaque bool) {
	hasFork := ch.Fork.ID != "" || ch.Fork.Name != ""
	hasProps := len(ch.Properties) > 0

	if hasFork {
		s.charDetailArcRow(ch.Fork, toneText, opaque)
		if hasProps {
			hairlineRule()
		}
	}
	if hasProps {
		s.charDetailStatsTable(ch.Properties, opaque)
	}
	if !hasFork && !hasProps {
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text("角色面板").Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(muted))
			ui.Text("暂未获取到该角色的战斗面板与弧盘信息。").Style(style.FontSize(12.5), style.TextColor(muted), style.LineHeight(1.6))
		})
	}
}

func (s *Shell) charDetailArcRow(fork state.CheckInCharacterFork, toneText style.Color, opaque bool) {
	qColor := gameDataQualityColor(fork.Quality, toneText)
	ui.Row().Key("chardetail-fork").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
		s.curtainForkArtwork(fork, charDetailForkArtSize, qColor, opaque)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Text("弧盘").Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(muted), style.SingleLine(true))
				name := fork.Name
				if name == "" {
					name = fork.ID
				}
				ui.Text(name).Style(style.FontSize(14.5), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip(name)
				if q := gameDataQualityLabel(fork.Quality); q != "" {
					mono(q, 11.5).Style(style.FontWeight(700), style.TextColor(qColor))
				}
			})
			var meta []string
			if fork.Level > 0 {
				meta = append(meta, fmt.Sprintf("Lv.%d", fork.Level))
			}
			if fork.Level > 0 || fork.MixLevel > 0 {
				meta = append(meta, fmt.Sprintf("混频 %d 阶", fork.MixLevel))
			}
			for _, p := range fork.Properties {
				if p.Name != "" && p.Value != "" {
					meta = append(meta, p.Name+" "+p.Value)
				} else if p.Name != "" {
					meta = append(meta, p.Name)
				} else if p.Value != "" {
					meta = append(meta, p.Value)
				}
			}
			if len(meta) > 0 {
				line := strings.Join(meta, " · ")
				ui.Text(line).Style(style.Font(monoFont), style.FontSize(11.5), style.TextColor(paper.Alpha(.78)), style.SingleLine(true), style.Shrink(1)).Tooltip(line)
			}
		})
	})
}

// charDetailStatsTable renders the character's combat panel as a clean
// single-column zebra-tinted table so long Chinese stat names (such as
// "魂属性异能伤害增强") never cramp or truncate.
func (s *Shell) charDetailStatsTable(props []state.CheckInCharacterProperty, opaque bool) {
	visible := make([]state.CheckInCharacterProperty, 0, len(props))
	for _, p := range props {
		if p.Name != "" || p.ID != "" || p.Value != "" {
			visible = append(visible, p)
		}
	}
	if len(visible) == 0 {
		return
	}
	stripeBg := style.RGBA(255, 255, 255, .035)
	if opaque {
		stripeBg = s.theme.SurfaceHover.Alpha(.55)
	}
	ui.Column().Key("chardetail-properties").Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		ui.Text("角色面板").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(muted), style.SingleLine(true))
		ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
			for i, prop := range visible {
				name := prop.Name
				if name == "" {
					name = prop.ID
				}
				attrs := []style.Attr{
					style.Width(style.Fill), style.Height(25), style.Padding(0, 9), style.Radius(5),
					style.Align(style.Center), style.Gap(8),
				}
				if i%2 == 0 {
					attrs = append(attrs, style.Background(stripeBg))
				}
				ui.Row().Style(attrs...).Children(func() {
					ui.Text(name).Style(style.FontSize(12), style.TextColor(paper.Alpha(.82)), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip(name)
					mono(prop.Value, 12.5).Style(style.FontWeight(700), style.TextColor(paper), style.NoShrink(true))
				})
			}
		})
	})
}

// charDetailRightPlane renders the tall right Empty Curtain glass plane:
// compact score/grade header at the top, followed by a unified 3-column
// open hairline grid (Cartridge #1 + Drive Pieces #2..N) and quiet footer.
func (s *Shell) charDetailRightPlane(ch state.CheckInCharacter, core, pie []state.CheckInCurtainItem, totalArea int, canSwitch bool, cols int, toneText, companion style.Color, opaque, fillHeight bool) {
	sheet := checkInCard("chardetail-curtain").Style(style.Padding(14, 20, 10, 20), style.Gap(0))
	if fillHeight {
		sheet.Style(style.Height(style.Fill))
	}
	sheet.Children(func() {
		content := func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(0, 2, 2, 0)).Children(func() {
				if !ch.CurtainScored || len(ch.CurtainItems) == 0 {
					s.curtainEmptyState(ch)
					return
				}

				// 1) Compact iconic score & grade strip + core/drive breakdown.
				s.charDetailScoreHeader(ch, len(core), len(pie), totalArea, toneText, companion)
				hairlineRule()

				// 2) Unified 3-column open 1px-hairline grid: Cartridge first, then all Drive Pieces.
				ordered := make([]state.CheckInCurtainItem, 0, len(core)+len(pie))
				ordered = append(ordered, core...)
				ordered = append(ordered, pie...)
				perRow := max(cols, 1)
				ui.Column().Key("chardetail-curtain-grid").Style(style.Width(style.Fill)).Children(func() {
					for start := 0; start < len(ordered); start += perRow {
						if start > 0 {
							hairlineRule()
						}
						ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Stretch)).Children(func() {
							for i := 0; i < perRow; i++ {
								if i > 0 {
									verticalHairline()
								}
								if start+i < len(ordered) {
									s.charDetailCurtainTile(ordered[start+i], start+i, toneText, opaque)
								} else {
									ui.Box().Style(style.Grow(1), style.Basis(0))
								}
							}
						})
					}
				})
			})
		}

		if fillHeight {
			ui.ScrollView().Key("chardetail-curtain-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Scrollbars(true).Children(content)
		} else {
			content()
		}

		hairlineRule()
		shortcuts := "Esc 返回"
		if canSwitch {
			shortcuts += " · ←/→ 切角"
		}
		ui.Row().Style(style.Width(style.Fill), style.Padding(7, 0, 0, 0), style.Align(style.Center), style.Gap(8)).Children(func() {
			curtainLegendDot(toneText, "高亮有效")
			ui.Text("·").Style(style.FontSize(10.5), style.TextColor(muted.Alpha(.55)))
			ui.Text("350 满分制 · 权重来源：异环工坊 · 悬停词条查看详细权重").Style(style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip("角色权重数据来源：异环工坊开放接口")
			ui.Text(shortcuts).Style(style.FontSize(10.5), style.TextColor(muted.Alpha(.72)), style.SingleLine(true))
		})
	})
}

func (s *Shell) charDetailScoreHeader(ch state.CheckInCharacter, coreCount, pieCount, totalArea int, toneText, companion style.Color) {
	maxSlots := int((curtain.FullScore - curtain.CoreMax) / curtain.PieceScorePerArea)
	gradeColor := gameDataCurtainGradeColor(ch.CurtainGrade, toneText)
	summary := fmt.Sprintf("卡带 %d · 驱动 %d", coreCount, pieCount)
	if totalArea > 0 {
		summary += fmt.Sprintf(" · %d / %d 格", totalArea, maxSlots)
	}

	ui.Row().Key("curtain-score-hero").Style(style.Width(style.Fill), style.Padding(0, 0, 10, 0), style.Gap(18), style.Align(style.Stretch)).Children(func() {
		// Left iconic score + grade pair.
		ui.Row().Style(style.Align(style.Center), style.Gap(16), style.NoShrink(true)).Children(func() {
			ui.Column().Style(style.Gap(1), style.Align(style.Start)).Children(func() {
				ui.Row().Style(style.Align(style.End), style.Gap(4)).Children(func() {
					mono(fmt.Sprintf("%.1f", ch.CurtainScore), 30).Style(style.FontWeight(700), style.TextColor(paper))
					mono("/ 350", 11.5).Style(style.TextColor(muted), style.Padding(0, 0, 4, 0))
				})
				ui.Text("空幕评分").Style(style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true))
			})
			verticalHairline()
			ui.Column().Style(style.Gap(1), style.Align(style.Center)).Children(func() {
				mono(ch.CurtainGrade, 28).Style(style.FontWeight(700), style.LetterSpacing(1), style.TextColor(gradeColor))
				ui.Text("空幕评级").Style(style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true))
			})
		})

		verticalHairline()

		// Right compact breakdown meters + slot summary.
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Center), style.Gap(6)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					curtainBreakdownMeter("卡带", ch.CurtainCore, curtain.CoreMax, toneText)
				})
				ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					curtainBreakdownMeter("驱动块", ch.CurtainPie, curtain.FullScore-curtain.CoreMax, companion)
				})
			})
			mono(summary, 10.5).Style(style.TextColor(muted.Alpha(.85)))
		})
	})
}

// charDetailCurtainTile renders one Cartridge (卡带) or Drive Piece (驱动块)
// inside the unified 3-column open 1px-hairline grid. Effective stats light up
// in accent color; alternating subtle row shading replaces box-in-box borders.
func (s *Shell) charDetailCurtainTile(item state.CheckInCurtainItem, idx int, toneText style.Color, opaque bool) {
	qColor := curtainPieceQualityColor(item.ID, toneText)
	gradeColor := gameDataCurtainGradeColor(item.Grade, toneText)
	artKey := fmt.Sprintf("curtain-drive-art-%d-%s", idx, item.ID)
	if item.Core {
		artKey = fmt.Sprintf("curtain-core-art-%d-%s", idx, item.ID)
	}
	stripeBg := style.RGBA(255, 255, 255, .035)
	mainBg := toneText.Alpha(.09)
	if opaque {
		stripeBg = s.theme.SurfaceHover.Alpha(.55)
		mainBg = s.theme.SurfaceHover
	}
	scoreTip := fmt.Sprintf("%.1f 分 · %s级", item.Score, item.Grade)
	if item.Max > 0 {
		scoreTip = fmt.Sprintf("%.1f %s · %s级", item.Score, curtainItemMaxText(item.Max), item.Grade)
	}

	ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(8, 0, 8, 0), style.Gap(6)).Children(func() {
		// Compact tile header: artwork + name/Lv + score/grade.
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(9)).Children(func() {
			s.curtainItemArtwork(item, charDetailPieceArtSize, qColor, opaque, artKey)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
					ui.Text(item.Name).Style(style.FontSize(12.5), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip(item.Name)
					mono(fmt.Sprintf("Lv.%d", item.Level), 10).Style(style.TextColor(muted), style.NoShrink(true))
				})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(6)).Tooltip(scoreTip).Children(func() {
					mono(fmt.Sprintf("%.1f分", item.Score), 12).Style(style.FontWeight(700), style.TextColor(gradeColor))
					mono(item.Grade+"级", 11.5).Style(style.FontWeight(700), style.TextColor(gradeColor))
					if item.Core {
						ui.Text("卡带").Style(style.FontSize(10), style.TextColor(muted.Alpha(.82)), style.SingleLine(true), style.Padding(0, 0, 1, 2))
					} else if item.Area > 0 {
						mono(fmt.Sprintf("%d格", item.Area), 10).Style(style.TextColor(muted.Alpha(.82)), style.Padding(0, 0, 1, 2))
					}
				})
			})
		})

		// Stat rows: Cartridge main stat (when present) + substats with subtle zebra tint.
		ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
			rowIdx := 0
			for _, prop := range item.MainProperties {
				bg := stripeBg
				if item.Core {
					bg = mainBg
				}
				curtainTileStatRow(prop, item.Core, bg, toneText)
				rowIdx++
			}
			for _, prop := range item.Properties {
				var bg style.Color
				if rowIdx%2 == 0 {
					bg = stripeBg
				}
				curtainTileStatRow(prop, false, bg, toneText)
				rowIdx++
			}
		})
	})
}

func curtainTileStatRow(prop state.CheckInCurtainProperty, isMain bool, bg, toneText style.Color) {
	nameColor := muted.Alpha(.86)
	valColor := paper.Alpha(.72)
	weight := 500
	if prop.Weight > 0 {
		nameColor = paper.Alpha(.88)
		valColor = paper.Alpha(.92)
		if prop.Highlight {
			nameColor = toneText
			valColor = toneText
			weight = 600
		}
	} else if isMain {
		nameColor = paper.Alpha(.90)
		valColor = paper.Alpha(.92)
		weight = 600
	}
	attrs := []style.Attr{
		style.Width(style.Fill), style.Height(19), style.Padding(0, 6), style.Radius(4),
		style.Align(style.Center), style.Gap(6),
	}
	if bg != (style.Color{}) {
		attrs = append(attrs, style.Background(bg))
	}
	ui.Row().Style(attrs...).Tooltip(curtainPropertyTooltip(prop)).Children(func() {
		ui.Text(prop.Name).Style(style.FontSize(11), style.FontWeight(weight), style.TextColor(nameColor), style.SingleLine(true), style.Grow(1), style.Shrink(1))
		mono(curtainSignedValue(prop.Value), 11).Style(style.FontWeight(600), style.TextColor(valColor), style.NoShrink(true))
	})
}

func curtainSignedValue(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		return s
	}
	return "+" + s
}

func curtainPropertyTooltip(prop state.CheckInCurtainProperty) string {
	val := curtainSignedValue(prop.Value)
	if prop.Weight > 0 {
		return fmt.Sprintf("%s %s · 权重 %.2f", prop.Name, val, prop.Weight)
	}
	return fmt.Sprintf("%s %s · 不计权重", prop.Name, val)
}

func (s *Shell) curtainNavIconButton(key, label, tip, iconGlyph string, toneText style.Color, opaque bool, onClick func()) {
	hoverBg := style.RGBA(255, 255, 255, .10)
	if opaque {
		hoverBg = s.theme.SurfaceHover
	}
	attrs := []style.Attr{
		style.Width(28), style.Height(28), style.Radius(14),
		style.Justify(style.Center), style.Align(style.Center),
		style.TextColor(paper.Alpha(.84)), style.Cursor(style.CursorPointer),
		style.Hover(style.Of(style.Background(hoverBg), style.TextColor(paper))),
		style.FocusVisible(style.Of(style.Background(hoverBg), style.BorderWidth(1), style.BorderColor(toneText.Alpha(.72)))),
	}
	if tr := s.colorTransition(); tr != (style.Attr{}) {
		attrs = append(attrs, tr)
	}
	ui.ButtonBase().Key(key).Label(label).Tooltip(tip).Style(attrs...).OnClick(onClick).Children(func() {
		glyph(iconGlyph, 11)
	})
}

func (s *Shell) curtainForkArtwork(fork state.CheckInCharacterFork, size float32, qColor style.Color, opaque bool) {
	var img *ui.Bitmap
	if fork.ID != "" {
		img = s.wishIcon(fork.ID)
	}
	auraAttrs := []style.Attr{
		style.Width(size), style.Height(size), style.NoShrink(true),
		style.Justify(style.Center), style.Align(style.Center),
	}
	if !opaque {
		auraAttrs = append(auraAttrs, ui.GradientFill(ui.RadialGradient{
			Radius: size * 0.58,
			Stops: []ui.GradientStop{
				{Color: qColor.Alpha(.22), At: 0},
				{Color: qColor.Alpha(.05), At: .62},
				{Color: style.Transparent, At: 1},
			},
		}))
	}
	label := fork.Name
	if label == "" {
		label = fork.ID
	}
	key := "curtain-fork-art-" + fork.ID
	if img != nil {
		ui.Box().Style(auraAttrs...).Children(func() {
			ui.Image(img).Fit(ui.Contain).Key(key).Style(style.Width(size), style.Height(size)).Label(label)
		})
		return
	}
	ui.Box().Key(key).Role(ui.RoleImage).Label(label + "，图标不可用").Style(auraAttrs...).Children(func() {
		mono("ARC", 10).Style(style.FontWeight(700), style.LetterSpacing(1.1), style.TextColor(qColor.Alpha(.82))).PassThrough(true)
	})
}

func (s *Shell) curtainItemArtwork(item state.CheckInCurtainItem, size float32, qColor style.Color, opaque bool, key string) {
	var img *ui.Bitmap
	if driveKey := gamemedia.DriveKey(item.ID); driveKey != "" {
		img = s.wishIcon(driveKey)
	}
	auraAttrs := []style.Attr{
		style.Width(size), style.Height(size), style.NoShrink(true),
		style.Justify(style.Center), style.Align(style.Center),
	}
	if !opaque {
		auraAttrs = append(auraAttrs, ui.GradientFill(ui.RadialGradient{
			Radius: size * 0.58,
			Stops: []ui.GradientStop{
				{Color: qColor.Alpha(.22), At: 0},
				{Color: qColor.Alpha(.06), At: .62},
				{Color: style.Transparent, At: 1},
			},
		}))
	}
	if img != nil {
		ui.Box().Style(auraAttrs...).Children(func() {
			ui.Image(img).Fit(ui.Contain).Key(key).Style(style.Width(size), style.Height(size)).Label(item.Name)
		})
		return
	}
	fallback := ui.Box().Key(key).Role(ui.RoleImage).Label(item.Name + "，图标不可用").Style(auraAttrs...)
	fallback.Children(func() {
		if item.Core {
			mono("CORE", 9.5).Style(style.FontWeight(700), style.LetterSpacing(1.1), style.TextColor(qColor.Alpha(.85))).PassThrough(true)
			return
		}
		if item.Area > 0 {
			curtainAreaPips(item.Area, qColor)
			return
		}
		ui.Box().Style(style.Width(10), style.Height(10), style.Radius(3), style.Background(qColor.Alpha(.70))).PassThrough(true)
	})
}

func (s *Shell) curtainEmptyState(ch state.CheckInCharacter) {
	title := "当前角色未装备空幕"
	body := "该角色当前没有可评分的空幕装备。"
	if ch.CurtainEquipped {
		title = "暂无法计算空幕评分"
		body = "暂未获取到该角色的异环工坊权重，无法计算评分。"
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(56, 24), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text(title).Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(paper))
		ui.Text(body).Style(style.FontSize(12.5), style.TextColor(muted), style.LineHeight(1.6), style.TextAlign(style.Center))
	})
}

func curtainBreakdownMeter(label string, score, maxVal float64, fill style.Color) {
	ratio := float32(0)
	if maxVal > 0 {
		ratio = min(max(float32(score/maxVal), 0), 1)
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(4)).Children(func() {
			ui.Text(label).Style(style.FontSize(11), style.FontWeight(500), style.TextColor(paper.Alpha(.82)), style.SingleLine(true), style.Grow(1))
			mono(fmt.Sprintf("%.1f", score), 12.5).Style(style.FontWeight(700), style.TextColor(paper))
			mono(curtainItemMaxText(maxVal), 10).Style(style.TextColor(muted), style.Padding(0, 0, 1, 0))
		})
		progressTrack(ratio, 2.5, fill)
	})
}

func curtainLegendDot(color style.Color, label string) {
	ui.Row().Style(style.Align(style.Center), style.Gap(5), style.NoShrink(true)).Children(func() {
		ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Background(color)).PassThrough(true)
		ui.Text(label).Style(style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true))
	})
}

func curtainAreaPips(area int, color style.Color) {
	n := min(area, 6)
	ui.Row().Style(style.Align(style.Center), style.Gap(2.5)).PassThrough(true).Children(func() {
		for range n {
			ui.Box().Style(style.Width(5.5), style.Height(5.5), style.Radius(1.5), style.Background(color.Alpha(.82))).PassThrough(true)
		}
	})
}

func curtainSplitItems(items []state.CheckInCurtainItem) (core, pie []state.CheckInCurtainItem, totalArea int) {
	for _, item := range items {
		if item.Core {
			core = append(core, item)
		} else {
			pie = append(pie, item)
			totalArea += item.Area
		}
	}
	return core, pie, totalArea
}

func curtainPieceQualityColor(id string, fallback style.Color) style.Color {
	lower := strings.ToLower(id)
	switch {
	case strings.Contains(lower, "orange"), strings.Contains(lower, "gold"):
		return style.Hex("#FFB84D")
	case strings.Contains(lower, "purple"):
		return style.Hex("#B98EFF")
	case strings.Contains(lower, "blue"):
		return style.Hex("#66B8FF")
	}
	return fallback
}

func curtainItemMaxText(maxScore float64) string {
	if math.Abs(maxScore-math.Round(maxScore)) < 0.05 {
		return fmt.Sprintf("/ %.0f", math.Round(maxScore))
	}
	return fmt.Sprintf("/ %.1f", maxScore)
}
