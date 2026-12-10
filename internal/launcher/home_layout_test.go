// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func TestNativeLaunchBlockAcrossAllFlows(t *testing.T) {
	for _, size := range [][2]int{{1024, 631}, {1280, 720}, {1600, 900}} {
		for flow := state.Checking; flow <= state.Failed; flow++ {
			s := NewShell(settled(flow))
			tt := ui.NewTester(s.View, float32(size[0]), float32(size[1]))
			cta, ok := tt.AccessByRole(ui.RoleButton, state.Present(s.Model).Primary)
			if !ok || cta.Bounds.W != actionWidth || cta.Bounds.H != actionHeight {
				t.Fatalf("launch block must keep one native footprint: size=%v flow=%v bounds=%+v", size, flow, cta.Bounds)
			}
			if cta.Bounds.X+cta.Bounds.W > float32(size[0])-dockRight || cta.Bounds.Y+cta.Bounds.H > float32(size[1])-homeBottom {
				t.Fatalf("launch block leaves the safe area: %+v", cta.Bounds)
			}
			s.Dispose()
		}
	}
}

func TestNativeUnlocatedHomeHasSeparateDownloadAndLocateActions(t *testing.T) {
	m := state.InitialNormal()
	m.Managed.Phase = state.ManagedUnlocated
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	const locateLabel = "定位游戏"
	const promptLabel = "已下载游戏？点击"
	if tt.HasText("尚未定位") || tt.HasText("尚未定位游戏") {
		t.Error("the download and locate actions already describe what a first-time user can do")
	}
	download, downloadOK := tt.AccessByRole(ui.RoleButton, "下载游戏")
	locate, locateOK := tt.AccessByRole(ui.RoleButton, locateLabel)
	prompt, promptOK := tt.Find(promptLabel)
	if !downloadOK || !locateOK || !promptOK || locate.Bounds.Y < download.Bounds.Y+download.Bounds.H ||
		locate.Bounds.X < prompt.X+prompt.W || locate.Bounds.X+locate.Bounds.W > download.Bounds.X+download.Bounds.W {
		t.Fatalf("locate link must follow the prompt, below download: download=%+v prompt=%+v locate=%+v", download, prompt, locate)
	}
	tt.ClickAt(ui.Point{X: prompt.X + prompt.W/2, Y: prompt.Y + prompt.H/2})
	if s.Model.Overlay != state.NoOverlay {
		t.Fatal("clicking the prompt opened a panel")
	}
	if err := tt.Click("下载游戏"); err != nil || s.Model.Page != state.Home {
		t.Fatalf("download action must stay on home: %v, overlay=%v, page=%v", err, s.Model.Overlay, s.Model.Page)
	}
	panel, found := tt.AccessByRole(ui.RoleDialog, "选择安装路径")
	if !found || math.Abs(float64(panel.Bounds.X+panel.Bounds.W/2-512)) > 1 ||
		math.Abs(float64(panel.Bounds.Y+panel.Bounds.H/2-315.5)) > 1 || panel.Bounds.W > 560 || panel.Bounds.H > 400 {
		t.Fatalf("install path should open a compact, centered modal: %+v", panel.Bounds)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择目录"); !ok {
		t.Fatal("install dialog does not offer directory selection")
	}
	if !tt.HasText("尚未选择目录") {
		t.Fatal("install dialog needs an honest empty path state")
	}
	if err := tt.Click("关闭安装路径"); err != nil || s.Model.Overlay != state.NoOverlay {
		t.Fatalf("close install dialog: %v, overlay=%v", err, s.Model.Overlay)
	}
	if err := tt.Click(locateLabel); err != nil || s.Model.Overlay != state.LocateGame {
		t.Fatalf("locate action: %v, overlay=%v", err, s.Model.Overlay)
	}
}

// The media lane reveals over the bottom strip, which is exactly where the
// first-run locate link hangs. Reaching for the link must not open the lane
// under it, and once the lane is up the link must still own its pixels.
func TestUnlocatedLocateActionOutranksMediaLane(t *testing.T) {
	m := state.InitialNormal()
	m.Managed.Phase = state.ManagedUnlocated
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	locate, ok := tt.AccessByRole(ui.RoleButton, "定位游戏")
	if !ok {
		t.Fatal("unlocated home lost its locate action")
	}
	x := locate.Bounds.X + locate.Bounds.W/2
	y := locate.Bounds.Y + locate.Bounds.H - 2
	if y < 631-consoleHeight {
		t.Fatalf("locate action no longer reaches into the media lane: %+v", locate.Bounds)
	}
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if s.mediaBarShown() {
		t.Fatalf("pointer on the locate action revealed the media lane: bar=%v", s.Model.Bar)
	}
	tt.MoveTo(ui.Point{X: 600, Y: 629})
	tt.Frame()
	if !s.mediaBarShown() {
		t.Fatal("pointer in the bottom strip did not reveal the media lane")
	}
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if !s.mediaBarShown() {
		t.Fatalf("the lane must keep its leave grace under the approaching pointer: bar=%v", s.Model.Bar)
	}
	tt.ClickAt(ui.Point{X: x, Y: y})
	if s.Model.Overlay != state.LocateGame {
		t.Fatalf("the media lane swallowed the lower half of the locate action: overlay=%v", s.Model.Overlay)
	}
}

