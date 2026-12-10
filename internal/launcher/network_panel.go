// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// NetworkForm is the network panel's unsaved edit.
type NetworkForm struct {
	Proxy        uint8
	ProxyURL     string
	Mirror       bool
	MirrorPrefix string
}

func networkForm(n state.NetworkState) NetworkForm {
	return NetworkForm{Proxy: n.Proxy, ProxyURL: n.ProxyURL, Mirror: n.Mirror, MirrorPrefix: n.MirrorPrefix}
}

func (s *Shell) selectSettingsSection(section state.LauncherSettingsSection) {
	s.Dispatch(state.Event{Kind: state.SelectLauncherSettingsSection, Index: uint8(section)})
}

func (s *Shell) networkPanelMount() {
	sig := s.ensureSignals()
	saving := func() bool {
		_ = sig.settings.Get()
		return s.Model.Network.Saving
	}
	input := func(key, label, placeholder string, value *ui.Signal[string], dst *string, disabled func() bool) {
		ui.TextInput(value).
			Placeholder(placeholder).
			Key(key).Label(label).
			Style(style.Width(style.Fill), style.Height(38), style.Padding(8, 12), style.Radius(10), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .12)), style.Background(style.RGBA(255, 255, 255, .05)), style.TextColor(paper), style.FontSize(13)).
			Disabled(disabled).
			OnChange(func() { *dst = value.Peek() })
	}
	ui.Column().Key("network-content").Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		ui.Text("代理").Style(style.FontSize(15), style.FontWeight(600))
		ui.Dynamic(func() {
			_ = sig.settings.Get()
			proxyMode := sig.netProxy.Get()
			tone, fg := s.tone(), s.onTone()
			n := s.Model.Network
			ui.Row().Key("proxy-mode").Style(style.Width(style.Fill), style.Gap(4), style.Padding(4), style.Radius(16), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10))).
				Role(ui.RoleTabList).Label("代理方式").Children(func() {
				for i, label := range []string{"跟随系统", "直连", "自定义"} {
					mode := uint8(i)
					selected := proxyMode == mode
					attrs := []style.Attr{
						style.Grow(1), style.Height(32), style.Radius(12),
						style.Justify(style.Center), style.Align(style.Center),
					}
					if selected {
						attrs = append(attrs, style.Background(tone), style.TextColor(fg))
					} else {
						hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .09)), style.TextColor(paper))
						attrs = append(attrs, style.Background(style.Transparent), style.TextColor(muted), style.Hover(hoverAttr), style.FocusVisible(hoverAttr))
					}
					b := ui.ButtonBase().Key("proxy-" + label).Label(label).Role(ui.RoleTab).Checked(selected).Style(attrs...).Disabled(n.Saving)
					b.Children(func() { ui.Text(label).Style(style.FontSize(13), style.FontWeight(600)) }).OnClick(func() {
						s.NetworkForm.Proxy = mode
						sig.netProxy.Set(mode)
					})
				}
			})
		})
		ui.DynamicOn(sig.netProxy.Get, func(mode uint8) {
			switch mode {
			case state.ProxySystem:
				ui.Text("使用 Windows 手动代理设置。").Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.6))
			case state.ProxyDirect:
				ui.Text("所有请求直接连接，忽略系统代理。").Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.6))
			case state.ProxyCustom:
				input("proxy-url", "代理地址", "http://127.0.0.1:7890 或 socks5://127.0.0.1:1080", sig.netProxyURL, &s.NetworkForm.ProxyURL, saving)
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .09)), style.Margin(2, 0, 2, 0))
		ui.Row().Style(style.Width(style.Fill), style.Height(32), style.Align(style.Center)).Children(func() {
			caption := ui.Text("GitHub 加速").Style(style.FontSize(15), style.FontWeight(600), style.Grow(1))
			s.formSwitch("mirror-setting", caption, sig.netMirror, saving, func(on bool) {
				s.NetworkForm.Mirror = on
			})
		})
		ui.Text("通过第三方镜像下载启动器更新。").Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.6))
		input("mirror-prefix", "镜像前缀", "https://gh-proxy.com/", sig.netMirrorURL, &s.NetworkForm.MirrorPrefix, func() bool {
			return !sig.netMirror.Get() || saving()
		})
		ui.Dynamic(func() {
			_ = sig.settings.Get()
			n := s.Model.Network
			toneText := s.toneText()
			switch {
			case n.Error != "":
				ui.Text(n.Error).Style(style.FontSize(12), style.TextColor(warning), style.LineHeight(1.5))
			case n.Saved:
				ui.Text("已保存").Style(style.FontSize(12), style.TextColor(toneText))
			}
			label := "保存"
			if n.Saving {
				label = "正在保存…"
			}
			b := s.accentButton("network-save", label).Style(style.Width(style.Fill))
			if n.Saving {
				b.Disabled(true)
			}
			b.OnClick(func() {
				s.NetworkForm.Proxy = sig.netProxy.Peek()
				s.NetworkForm.ProxyURL = sig.netProxyURL.Peek()
				s.NetworkForm.Mirror = sig.netMirror.Peek()
				s.NetworkForm.MirrorPrefix = sig.netMirrorURL.Peek()
				f := s.NetworkForm
				s.Dispatch(state.Event{Kind: state.NetworkApply, Index: f.Proxy, Path: f.ProxyURL, Enabled: f.Mirror, Message: f.MirrorPrefix})
			})
		})
	})
}

// formSwitch edits a form signal in place; nothing reaches the model until
// the form is saved.
func (s *Shell) formSwitch(key string, caption ui.Element, on *ui.Signal[bool], disabled func() bool, onChange func(bool)) {
	sig := s.ensureSignals()
	b := ui.SwitchBase(on).Key(key).LabelledBy(caption).
		Style(
			style.Width(46), style.Height(28), style.Radius(14), style.BorderWidth(1),
			style.Dynamic(func() style.Attr {
				_ = sig.tone.Get()
				checked := on.Get()
				dis := disabled()
				tone := s.tone()
				if checked {
					return style.Of(style.Background(tone), style.BorderColor(pureWhite.Alpha(.22)))
				}
				attrs := []style.Attr{style.Background(style.RGBA(255, 255, 255, .12)), style.BorderColor(style.RGBA(255, 255, 255, .15))}
				if !dis {
					attrs = append(attrs, style.Hover(style.Background(style.RGBA(255, 255, 255, .18))))
				}
				return style.Of(attrs...)
			}),
		).
		Disabled(disabled).
		OnChange(func() {
			if onChange != nil {
				onChange(on.Peek())
			}
		})
	b.Children(func() {
		ui.Box().Style(
			style.Position(style.Absolute), style.Top(3), style.Width(22), style.Height(22), style.Radius(11),
			style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: style.RGBA(0, 0, 0, .28)}),
			style.Dynamic(func() style.Attr {
				_ = sig.tone.Get()
				if on.Get() {
					knob := pureWhite
					if contrastRatio(s.tone(), pureWhite) < 2.2 {
						knob = ink
					}
					return style.Of(style.Left(21), style.Background(knob))
				}
				return style.Of(style.Left(3), style.Background(style.RGBA(235, 238, 245, .86)))
			}),
		)
	})
}
