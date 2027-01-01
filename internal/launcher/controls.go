// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// MyGo 按指针识别过渡配置，重建控件时复用这些只读实例。
var (
	controlColorsTransition = &ui.Transition{Colors: true, Animation: ui.Animation{Duration: 140 * time.Millisecond}}
	buttonPressTransition   = &ui.Transition{
		Colors: true, Pose: true, Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: pageEaseOut},
	}
	glyphPressTransition = &ui.Transition{Pose: true, Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: pageEaseOut}}
	knobSlideTransition  = &ui.Transition{
		Position: true, Pose: true, Colors: true, Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: pageEaseOut},
	}
)

func (s *Shell) colorTransition() style.Attr {
	if !s.motion() {
		return style.Attr{}
	}
	return ui.Animate(controlColorsTransition)
}

// 输入框沿用原来的编辑实例，聚焦只改变边框颜色。
func (s *Shell) textField(value *ui.Signal[string]) *ui.TextInputElement {
	sig := s.ensureSignals()
	field := ui.TextInput(value)
	field.Style(style.Dynamic(func() style.Attr {
		_ = sig.stage.Get()
		_ = sig.tone.Get()
		return style.Of(style.Focused(style.BorderColor(s.toneText())), s.colorTransition())
	}))
	return field
}

func (s *Shell) buttonMotion() style.Attr {
	if !s.Model.StationLayout() || !s.motion() {
		return s.colorTransition()
	}
	return style.Of(style.Pressed(style.Scale(actionPressScale)), ui.Animate(buttonPressTransition))
}

// 只移动图形，保持关闭、翻页等小按钮的点击范围不变。
func (s *Shell) buttonGlyph(b ui.Element, icon string, size float32) {
	b.Group().Children(func() {
		if !s.motion() || !s.Model.StationLayout() {
			glyph(icon, size)
			return
		}
		ui.Box().PassThrough(true).Style(
			style.GroupHover(style.Scale(iconHoverScale)), style.GroupPressed(style.Scale(iconPressScale)),
			ui.Animate(glyphPressTransition),
		).Children(func() { glyph(icon, size) })
	})
}

func (s *Shell) knobMotion() style.Attr {
	if !s.motion() {
		return style.Attr{}
	}
	return style.Of(style.GroupPressed(style.Scale(knobPressScale)), ui.Animate(knobSlideTransition))
}

// 按钮用实色区分操作层级，键盘焦点单独描边。
func (s *Shell) quietButton(key, label string, disabled bool) ui.Element {
	return s.quietIconButton(key, label, "", disabled)
}

func (s *Shell) quietIconButton(key, label, icon string, disabled bool) ui.Element {
	fill, fg := albumBase, paper
	if disabled {
		fill, fg = stationDisabled, muted
	}
	return s.actionButton(key, label, icon, fill, fg, false).Disabled(disabled).DimDisabled(false)
}

func (s *Shell) accentButton(key, label string) ui.Element {
	return s.actionButton(key, label, "", s.tone(), s.onTone(), true)
}

func contrastBorder(normal, high style.Color) style.Attr {
	c := ui.Current()
	return style.BorderColor(func() style.Color {
		if c.Preferences().HighContrast {
			return high
		}
		return normal
	})
}

func (s *Shell) actionButton(key, label, icon string, fill, fg style.Color, primary bool) ui.Element {
	height, size, weight, pad := float32(40), float32(13), style.Weight(500), float32(16)
	if primary {
		height, size, weight, pad = 42, 14, 700, 22
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(
		style.Height(height), style.Radius(stationButtonRadius), style.Padding(0, pad), style.Justify(style.Center),
		style.Background(fill), style.TextColor(fg), style.BorderWidth(1), contrastBorder(style.Transparent, fg),
		style.Hover(style.Background(fill.Mix(pureWhite, .09))),
		style.Pressed(style.Background(fill.Mix(ink, .14))),
		style.FocusVisible(style.BorderWidth(2), style.BorderColor(fg)),
	)
	b.Style(s.buttonMotion())
	b.Children(func() {
		text := func() { ui.Text(label).Style(style.FontSize(size), style.FontWeight(weight), style.SingleLine(true)) }
		if icon == "" || !s.Model.StationLayout() {
			text()
			return
		}
		ui.Show(compactStationWidth, text, func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				glyph(icon, 16)
				text()
			})
		})
	})
	return b
}

