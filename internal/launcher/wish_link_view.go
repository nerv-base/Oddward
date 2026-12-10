// SPDX-License-Identifier: GPL-3.0-or-later
package launcher

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	wishLinkWidth     = 520
	wishLinkInset     = 26
	wishLinkGap       = 16
	wishRoleRowHeight = 52
	wishRoleListMax   = 220
)

func wishRoleListHeight(roles int) float32 {
	if roles == 0 {
		return 32
	}
	h := float32(roles) * wishRoleRowHeight
	return min(h, wishRoleListMax)
}

func (s *Shell) wishLinkOverlayMount() {
	sig := s.ensureSignals()
	ui.Show(sig.wishLinking, func() {
		s.wishLinkDialogMount()
	})
}

func (s *Shell) wishLinkDialogMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	ui.Overlay(func() {
		back := ui.Box().Key("wish-link-backdrop").Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Background(func() style.Color {
				if p := c.Preferences(); p.HighContrast || p.ReduceTransparency {
					return ink
				}
				return style.RGBA(5, 7, 12, .64)
			}),
			style.Align(style.Center), style.Justify(style.Center),
		).Modal()
		back.Children(func() {
			ui.Column().Key("wish-link-dialog").Style(style.Width(wishLinkWidth), style.Padding(wishLinkInset), style.Gap(wishLinkGap), style.Radius(sheetRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: style.RGBA(0, 0, 0, .52)}), style.TextColor(paper)).Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .78), OpaqueFill: s.theme.Surface}).
				Role(ui.RoleDialog).Label("关联塔吉多").Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
						ui.Dynamic(func() {
							_ = sig.overlayContent.Get()
							mono(fmt.Sprintf("TAJIDUO / 0%d", int(s.Model.Wish.Link.Step)+1), 10).Style(style.TextColor(s.toneText()))
						})
						ui.Text("关联塔吉多").Style(style.FontSize(22), style.FontWeight(700))
					})
					s.quietButton("wish-link-cancel", "取消", false).Style(style.Height(34), style.Radius(17)).Role(ui.RoleButton).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.WishLinkCancel})
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .10)))
				ui.DynamicOn(func() state.WishLinkStep {
					_ = sig.overlayContent.Get()
					return s.Model.Wish.Link.Step
				}, func(step state.WishLinkStep) {
					switch step {
					case state.WishLinkNotice:
						ui.Dynamic(func() {
							_ = sig.overlayContent.Get()
							l := s.Model.Wish.Link
							ui.Text("关联须知").Style(style.FontSize(16), style.FontWeight(600))
							ui.Text("使用已保存的游戏账号可以直接关联塔吉多，无需短信；这会顶掉手机上已登录的塔吉多。也可以改用短信登录，手机号尚未注册时平台会自动创建账号。").Style(style.FontSize(13), style.LineHeight(1.65))
							ui.Text("Oddward 是非官方工具。仅保存加密的续期凭据，不保存短信验证码；使用前请在官方客户端阅读《用户协议》和《隐私政策》。").Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.6))
							ui.Text("记录仅在你点击更新时获取；解除关联后，本地档案仍会保留。").Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.6))
							ui.Row().Style(style.Width(style.Fill), style.Padding(10, 14), style.Radius(14), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Gap(12), style.Align(style.Center)).Children(func() {
								caption := ui.Text("我已阅读并同意").Style(style.FontSize(14), style.FontWeight(500), style.Grow(1))
								s.preferenceSwitch("wish-link-agree", caption, l.Agreed, false, state.WishLinkAgree)
							})
							ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Justify(style.End)).Children(func() {
								s.quietButton("wish-link-sms-mode", "用短信登录", !l.Agreed || l.Busy).Style(style.Radius(20)).Role(ui.RoleButton).OnClick(func() {
									s.Dispatch(state.Event{Kind: state.WishLinkContinue})
								})
								s.accentButton("wish-link-saved", "用已保存的游戏账号").Role(ui.RoleButton).Disabled(!l.Agreed || l.Busy).OnClick(func() {
									s.Dispatch(state.Event{Kind: state.WishLinkUseSaved})
								})
							})
						})
					case state.WishLinkPhone:
						busy := func() bool {
							_ = sig.overlayContent.Get()
							return s.Model.Wish.Link.Busy
						}
						ui.Text("使用已保存游戏账号对应的手机号").Style(style.FontSize(13), style.TextColor(muted))
						ui.TextInput(sig.wishLinkPhone).
							Placeholder("手机号").
							Key("wish-link-phone").Label("塔吉多手机号").Role(ui.RoleTextField).
							Style(style.Width(style.Fill), style.Height(42), style.Padding(8, 12), style.Radius(12), style.FontSize(14), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .14)), style.TextColor(paper)).
							Disabled(busy).
							OnChange(func() {
								clean := digitsOnly(sig.wishLinkPhone.Peek(), 11)
								s.wishLink.phone = clean
								if clean != sig.wishLinkPhone.Peek() {
									sig.wishLinkPhone.Set(clean)
								}
							})
						ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.TextInput(sig.wishLinkCode).
								Placeholder("短信验证码").
								Key("wish-link-code").Label("塔吉多验证码").Role(ui.RoleTextField).
								Style(style.Grow(1), style.Height(42), style.Padding(8, 12), style.Radius(12), style.FontSize(14), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .14)), style.TextColor(paper)).
								Disabled(busy).
								OnChange(func() {
									clean := digitsOnly(sig.wishLinkCode.Peek(), 6)
									s.wishLink.code = clean
									if clean != sig.wishLinkCode.Peek() {
										sig.wishLinkCode.Set(clean)
									}
								})
							ui.Dynamic(func() {
								_ = sig.overlayContent.Get()
								phone := sig.wishLinkPhone.Get()
								l := s.Model.Wish.Link
								left := state.WishLinkCooldown(l.SMSUntil, s.now)
								label := "发送验证码"
								if left > 0 {
									label = fmt.Sprintf("%d 秒后重发", left)
								}
								s.quietButton("wish-link-sms", label, l.Busy || left > 0 || !mainlandPhone(phone)).Style(style.Height(42), style.Radius(12)).Role(ui.RoleButton).OnClick(func() {
									s.wishLink.phone = digitsOnly(sig.wishLinkPhone.Peek(), 11)
									s.Dispatch(state.Event{Kind: state.WishLinkSendSMS, Now: s.now})
								})
							})
						})
						ui.Dynamic(func() {
							_ = sig.overlayContent.Get()
							phone := sig.wishLinkPhone.Get()
							code := sig.wishLinkCode.Get()
							l := s.Model.Wish.Link
							if l.CodeSent {
								ui.Text("验证码已发送").Style(style.FontSize(12), style.TextColor(s.toneText()))
							}
							s.accentButton("wish-link-login", "登录并读取角色").Style(style.Width(style.Fill)).Role(ui.RoleButton).
								Disabled(l.Busy || !mainlandPhone(phone) || len(code) < 4).OnClick(func() {
								s.wishLink.phone = digitsOnly(sig.wishLinkPhone.Peek(), 11)
								s.wishLink.code = digitsOnly(sig.wishLinkCode.Peek(), 6)
								s.Dispatch(state.Event{Kind: state.WishLinkSubmit})
							})
						})
					case state.WishLinkRole:
						ui.Dynamic(func() {
							_ = sig.overlayContent.Get()
							l := s.Model.Wish.Link
							ui.Text("选择游戏角色").Style(style.FontSize(16), style.FontWeight(600))
							ui.Text("已绑定角色可以直接选择；其他角色仅在点击「绑定」后提交到塔吉多。").Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.6))
							ui.ScrollView().Key("wish-link-roles").Style(style.Width(style.Fill), style.Height(wishRoleListHeight(len(s.wishLink.roles)))).Scrollbars(true).Children(func() {
								ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
									if len(s.wishLink.roles) == 0 {
										ui.Text("暂无可选角色，请先在官方客户端创建或绑定角色。").Style(style.FontSize(13), style.TextColor(muted))
									}
									for _, r := range s.wishLink.roles {
										r := r
										ui.Row().Key("wish-role-"+r.ID).Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Gap(12), style.Align(style.Center)).Children(func() {
											ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
												ui.Text(r.Name).Style(style.FontSize(14), style.FontWeight(600))
												mono(r.ID, 11).Style(style.TextColor(muted))
											})
											label, kind, accessible := "绑定", state.WishLinkBind, "绑定 "+r.Name
											if r.Bound {
												label, kind, accessible = "选择已绑定角色", state.WishLinkSelectBound, "选择已绑定角色 "+r.Name
											}
											s.quietButton("wish-role-pick-"+r.ID, label, l.Busy).Style(style.Height(34), style.Radius(17)).Label(accessible).Role(ui.RoleButton).OnClick(func() {
												s.Dispatch(state.Event{Kind: kind, WishRoleID: r.ID})
											})
										})
									}
								})
							})
						})
					}
				})
				ui.Dynamic(func() {
					_ = sig.overlayContent.Get()
					l := s.Model.Wish.Link
					if l.Busy {
						ui.Text("正在处理…").Style(style.FontSize(13), style.TextColor(muted))
					}
					if l.Failure != state.WishLinkFailureNone {
						ui.Text(wishLinkFailureText(l.Failure)).Style(style.FontSize(13), style.TextColor(warning), style.LineHeight(1.5))
					}
				})
			})
		})
		back.OverlayShortcut(0, ui.KeyEscape, func() {
			s.Dispatch(state.Event{Kind: state.WishLinkCancel})
		})
	})
}
