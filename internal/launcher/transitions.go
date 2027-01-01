// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	pageEnterDuration     = 240 * time.Millisecond
	pageExitDuration      = 105 * time.Millisecond
	backdropEnterDuration = 220 * time.Millisecond
	backdropExitDuration  = 160 * time.Millisecond
	overlayEnterDuration  = 220 * time.Millisecond
	overlayExitDuration   = 150 * time.Millisecond
	sectionEnterDuration  = 190 * time.Millisecond
	sectionExitDuration   = 120 * time.Millisecond
	popupEnterDuration    = 170 * time.Millisecond
	popupExitDuration     = 120 * time.Millisecond
)

var (
	// pageEaseOut gives page and sheet entrances a swift initial response with
	// a calm, zero-overshoot deceleration into rest.
	pageEaseOut = ui.CubicBezier(0.22, 1, 0.36, 1)

	subpageBackdropTint = style.RGBA(8, 11, 20, .80)
)

type settingsTabBarMatch struct{}

var (
	pageTransition = &ui.Transition{
		Pose:         true,
		Opacity:      true,
		Animation:    ui.Animation{Duration: pageEnterDuration, Ease: pageEaseOut},
		ExitDuration: pageExitDuration,
		ExitEase:     ui.EaseOut,
	}
	subpageTransition = &ui.Transition{
		Pose: true, Opacity: true, Animation: ui.Animation{Duration: sectionEnterDuration, Ease: pageEaseOut},
	}
	opaqueSubpageTransition = &ui.Transition{
		Pose: true, Animation: ui.Animation{Duration: sectionEnterDuration, Ease: pageEaseOut},
	}
	sectionTransition = &ui.Transition{
		Pose:         true,
		Opacity:      true,
		Animation:    ui.Animation{Duration: sectionEnterDuration, Ease: pageEaseOut},
		ExitDuration: sectionExitDuration,
		ExitEase:     ui.EaseOut,
	}
	popupTransition = &ui.Transition{
		Pose:         true,
		Opacity:      true,
		Animation:    ui.Animation{Duration: popupEnterDuration, Ease: pageEaseOut},
		ExitDuration: popupExitDuration,
		ExitEase:     ui.EaseOut,
	}
	overlayPanelTransition = &ui.Transition{
		Pose: true, Opacity: true,
		Animation:    ui.Animation{Duration: overlayEnterDuration, Ease: ui.CubicBezier(.18, .87, .28, 1)},
		ExitDuration: overlayExitDuration,
		ExitEase:     ui.CubicBezier(.45, 0, .85, .5),
	}
	overlayFade  = newFadeTransition(overlayEnterDuration, overlayExitDuration)
	backdropFade = newFadeTransition(backdropEnterDuration, backdropExitDuration)
	locateFade   = newFadeTransition(pageEnterDuration, pageExitDuration)
	linkStepFade = newFadeTransition(180*time.Millisecond, 110*time.Millisecond)
	galleryFade  = newFadeTransition(180*time.Millisecond, 140*time.Millisecond)
)

func pageKey(p state.Page) string {
	switch p {
	case state.Home:
		return "page-home"
	case state.WishAnalysis:
		return "page-wish"
	case state.CheckIn:
		return "page-checkin"
	case state.GameData:
		return "page-gamedata"
	case state.Gallery:
		return "page-gallery"
	case state.LauncherSettings:
		return "page-settings"
	default:
		return "page-unknown"
	}
}

// 方向由导航项的顺序决定，设置页单独使用纵深过渡。
func pageTransitionDir(prev, next state.Page) int8 {
	if prev == next || prev == state.LauncherSettings || next == state.LauncherSettings {
		return 0
	}
	if next > prev {
		return 1
	}
	return -1
}

// settingsSectionDir returns +1 when moving downward in the settings tab list
// and -1 when moving upward.
func settingsSectionDir(prev, next state.LauncherSettingsSection) int8 {
	if next > prev {
		return 1
	}
	if next < prev {
		return -1
	}
	return 0
}

func (s *Shell) pageEnterAttr(dir int8) style.Attr {
	if s.stationTheme() && dir != 0 {
		return style.Of(style.Y(float32(dir)*railPageTravel), style.Opacity(0))
	}
	if dir == 0 {
		return style.Of(style.Y(pageDepthDistance), style.Opacity(0))
	}
	return style.Of(style.X(float32(dir)*pageSlideDistance), style.Opacity(0))
}

func (s *Shell) pageExitAttr(dir int8) style.Attr {
	if s.stationTheme() && dir != 0 {
		return style.Of(style.Y(-float32(dir)*railPageRetreat), style.Opacity(0))
	}
	if dir == 0 {
		return style.Of(style.Y(pageDepthDistance*0.5), style.Opacity(0))
	}
	return style.Of(style.X(float32(-dir)*pageExitDistance), style.Opacity(0))
}

