// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// generalSection holds choices about running Oddward itself.
func (s *Shell) generalSection(c *ui.Context) {
	s.settingsGroupCard(c, "general-card", func() {
		s.settingRow(c, "close-to-tray", "关闭窗口时最小化到托盘",
			"关闭后 Oddward 继续在后台运行；从托盘图标重新打开，或在托盘菜单里退出。", s.Model.CloseToTray, false, state.ToggleCloseToTray)
		ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, .09))
		s.settingRow(c, "check-updates", "启动时检查 Oddward 更新",
			"发现有新版本时在标题栏提示；关闭后可以在关于页手动检查。", s.Model.CheckUpdates, false, state.ToggleCheckUpdates)
	})
}

// appearanceSection groups every visual preference, including a live optical
// material & dynamic accent swatch and restoring the official background.
func (s *Shell) appearanceSection(c *ui.Context) {
	tone := s.tone()
	toneText := s.toneText()
	companion := accentCompanion(tone)
	s.auraCard(c, "appearance-preview-card", tone).Padding(16, 20).Gap(0).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
			// Live blown-glass prism orb reflecting the active version accent.
			ui.Row(c).Size(52, 52).Radius(26).AlignItems(ui.Center).Justify(ui.Center).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				paintJewelCapsule(pt, r, 26, tone, companion, .85)
			}).DrawOver(func(pt *ui.Painter, r ui.Rect) {
				if !pt.Preferences().HighContrast {
					inset := ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}
					paintAnomalyRingAccent(pt, inset, pureWhite.Alpha(.55), pureWhite)
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "棱镜液态玻璃 · 光学主题").FontSize(15).FontWeight(700).TextColor(paper).SingleLine()
					ui.Row(c).Height(20).Padding(0, 8).Radius(10).AlignItems(ui.Center).Gap(5).
						Background(tone.Alpha(.18)).Border(1, toneText.Alpha(.42)).Children(func() {
						mono(c, fmt.Sprintf("#%02X%02X%02X", tone.R, tone.G, tone.B), 10.5).FontWeight(600).TextColor(toneText)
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
				ui.Text(c, mode+" · "+motion).FontSize(12).TextColor(muted).SingleLine()
			})
			// Companion chromatic dispersion swatch pair.
			ui.Row(c).Gap(6).AlignItems(ui.Center).PassThrough().Children(func() {
				ui.Box(c).Size(14, 14).Radius(7).Background(tone).Border(1, pureWhite.Alpha(.38))
				ui.Box(c).Size(14, 14).Radius(7).Background(companion).Border(1, pureWhite.Alpha(.38))
			})
		})
	})
	s.settingsGroupCard(c, "appearance-card", func() {
		s.settingRow(c, "motion-setting", "动态背景", "关闭后显示静态背景。", s.Model.Motion, s.Model.Media == state.MediaUnavailable, state.ToggleMotion)
		ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, .09))
		s.settingRow(c, "reduced-motion", "减少动态效果", "暂停背景播放和界面动画。", s.Model.ReducedMotion, false, state.ToggleReducedMotion)
		ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, .09))
		s.settingRow(c, "accent-follow", "强调色跟随版本主视觉", "关闭后使用 Oddward 的默认黄色。", s.Model.AccentFollow, false, state.ToggleAccentFollow)
	})
	if s.Model.CustomBackground {
		toneText := s.toneText()
		s.settingsGroupCard(c, "custom-bg-card", func() {
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(7, 7).Radius(3.5).Background(toneText)
						ui.Text(c, "已启用自定义静态背景").FontSize(14).FontWeight(600).TextColor(paper).SingleLine()
					})
					ui.Text(c, "当前使用海特洛相册中的照片作为启动器静态背景，强调色已自动适配。").FontSize(12).TextColor(muted).LineHeight(1.5)
				})
				s.quietButton(c, "restore-official-bg", "恢复官方背景", s.Model.Gallery.Busy).Height(36).Radius(18).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.GalleryClearCustomBackground})
				})
			})
		})
	}
	ui.Text(c, "可在「海特洛相册」中将任意照片设为自定义静态背景；也可通过启动参数 -background / -background-still 或 ODDWARD_BACKGROUND 环境变量覆盖，启动参数优先级最高。").
		FontSize(12).TextColor(muted).LineHeight(1.6).Padding(0, 6)
	if s.Model.MediaPreview {
		ui.Text(c, "MOCK · 媒体状态预览").FontSize(12).TextColor(muted).Padding(0, 6)
	}
}

// filesSection exposes the folders Oddward writes to. Paths are read-only here:
// the settings dialog must never move user data behind the user's back.
func (s *Shell) filesSection(c *ui.Context) {
	folder := func(key, title, detail, path string) {
		s.settingsGroupCard(c, key, func() {
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, title).FontSize(15).FontWeight(600)
					ui.Text(c, detail).FontSize(12).TextColor(muted).LineHeight(1.5)
				})
				button := s.quietButton(c, key+"-open", "打开文件夹", s.OpenFolder == nil || path == "").Height(36).Radius(18)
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
			ui.Row(c).FillWidth().Padding(8, 12).Radius(10).Background(ui.RGBA(255, 255, 255, .04)).
				Border(1, ui.RGBA(255, 255, 255, .07)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, displayPath).Font(monoFont).FontSize(12).TextColor(muted).SingleLine().Tooltip(path)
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
