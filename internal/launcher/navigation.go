// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"sync"

	"github.com/egoist/mygo/style"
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

type navActiveLensMatch struct{}

// navigation renders Oddward's Spatial Top Sky Bar: the Oddward orbital crest
// pill anchored top-left and a centered floating Prismatic Liquid Glass island
// displaying clear icon + label tabs for every destination.
func (s *Shell) navigation() {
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
	s.railMark()

	// Top-center floating Prismatic Liquid Glass navigation island.
	ui.Row().Key("sky-nav-wrap").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(skyBarTop), style.Height(skyBarHeight), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true).Children(func() {
		ui.Row().Key("rail").Style(style.Height(skyBarHeight), style.Padding(4, 5), style.Gap(3), style.Align(style.Center), style.Radius(skyBarHeight/2), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -2, Color: style.RGBA(0, 0, 0, .34)})).Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .26), Clarity: .34, Accent: toneText, OpaqueFill: style.Hex("#161922")}).
			Children(func() {
				for _, item := range items {
					item := item
					selected := s.Model.Page == item.page
					color := style.RGBA(232, 238, 248, .72)
					if selected {
						color = paper
					}
					hoverFill := style.RGBA(255, 255, 255, .10)
					if selected {
						hoverFill = style.Transparent
					}
					hoverAttr := style.Of(style.Background(hoverFill), style.TextColor(paper))
					attrs := []style.Attr{
						style.Height(skyNavTabH), style.Padding(0, 12), style.Gap(6), style.Radius(skyNavTabH / 2),
						style.Justify(style.Center), style.Align(style.Center),
						style.Background(style.Transparent), style.TextColor(color),
						style.Hover(hoverAttr), style.FocusVisible(hoverAttr),
						style.Pressed(style.Background(style.RGBA(255, 255, 255, .18))),
					}
					if tr := s.colorTransition(); tr != (style.Attr{}) {
						attrs = append(attrs, tr)
					}
					b := ui.ButtonBase().Key(item.key).Label(item.label).Tooltip(item.label).Style(attrs...)
					if selected {
						b.Current(ui.CurrentPage).Ref(&s.navigationFocus)
						if sig := s.rx.sig; sig != nil && sig.pendingNavFocus {
							sig.pendingNavFocus = false
							b.Focus()
						}
					}
					b.Children(func() {
						if selected {
							// Luminous gliding crystal lens anchored quietly behind icon & label.
							lensAttrs := []style.Attr{
								style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Radius(skyNavTabH / 2),
								ui.GradientFill(ui.RadialGradient{
									Center: ui.Point{X: .5, Y: .65},
									Radius: 48,
									Stops: []ui.GradientStop{
										{Color: tone.Alpha(.34), At: 0},
										{Color: pureWhite.Alpha(.13), At: .62},
										{Color: pureWhite.Alpha(.05), At: 1},
									},
								}),
								style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.24)),
							}
							if s.motion() {
								lensAttrs = append(lensAttrs, ui.Animate(&ui.Transition{
									Match:     navActiveLensMatch{},
									Position:  true,
									Size:      true,
									Colors:    true,
									Animation: ui.Snappy,
								}))
							}
							ui.Box().Key("nav-active-lens").Style(lensAttrs...).PassThrough(true)
							ui.Box().Style(style.Position(style.Absolute), style.Left(18), style.Right(18), style.Bottom(2), style.Height(2), style.Radius(1), style.Background(toneText), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 8, Spread: 0, Color: toneText.Alpha(.85)})).PassThrough(true)
						}
						if icon := lookupLauncherIcon(item.icon); icon != nil {
							ui.Icon(icon).Style(style.FontSize(15))
						}
						weight := 500
						if selected {
							weight = 600
						}
						ui.Text(item.short).Style(style.FontSize(12.5), style.FontWeight(style.Weight(weight)), style.SingleLine(true)).PassThrough(true)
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
func (s *Shell) railMark() {
	toneText := s.toneText()
	ui.Row().Key("rail-mark-row").Style(style.Position(style.Absolute), style.Left(skyBarLeft), style.Top(skyBarTop), style.Height(skyBarHeight), style.Gap(8), style.Align(style.Center)).Children(func() {
		pill := ui.Row().Key("rail-mark").Style(style.Height(skyBarHeight), style.Padding(0, 14, 0, 6), style.Gap(8), style.Radius(skyBarHeight/2), style.Align(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -2, Color: style.RGBA(0, 0, 0, .30)})).Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .24), Accent: toneText, OpaqueFill: style.Hex("#161922")}).
			DragWindow()
		pill.Children(func() {
			crest := ui.Box().Style(style.Width(30), style.Height(30), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true)
			crest.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				if !pt.Preferences().HighContrast {
					paintAnomalyRingAccent(pt, r, pureWhite.Alpha(.38), toneText)
				}
			})
			crest.Children(func() {
				ui.Icon(brandSymbol()).Style(style.Width(brandMarkSize), style.Height(brandMarkSize), style.TextColor(paper)).Label("Oddward 标志").PassThrough(true)
			})
			mono("ODDWARD", 11.5).Style(style.FontWeight(700), style.LetterSpacing(2.0), style.TextColor(paper.Alpha(.92))).PassThrough(true)
		})
	})
}

// settingsSkyButton renders the launcher settings orb inside the unified
// top-right utility & window controls capsule.
func (s *Shell) settingsSkyButtonMount() {
	sig := s.ensureSignals()
	isSelected := func() bool {
		return sig.page.Get() == state.LauncherSettings
	}
	attrs := []style.Attr{
		style.Width(captionSize), style.Height(captionSize), style.Radius(captionSize / 2),
		style.Justify(style.Center), style.Align(style.Center),
		style.Background(style.Transparent),
		style.TextColor(func() style.Color {
			if isSelected() {
				return paper
			}
			return style.RGBA(235, 240, 250, .82)
		}),
		style.Dynamic(func() style.Attr {
			hoverFill := style.RGBA(255, 255, 255, .13)
			if isSelected() {
				hoverFill = style.Transparent
			}
			hoverAttr := style.Of(style.Background(hoverFill), style.TextColor(paper))
			return style.Of(style.Hover(hoverAttr), style.FocusVisible(hoverAttr))
		}),
		style.Pressed(style.Background(style.RGBA(255, 255, 255, .20))),
	}
	if tr := s.colorTransition(); tr != (style.Attr{}) {
		attrs = append(attrs, tr)
	}
	settings := ui.ButtonBase().Key("settings").Label("启动器设置").Tooltip("启动器设置").Style(attrs...)
	syncCurrent := func(page state.Page) {
		if page == state.LauncherSettings {
			settings.Current(ui.CurrentPage)
		} else {
			settings.Current(0)
		}
	}
	syncCurrent(s.Model.Page)
	ui.Watch(sig.page.Get, func(page, _ state.Page) {
		syncCurrent(page)
	})
	settings.Children(func() {
		ui.Show(isSelected, func() {
			ui.Box().Style(
				style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Radius(captionSize/2),
				style.Dynamic(func() style.Attr {
					tone := sig.tone.Get()
					return ui.GradientFill(ui.RadialGradient{
						Radius: captionSize * .56,
						Stops: []ui.GradientStop{
							{Color: tone.Alpha(.42), At: 0},
							{Color: pureWhite.Alpha(.12), At: 1},
						},
					})
				}),
				style.BorderWidth(1),
				style.BorderColor(func() style.Color {
					_ = sig.tone.Get()
					return s.toneText().Alpha(.55)
				}),
			).PassThrough(true)
		})
		glyph("\uE713", 15)
	}).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
	})
}
