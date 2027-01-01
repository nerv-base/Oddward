// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type fakeUpdates struct {
	mu        sync.Mutex
	offer     UpdateOffer
	checks    int
	stages    int
	restarts  int
	skipped   []string
	stageErr  error
	restartOK bool
}

func (f *fakeUpdates) Check(context.Context) (UpdateOffer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checks++
	return f.offer, nil
}

func (f *fakeUpdates) Stage(_ context.Context, progress func(done, total int64)) error {
	f.mu.Lock()
	f.stages++
	err, size := f.stageErr, f.offer.Size
	f.mu.Unlock()
	progress(size/2, size)
	progress(size, size)
	return err
}

func (f *fakeUpdates) Restart() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restarts++
	if !f.restartOK {
		return errors.New("stub missing")
	}
	return nil
}

func (f *fakeUpdates) SaveSkipped(_ context.Context, v string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.skipped = append(f.skipped, v)
	return nil
}

func (f *fakeUpdates) count(n *int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *n
}

// waitFor renders frames until cond holds; worker results arrive between frames.
func waitFor(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
}

func updatableShell(t *testing.T, f *fakeUpdates, w, h int) (*Shell, *ui.Tester) {
	m := settled(state.Ready)
	m.Update = state.UpdateState{Phase: state.SelfUpdateIdle, Current: "0.1.0"}
	s := NewShell(m)
	t.Cleanup(s.Dispose)
	s.UpdateBackend = f
	tt := ui.NewTester(s.View, float32(w), float32(h))
	tt.Frame()
	return s, tt
}

func TestUpdateExternalOpensVerifiedRelease(t *testing.T) {
	f := &fakeUpdates{offer: UpdateOffer{Version: "0.2.0", Notes: "修复启动问题", Size: 8 << 20, Newer: true}}
	m := settled(state.Ready)
	m.Update = state.UpdateState{Phase: state.SelfUpdateIdle, Current: "0.1.0", External: true}
	s := NewShell(m)
	t.Cleanup(s.Dispose)
	s.UpdateBackend = f
	var opened string
	s.OpenURL = func(url string) { opened = url }
	tt := ui.NewTester(s.View, 1120, 680)
	tt.Frame()
	waitFor(t, tt, "update check", func() bool { return s.Model.Update.Phase == state.SelfUpdateAvailable })
	if err := tt.Click("Oddward 新版本 v0.2.0"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("更新体积") || tt.HasText("立即更新") || !tt.HasText("修复启动问题") {
		t.Fatal("expected the notes without a Windows download")
	}
	if err := tt.Click("下载 Linux 发行包"); err != nil {
		t.Fatal(err)
	}
	if opened != "https://github.com/nerv-base/Oddward/releases/tag/v0.2.0" || f.count(&f.stages) != 0 {
		t.Fatalf("opened %q, staged %d", opened, f.count(&f.stages))
	}
}

func TestUpdatePillWalksTheReleaseToARestart(t *testing.T) {
	f := &fakeUpdates{offer: UpdateOffer{Version: "0.2.0", Notes: "修复了若干问题", Size: 8 << 20, Newer: true}, restartOK: true}
	s, tt := updatableShell(t, f, 1280, 720)
	closed := false
	s.CloseWindow = func() { closed = true }
	waitFor(t, tt, "automatic check", func() bool { return s.Model.Update.Phase == state.SelfUpdateAvailable })
	if f.count(&f.checks) != 1 {
		t.Fatalf("start-up must check exactly once, got %d", f.checks)
	}
	pill, ok := tt.Find("Oddward 新版本 v0.2.0")
	minimize, _ := tt.Find("最小化")
	if !ok || pill.X+pill.W > minimize.X || !near(pill.Y+pill.H/2, minimize.Y+minimize.H/2, 1) || pill.H != captionPillHeight {
		t.Fatalf("the pill must sit left of the caption pill vertically aligned on their line: %+v vs %+v", pill, minimize)
	}
	if err := tt.Click("Oddward 新版本 v0.2.0"); err != nil {
		t.Fatal(err)
	}
	if s.Model.Overlay != state.UpdateDetails || !tt.HasText("修复了若干问题") || !tt.HasText("v0.2.0") {
		t.Fatal("the pill must open the release notes")
	}
	if err := tt.Click("立即更新"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "staged", func() bool { return s.Model.Update.Phase == state.SelfUpdateReady })
	if s.Model.Update.Downloaded != 8<<20 {
		t.Fatalf("progress must report real bytes: %+v", s.Model.Update)
	}
	if _, ok := tt.Find("重启以更新"); !ok {
		t.Fatal("pill must say the update waits for a restart")
	}
	if err := tt.Click("重启并更新"); err != nil {
		t.Fatal(err)
	}
	if f.count(&f.restarts) != 1 || !closed {
		t.Fatalf("restart must start the stub and close: restarts %d closed %v", f.restarts, closed)
	}
}

func TestUpdateRestartWaitsForTheGameAndReportsAFailedStub(t *testing.T) {
	f := &fakeUpdates{offer: UpdateOffer{Version: "0.2.0", Size: 1 << 20, Newer: true}}
	s, tt := updatableShell(t, f, 1280, 720)
	waitFor(t, tt, "check", func() bool { return s.Model.Update.Phase == state.SelfUpdateAvailable })
	s.Dispatch(state.Event{Kind: state.UpdateDownload})
	waitFor(t, tt, "staged", func() bool { return s.Model.Update.Phase == state.SelfUpdateReady })
	s.Model.Flow = state.Running
	s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails})
	tt.Frame()
	if !tt.HasText("游戏或登录组件仍在运行，结束后再重启更新。") {
		t.Fatal("blocked restart must say why")
	}
	_ = tt.Click("重启并更新")
	if f.count(&f.restarts) != 0 {
		t.Fatal("restart must wait while the game runs")
	}
	s.Model.Flow = state.Ready
	s.markDirty(dirtyOverlay)
	tt.Frame()
	if err := tt.Click("重启并更新"); err != nil {
		t.Fatal(err)
	}
	if f.count(&f.restarts) != 1 || s.Model.Closed || !tt.HasText("无法启动新版本：stub missing") {
		t.Fatalf("a failed stub must keep the launcher open with the reason: %+v", s.Model.Update)
	}
}

