// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const consoleHeight float32 = 60

func (s *Shell) mediaBarShown() bool {
	return s.Model.Page != state.LauncherSettings && s.Model.Overlay == state.NoOverlay && (s.Model.Bar == state.MediaBarVisible || s.Model.Bar == state.MediaBarLeaving)
}

// Pointer and focus are observations, not playback commands. Hidden controls
// never remain hit-testable, unlike opacity-only background strips.
func (s *Shell) updateMediaBar(c *ui.Context, root ui.Element) {
	if s.Model.Page == state.LauncherSettings {
		if s.Model.Overlay == state.NoOverlay && c.Shortcut(0, ui.KeyEscape) {
			s.Dispatch(state.Event{Kind: state.Dismiss})
			if s.Model.Bar != state.MediaBarVisible {
				s.navigationFocus.Focus()
			}
		}
		return
	}
	x, y, inside := root.PointerPosition()
	bounds := root.Bounds()
	near := inside && bounds.H > 0 && y >= bounds.H-consoleHeight
	if near && s.locateShown {
		// The first-run link hangs into this strip. Do not open the lane under
		// a control the user is already reaching for.
		link := locateActionBounds(bounds.W, bounds.H)
		near = x < link.X || x >= link.X+link.W || y < link.Y || y >= link.Y+link.H
	}
	focused := s.mediaFocus.FocusWithin(c)
	occupied := near || focused
	now := c.Now()
	bar := s.Model.Bar
	needDispatch := s.Model.Overlay == state.NoOverlay && (occupied != (bar == state.MediaBarVisible) ||
		(bar == state.MediaBarDismissed && !occupied) ||
		(bar == state.MediaBarLeaving && !now.Before(s.Model.BarDeadline)))
	if needDispatch {
		s.Dispatch(state.Event{Kind: state.MediaBarActivity, Enabled: near, Focused: focused, Now: now})
	}
	if s.Model.Overlay == state.NoOverlay {
		if c.Shortcut(0, ui.KeyF6) {
			s.Dispatch(state.Event{Kind: state.RevealMediaBar})
			s.mediaFocus.Focus()
		} else if s.mediaBarShown() && c.Shortcut(0, ui.KeyEscape) {
			s.dismissMediaBar()
		}
	}
	if s.Model.Bar == state.MediaBarLeaving {
		c.After(s.Model.BarDeadline.Sub(c.Now()))
	}
}

func (s *Shell) dismissMediaBar() {
	s.Dispatch(state.Event{Kind: state.HideMediaBar})
	s.mediaFocus.CancelFocus()
	s.navigationFocus.Focus()
}

func (s *Shell) mediaBar(c *ui.Context) {
	if s.Model.Overlay != state.NoOverlay {
		return
	}
	if !s.mediaBarShown() {
		return
	}
	// A feather-light edge shade keeps the wallpaper unblurred while cradling
	// the centered controls inside a compact floating Liquid Glass capsule.
	bar := ui.Box(c.Key("media-bar")).Absolute().Left(0).Right(0).Bottom(0).Height(consoleHeight).
		Role(ui.RoleToolbar).Label("背景播放控制").
		Focusable().TabStop(false).Bind(&s.mediaFocus)
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		bar.Background(c.Theme().Surface)
	} else {
		bar.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.Transparent, At: 0},
			{Color: ui.RGBA(0, 0, 0, .34), At: .60},
			{Color: ui.RGBA(0, 0, 0, .52), At: 1},
		}})
	}
	if s.motion() {
		entered := ui.Local(bar, "entered", func() bool { return false })
		if !*entered {
			bar.AnimatePose(ui.Pose{Y: 8, Fade: 1}, ui.Animation{Duration: 180 * time.Millisecond})
			*entered = true
			c.Invalidate()
		} else {
			bar.AnimatePose(ui.Pose{}, ui.Animation{Duration: 180 * time.Millisecond})
		}
	}
	bar.Children(func() {
		ui.Row(c.Key("media-icons")).Absolute().Left(0).Right(0).Bottom(8).Height(40).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("media-capsule")).Height(40).Padding(4, 6).Gap(4).Radius(20).AlignItems(ui.Center).
				Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .30), Accent: s.toneText(), OpaqueFill: ui.Hex("#161922")}).
				Shadow(0, 12, 30, -2, ui.RGBA(0, 0, 0, .36)).Children(func() {
				s.mediaControl(c)
				iconButton(c, "background-settings", "背景设置", "\uE713", 32, func() { s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings, FromMedia: true}) }).Radius(16).TextColor(paper)
				iconButton(c, "hide-media-bar", "收起控制台", "\uE8BB", 32, s.dismissMediaBar).Radius(16).TextColor(paper)
			})
		})
	})
}

func (s *Shell) mediaControl(c *ui.Context) {
	label, icon := "暂停动态背景", "\uE769"
	if !s.Model.AnimateBackground() {
		label, icon = "播放动态背景", "\uE768"
	}
	status := "暂停视频并显示静态背景"
	if !s.Model.AnimateBackground() {
		status = "播放动态背景 · 静音循环"
	}
	if s.Model.Media == state.MediaLoading {
		status = "正在加载视频，暂显静态背景"
	}
	if s.Model.Media == state.MediaUnavailable {
		status = "视频不可用，显示静态背景"
	}
	if s.Model.ReducedMotion || s.Model.SystemReducedMotion {
		status = "减少动态效果已开启，可在设置中调整"
	}
	b := ui.ButtonBase(c.Key("motion")).Label(label).Tooltip(status).Size(32, 32).Radius(16).Justify(ui.Center).AlignItems(ui.Center).TextColor(paper).
		Disabled(s.Model.Media == state.MediaUnavailable || s.Model.Media == state.MediaLoading || s.Model.ReducedMotion || s.Model.SystemReducedMotion)
	fill := ui.Transparent
	if b.Hovered() {
		fill = ui.RGBA(255, 255, 255, .14)
	}
	if b.Pressed() {
		fill = ui.RGBA(255, 255, 255, .24)
	}
	s.controlFill(b, fill)
	b.Children(func() { glyph(c, icon, 15) }).OnClick(func() { s.Dispatch(state.Event{Kind: state.ToggleMotion}) })
}