func (s *Shell) preferenceSwitch(key string, caption ui.Element, on, disabled bool, event state.EventKind) {
	s.preferenceSwitchFor(key, caption, on, disabled, func(on bool) state.Event {
		return state.Event{Kind: event, Enabled: on}
	})
}

// preferenceSwitchFor is preferenceSwitch with the event built by the caller,
// so one page can carry an extra dimension (which daily task).
func (s *Shell) preferenceSwitchFor(key string, caption ui.Element, on, disabled bool, event func(on bool) state.Event) ui.Element {
	// Bind only a local signal. The callback emits an event, never edits Model.
	sig := ui.NewSignal(on)
	tone := s.tone()
	x, fill, knob := float32(3), stationSwitch, paper
	attrs := []style.Attr{style.Width(46), style.Height(28), style.Radius(14)}
	if on {
		x, fill, knob = 21, tone, pureWhite
		if contrastRatio(tone, pureWhite) < 2.2 {
			knob = ink
		}
	}
	attrs = append(attrs, style.Background(fill), style.BorderWidth(1), contrastBorder(style.Transparent, paper), style.FocusVisible(style.BorderColor(paper)))
	if !disabled {
		hoverFill, pressFill := fill.Mix(paper, .15), fill.Mix(ink, .12)
		if on {
			hoverFill, pressFill = tone.Mix(pureWhite, .10), tone.Mix(ink, .10)
		}
		attrs = append(attrs, style.Hover(style.Background(hoverFill)), style.Pressed(style.Background(pressFill)))
		if tr := s.colorTransition(); tr != (style.Attr{}) {
			attrs = append(attrs, tr)
		}
	}
	b := ui.SwitchBase(sig).Group().Key(key).LabelledBy(caption).Style(attrs...).Disabled(disabled)
	b.Children(func() {
		knobAttrs := []style.Attr{
			style.Position(style.Absolute), style.Left(x), style.Top(3), style.Width(22), style.Height(22), style.Radius(11),
			style.Background(knob),
		}
		ui.Box().PassThrough(true).Style(knobAttrs...).Style(s.knobMotion())
	}).OnChange(func() { s.Dispatch(event(sig.Peek())) })
	return b
}

func sectionCard(key string) ui.Element {
	return ui.Column().Key(key).Style(style.Width(style.Fill), style.Radius(cardRadius), style.Overflow(style.Clip), style.Background(albumBase))
}

// hairlineRule draws a clean 1px horizontal divider inside single-plane surfaces.
func hairlineRule() {
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .08))).PassThrough(true)
}

// accentHairline draws a subtle gradient 1px rule tinted at the leading edge.
func accentHairline(accent style.Color) {
	ui.Box().Style(style.Width(style.Fill), style.Height(1), ui.GradientFill(ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: accent.Alpha(.34), At: 0},
			{Color: pureWhite.Alpha(.09), At: .42},
			{Color: style.Transparent, At: 1},
		},
	})).PassThrough(true)
}

// verticalHairline draws a clean 1px vertical divider between open metric cells.
func verticalHairline() {
	ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(style.RGBA(255, 255, 255, .08))).PassThrough(true)
}

// 经典背景直接覆盖深色遮罩，无障碍模式使用不透明底色。
func (s *Shell) pageSurface(key string, tint style.Color) ui.Element {
	return canvas(key).Style(s.surfaceBackground(tint))
}

// 直接订阅系统偏好，已打开的页面也能立即切换到主题底色。
func (s *Shell) surfaceBackground(normal style.Color) style.Attr {
	c := ui.Current()
	return style.Background(func() style.Color {
		if prefs := c.Preferences(); prefs.ReduceTransparency || prefs.HighContrast {
			return s.theme.Surface
		}
		return normal
	})
}