func TestSkippingAVersionPersistsAndHidesThePill(t *testing.T) {
	f := &fakeUpdates{offer: UpdateOffer{Version: "0.2.0", Size: 1 << 20, Newer: true}}
	s, tt := updatableShell(t, f, 1280, 720)
	waitFor(t, tt, "check", func() bool { return s.Model.Update.Phase == state.SelfUpdateAvailable })
	_ = tt.Click("Oddward 新版本 v0.2.0")
	if err := tt.Click("忽略此版本更新"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "skip saved", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.skipped) == 1 })
	if f.skipped[0] != "0.2.0" || s.Model.Overlay != state.NoOverlay {
		t.Fatalf("skip: %v overlay %v", f.skipped, s.Model.Overlay)
	}
	if _, ok := tt.Find("Oddward 新版本 v0.2.0"); ok {
		t.Fatal("a skipped version must not keep nagging")
	}
	if clickFailed(tt, "启动器设置") || clickFailed(tt, "关于") {
		t.Fatal("about section unreachable")
	}
	if !tt.HasText("已忽略 v0.2.0 更新") {
		t.Fatal("about version row must report the ignored release")
	}
}

func TestSettingsShowsTheVersionAndChecksOnRequest(t *testing.T) {
	f := &fakeUpdates{offer: UpdateOffer{Version: "0.1.0"}}
	s, tt := updatableShell(t, f, 1280, 720)
	waitFor(t, tt, "auto check", func() bool { return s.Model.Update.Phase == state.SelfUpdateCurrent })
	if clickFailed(tt, "启动器设置") || clickFailed(tt, "关于") {
		t.Fatal("settings unreachable")
	}
	if !tt.HasText("v0.1.0") || !tt.HasText("已是最新版本") {
		t.Fatal("settings must show the running version and the last result")
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "manual check", func() bool { return f.count(&f.checks) == 2 && s.Model.Update.Phase == state.SelfUpdateCurrent })
}

