// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// homeAccountRow floats above the launch console as a compact Liquid Glass pill.
// It only lists accounts the login window already saved.
func (s *Shell) homeAccountRow(current state.SavedAccount) ui.Element {
	toneText := s.toneText()
	b := ui.ButtonBase().Key("home-account-row").Label("当前账号 "+current.Label).
		Tooltip("切换下次使用的账号").
		Style(
			style.Height(homeStaminaPillHeight), style.Padding(0, 12, 0, 8), style.Radius(homeStaminaPillHeight/2),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -2, Color: style.RGBA(0, 0, 0, .30)}),
			style.TextColor(paper),
			style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))),
		).
		Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .28), Interactive: s.motion(), Accent: toneText, OpaqueFill: style.Hex("#161922")}).
		Children(func() {
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).PassThrough(true).Children(func() {
				ui.Row().Style(style.Width(20), style.Height(20), style.Radius(10), style.Background(style.RGBA(255, 255, 255, .12)), style.Justify(style.Center), style.Align(style.Center), style.TextColor(toneText)).Children(func() {
					glyph("\uE77B", 11)
				})
				ui.Text(current.Label).Style(style.FontSize(downloadCaptionSize), style.FontWeight(600), style.SingleLine(true))
				ui.Box().Style(style.TextColor(muted)).Children(func() { glyph("\uE70D", 10) })
			})
		}).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.HomeAccountsToggle})
	})
	return b
}

// homeAccountsPopup lists every remembered account inside a Liquid Glass card.
func (s *Shell) homeAccountsPopup() ui.Element {
	m := s.Model
	toneText := s.toneText()
	rows := int(m.HomeAccounts.Count)
	visible := rows
	if visible > 6 {
		visible = 6
	}
	box := ui.Column().Key("home-account-popup").Style(style.Width(homeDockWidth), style.Padding(10), style.Gap(4), style.Radius(homeDockPopupRadius), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 42, Spread: -2, Color: style.RGBA(0, 0, 0, .40)})).Material(liquidGlass{Tint: style.RGBA(12, 15, 26, .54), Clarity: .26, Accent: toneText, OpaqueFill: style.Hex("#161922")}).
		Role(ui.RoleGroup).Label("已保存的账号")
	box.Children(func() {
		ui.Text("下次使用的账号").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(muted), style.Padding(2, 8), style.SingleLine(true))
		ui.ScrollView().Key("home-account-list").Style(style.Height(float32(visible*34)), style.Width(homeDockWidth-20)).
			Scrollbars(rows > 6).Children(func() {
			for i := 0; i < rows; i++ {
				index, account := i, m.HomeAccounts.Accounts[i]
				selected := account.ID == m.HomeAccounts.Current
				rowKey := "home-account-" + account.ID
				bg := style.Transparent
				if selected {
					bg = style.RGBA(255, 255, 255, .10)
				}
				hoverAttr := style.Background(style.RGBA(255, 255, 255, .15))
				row := ui.ButtonBase().Key(rowKey).Label(account.Label).Style(
					style.Width(style.Fill), style.Height(32), style.Padding(0, 8), style.Radius(10),
					style.Align(style.Center), style.TextColor(paper), style.Background(bg),
					style.Hover(hoverAttr), style.FocusVisible(hoverAttr),
				)
				row.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).PassThrough(true).Children(func() {
						ui.Text(account.Label).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Grow(1), style.TextAlign(style.Start))
						if selected {
							ui.Box().Style(style.TextColor(toneText)).Children(func() { glyph("\uE73E", 13) })
						}
					})
				}).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.HomeAccountUse, Index: uint8(index)})
				})
			}
		})
		if m.HomeAccounts.Error != "" {
			ui.Text(m.HomeAccounts.Error).Style(style.FontSize(11), style.TextColor(warning), style.Padding(2, 8))
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .08)), style.Margin(2, 4, 2, 4))
		ui.Text("添加账号请在登录窗口中完成").Style(style.FontSize(11), style.TextColor(muted), style.Padding(2, 8), style.SingleLine(true))
	})
	return box
}
