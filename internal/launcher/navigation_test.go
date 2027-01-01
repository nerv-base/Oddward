// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func TestNavigationPreservesOperationAndRejectsHiddenActions(t *testing.T) {
	m := settled(state.Downloading)
	m.Progress = .31
	next, fx := state.Reduce(m, state.Event{Kind: state.Navigate, Page: state.WishAnalysis})
	if next.Page != state.WishAnalysis || next.Flow != m.Flow || next.Token != m.Token || next.Progress != m.Progress || len(fx) != 0 {
		t.Fatalf("navigation must change only page, preserving the operation: %+v %+v", next, fx)
	}
	unchanged, fx := state.Reduce(next, state.Event{Kind: state.Primary})
	if unchanged != next || len(fx) != 0 {
		t.Fatal("hidden primary action must be rejected")
	}
	next, _ = state.Reduce(next, state.Event{Kind: state.Progressed, Token: m.Token, Progress: .52})
	if next.Progress != .52 {
		t.Fatal("operation must continue away from home")
	}
	next, _ = state.Reduce(next, state.Event{Kind: state.Navigate, Page: state.CheckIn})
	next, _ = state.Reduce(next, state.Event{Kind: state.Navigate, Page: state.Home})
	if next.Page != state.Home || next.Progress != .52 || next.Token != m.Token {
		t.Fatal("returning must not reset task")
	}
}

func TestNavigationGuardsAndScenarioReturn(t *testing.T) {
	for _, overlay := range []state.Overlay{state.LaunchNotice, state.Scenarios, state.ConfirmQuit} {
		m := settled(state.Ready)
		m.Overlay = overlay
		next, fx := state.Reduce(m, state.Event{Kind: state.Navigate, Page: state.CheckIn})
		if next != m || len(fx) != 0 {
			t.Fatalf("modal %v must block page changes", overlay)
		}
	}
	m := settled(state.Ready)
	next, _ := state.Reduce(m, state.Event{Kind: state.Navigate, Page: state.Page(255)})
	if next != m {
		t.Fatal("unknown page must not be accepted")
	}
	m.Page, m.Overlay = state.CheckIn, state.Scenarios
	next, _ = state.Reduce(m, state.Event{Kind: state.SelectScenario, Flow: state.Paused})
	if next.Page != state.Home || next.Flow != state.Paused {
		t.Fatal("scenario preview must reveal its game state on home")
	}
}

func TestNativeFeatureNavigationKeepsPagesHonest(t *testing.T) {
	for _, size := range [][2]int{{1024, 631}, {1280, 720}, {1600, 900}} {
		s := NewShell(settled(state.Ready))
		t.Cleanup(s.Dispose)
		tt := ui.NewTester(s.View, float32(size[0]), float32(size[1]))
		for _, item := range []struct {
			label string
			page  state.Page
		}{{"抽卡分析", state.WishAnalysis}, {"每日签到", state.CheckIn}} {
			if clickFailed(tt, item.label) || s.Model.Page != item.page {
				t.Fatalf("missing functional navigation %s", item.label)
			}
			if item.page == state.CheckIn {
				loadCheckInPage(t, s, linkedCheckInPayload("preview-account"))
				tt.Frame()
				if !tt.HasText("游戏签到") || !tt.HasText("社区签到") {
					t.Fatal("check-in page must show both tasks")
				}
			}
			for _, node := range tt.AccessAll() {
				if node.Role == ui.RoleText {
					for _, r := range node.Name {
						if r >= '\uE000' && r <= '\uF8FF' {
							t.Fatal("decorative icons must not be announced as private-use text")
						}
					}
				}
			}
			if tt.HasText("MOCK · 仅内存演示") {
				t.Fatal("no page may present local demo data as a mock")
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "启动游戏"); ok {
				t.Fatal("hidden game CTA must not remain accessible")
			}
			if err := tt.Click("启动器设置"); err != nil {
				t.Fatalf("settings must remain available off home (%s at %v, bar=%v): %v", item.label, size, s.Model.Bar, err)
			}
			tt.Key(0, ui.KeyEscape)
			if s.Model.Page != item.page {
				t.Fatal("closing settings must restore current page")
			}
		}
		if clickFailed(tt, "游戏主页") || clickFailed(tt, "启动游戏") {
			t.Fatal("home action must return")
		}
	}
}

func TestNativeNavigationKeepsDemoClockRunning(t *testing.T) {
	s := NewShell(settled(state.Downloading))
	t.Cleanup(s.Dispose)
	tt := ui.NewTester(s.View, 1280, 720)
	if clickFailed(tt, "抽卡分析") {
		t.Fatal("missing analysis page")
	}
	tt.Advance(time.Second)
	if s.Model.Page != state.WishAnalysis || s.Model.Progress <= 0 {
		t.Fatal("navigation stopped operation")
	}
	if clickFailed(tt, "游戏主页") || !tt.HasText("暂停下载") {
		t.Fatal("return must show active operation")
	}
}

