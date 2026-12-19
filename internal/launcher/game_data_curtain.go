// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func (s *Shell) gameDataCurtainDetailMount() {
	sig := s.ensureSignals()
	ui.DynamicOn(func() string {
		_ = sig.gameData.Get()
		_ = sig.overlay.Get()
		if s.Model.Page != state.GameData || s.Model.Overlay != state.NoOverlay {
			return ""
		}
		return s.Model.CheckIn.CurtainDetailRoleID
	}, func(roleID string) {
		if roleID == "" {
			return
		}
		s.gameDataCurtainDetailOverlay(roleID)
	})
}

// gameDataCurtainDetailOverlay renders the centered 空幕 detail dialog for one
// character: total score, per-piece scores and weighted stat lines.
func (s *Shell) gameDataCurtainDetailOverlay(roleID string) {
	c := ui.Current()
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	closeModal := func() {
		s.Dispatch(state.Event{Kind: state.CurtainDetailClose})
	}
	role := s.Model.CheckIn.Role
	if role.Details == nil {
		return
	}
	var ch state.CheckInCharacter
	found := false
	for _, candidate := range role.Details.Characters {
		if candidate.ID == roleID {
			ch, found = candidate, true
			break
		}
	}
	if !found {
		return
	}
	toneText := s.toneText()

	shade := style.RGBA(6, 7, 10, .48)
	tint := style.RGBA(18, 19, 24, .86)
	if opaque {
		shade = ink
		tint = s.theme.Surface
	}

	ui.Overlay(func() {
		backAttrs := []style.Attr{
			style.Position(style.Absolute),
			style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Background(shade),
		}
		backAttrs = append(backAttrs, s.overlayBackdropMotionAttrs(opaque)...)
		ui.Box().Key("curtain-detail-backdrop").Style(backAttrs...)

		wrapAttrs := []style.Attr{
			style.Position(style.Absolute),
			style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(style.Center), style.Align(style.Center),
			style.Padding(24),
		}
		wrapAttrs = append(wrapAttrs, s.overlayPanelMotionAttrs(style.Scale(0.96), style.Scale(0.97))...)
		wrap := ui.Row().Key("curtain-detail-wrap").Style(wrapAttrs...).PassThrough(true).Modal()
		wrap.OverlayShortcut(0, ui.KeyEscape, closeModal)
		wrap.Children(func() {
			attrs := []style.Attr{
				style.Width(func() style.Length {
					sz := c.Size().Get()
					return style.Px(min(curtainDetailDialogWidth, max(sz.Width-64, 480)))
				}),
				style.Height(func() style.Length {
					sz := c.Size().Get()
					return style.Px(min(curtainDetailDialogHeight, max(sz.Height-64, 380)))
				}),
				style.Padding(22, 24, 18, 24),
				style.Gap(14),
				style.Radius(sheetRadius),
				style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: style.RGBA(0, 0, 0, .52)}),
			}
			if opaque {
				attrs = append(attrs, style.Background(tint), style.BorderWidth(1), style.BorderColor(muted))
			}
			panel := ui.Column().Key("curtain-detail-panel").Style(attrs...).
				Role(ui.RoleDialog).Label("空幕详情 · " + ch.Name).
				OnPressOutside(closeModal)
			if !opaque {
				panel.Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .78), OpaqueFill: s.theme.Surface})
			}
			panel.Children(func() {
				s.curtainDetailHeader(ch, toneText, closeModal)
				hairlineRule()
				if !ch.CurtainScored || len(ch.CurtainItems) == 0 {
					body := "该角色当前没有可评分的空幕装备。"
					if ch.CurtainEquipped {
						body = "暂未获取到该角色的异环工坊权重，无法计算评分。"
					}
					ui.Text(body).Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))
					ui.Box().Style(style.Grow(1))
				} else {
					ui.ScrollView().Key("curtain-detail-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Scrollbars(true).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
							s.curtainDetailItems(ch.CurtainItems, toneText)
						})
					})
				}
				hairlineRule()
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Text("350 满分制 · 角色权重数据来源：异环工坊开放接口").Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip("角色权重数据来源：异环工坊开放接口")
					s.checkInQuietButton("curtain-detail-close", "关闭", false).Style(style.Height(32), style.Radius(16), style.Padding(0, 14)).OnClick(closeModal)
				})
			})
		})
	})
}

