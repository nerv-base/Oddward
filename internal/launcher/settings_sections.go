// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// generalSection holds choices about running Oddward itself.
func (s *Shell) generalSection() {
	s.settingsGroupCard("general-card", func() {
		s.settingRow("close-to-tray", "关闭窗口时最小化到托盘",
			"关闭后 Oddward 继续在后台运行；从托盘图标重新打开，或在托盘菜单里退出。", s.Model.CloseToTray, false, state.ToggleCloseToTray)
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .09)))
		s.settingRow("check-updates", "启动时检查 Oddward 更新",
			"发现有新版本时在标题栏提示；关闭后可以在关于页手动检查。", s.Model.CheckUpdates, false, state.ToggleCheckUpdates)
	})
}

// appearanceSection groups every visual preference, including a live optical
// material & dynamic accent swatch and restoring the official background.
func (s *Shell) appearanceSection() {
	tone := s.tone()
	toneText := s.toneText()
	companion := accentCompanion(tone)
	s.auraCard("appearance-preview-card", tone).Style(style.Padding(16, 20), style.Gap(0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(16)).Children(func() {
			// Live blown-glass prism orb reflecting the active version accent.
			ui.Row().Style(style.Width(52), style.Height(52), style.Radius(26), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
				paintJewelCapsule(pt, r, 26, tone, companion, .85)
			}).DrawOver(func(pt *ui.Painter, r ui.Rect) {
				if !pt.Preferences().HighContrast {
					inset := ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}
					paintAnomalyRingAccent(pt, inset, pureWhite.Alpha(.55), pureWhite)
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
					ui.Text("棱镜液态玻璃 · 光学主题").Style(style.FontSize(15), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
					ui.Row().Style(style.Height(20), style.Padding(0, 8), style.Radius(10), style.Align(style.Center), style.Gap(5), style.Background(tone.Alpha(.18)), style.BorderWidth(1), style.BorderColor(toneText.Alpha(.42))).Children(func() {
						mono(fmt.Sprintf("#%02X%02X%02X", tone.R, tone.G, tone.B), 10.5).Style(style.FontWeight(600), style.TextColor(toneText))
					})
				})
				mode := "跟随版本主视觉取色"
				if !s.Model.AccentFollow || s.Accent.A == 0 {
					mode = "Oddward 默认信号金"
				}
				motion := "完整光学动效"
				if !s.motion() {
					motion = "已减少动态效果"
				}
				ui.Text(mode+" · "+motion).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
			// Companion chromatic dispersion swatch pair.
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).PassThrough(true).Children(func() {
				ui.Box().Style(style.Width(14), style.Height(14), style.Radius(7), style.Background(tone), style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.38)))
				ui.Box().Style(style.Width(14), style.Height(14), style.Radius(7), style.Background(companion), style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.38)))
			})
		})
	})
	s.settingsGroupCard("appearance-card", func() {
		s.settingRow("motion-setting", "动态背景", "关闭后显示静态背景。", s.Model.Motion, s.Model.Media == state.MediaUnavailable, state.ToggleMotion)
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .09)))
		s.settingRow("reduced-motion", "减少动态效果", "暂停背景播放和界面动画。", s.Model.ReducedMotion, false, state.ToggleReducedMotion)
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .09)))
		s.settingRow("accent-follow", "强调色跟随版本主视觉", "关闭后使用 Oddward 的默认黄色。", s.Model.AccentFollow, false, state.ToggleAccentFollow)
	})
	if s.Model.CustomBackground {
		toneText := s.toneText()
		s.settingsGroupCard("custom-bg-card", func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Width(7), style.Height(7), style.Radius(3.5), style.Background(toneText))
						ui.Text("已启用自定义静态背景").Style(style.FontSize(14), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true))
					})
					ui.Text("当前使用海特洛相册中的照片作为启动器静态背景，强调色已自动适配。").Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
				})
				s.quietButton("restore-official-bg", "恢复官方背景", s.Model.Gallery.Busy).Style(style.Height(36), style.Radius(18)).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.GalleryClearCustomBackground})
				})
			})
		})
	}
	ui.Text("可在「海特洛相册」中将任意照片设为自定义静态背景；也可通过启动参数 -background / -background-still 或 ODDWARD_BACKGROUND 环境变量覆盖，启动参数优先级最高。").
		Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.6), style.Padding(0, 6))
	if s.Model.MediaPreview {
		ui.Text("MOCK · 媒体状态预览").Style(style.FontSize(12), style.TextColor(muted), style.Padding(0, 6))
	}
}

// filesSection exposes the folders Oddward writes to. Paths are read-only here:
// the settings dialog must never move user data behind the user's back.
func (s *Shell) filesSection() {
	folder := func(key, title, detail, path string) {
		s.settingsGroupCard(key, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text(title).Style(style.FontSize(15), style.FontWeight(600))
					ui.Text(detail).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
				})
				button := s.quietButton(key+"-open", "打开文件夹", s.OpenFolder == nil || path == "").Style(style.Height(36), style.Radius(18))
				button.OnClick(func() {
					if s.OpenFolder != nil && path != "" {
						s.OpenFolder(path)
					}
				})
			})
			displayPath := path
			if displayPath == "" {
				displayPath = "尚未配置路径"
			}
			ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(10), style.Background(style.RGBA(255, 255, 255, .04)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .07)), style.Align(style.Center)).Children(func() {
				ui.Text(displayPath).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(muted), style.SingleLine(true)).Tooltip(path)
			})
		})
	}
	folder("data-folder", "设置与账号", "启动器设置、已保存账号和抽卡档案。", s.DataDir)
	game := s.Model.Managed.Root
	detail := "已定位的游戏安装目录。"
	if game == "" {
		detail = "还没有定位游戏；先在主页选择安装或定位。"
	}
	folder("game-folder", "游戏安装", detail, game)
}
