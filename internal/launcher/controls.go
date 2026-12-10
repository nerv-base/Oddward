// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// Liquid Glass & optical crystalline shared controls. Input, focus and
// accessibility remain MyGo's; strong jewel fill is reserved for the primary
// safe action.
func (s *Shell) colorTransition() style.Attr {
	if !s.motion() {
		return style.Attr{}
	}
	return ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 140 * time.Millisecond}})
}

// quietButton is a crystalline glass key: crisp translucent surface, delicate
// top specular lip, smooth hover illumination and accessible focus ring.
func (s *Shell) quietButton(key, label string, disabled bool) ui.Element {
	c := ui.Current()
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	baseFill := style.RGBA(255, 255, 255, .07)
	baseBorder := style.RGBA(255, 255, 255, .14)
	textColor := paper
	if opaque {
		baseFill = s.theme.Surface
		baseBorder = muted
	}
	if disabled {
		textColor = style.Hex("#6E7482")
		if opaque {
			baseFill = s.theme.Surface
			baseBorder = style.RGBA(255, 255, 255, .10)
		} else {
			baseFill = style.RGBA(255, 255, 255, .03)
			baseBorder = style.RGBA(255, 255, 255, .07)
		}
	}
	attrs := []style.Attr{
		style.Height(40), style.Radius(12), style.Padding(0, 16), style.Justify(style.Center),
		style.Background(baseFill), style.BorderWidth(1), style.BorderColor(baseBorder), style.TextColor(textColor),
	}
	if !disabled {
		hoverFill := style.RGBA(255, 255, 255, .14)
		if opaque {
			hoverFill = s.theme.SurfaceHover
		}
		hoverAttr := style.Of(style.Background(hoverFill), style.BorderWidth(1), style.BorderColor(s.toneText().Alpha(.72)))
		pressAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .19)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .28)))
		attrs = append(attrs, style.Hover(hoverAttr), style.FocusVisible(hoverAttr), style.Pressed(pressAttr))
		if tr := s.colorTransition(); tr != (style.Attr{}) {
			attrs = append(attrs, tr)
		}
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(attrs...).Disabled(disabled).DimDisabled(false)
	b.Children(func() { ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true)) })
	return b
}

// accentButton is the luminous blown-glass jewel pill of a page or panel: its
// single main, safe action. Uses art-derived tone with automatic high-contrast
// foreground and curved liquid-glass meniscus highlights.
func (s *Shell) accentButton(key, label string) ui.Element {
	tone := s.tone()
	fg := s.onTone()
	companion := accentCompanion(tone)
	hoverShadow := style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: tone.Alpha(.48)})
	attrs := []style.Attr{
		style.Height(42), style.Radius(21), style.Padding(0, 22), style.Justify(style.Center),
		style.TextColor(fg), style.Overflow(style.Clip),
		style.Shadow(style.BoxShadow{X: 0, Y: 5, Blur: 16, Spread: 0, Color: tone.Alpha(.30)}),
		style.Hover(hoverShadow), style.FocusVisible(hoverShadow),
	}
	if s.motion() {
		attrs = append(attrs, ui.Animate(&ui.Transition{Shadow: true, Animation: ui.Animation{Duration: 160 * time.Millisecond}}))
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(attrs...)
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		fill, glow := tone, float32(.35)
		if !pt.Disabled() {
			if pt.Pressed() {
				fill, glow = tone.Mix(ink, .14), .15
			} else if pt.Hovered() {
				fill, glow = tone.Mix(pureWhite, .14), 1.0
			}
		}
		paintJewelCapsule(pt, r, min(r.H/2, 21), fill, companion, glow)
	})
	b.Children(func() { ui.Text(label).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true)) })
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
	x, fill, knob := float32(3), style.RGBA(255, 255, 255, .12), style.RGBA(235, 238, 245, .86)
	border := style.RGBA(255, 255, 255, .16)
	attrs := []style.Attr{style.Width(46), style.Height(28), style.Radius(14)}
	if on {
		x, fill, knob = 21, tone, pureWhite
		if contrastRatio(tone, pureWhite) < 2.2 {
			knob = ink
		}
		border = pureWhite.Alpha(.28)
		if !disabled {
			attrs = append(attrs, style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 12, Spread: 0, Color: tone.Alpha(.36)}))
		}
	}
	attrs = append(attrs, style.Background(fill), style.BorderWidth(1), style.BorderColor(border))
	if !disabled {
		hoverFill, pressFill := style.RGBA(255, 255, 255, .18), style.RGBA(255, 255, 255, .24)
		if on {
			hoverFill, pressFill = tone.Mix(pureWhite, .10), tone.Mix(ink, .10)
		}
		attrs = append(attrs, style.Hover(style.Background(hoverFill)), style.Pressed(style.Background(pressFill)))
		if tr := s.colorTransition(); tr != (style.Attr{}) {
			attrs = append(attrs, tr)
		}
	}
	b := ui.SwitchBase(sig).Key(key).LabelledBy(caption).Style(attrs...).Disabled(disabled)
	b.Children(func() {
		knobAttrs := []style.Attr{
			style.Position(style.Absolute), style.Left(x), style.Top(3), style.Width(22), style.Height(22), style.Radius(11),
			style.Background(knob), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: style.RGBA(0, 0, 0, .30)}),
		}
		if s.motion() {
			knobAttrs = append(knobAttrs, ui.Animate(&ui.Transition{Position: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}}))
		}
		ui.Box().Style(knobAttrs...)
	}).OnChange(func() { s.Dispatch(event(sig.Peek())) })
	return b
}

