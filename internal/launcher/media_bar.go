// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const consoleHeight float32 = 60

var mediaBarTransition = &ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: pageEaseOut}, ExitDuration: 140 * time.Millisecond, ExitEase: ui.EaseOut}

func (s *Shell) mediaBarShown() bool {
	return s.Model.Page != state.LauncherSettings && s.Model.Page != state.Gallery && s.Model.Overlay == state.NoOverlay && (s.Model.Bar == state.MediaBarVisible || s.Model.Bar == state.MediaBarLeaving)
}

// Pointer and focus are observations, not playback commands. Hidden controls
// never remain hit-testable, unlike opacity-only background strips.
func (s *Shell) evaluateMediaBar(c *ui.Context) {
	if c == nil || s.Model.Page == state.LauncherSettings || s.Model.Page == state.Gallery {
		return
	}
	sig := s.ensureSignals()
	sz := ui.Untrack(c.Size().Get)
	bounds := ui.Rect{W: sz.Width, H: sz.Height}
	if sig.rootBounds.W > 0 && sig.rootBounds.H > 0 {
		bounds = sig.rootBounds
	}
	x, y, inside := sig.rootPtrX, sig.rootPtrY, sig.rootPtrInside
	near := inside && bounds.H > 0 && y >= bounds.H-consoleHeight
	if near && s.locateShown {
		// The first-run link hangs into this strip. Do not open the lane under
		// a control the user is already reaching for.
		link := s.locateActionBounds(bounds.W, bounds.H)
		near = x < link.X || x >= link.X+link.W || y < link.Y || y >= link.Y+link.H
	}
	focused := s.mediaFocus.FocusWithin()
	occupied := near || focused
	now := c.Now()
	bar := s.Model.Bar
	needDispatch := s.Model.Overlay == state.NoOverlay && (occupied != (bar == state.MediaBarVisible) ||
		(bar == state.MediaBarDismissed && !occupied) ||
		(bar == state.MediaBarLeaving && !now.Before(s.Model.BarDeadline)))
	if needDispatch {
		s.Dispatch(state.Event{Kind: state.MediaBarActivity, Enabled: near, Focused: focused, Now: now})
	}
}

func (s *Shell) dismissMediaBar() {
	s.Dispatch(state.Event{Kind: state.HideMediaBar})
	s.navigationFocus.Focus()
}

func (s *Shell) mediaBarMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	ui.Show(sig.mediaBarShown, func() {
		s.mediaBar(c)
	})
}

func (s *Shell) mediaBar(c *ui.Context) {
	sig := s.ensureSignals()
	// 边缘压暗以便在明亮背景上识别播放控件。
	attrs := []style.Attr{
		style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(consoleHeight),
		style.Dynamic(func() style.Attr {
			prefs := c.Preferences()
			if prefs.ReduceTransparency || prefs.HighContrast {
				return style.Background(style.Palette.Surface)
			}
			return ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: style.Transparent, At: 0},
				{Color: style.RGBA(0, 0, 0, .34), At: .60},
				{Color: style.RGBA(0, 0, 0, .52), At: 1},
			}})
		}),
	}
	if s.motion() {
		attrs = append(attrs,
			style.Enter(style.Y(8), style.Opacity(0)),
			style.Exit(style.Y(8), style.Opacity(0)),
			ui.Animate(mediaBarTransition),
		)
	}
	bar := ui.Box().Key("media-bar").Style(attrs...).
		Role(ui.RoleToolbar).Label(Localize("背景播放控制")).
		Focusable().TabStop(false).Ref(&s.mediaFocus)
	ui.OnCleanup(func() {
		if s.mediaFocus == bar {
			s.mediaFocus = ui.Element{}
		}
	})
	if sig.pendingMediaFocus {
		sig.pendingMediaFocus = false
		bar.Focus()
	}
	ui.Watch(bar.FocusWithin, func(_, _ bool) {
		s.evaluateMediaBar(c)
	})
	bar.Children(func() {
		ui.Row().Key("media-icons").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(8), style.Height(40), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			ui.Row().Key("media-capsule").Style(style.Height(40), style.Padding(4, 6), style.Gap(4), style.Radius(20), style.Align(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .36)})).Style(style.Background(albumBase)).
				Children(func() {
					ui.Dynamic(func() {
						_ = sig.mediaBar.Get()
						_ = sig.chrome.Get()
						s.mediaControl()
					})
					s.iconButton("background-settings", Localize("背景设置"), "\uE713", 32, func() { s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings, FromMedia: true}) }).Style(style.Radius(16), style.TextColor(paper))
					s.iconButton("hide-media-bar", Localize("收起控制台"), "\uE8BB", 32, s.dismissMediaBar).Style(style.Radius(16), style.TextColor(paper))
				})
		})
	})
}

func (s *Shell) mediaControl() {
	label, icon := Localize("暂停动态背景"), "\uE769"
	if !s.Model.AnimateBackground() {
		label, icon = Localize("播放动态背景"), "\uE768"
	}
	status := Localize("暂停视频并显示静态背景")
	if !s.Model.AnimateBackground() {
		status = Localize("播放动态背景 · 静音循环")
	}
	if s.Model.Media == state.MediaLoading && s.deferredVideo == noVideo {
		status = Localize("正在加载视频，暂显静态背景")
	}
	if s.Model.Media == state.MediaUnavailable {
		status = Localize("视频不可用，显示静态背景")
	}
	if s.Model.ReducedMotion || s.Model.SystemReducedMotion {
		status = Localize("减少动态效果已开启，可在设置中调整")
	}
	attrs := []style.Attr{
		style.Width(32), style.Height(32), style.Radius(16),
		style.Justify(style.Center), style.Align(style.Center),
		style.Background(style.Transparent), style.TextColor(paper),
		style.Hover(style.Background(style.RGBA(255, 255, 255, .14))),
		style.Pressed(style.Background(style.RGBA(255, 255, 255, .24))),
	}
	if tr := s.colorTransition(); tr != (style.Attr{}) {
		attrs = append(attrs, tr)
	}
	b := ui.ButtonBase().Key("motion").Label(label).Tooltip(status).Style(attrs...).
		Disabled(s.Model.Media == state.MediaUnavailable || s.Model.Media == state.MediaLoading && s.deferredVideo == noVideo || s.Model.ReducedMotion || s.Model.SystemReducedMotion)
	b.Children(func() { glyph(icon, 15) }).OnClick(func() { s.Dispatch(state.Event{Kind: state.ToggleMotion}) })
}
