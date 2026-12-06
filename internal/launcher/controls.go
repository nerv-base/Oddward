// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// Liquid Glass & optical crystalline shared controls. Input, focus and
// accessibility remain MyGo's; strong jewel fill is reserved for the primary
// safe action.
func (s *Shell) controlFill(b ui.Element, color ui.Color) {
	if s.motion() {
		color = b.AnimateColor("control-fill", color, ui.Animation{Duration: 140 * time.Millisecond})
	}
	b.Background(color)
}

// quietButton is a crystalline glass key: crisp translucent surface, delicate
// top specular lip, smooth hover illumination and accessible focus ring.
func (s *Shell) quietButton(c *ui.Context, key, label string, disabled bool) ui.Element {
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(40).Radius(12).Padding(0, 16).Justify(ui.Center).
		Border(1, ui.RGBA(255, 255, 255, .14)).TextColor(paper).Disabled(disabled).DimDisabled(false)
	fill := ui.RGBA(255, 255, 255, .07)
	if opaque {
		fill = s.theme.Surface
		b.Border(1, muted)
	}
	if disabled {
		b.TextColor(ui.Hex("#6E7482"))
		if opaque {
			fill = s.theme.Surface
			b.Border(1, ui.RGBA(255, 255, 255, .10))
		} else {
			fill = ui.RGBA(255, 255, 255, .03)
			b.Border(1, ui.RGBA(255, 255, 255, .07))
		}
	} else if b.Pressed() {
		fill = ui.RGBA(255, 255, 255, .19)
		b.Border(1, ui.RGBA(255, 255, 255, .28))
	} else if b.Hovered() || b.FocusVisible() {
		if opaque {
			fill = s.theme.SurfaceHover
		} else {
			fill = ui.RGBA(255, 255, 255, .14)
		}
		b.Border(1, s.toneText().Alpha(.72))
	}
	s.controlFill(b, fill)
	b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(500).SingleLine() })
	return b
}

// accentButton is the luminous blown-glass jewel pill of a page or panel: its
// single main, safe action. Uses art-derived tone with automatic high-contrast
// foreground and curved liquid-glass meniscus highlights.
func (s *Shell) accentButton(c *ui.Context, key, label string) ui.Element {
	tone := s.tone()
	fg := s.onTone()
	companion := accentCompanion(tone)
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(42).Radius(21).Padding(0, 22).Justify(ui.Center).TextColor(fg).Clip()
	fill, glow := tone, float32(.35)
	if b.Pressed() {
		fill, glow = tone.Mix(ink, .14), .15
	} else if b.Hovered() || b.FocusVisible() {
		fill, glow = tone.Mix(pureWhite, .14), 1.0
		b.Shadow(0, 8, 24, 0, tone.Alpha(.48))
	} else {
		b.Shadow(0, 5, 16, 0, tone.Alpha(.30))
	}
	if s.motion() {
		fill = b.AnimateColor("accent-fill", fill, ui.Animation{Duration: 140 * time.Millisecond})
		glow = b.AnimateTo("accent-glow", glow, ui.Animation{Duration: 180 * time.Millisecond})
	}
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		paintJewelCapsule(pt, r, min(r.H/2, 21), fill, companion, glow)
	})
	b.Children(func() { ui.Text(c, label).FontSize(14).FontWeight(700).SingleLine() })
	return b
}

func (s *Shell) preferenceSwitch(c *ui.Context, key string, caption ui.Element, on, disabled bool, event state.EventKind) {
	s.preferenceSwitchFor(c, key, caption, on, disabled, func(on bool) state.Event {
		return state.Event{Kind: event, Enabled: on}
	})
}

// preferenceSwitchFor is preferenceSwitch with the event built by the caller,
// so one page can carry an extra dimension (which daily task).
func (s *Shell) preferenceSwitchFor(c *ui.Context, key string, caption ui.Element, on, disabled bool, event func(on bool) state.Event) ui.Element {
	// Bind only a local value. The callback emits an event, never edits Model.
	b := ui.SwitchBase(c.Key(key), &on).LabelledBy(caption).Size(46, 28).Radius(14).Disabled(disabled)
	tone := s.tone()
	x, fill, knob := float32(3), ui.RGBA(255, 255, 255, .12), ui.RGBA(235, 238, 245, .86)
	border := ui.RGBA(255, 255, 255, .16)
	if on {
		x, fill, knob = 21, tone, pureWhite
		if contrastRatio(tone, pureWhite) < 2.2 {
			knob = ink
		}
		border = pureWhite.Alpha(.28)
		if !disabled {
			b.Shadow(0, 3, 12, 0, tone.Alpha(.36))
		}
	}
	if b.Hovered() && !disabled {
		if on {
			fill = tone.Mix(pureWhite, .10)
		} else {
			fill = ui.RGBA(255, 255, 255, .18)
		}
	}
	if b.Pressed() && !disabled {
		if on {
			fill = tone.Mix(ink, .10)
		} else {
			fill = ui.RGBA(255, 255, 255, .24)
		}
	}
	s.controlFill(b, fill)
	if s.motion() {
		x = b.AnimateTo("knob", x, ui.Animation{Duration: 150 * time.Millisecond})
	}
	b.Border(1, border).Children(func() {
		ui.Box(c).Absolute().Left(x).Top(3).Size(22, 22).Radius(11).Background(knob).
			Shadow(0, 2, 6, 0, ui.RGBA(0, 0, 0, .30))
	}).OnChange(func() { s.Dispatch(event(on)) })
	return b
}

