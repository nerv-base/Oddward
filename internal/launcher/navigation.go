// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/branding"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	skyBarTop     float32 = 14
	skyBarHeight  float32 = 42
	skyNavTabH    float32 = 34
	skyBarLeft    float32 = 24
	railWidth     float32 = 0 // spatial top-bar layout: zero left sidebar
	brandMarkSize float32 = 20
)

// navigation renders Oddward's Spatial Top Sky Bar: the Oddward orbital crest
// pill anchored top-left and a centered floating Prismatic Liquid Glass island
// displaying clear icon + label tabs for every destination.
func (s *Shell) navigation(c *ui.Context) {
	items := []struct {
		key, label, short, icon string
		page                    state.Page
	}{
		{"home", "游戏主页", "主页", "\uE80F", state.Home},
		{"wish-analysis", "抽卡分析", "抽卡", "\uE9D9", state.WishAnalysis},
		{"check-in", "每日签到", "签到", "\uE787", state.CheckIn},
		{"game-data", "游戏数据", "数据", "\uE8A5", state.GameData},
		{"gallery", "相册", "相册", "\uEB9F", state.Gallery},
	}
	tone := s.tone()
	toneText := s.toneText()

	// Top-left floating Oddward orbital brand capsule (also drags the window).
	s.railMark(c)

	// Top-center floating Prismatic Liquid Glass navigation island.
	ui.Row(c.Key("sky-nav-wrap")).Absolute().Left(0).Right(0).Top(skyBarTop).Height(skyBarHeight).
		Justify(ui.Center).AlignItems(ui.Center).PassThrough().Children(func() {
		ui.Row(c.Key("rail")).Height(skyBarHeight).Padding(4, 5).Gap(3).AlignItems(ui.Center).
			Radius(skyBarHeight/2).
			Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .26), Clarity: .34, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
			Shadow(0, 12, 32, -2, ui.RGBA(0, 0, 0, .34)).Children(func() {
			for _, item := range items {
				item := item
				selected := s.Model.Page == item.page
				b := ui.ButtonBase(c.Key(item.key)).Label(item.label).Tooltip(item.label).
					Height(skyNavTabH).Padding(0, 12).Gap(6).Radius(skyNavTabH / 2).
					Justify(ui.Center).AlignItems(ui.Center).TextColor(muted)
				fill := ui.Transparent
				color := ui.RGBA(232, 238, 248, .72)
				if selected {
					color = paper
					b.TextColor(paper).Current(ui.CurrentPage).Bind(&s.navigationFocus)
				}
				if b.Hovered() || b.FocusVisible() {
					if !selected {
						fill = ui.RGBA(255, 255, 255, .10)
					}
					color = paper
					b.TextColor(paper)
				}
				if b.Pressed() {
					fill = ui.RGBA(255, 255, 255, .18)
				}
				s.controlFill(b, fill)
				b.Children(func() {
					if selected {
						// Luminous gliding crystal lens anchored quietly behind icon & label.
						lens := ui.Box(c.Key("nav-active-lens")).Absolute().Fill().Radius(skyNavTabH/2).PassThrough().
							RadialGradient(ui.RadialGradient{
								Center: ui.Point{X: .5, Y: .65},
								Radius: 48,
								Stops: []ui.GradientStop{
									{Color: tone.Alpha(.34), At: 0},
									{Color: pureWhite.Alpha(.13), At: .62},
									{Color: pureWhite.Alpha(.05), At: 1},
								},
							}).Border(1, pureWhite.Alpha(.24))
						if s.motion() {
							anim := ui.Snappy
							lens.Transition(ui.ElementTransition{
								Match:     "nav-active-lens",
								Animation: &anim,
							})
						}
						ui.Box(c).Absolute().Left(18).Right(18).Bottom(2).Height(2).Radius(1).
							Background(toneText).Shadow(0, 0, 8, 0, toneText.Alpha(.85)).PassThrough()
					}
					if icon := lookupLauncherIcon(item.icon); icon != nil {
						ui.Icon(c, icon).FontSize(15).TextColor(color)
					}
					weight := 500
					if selected {
						weight = 600
					}
					ui.Text(c, item.short).FontSize(12.5).FontWeight(weight).TextColor(color).SingleLine().PassThrough()
				}).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.Navigate, Page: item.page})
				})
			}
		})
	})
}

var brandSymbol = sync.OnceValue(func() *ui.SVG {
	return ui.MustParseSVG(branding.SymbolSVG)
})

// railMark floats Oddward's Anomaly Eye + wordmark inside a top-left Prismatic
// Liquid Glass capsule that doubles as a window drag handle.
func (s *Shell) railMark(c *ui.Context) {
	toneText := s.toneText()
	ui.Row(c.Key("rail-mark-row")).Absolute().Left(skyBarLeft).Top(skyBarTop).Height(skyBarHeight).
		Gap(8).AlignItems(ui.Center).Children(func() {
		pill := ui.Row(c.Key("rail-mark")).Height(skyBarHeight).Padding(0, 14, 0, 6).Gap(8).
			Radius(skyBarHeight/2).AlignItems(ui.Center).
			Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .24), Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
			Shadow(0, 10, 28, -2, ui.RGBA(0, 0, 0, .30)).DragWindow()
		pill.Children(func() {
			crest := ui.Box(c).Size(30, 30).Justify(ui.Center).AlignItems(ui.Center).PassThrough()
			crest.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				if !pt.Preferences().HighContrast {
					paintAnomalyRingAccent(pt, r, pureWhite.Alpha(.38), toneText)
				}
			})
			crest.Children(func() {
				ui.Icon(c, brandSymbol()).Size(brandMarkSize, brandMarkSize).TextColor(paper).Label("Oddward 标志").PassThrough()
			})
			mono(c, "ODDWARD", 11.5).FontWeight(700).LetterSpacing(2.0).TextColor(paper.Alpha(.92)).PassThrough()
		})
	})
}

// settingsSkyButton renders the launcher settings orb inside the unified
// top-right utility & window controls capsule.
func (s *Shell) settingsSkyButton(c *ui.Context) {
	tone := s.tone()
	toneText := s.toneText()
	settingsSelected := s.Model.Page == state.LauncherSettings
	settings := ui.ButtonBase(c.Key("settings")).Label("启动器设置").Tooltip("启动器设置").
		Size(captionSize, captionSize).Radius(captionSize / 2).Justify(ui.Center).AlignItems(ui.Center).
		TextColor(ui.RGBA(235, 240, 250, .82))
	fill := ui.Transparent
	if settingsSelected {
		settings.TextColor(paper).Current(ui.CurrentPage).Bind(&s.navigationFocus)
	}
	if settings.Hovered() || settings.FocusVisible() {
		if !settingsSelected {
			fill = ui.RGBA(255, 255, 255, .13)
		}
		settings.TextColor(paper)
	}
	if settings.Pressed() {
		fill = ui.RGBA(255, 255, 255, .20)
	}
	s.controlFill(settings, fill)
	settings.Children(func() {
		if settingsSelected {
			ui.Box(c).Absolute().Fill().Radius(captionSize/2).PassThrough().RadialGradient(ui.RadialGradient{
				Radius: captionSize * .56,
				Stops: []ui.GradientStop{
					{Color: tone.Alpha(.42), At: 0},
					{Color: pureWhite.Alpha(.12), At: 1},
				},
			}).Border(1, toneText.Alpha(.55))
		}
		glyph(c, "\uE713", 15)
	}).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
	})
}