func (s *Shell) curtainDetailHeader(ch state.CheckInCharacter, toneText style.Color, closeModal func()) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14)).Children(func() {
		s.roleAvatarBadge(ch.Name, 44)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text(ch.Name).Style(style.FontSize(19), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Shrink(1))
				if quality := gameDataQualityLabel(ch.Quality); quality != "" {
					mono(quality, 11.5).Style(style.FontWeight(700), style.TextColor(gameDataQualityColor(ch.Quality, toneText)))
				}
				if element := gameDataElementLabel(ch.ElementType); element != "" {
					ui.Text(element).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(toneText.Alpha(.86)), style.SingleLine(true))
				}
			})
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
			if ch.CurtainScored {
				meta = append(meta, fmt.Sprintf("空幕 %.1f · %s", ch.CurtainScore, ch.CurtainGrade))
			}
			if len(meta) > 0 {
				ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true)).Tooltip(strings.Join(meta, " · "))
			}
		})
		iconButton("curtain-detail-x", "关闭空幕详情", "\uE8BB", 30, closeModal)
	})
	if ch.CurtainScored {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10), style.Padding(10, 12), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .07))).Children(func() {
			ui.Column().Style(style.Gap(1)).Children(func() {
				ui.Text("空幕评分").Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
				ui.Row().Style(style.Align(style.Center), style.Gap(5)).Children(func() {
					mono(fmt.Sprintf("%.1f", ch.CurtainScore), 24).Style(style.FontWeight(700), style.TextColor(paper))
					mono("/ 350", 11.5).Style(style.TextColor(muted))
				})
			})
			ui.Text(ch.CurtainGrade).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(gameDataCurtainGradeColor(ch.CurtainGrade, toneText)), style.SingleLine(true))
			ui.Box().Style(style.Grow(1))
			ui.Column().Style(style.Align(style.End), style.Gap(2)).Children(func() {
				mono(fmt.Sprintf("卡带 %.1f", ch.CurtainCore), 12).Style(style.TextColor(paper.Alpha(.86)))
				mono(fmt.Sprintf("驱动 %.1f", ch.CurtainPie), 12).Style(style.TextColor(paper.Alpha(.86)))
			})
		})
	}
}

func (s *Shell) curtainDetailItems(items []state.CheckInCurtainItem, toneText style.Color) {
	var core, pie []state.CheckInCurtainItem
	for _, item := range items {
		if item.Core {
			core = append(core, item)
		} else {
			pie = append(pie, item)
		}
	}
	if len(core) > 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Text("卡带").Style(style.FontSize(13), style.FontWeight(700), style.TextColor(paper))
			for i, item := range core {
				if i > 0 {
					hairlineRule()
				}
				s.curtainDetailItem(item, toneText)
			}
		})
	}
	if len(pie) > 0 {
		area := 0
		for _, item := range pie {
			area += item.Area
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Text(fmt.Sprintf("驱动块 · %d 件 · %d 格", len(pie), area)).Style(style.FontSize(13), style.FontWeight(700), style.TextColor(paper))
			for i, item := range pie {
				if i > 0 {
					hairlineRule()
				}
				s.curtainDetailItem(item, toneText)
			}
		})
	}
}

func (s *Shell) curtainDetailItem(item state.CheckInCurtainItem, toneText style.Color) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(5), style.Padding(4, 2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(item.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip(item.Name)
			meta := fmt.Sprintf("Lv.%d", item.Level)
			if !item.Core && item.Area > 0 {
				meta += fmt.Sprintf(" · %d 格", item.Area)
			}
			mono(meta, 11).Style(style.TextColor(muted))
			mono(fmt.Sprintf("%.1f", item.Score), 12.5).Style(style.FontWeight(700), style.TextColor(paper))
			ui.Text(item.Grade).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(gameDataCurtainGradeColor(item.Grade, toneText)), style.SingleLine(true))
		})
		if len(item.MainProperties) > 0 {
			label := "主词条"
			if !item.Core {
				label = "主词条（不计分）"
			}
			s.curtainPropertyRows(label, item.MainProperties, toneText, item.Core)
		}
		if len(item.Properties) > 0 {
			s.curtainPropertyRows("副词条", item.Properties, toneText, true)
		}
	})
}

func (s *Shell) curtainPropertyRows(label string, props []state.CheckInCurtainProperty, toneText style.Color, showWeight bool) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(10)).Children(func() {
		ui.Text(label).Style(style.FontSize(10.5), style.TextColor(muted), style.Width(94), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			for _, prop := range props {
				color := paper.Alpha(.86)
				if prop.Highlight && prop.Weight > 0 {
					color = toneText
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
					ui.Text(prop.Name).Style(style.FontSize(11.5), style.TextColor(color), style.SingleLine(true), style.Grow(1), style.Shrink(1))
					mono(prop.Value, 11.5).Style(style.TextColor(paper.Alpha(.88)))
					if showWeight && prop.Weight > 0 {
						mono(fmt.Sprintf("权重 %.2f", prop.Weight), 10.5).Style(style.TextColor(muted))
					}
				})
			}
		})
	})
}