func TestDevelopmentBuildsNeverCheck(t *testing.T) {
	s := NewShell(settled(state.Ready))
	t.Cleanup(s.Dispose)
	tt := ui.NewTester(s.View, 1280, 720)
	if clickFailed(tt, "启动器设置") || clickFailed(tt, "关于") {
		t.Fatal("settings unreachable")
	}
	if !tt.HasText("开发版本") {
		t.Fatal("unversioned builds must say so")
	}
	field, ok := tt.AccessByRole(ui.RoleButton, "检查更新")
	if !ok || !field.Disabled {
		t.Fatal("a development build has nothing to check")
	}
}

type fakeNetwork struct {
	mu    sync.Mutex
	saved []state.NetworkState
	err   error
}

func (f *fakeNetwork) Apply(_ context.Context, n state.NetworkState) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.saved = append(f.saved, n)
	return nil
}

func scrollNetworkTo(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到网络设置项 %s", label)
	}
	tt.Scroll(ui.Point{X: 650, Y: 400}, 0, box.Y-310)
	tt.Advance(time.Second)
	tt.Frame()
}

func TestNetworkPanelEditsAFormAndSavesOnce(t *testing.T) {
	m := settled(state.Ready)
	m.Network = state.NetworkState{MirrorPrefix: "https://gh-proxy.com/"}
	s := NewShell(m)
	t.Cleanup(s.Dispose)
	f := &fakeNetwork{}
	s.NetworkBackend = f
	tt := ui.NewTester(s.View, 1024, 631)
	if clickFailed(tt, "启动器设置") || clickFailed(tt, "下载与网络") {
		t.Fatal("network settings unreachable")
	}
	if s.Model.Page != state.LauncherSettings || s.Model.Overlay != state.NoOverlay || s.Model.SettingsSection != state.SettingsNetwork || !tt.HasText("跟随系统") {
		t.Fatal("network panel missing")
	}
	scrollNetworkTo(t, tt, "自定义")
	if err := tt.Click("自定义"); err != nil {
		t.Fatal(err)
	}
	scrollNetworkTo(t, tt, "代理地址")
	if err := tt.Click("代理地址"); err != nil {
		t.Fatal(err)
	}
	tt.Type("socks5://127.0.0.1:1080")
	if clickFailed(tt, "关于") || clickFailed(tt, "下载与网络") || s.NetworkForm.ProxyURL != "socks5://127.0.0.1:1080" {
		t.Fatal("switching settings sections must preserve unsaved network edits")
	}
	scrollNetworkTo(t, tt, "GitHub 加速")
	if err := tt.Click("GitHub 加速"); err != nil {
		t.Fatal(err)
	}
	if s.Model.Network.Proxy != state.ProxySystem || s.Model.Network.Mirror {
		t.Fatal("editing must not touch the saved preference")
	}
	save, ok := tt.Find("保存")
	panel, _ := tt.AccessByRole(ui.RoleGroup, "启动器设置内容")
	if !ok || save.Y+save.H > panel.Bounds.Y+panel.Bounds.H {
		t.Fatalf("save must stay reachable at the minimum window: %+v in %+v", save, panel.Bounds)
	}
	scrollNetworkTo(t, tt, "保存")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "saved", func() bool { return s.Model.Network.Saved })
	want := state.NetworkState{Proxy: state.ProxyCustom, ProxyURL: "socks5://127.0.0.1:1080", Mirror: true, MirrorPrefix: "https://gh-proxy.com/"}
	got := f.saved[0]
	if len(f.saved) != 1 || got.Proxy != want.Proxy || got.ProxyURL != want.ProxyURL || got.Mirror != want.Mirror || got.MirrorPrefix != want.MirrorPrefix {
		t.Fatalf("saved %+v", f.saved)
	}
	if !tt.HasText("已保存") {
		t.Fatal("save must confirm")
	}
}

func TestNetworkPanelShowsWhyASaveFailed(t *testing.T) {
	s := NewShell(settled(state.Ready))
	t.Cleanup(s.Dispose)
	s.NetworkBackend = &fakeNetwork{err: errors.New("代理地址必须是 http:// 或 socks5://")}
	tt := ui.NewTester(s.View, 1280, 720)
	s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
	s.selectSettingsSection(state.SettingsNetwork)
	tt.Frame()
	scrollNetworkTo(t, tt, "保存")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "failure", func() bool { return s.Model.Network.Error != "" })
	if !tt.HasText("代理地址必须是 http:// 或 socks5://") {
		t.Fatal("the reason must be shown")
	}
}