func TestNativeSpineCellsKeepAccessibleTargets(t *testing.T) {
	for _, size := range [][2]int{{1024, 631}, {1280, 720}, {1600, 900}} {
		s := NewShell(settled(state.Ready))
		t.Cleanup(s.Dispose)
		tt := ui.NewTester(s.View, float32(size[0]), float32(size[1]))

		for _, label := range []string{"游戏主页", "抽卡分析", "每日签到", "游戏数据", "相册"} {
			a, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok || a.Bounds.H != railTileHeight || a.Bounds.W < 58 || !a.Focusable {
				t.Fatalf("top sky nav island must retain accessible icon+label targets: %s %+v", label, a)
			}
			// MyGo 会省略与名称相同的描述，悬停提示仍应显示完整名称。
			if a.Description == label {
				t.Fatalf("nav tab %s repeats its name for screen readers", label)
			}
			if err := tt.Hover(label); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if _, ok := tt.AccessByRole(ui.RoleTooltip, label); !ok {
				t.Fatalf("nav tab %s lost its tooltip", label)
			}
		}
		settings, ok := tt.AccessByRole(ui.RoleButton, "启动器设置")
		if !ok || settings.Bounds.X+settings.Bounds.W > railWidth || settings.Bounds.H != railTileHeight || settings.Bounds.Y < float32(size[1])-80 {
			t.Fatalf("settings orb must sit inside the top-right system capsule: %+v", settings)
		}
		for _, tc := range []struct {
			label string
			page  state.Page
		}{{"抽卡分析", state.WishAnalysis}, {"每日签到", state.CheckIn}, {"游戏主页", state.Home}} {
			if clickFailed(tt, tc.label) {
				t.Fatalf("navigation %s inaccessible", tc.label)
			}
			a, _ := tt.AccessByRole(ui.RoleButton, tc.label)
			if s.Model.Page != tc.page || a.Current != ui.CurrentPage || !a.Focused {
				t.Fatalf("selected navigation lost current/focus semantics: %+v", a)
			}
		}
	}
}

func TestNativeSpineIsFullHeightAndMarksSelectionWithQuietFill(t *testing.T) {
	s := NewShell(settled(state.Ready))
	t.Cleanup(s.Dispose)
	tt := ui.NewTester(func() {
		c := ui.Current()
		sig := s.ensureSignals()
		c.SetTheme(s.theme)
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Hex("#404040"))).Children(func() {
			ui.Dynamic(func() {
				_ = sig.chrome.Get()
				s.navigation()
			})
		})
	}, 1024, 631)
	initial := tt.Image()
	for _, y := range []int{2, 120, 620} {
		if px := initial.RGBAAt(2, y); px.R != bezel.R || px.G != bezel.G || px.B != bezel.B {
			t.Fatalf("导航栏未覆盖 y=%d: %v", y, px)
		}
	}
	for _, tc := range []struct {
		label string
		page  state.Page
	}{{"游戏主页", state.Home}, {"抽卡分析", state.WishAnalysis}, {"每日签到", state.CheckIn}} {
		s.Model.Page = tc.page
		s.markDirty(dirtyChrome)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, _ := tt.Find(tc.label)
		other, _ := tt.Find("抽卡分析")
		if tc.page == state.WishAnalysis {
			other, _ = tt.Find("游戏主页")
		}
		frame := tt.Image()
		selected := frame.RGBAAt(int(r.X+6), int(r.Y+r.H/2))
		idle := frame.RGBAAt(int(other.X+6), int(other.Y+other.H/2))
		if selected.R <= idle.R || selected.G <= idle.G || selected.B <= idle.B {
			t.Fatalf("selected navigation %s needs the luminous inner lens: selected %+v idle %+v", tc.label, selected, idle)
		}
	}
}

func TestNativeColdWhiteSwitchRetainsHitAreaAndSemantics(t *testing.T) {
	s := NewShell(settled(state.Ready))
	t.Cleanup(s.Dispose)
	tt := ui.NewTester(s.View, 1280, 720)
	if clickFailed(tt, "启动器设置") || clickFailed(tt, "外观") {
		t.Fatal("settings unavailable")
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "减少动态效果")
	if !ok || sw.Bounds.W < 44 || sw.Bounds.H < 28 {
		t.Fatalf("custom switch needs a generous native hit area: %+v", sw)
	}
	if clickFailed(tt, "减少动态效果") || !s.Model.ReducedMotion {
		t.Fatal("custom face lost caption activation")
	}
	tt.Key(0, ui.KeySpace)
	if s.Model.ReducedMotion {
		t.Fatal("custom face lost keyboard activation")
	}
}