// pageAura paints dual chromatic ambient blooms and Oddward × 《异环》's
// whisper-subtle orbital geometric watermark across a sub-page backdrop.
// Cached into an offscreen ui.Canvas so sub-page frames pay one quad instead
// of re-evaluating two large radial gradients and orbital arcs every frame.
func (s *Shell) pageAura() {
	c := ui.Current()
	tone := s.tone()
	toneText := s.toneText()
	companion := s.toneCompanion()
	ui.Show(func() bool {
		prefs := c.Preferences()
		return !prefs.HighContrast && !prefs.ReduceTransparency
	}, func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			sc := pt.Scale()
			if sc <= 0 {
				sc = 1
			}
			pw, ph := max(int(r.W*sc+0.5), 1), max(int(r.H*sc+0.5), 1)
			ac := &s.auraCache
			if ac.canvas == nil || ac.w != pw || ac.h != ph || ac.scale != sc || ac.tone != tone || ac.toneText != toneText {
				if ac.canvas == nil || ac.w != pw || ac.h != ph {
					ac.canvas = ui.NewCanvas(pw, ph)
				}
				ac.w, ac.h, ac.scale, ac.tone, ac.toneText = pw, ph, sc, tone, toneText
				ac.canvas.Draw(pt, func(cp *ui.Painter) {
					drawContent := func() {
						box := ui.Rect{W: r.W, H: r.H}
						cp.FillRadialGradient(ui.Rect{X: 40, Y: -220, W: 720, H: 620}, ui.RadialGradient{
							Radius: 360,
							Stops: []ui.GradientStop{
								{Color: tone.Alpha(.16), At: 0},
								{Color: tone.Alpha(.05), At: .48},
								{Color: style.Transparent, At: 1},
							},
						}, 0)
						cp.FillRadialGradient(ui.Rect{X: r.W - 520, Y: r.H - 400, W: 660, H: 620}, ui.RadialGradient{
							Radius: 330,
							Stops: []ui.GradientStop{
								{Color: companion.Alpha(.12), At: 0},
								{Color: tone.Alpha(.04), At: .52},
								{Color: style.Transparent, At: 1},
							},
						}, 0)
						paintAnomalyOrbitWatermark(cp, box, toneText)
					}
					if sc != 1 {
						cp.Transform(ui.Scaling(sc, sc).Around(0, 0), drawContent)
					} else {
						drawContent()
					}
				})
			}
			pt.Image(ac.canvas.Bitmap(), r, ui.Cover)
		})
	})
}

// 进度以实际比例绘制。
func progressTrack(ratio float32, height float32, fill style.Color) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	r := height / 2
	ui.Box().Style(style.Width(style.Fill), style.Height(height), style.Radius(r), style.Background(style.RGBA(255, 255, 255, .09))).PassThrough(true).Draw(func(pt *ui.Painter, box ui.Rect) {
		if ratio <= 0 || box.W <= 0 {
			return
		}
		w := max(box.W*ratio, box.H)
		if w > box.W {
			w = box.W
		}
		pt.Fill(ui.Rect{X: box.X, Y: box.Y, W: w, H: box.H}, fill, r)
	})
}

// segmentedGauge draws a clean row of slim charge segments (used for discrete
// daily activity and weekly boss quotas).
func segmentedGauge(filled, total int, fill style.Color) {
	if total <= 0 {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Height(4), style.Gap(5)).PassThrough(true).Children(func() {
		for i := range total {
			if i < filled {
				ui.Box().Style(
					style.Grow(1), style.Height(style.Fill), style.Radius(2),
					ui.GradientFill(ui.LinearGradient{
						Angle: 90,
						Stops: []ui.GradientStop{
							{Color: fill.Alpha(.88), At: 0},
							{Color: fill.Mix(pureWhite, .18), At: 1},
						},
					}),
				).PassThrough(true)
			} else {
				ui.Box().Style(
					style.Grow(1), style.Height(style.Fill), style.Radius(2),
					style.Background(style.RGBA(255, 255, 255, .09)),
				).PassThrough(true)
			}
		}
	})
}