// glassCard creates an elevated optical crystal card for sub-page sections.
func (s *Shell) glassCard(key string) ui.Element {
	return s.auraCard(key, style.Color{})
}

// auraCard creates an optical crystal card with an optional top-edge prismatic
// aura flare (for pool signatures, check-in passes, and hero identity panels).
func (s *Shell) auraCard(key string, aura style.Color) ui.Element {
	return ui.Column().Key(key).Style(style.Width(style.Fill), style.Radius(cardRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -4, Color: style.RGBA(0, 0, 0, .30)})).Material(crystallineSurface{Aura: aura, Accent: s.toneText()})

}

func (s *Shell) liveVideoVisible() bool {
	return s.Player != nil && !s.Model.MediaPreview && s.Model.Media == state.MediaPlaying && s.Model.AnimateBackground() && s.Player.Playing()
}

// pageSurface creates the full-bleed blurred atmospheric veil shared by all
// secondary pages, allowing the current version's artwork to glow subtly behind
// optical foreground cards. When no background video is animating, the blurred
// backdrop is cached into an offscreen ui.Canvas so scrolling/hovering pays one
// textured quad instead of re-running a full-window Gaussian blur every frame.
func (s *Shell) pageSurface(key string, tint style.Color) ui.Element {
	c := ui.Current()
	surface := canvas(key)
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		surface.Style(style.Background(style.Palette.Surface))
		return surface
	}
	if s.liveVideoVisible() {
		surface.Material(frostedSurface{Tint: tint, Radius: 28})
		return surface
	}
	tone := s.tone()
	surface.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		sc := pt.Scale()
		if sc <= 0 {
			sc = 1
		}
		pw, ph := max(int(r.W*sc+0.5), 1), max(int(r.H*sc+0.5), 1)
		bc := &s.backdropCache
		if bc.canvas == nil || bc.w != pw || bc.h != ph || bc.scale != sc || bc.poster != s.Poster || bc.tint != tint || bc.tone != tone {
			if bc.canvas == nil || bc.w != pw || bc.h != ph {
				bc.canvas = ui.NewCanvas(pw, ph)
			}
			bc.w, bc.h, bc.scale, bc.poster, bc.tint, bc.tone = pw, ph, sc, s.Poster, tint, tone
			bc.canvas.Draw(pt, func(cp *ui.Painter) {
				drawContent := func() {
					box := ui.Rect{W: r.W, H: r.H}
					cp.FillGradient(box, ui.LinearGradient{
						Angle: 145,
						Stops: []ui.GradientStop{
							{Color: style.Hex("#1B202C"), At: 0},
							{Color: style.Hex("#0B0D13"), At: 1},
						},
					}, 0)
					if s.Poster != nil {
						cp.Image(s.Poster, box, ui.Cover)
					} else {
						cp.FillRadialGradient(ui.Rect{X: r.W - 640, Y: -260, W: 860, H: 860}, ui.RadialGradient{
							Radius: 430,
							Stops: []ui.GradientStop{
								{Color: tone.Alpha(.14), At: 0},
								{Color: tone.Alpha(.04), At: .52},
								{Color: style.Transparent, At: 1},
							},
						}, 0)
					}
					frostedSurface{Tint: tint, Radius: 28}.PaintMaterial(cp, box, [4]float32{})
				}
				if sc != 1 {
					cp.Transform(ui.Scaling(sc, sc).Around(0, 0), drawContent)
				} else {
					drawContent()
				}
			})
		}
		pt.Image(bc.canvas.Bitmap(), r, ui.Cover)
	})
	return surface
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