// glassCard creates an elevated optical crystal card for sub-page sections.
func (s *Shell) glassCard(c *ui.Context, key string) ui.Element {
	return s.auraCard(c, key, ui.Color{})
}

// auraCard creates an optical crystal card with an optional top-edge prismatic
// aura flare (for pool signatures, check-in passes, and hero identity panels).
func (s *Shell) auraCard(c *ui.Context, key string, aura ui.Color) ui.Element {
	return ui.Column(c.Key(key)).FillWidth().Radius(cardRadius).Clip().
		Material(crystallineSurface{Aura: aura, Accent: s.toneText()}).
		Shadow(0, 14, 34, -4, ui.RGBA(0, 0, 0, .30))
}

func (s *Shell) liveVideoVisible() bool {
	return s.Player != nil && !s.Model.MediaPreview && s.Model.Media == state.MediaPlaying && s.Model.AnimateBackground() && s.Player.Playing()
}

// pageSurface creates the full-bleed blurred atmospheric veil shared by all
// secondary pages, allowing the current version's artwork to glow subtly behind
// optical foreground cards. When no background video is animating, the blurred
// backdrop is cached into an offscreen ui.Canvas so scrolling/hovering pays one
// textured quad instead of re-running a full-window Gaussian blur every frame.
func (s *Shell) pageSurface(c *ui.Context, key string, tint ui.Color) ui.Element {
	surface := canvas(c, key)
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		surface.Background(c.Theme().Surface)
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
							{Color: ui.Hex("#1B202C"), At: 0},
							{Color: ui.Hex("#0B0D13"), At: 1},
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
								{Color: ui.Transparent, At: 1},
							},
						}, 0)
					}
					frostedSurface{Tint: tint, Radius: 28}.PaintMaterial(cp, box, [4]float32{})
				}
				if sc != 1 {
					cp.Transform(ui.Scaling(sc, sc), 0, 0, drawContent)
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
func (s *Shell) pageAura(c *ui.Context) {
	prefs := c.Preferences()
	if prefs.HighContrast || prefs.ReduceTransparency {
		return
	}
	tone := s.tone()
	toneText := s.toneText()
	companion := s.toneCompanion()
	ui.Box(c).Fill().PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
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
							{Color: ui.Transparent, At: 1},
						},
					}, 0)
					cp.FillRadialGradient(ui.Rect{X: r.W - 520, Y: r.H - 400, W: 660, H: 620}, ui.RadialGradient{
						Radius: 330,
						Stops: []ui.GradientStop{
							{Color: companion.Alpha(.12), At: 0},
							{Color: tone.Alpha(.04), At: .52},
							{Color: ui.Transparent, At: 1},
						},
					}, 0)
					paintAnomalyOrbitWatermark(cp, box, toneText)
				}
				if sc != 1 {
					cp.Transform(ui.Scaling(sc, sc), 0, 0, drawContent)
				} else {
					drawContent()
				}
			})
		}
		pt.Image(ac.canvas.Bitmap(), r, ui.Cover)
	})
}

// pageKicker draws the editorial tracked eyebrow identifying the launcher page
// inside Oddward's optical telemetry system.
func (s *Shell) pageKicker(c *ui.Context, code string) {
	toneText := s.toneText()
	ui.Row(c).Gap(7).AlignItems(ui.Center).PassThrough().Children(func() {
		ui.Box(c).Size(10, 10).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Stroke(r, toneText.Alpha(.85), 5, 1.2)
			pt.Fill(ui.Rect{X: r.X + 3.5, Y: r.Y + 3.5, W: 3, H: 3}, pureWhite.Alpha(.92), 1.5)
		})
		mono(c, "ODDWARD // "+code, 10.5).FontWeight(600).LetterSpacing(1.6).TextColor(toneText.Alpha(.90))
	})
}

// progressTrack draws a sleek luminous liquid-glass meter bar with a glowing
// leading-edge highlight.
func progressTrack(c *ui.Context, ratio float32, height float32, fill ui.Color) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	r := height / 2
	ui.Box(c).FillWidth().Height(height).Radius(r).Background(ui.RGBA(255, 255, 255, .10)).PassThrough().Draw(func(pt *ui.Painter, box ui.Rect) {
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
func segmentedGauge(c *ui.Context, filled, total int, fill ui.Color) {
	if total <= 0 {
		return
	}
	ui.Row(c).FillWidth().Height(7).Gap(5).PassThrough().Children(func() {
		for i := range total {
			active := i < filled
			cell := ui.Box(c).Grow(1).FillHeight().Radius(3.5).PassThrough()
			if active {
				cell.LinearGradient(ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{Color: fill, At: 0},
						{Color: fill.Mix(pureWhite, .26), At: 1},
					},
				}).Shadow(0, 0, 8, 0, fill.Alpha(.42))
			} else {
				cell.Background(ui.RGBA(255, 255, 255, .10)).Border(1, ui.RGBA(255, 255, 255, .06))
			}
		}
	})
}