func TestSettingsStillFitWithTheVersionRowAtTheMinimumWindow(t *testing.T) {
	s := NewShell(settled(state.Ready))
	t.Cleanup(s.Dispose)
	tt := ui.NewTester(s.View, 1024, 631)
	if clickFailed(tt, "启动器设置") || clickFailed(tt, "关于") {
		t.Fatal("settings unreachable")
	}
	tt.Advance(time.Second)
	tt.Frame()
	panel, _ := tt.AccessByRole(ui.RoleGroup, "启动器设置内容")
	for _, label := range []string{"更新日志", "检查更新", "常规", "外观", "下载与网络", "文件", "关于"} {
		r, ok := tt.Find(label)
		if !ok || r.Y+r.H > panel.Bounds.Y+panel.Bounds.H-20 {
			t.Fatalf("%s clipped: %+v in %+v", label, r, panel.Bounds)
		}
	}
}

type fakeUpdateNotes struct {
	mu       sync.Mutex
	res      UpdateNotesResult
	err      error
	imgBytes []byte
	queries  []UpdateNotesQuery
	seen     []string
	show     []bool
}

func (f *fakeUpdateNotes) FetchNotes(_ context.Context, q UpdateNotesQuery) (UpdateNotesResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	if f.err != nil {
		return UpdateNotesResult{}, f.err
	}
	return f.res, nil
}

func (f *fakeUpdateNotes) FetchImage(context.Context, string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.imgBytes) == 0 {
		return nil, errors.New("no image")
	}
	return f.imgBytes, nil
}

func (f *fakeUpdateNotes) SaveLastSeenVersion(_ context.Context, v string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, v)
	return nil
}

func (f *fakeUpdateNotes) SaveShowNotesAfterUpdate(_ context.Context, enabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.show = append(f.show, enabled)
	return nil
}

func solidCoverPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUpdateOfferRendersDualPaneMarkdownAndFramedCover(t *testing.T) {
	checkUpdateOfferWithCover(t, false)
}

func TestUpdateExternalCompactCoverAndDownloadButton(t *testing.T) {
	checkUpdateOfferWithCover(t, true)
}