// pageKicker draws the editorial tracked eyebrow identifying the launcher page
// inside Oddward's optical telemetry system.
func (s *Shell) pageKicker(code string) {
	toneText := s.toneText()
	ui.Row().Style(style.Gap(7), style.Align(style.Center)).PassThrough(true).Children(func() {
		ui.Box().Style(style.Width(10), style.Height(10)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Border(r, toneText.Alpha(.85), 1.2, 5)
			pt.Fill(ui.Rect{X: r.X + 3.5, Y: r.Y + 3.5, W: 3, H: 3}, pureWhite.Alpha(.92), 1.5)
		})
		mono("ODDWARD // "+code, 10.5).Style(style.FontWeight(600), style.LetterSpacing(1.6), style.TextColor(toneText.Alpha(.90)))
	})
}

// progressTrack draws a sleek luminous liquid-glass meter bar with a glowing
// leading-edge highlight.
func progressTrack(ratio float32, height float32, fill style.Color) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	r := height / 2
	ui.Box().Style(style.Width(style.Fill), style.Height(height), style.Radius(r), style.Background(style.RGBA(255, 255, 255, .10))).PassThrough(true).Draw(func(pt *ui.Painter, box ui.Rect) {
		if ratio <= 0 || box.W <= 0 {
			return
		}
		w := max(box.W*ratio, box.H)
		if w > box.W {
			w = box.W
		}
		pt.FillGradient(ui.Rect{X: box.X, Y: box.Y, W: w, H: box.H}, ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: fill.Alpha(.88), At: 0},
				{Color: fill.Mix(pureWhite, .22), At: 1},
			},
		}, r)
		if !pt.Preferences().HighContrast && w > box.H+4 {
			capR := max(height*.7, 2.5)
			pt.Fill(ui.Rect{X: box.X + w - capR, Y: box.Y + box.H/2 - capR/2, W: capR, H: capR}, pureWhite.Alpha(.75), capR/2)
		}
	})
}

// segmentedGauge draws a row of crystalline charge cells (used for discrete
// daily activity and weekly boss quotas).
func segmentedGauge(filled, total int, fill style.Color) {
	if total <= 0 {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Height(7), style.Gap(5)).PassThrough(true).Children(func() {
		for i := range total {
			active := i < filled
			if active {
				ui.Box().Style(
					style.Grow(1), style.Height(style.Fill), style.Radius(3.5),
					ui.GradientFill(ui.LinearGradient{
						Angle: 90,
						Stops: []ui.GradientStop{
							{Color: fill, At: 0},
							{Color: fill.Mix(pureWhite, .26), At: 1},
						},
					}),
					style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 8, Spread: 0, Color: fill.Alpha(.42)}),
				).PassThrough(true)
			} else {
				ui.Box().Style(
					style.Grow(1), style.Height(style.Fill), style.Radius(3.5),
					style.Background(style.RGBA(255, 255, 255, .10)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .06)),
				).PassThrough(true)
			}
		}
	})
}