func (s *Shell) pageTransitionAttrs(dir int8) []style.Attr {
	if !s.motion() {
		return nil
	}
	return []style.Attr{
		style.Enter(s.pageEnterAttr(dir)),
		style.Exit(s.pageExitAttr(dir)),
		ui.Animate(pageTransition),
	}
}

// 进入下一级从右侧接入，返回时从左侧接回。旧内容直接卸载，避免旧档案和输入内容残留。
func (s *Shell) subpageArrival(content ui.Element, forward bool) {
	if !s.motion() {
		return
	}
	dx := submenuTravel
	if !forward {
		dx = -dx
	}
	// 入场姿态只在挂载时确定，偏好变化不应重播转场。
	prefs := ui.Untrack(ui.Current().Preferences)
	fade := !prefs.HighContrast && !prefs.ReduceTransparency
	transition := opaqueSubpageTransition
	pose := style.X(dx)
	if fade {
		transition = subpageTransition
		pose = style.Of(pose, style.Opacity(.38))
	}
	content.Style(style.Enter(pose), ui.Animate(transition))
}

func (s *Shell) sectionTransitionAttrs(dir int8) []style.Attr {
	if !s.motion() {
		return nil
	}
	if dir == 0 {
		dir = 1
	}
	return []style.Attr{
		style.Enter(style.Y(float32(dir)*settingsSectionEnterY), style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(sectionTransition),
	}
}

func newFadeTransition(enter, exit time.Duration) *ui.Transition {
	return &ui.Transition{Opacity: true, Animation: ui.Animation{Duration: enter, Ease: pageEaseOut}, ExitDuration: exit, ExitEase: ui.EaseOut}
}

func (s *Shell) fadeTransitionAttrs(transition *ui.Transition) []style.Attr {
	if !s.motion() {
		return nil
	}
	return []style.Attr{
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(transition),
	}
}

func (s *Shell) popupTransitionAttrs() []style.Attr {
	if !s.motion() {
		return nil
	}
	return []style.Attr{
		style.Enter(style.Y(popupEnterDistance), style.Opacity(0)),
		style.Exit(style.Y(popupExitDistance), style.Opacity(0)),
		ui.Animate(popupTransition),
	}
}

func (s *Shell) overlayBackdropMotionAttrs(opaque bool) []style.Attr {
	if !s.motion() || opaque {
		return nil
	}
	return s.fadeTransitionAttrs(overlayFade)
}

// 居中对话框从下方轻抬，退场沿原路收回。侧边抽屉保持自己的方向。
func (s *Shell) dialogMotionAttrs() []style.Attr {
	return s.overlayPanelMotionAttrs(
		style.Of(style.Y(dialogLift), style.Scale(dialogScale)),
		style.Of(style.Y(dialogSettle), style.Scale(dialogExitScale)),
	)
}

func (s *Shell) overlayPanelMotionAttrs(enterPose, exitPose style.Attr) []style.Attr {
	if !s.motion() {
		return nil
	}
	prefs := ui.Untrack(ui.Current().Preferences)
	if prefs.HighContrast || prefs.ReduceTransparency {
		return nil
	}
	return []style.Attr{
		style.Enter(enterPose, style.Opacity(0)),
		style.Exit(exitPose, style.Opacity(0)),
		ui.Animate(overlayPanelTransition),
	}
}

// 子页面共用背景，切换页面时避免重复叠加。
func (s *Shell) subpageBackdropMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	ui.Show(func() bool {
		return sig.page.Get() != state.Home
	}, func() {
		wrap := canvas("subpage-backdrop").PassThrough(true).Style(
			style.Dynamic(func() style.Attr {
				_ = sig.stage.Get()
				prefs := c.Preferences()
				if prefs.HighContrast || prefs.ReduceTransparency || !s.motion() {
					return style.Attr{}
				}
				return style.Of(s.fadeTransitionAttrs(backdropFade)...)
			}),
		)
		wrap.Children(func() {
			ui.Dynamic(func() {
				_ = sig.stage.Get()
				_ = sig.tone.Get()
				_ = c.Preferences()
				if s.stationTheme() && !c.Preferences().HighContrast && !c.Preferences().ReduceTransparency {
					canvas("feature-surface").PassThrough(true).Style(style.Left(railWidth), stationSurface(s.tone()))
					return
				}
				surface := s.pageSurface("feature-surface", subpageBackdropTint)
				surface.PassThrough(true).Children(func() {
					s.pageAura()
				})
			})
		})
	})
}