func checkUpdateOfferWithCover(t *testing.T, external bool) {
	t.Helper()
	coverURL := "https://raw.githubusercontent.com/nerv-base/Oddward/v0.4.1/docs/screenshots/oddward-v0.4.1-cover.png"
	coverShade := color.RGBA{R: 35, G: 215, B: 115, A: 255}
	notesBackend := &fakeUpdateNotes{
		res: UpdateNotesResult{
			Markdown: "![测试插画](" + coverURL + ")\n\n# Oddward v0.4.1\n\n## 这次更新了什么\n\n- **游戏内活动叠加层**：支持原生承载。",
			Source:   "github-api",
			Versions: 2,
		},
		imgBytes: solidCoverPNG(t, 200, 300, coverShade),
	}
	f := &fakeUpdates{
		offer: UpdateOffer{
			Version:   "0.4.1",
			Published: "2026-12-15T06:00:00Z",
			Notes:     "短摘要",
			Size:      11 << 20,
			Newer:     true,
		},
		restartOK: true,
	}
	s, tt := updatableShell(t, f, 1280, 720)
	s.Model.Update.External = external
	s.UpdateNotesBackend = notesBackend
	var openedURL string
	s.OpenURL = func(raw string) { openedURL = raw }

	waitFor(t, tt, "check", func() bool { return s.Model.Update.Phase == state.SelfUpdateAvailable })
	if err := tt.Click("Oddward 新版本 v0.4.1"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "markdown loaded", func() bool { return s.Model.Update.NotesStatus == state.UpdateNotesReady })
	waitFor(t, tt, "cover image loaded", func() bool {
		sl := s.updateNotesMedia.slot(coverURL)
		return sl.sig.Peek() != nil
	})
	tt.Advance(time.Second)
	tt.Frame()

	dialog, ok := tt.AccessByRole(ui.RoleDialog, "Oddward 更新")
	if !ok || !near(dialog.Bounds.X+dialog.Bounds.W/2, 640, 2) {
		t.Fatalf("expected centered dual-pane dialog in 1280x720, got found=%v bounds=%+v", ok, dialog.Bounds)
	}
	for _, want := range []string{"发现新版本", "v0.4.1", "已合并 2 个版本", "这次更新了什么", "游戏内活动叠加层"} {
		if !tt.HasText(want) {
			t.Fatalf("missing expected update text %q", want)
		}
	}
	// Verify the cover illustration actually painted its emerald test pixels inside the dialog.
	img := tt.Image()
	foundCoverPixel := false
	for y := int(dialog.Bounds.Y) + 20; y < int(dialog.Bounds.Y+dialog.Bounds.H)-40 && !foundCoverPixel; y += 6 {
		for x := int(dialog.Bounds.X) + 20; x < int(dialog.Bounds.X+dialog.Bounds.W)-20; x += 6 {
			px := img.RGBAAt(x, y)
			if px.G > 170 && px.G > px.R+80 && px.G > px.B+40 {
				foundCoverPixel = true
				break
			}
		}
	}
	if !foundCoverPixel {
		t.Fatal("expected cover illustration pixels inside update dialog")
	}

	link := "在 GitHub 查看 Release"
	if external {
		link = "下载 Linux 发行包"
		cover, ok := tt.AccessByRole(ui.RoleImage, "测试插画")
		if !ok || !near(cover.Bounds.H, updatePosterCompactHeight, 2) {
			t.Fatalf("compact cover: found=%v bounds=%+v", ok, cover.Bounds)
		}
		button, ok := tt.AccessByRole(ui.RoleButton, link)
		b, d := button.Bounds, dialog.Bounds
		if !ok || b.X < d.X || b.X+b.W > d.X+d.W || b.Y < cover.Bounds.Y+cover.Bounds.H || b.Y+b.H > d.Y+d.H {
			t.Fatalf("download button: found=%v bounds=%+v dialog=%+v", ok, b, d)
		}
		if !tt.HasText("请选择原安装格式，AUR 用户请用包管理器升级。") {
			t.Fatal("missing Linux upgrade instructions")
		}
	}
	if err := tt.Click(link); err != nil {
		t.Fatal(err)
	}
	if openedURL != "https://github.com/nerv-base/Oddward/releases/tag/v0.4.1" {
		t.Fatalf("unexpected release url %q", openedURL)
	}
}

func TestPostUpdatePromptAndAboutChangelogFlow(t *testing.T) {
	notesBackend := &fakeUpdateNotes{
		res: UpdateNotesResult{
			Markdown: "# Oddward v0.4.1\n\n更新后自动展示测试正文。",
			Source:   "github-api",
			Versions: 2,
		},
	}
	m := settled(state.Ready)
	m.Update = state.UpdateState{
		Phase:                state.SelfUpdateCurrent,
		Current:              "0.4.1",
		ShowNotesAfterUpdate: true,
	}
	s := NewShell(m)
	t.Cleanup(s.Dispose)
	s.UpdateNotesBackend = notesBackend
	s.PostUpdatePromptPending = true
	s.PostUpdatePromptFrom = "0.3.3"

	tt := ui.NewTester(s.View, 1280, 720)
	tt.Frame()
	waitFor(t, tt, "post-update changelog opened and loaded", func() bool {
		return s.Model.Overlay == state.UpdateDetails && s.Model.Update.NotesStatus == state.UpdateNotesReady
	})
	tt.Frame()

	dialog, ok := tt.AccessByRole(ui.RoleDialog, "最近更新内容")
	if !ok || !near(dialog.Bounds.X+dialog.Bounds.W/2, 640, 2) {
		t.Fatalf("expected centered post-update changelog dialog, got found=%v bounds=%+v", ok, dialog.Bounds)
	}
	if !tt.HasText("v0.3.3 → v0.4.1") || !tt.HasText("更新后自动展示测试正文。") {
		t.Fatal("post-update changelog missing version range or body")
	}
	waitFor(t, tt, "last seen persisted", func() bool {
		notesBackend.mu.Lock()
		defer notesBackend.mu.Unlock()
		return len(notesBackend.seen) == 1 && notesBackend.seen[0] == "0.4.1"
	})

	if err := tt.Click("我知道了"); err != nil {
		t.Fatal(err)
	}
	if s.Model.Overlay != state.NoOverlay {
		t.Fatalf("expected overlay closed after ack, got %v", s.Model.Overlay)
	}

	// Open changelog manually from About page.
	if clickFailed(tt, "启动器设置") || clickFailed(tt, "关于") || clickFailed(tt, "更新日志") {
		t.Fatal("failed to open changelog from About")
	}
	waitFor(t, tt, "about history loaded", func() bool {
		notesBackend.mu.Lock()
		defer notesBackend.mu.Unlock()
		return len(notesBackend.queries) >= 2 && notesBackend.queries[1].IncludeHistory
	})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleDialog, "更新日志"); !ok {
		t.Fatal("expected About changelog dialog")
	}
}

