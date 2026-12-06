// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// homeAccountRow floats above the launch console as a compact Liquid Glass pill.
// It only lists accounts the login window already saved.
func (s *Shell) homeAccountRow(c *ui.Context, current state.SavedAccount) ui.Element {
	toneText := s.toneText()
	b := ui.ButtonBase(c.Key("home-account-row")).Label("当前账号 "+current.Label).
		Tooltip("切换下次使用的账号").Height(homeStaminaPillHeight).Padding(0, 12, 0, 8).Radius(homeStaminaPillHeight/2).
		Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .28), Interactive: s.motion(), Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
		Shadow(0, 10, 26, -2, ui.RGBA(0, 0, 0, .30)).TextColor(paper).Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).PassThrough().Children(func() {
			ui.Row(c).Size(20, 20).Radius(10).Background(ui.RGBA(255, 255, 255, .12)).
				Justify(ui.Center).AlignItems(ui.Center).TextColor(toneText).Children(func() {
				glyph(c, "\uE77B", 11)
			})
			ui.Text(c, current.Label).FontSize(downloadCaptionSize).FontWeight(600).SingleLine()
			ui.Box(c).TextColor(muted).Children(func() { glyph(c, "\uE70D", 10) })
		})
	}).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.HomeAccountsToggle})
	})
	if b.FocusVisible() {
		b.Border(1, toneText)
	}
	return b
}

// homeAccountsPopup lists every remembered account inside a Liquid Glass card.
func (s *Shell) homeAccountsPopup(c *ui.Context) ui.Element {
	m := s.Model
	toneText := s.toneText()
	rows := int(m.HomeAccounts.Count)
	visible := rows
	if visible > 6 {
		visible = 6
	}
	box := ui.Column(c.Key("home-account-popup")).Width(homeDockWidth).Padding(10).Gap(4).
		Radius(homeDockPopupRadius).
		Material(liquidGlass{Tint: ui.RGBA(12, 15, 26, .54), Clarity: .26, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
		Shadow(0, 18, 42, -2, ui.RGBA(0, 0, 0, .40)).
		Role(ui.RoleGroup).Label("已保存的账号")
	box.Children(func() {
		ui.Text(c, "下次使用的账号").FontSize(11).FontWeight(600).TextColor(muted).
			Padding(2, 8).SingleLine()
		ui.Scroll(c.Key("home-account-list")).Height(float32(visible * 34)).Width(homeDockWidth - 20).
			Scrollbars(rows > 6).Children(func() {
			for i := 0; i < rows; i++ {
				index, account := i, m.HomeAccounts.Accounts[i]
				selected := account.ID == m.HomeAccounts.Current
				rowKey := "home-account-" + account.ID
				row := ui.ButtonBase(c.Key(rowKey)).Label(account.Label).FillWidth().Height(32).
					Padding(0, 8).Radius(10).AlignItems(ui.Center).TextColor(paper)
				if selected {
					row.Background(ui.RGBA(255, 255, 255, .10))
				}
				if row.Hovered() || row.FocusVisible() {
					row.Background(ui.RGBA(255, 255, 255, .15))
				}
				row.Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).PassThrough().Children(func() {
						ui.Text(c, account.Label).FontSize(13).FontWeight(500).SingleLine().Grow(1).TextAlign(ui.Start)
						if selected {
							ui.Box(c).TextColor(toneText).Children(func() { glyph(c, "\uE73E", 13) })
						}
					})
				}).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.HomeAccountUse, Index: uint8(index)})
				})
			}
		})
		if m.HomeAccounts.Error != "" {
			ui.Text(c, m.HomeAccounts.Error).FontSize(11).TextColor(warning).
				Padding(2, 8).Wrap()
		}
		ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, .08)).Margin(2, 4, 2, 4)
		ui.Text(c, "添加账号请在登录窗口中完成").FontSize(11).TextColor(muted).
			Padding(2, 8).SingleLine()
	})
	return box
}