// F6 is the keyboard path to the lane. A pointer resting on the locate link
// suppresses the automatic reveal, so the explicit one must still hold.
func TestUnlocatedLocateActionDoesNotBlockF6Reveal(t *testing.T) {
	m := state.InitialNormal()
	m.Managed.Phase = state.ManagedUnlocated
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	locate, ok := tt.AccessByRole(ui.RoleButton, "定位游戏")
	if !ok {
		t.Fatal("unlocated home lost its locate action")
	}
	tt.MoveTo(ui.Point{X: locate.Bounds.X + locate.Bounds.W/2, Y: locate.Bounds.Y + locate.Bounds.H - 2})
	tt.Frame()
	tt.Key(0, ui.KeyF6)
	// Outlast the pointer-leave grace: focus, not the pointer, must hold it.
	tt.Advance(700 * time.Millisecond)
	if s.Model.Bar != state.MediaBarVisible {
		t.Fatalf("F6 reveal collapsed under the locate pointer: bar=%v", s.Model.Bar)
	}
}

func TestNativeLocatedHomeOmitsFirstRunCopy(t *testing.T) {
	s := NewShell(normalFixture(state.ManagedReady))
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	if _, ok := tt.AccessByRole(ui.RoleButton, "定位游戏"); ok || tt.HasText("已下载游戏？点击") {
		t.Error("located home still offers the first-run locate action")
	}
	if tt.HasText("普通模式 · 官方公告") || tt.HasText("已定位游戏") || tt.HasText("已定位 · "+filepath.Base(s.Model.Managed.Root)) {
		t.Error("normal home still shows redundant mode or directory status")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "游戏目录"); ok {
		t.Error("normal home duplicates the game directory action from game settings")
	}
}

func TestNativeNewsCoverAndReadingAreaAreOneConnectedModule(t *testing.T) {
	s := NewShell(settled(state.Ready))
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	module, ok := tt.Find("官方公告")
	cover, coverOK := tt.Find("查看官方公告")
	tabs, tabsOK := tt.Find("公告分类")
	if !ok || !coverOK || !tabsOK {
		t.Fatal("connected news must contain a cover and a category strip")
	}
	if module.W < 420 || module.W > newsWidth || module.H != newsHeight {
		t.Fatalf("news module does not match the dispatch composition: %+v", module)
	}
	if math.Abs(float64(cover.X+cover.W-tabs.X)) > 1 || cover.Y != tabs.Y || cover.X != module.X || cover.H != module.H {
		t.Fatalf("cover and announcements must touch without a gap: module=%+v cover=%+v tabs=%+v", module, cover, tabs)
	}
	cta, _ := tt.Find("启动游戏")
	if math.Abs(float64(module.Y+module.H-cta.Y-cta.H)) > 1 {
		t.Fatalf("news and action bottom baselines drift: %+v %+v", module, cta)
	}
}

func TestNativeWindowButtonsBlendWithBackdropAtRest(t *testing.T) {
	s := NewShell(settled(state.Ready))
	defer s.Dispose()
	poster := image.NewRGBA(image.Rect(0, 0, 32, 18))
	for y := range 18 {
		for x := range 32 {
			poster.SetRGBA(x, y, color.RGBA{150, 160, 170, 255})
		}
	}
	s.Poster = ui.NewBitmap(poster)
	tt := ui.NewTester(s.View, 1280, 720)
	settingsBtn, _ := tt.AccessByRole(ui.RoleButton, "启动器设置")
	artX := max(int(settingsBtn.Bounds.X)-18, 0)
	for _, label := range []string{"最小化", "最大化或还原", "关闭窗口"} {
		b, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || b.Bounds.W < 32 || b.Bounds.H < 32 {
			t.Fatalf("caption button lost native hit area: %s %+v", label, b)
		}
		// Unified Liquid Glass capsule keeps every glyph legible over bright art.
		y := int(b.Bounds.Y + b.Bounds.H/2)
		plate := tt.Image().RGBAAt(int(b.Bounds.X+5), y)
		art := tt.Image().RGBAAt(artX, y)
		if int(plate.R)+int(plate.G)+int(plate.B) >= int(art.R)+int(art.G)+int(art.B) {
			t.Fatalf("caption %s needs a darker glass plate over bright art: plate=%v art=%v", label, plate, art)
		}
	}
}
func TestNativeVersionArtworkContainsArbitraryAspectRatios(t *testing.T) {
	for _, dimensions := range [][2]int{{1097, 500}, {1600, 160}, {240, 720}} {
		s := NewShell(settled(state.Ready))
		s.Slogan = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, dimensions[0], dimensions[1])))
		tt := ui.NewTester(s.View, 1024, 631)
		r, ok := tt.Find("异环官网活动标语")
		news, _ := tt.Find("官方公告")
		if !ok || r.X != homeLeft || r.X+r.W > homeLeft+sloganWidth || r.Y < sloganTop || r.Y+r.H > news.Y-32 {
			t.Fatalf("replaceable artwork escapes its safe area: source=%v slogan=%+v news=%+v", dimensions, r, news)
		}
		if math.Abs(float64(r.W/r.H)-float64(dimensions[0])/float64(dimensions[1])) > .01 {
			t.Fatalf("replaceable artwork was distorted: %v %+v", dimensions, r)
		}
		s.Dispose()
	}
}