func TestExtractReleaseHeroCover(t *testing.T) {
	t.Run("extracts cover and artist credit after h1", func(t *testing.T) {
		md := "# Oddward v0.4.1\n\n![封面](https://raw.githubusercontent.com/nerv-base/Oddward/v0.4.1/docs/screenshots/oddward-v0.4.1-cover.png)\n\n*头图插画：[@Ryuwa](https://www.pixiv.net/users/15858722)。*\n\n## 这次更新了什么\n\n正文内容。"
		hero, stripped := extractReleaseHeroCover(md)
		if hero.ImageURL == "" || hero.CreditPrefix != "头图插画" || hero.CreditLinkLabel != "@Ryuwa" || hero.CreditLinkURL != "https://www.pixiv.net/users/15858722" {
			t.Fatalf("unexpected hero: %+v", hero)
		}
		if stripped != "# Oddward v0.4.1\n\n## 这次更新了什么\n\n正文内容。" {
			t.Fatalf("unexpected stripped markdown:\n%s", stripped)
		}
	})

	t.Run("does not steal inline screenshots after body prose", func(t *testing.T) {
		md := "# Oddward v0.4.1\n\n开头介绍段落。\n\n![截图](https://raw.githubusercontent.com/nerv-base/Oddward/v0.4.1/docs/screenshots/home.png)"
		hero, stripped := extractReleaseHeroCover(md)
		if hero.ImageURL != "" || stripped != md {
			t.Fatalf("inline body screenshot must stay in flow: hero=%+v stripped=%q", hero, stripped)
		}
	})
}

func TestUpdateMarkdownLinks(t *testing.T) {
	m := settled(state.Ready)
	m.Overlay = state.UpdateDetails
	m.Update = state.UpdateState{
		DialogMode:  state.UpdateDialogChangelog,
		NotesStatus: state.UpdateNotesReady,
		NotesMarkdown: "[官网](https://oddward.org)\n\n[邮件](mailto:example@example.org)\n\n[跳至详情](#details)\n\n" +
			strings.Repeat("版本说明。\n\n", 30) + "## Details\n\n详情正文。",
	}
	s := NewShell(m)
	defer s.Dispose()
	var opened []string
	s.OpenURL = func(url string) { opened = append(opened, url) }
	tt := ui.NewTester(s.View, 1024, 631)
	defer tt.Close()
	tt.Advance(time.Second)
	for _, label := range []string{"官网", "邮件", "跳至详情"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("未找到公告链接 %q", label)
		}
		tt.ClickAt(ui.Point{X: r.X + 8, Y: r.Y + r.H/2})
		tt.Frame()
	}
	tt.Advance(time.Second)
	if len(opened) != 1 || opened[0] != "https://oddward.org" || len(tt.OpenedURLs()) != 0 {
		t.Fatalf("外链应仅通过启动器打开一次，实际为 %v / %v", opened, tt.OpenedURLs())
	}
	if r, ok := tt.Find("Details"); !ok || r.Y < 0 || r.Y+r.H > 631 {
		t.Fatalf("点击锚点后未显示目标标题，位置为 %+v", r)
	}
}
