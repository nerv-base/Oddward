// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func TestHomeLaunchHoverAfterStalePreloadRestore(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	m = send(m, state.DownloadRecoveryScanRequest)
	m, _ = state.Reduce(m, state.Event{
		Kind: state.DownloadRestored, Token: m.Download.Request, Path: m.Managed.Root,
		Index: uint8(state.DownloadPreload), Stage: state.StageIdle, Body: "stale", Message: "1.5.0",
	})
	if m.Download.Preload != state.PreloadStateStale {
		t.Fatal("未恢复已过期的预下载记录")
	}
	for _, follow := range []bool{true, false} {
		m.AccentFollow = follow
		s := NewShell(m)
		defer s.Dispose()
		s.Dispatch(state.Event{Kind: state.HomeAccountsLoaded, Path: "a", Accounts: []state.SavedAccount{{ID: "a", Label: "夜航星"}}})
		tt := ui.NewTester(s.View, 1280, 720)
		account, ok := tt.Find("当前账号 夜航星")
		launch, found := tt.AccessByRole(ui.RoleButton, "启动游戏")
		if !ok || !found {
			t.Fatal("缺少账号或启动按钮")
		}
		tt.MoveTo(ui.Point{X: launch.Bounds.X + launch.Bounds.W/2, Y: launch.Bounds.Y + launch.Bounds.H/2})
		tt.Advance(time.Second)
		if _, visible := tt.AccessByRole(ui.RoleGroup, "下载详情"); visible || tt.HasText("尚未开始") {
			t.Errorf("主视觉取色=%t，空闲时悬停启动按钮弹出了下载详情", follow)
		}
		if after, visible := tt.Find("当前账号 夜航星"); !visible || after != account {
			t.Errorf("主视觉取色=%t，悬停后账号行被替换或移动", follow)
		}
	}
}

func TestHomeTransferKeepsCompactActionsAndVisibleDetails(t *testing.T) {
	for _, size := range [][2]int{{1024, 631}, {1280, 720}, {1600, 900}} {
		m := downloadFixture(state.DownloadRunning, state.StageNetwork)
		m.Download.Rate, m.Download.ETA = 3<<20, 442
		s := NewShell(m)
		tt := ui.NewTester(s.View, float32(size[0]), float32(size[1]))
		pause, pauseOK := tt.AccessByRole(ui.RoleButton, "暂停下载")
		gear, gearOK := tt.AccessByRole(ui.RoleButton, "游戏设置")
		if !pauseOK || !gearOK || pause.Bounds.H != homeDockHeight || gear.Bounds.H != homeDockHeight {
			t.Fatalf("%v compact actions must share one 48 DIP row: %+v %+v", size, pause.Bounds, gear.Bounds)
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "查看下载详情"); ok {
			t.Fatal("a separate download details button must not exist")
		}
		if !tt.HasText("3.0 MB/s") || !tt.HasText("07:22") {
			t.Fatal("速率与剩余时间应同时可见")
		}
		tt.MoveTo(ui.Point{X: pause.Bounds.X + pause.Bounds.W/2, Y: pause.Bounds.Y + pause.Bounds.H/2})
		tt.Frame()
		popup, ok := tt.AccessByRole(ui.RoleGroup, "下载详情")
		if !ok || popup.Bounds.W > homeTransferWidth+4 || popup.Bounds.H > 152 || popup.Bounds.Y+popup.Bounds.H >= pause.Bounds.Y || !tt.HasText("3.0 MB/s") || tt.HasText("本地复用") {
			t.Fatalf("hover should reveal only a compact transfer summary above the dock: %+v", popup.Bounds)
		}
		reached := false
		for range 24 {
			tt.Key(0, ui.KeyTab)
			if node, ok := tt.AccessByRole(ui.RoleButton, "暂停下载"); ok && node.Focused {
				reached = true
				break
			}
		}
		if !reached {
			t.Fatal("the transfer action is not keyboard reachable")
		}
		tt.MoveTo(ui.Point{X: 500, Y: 280})
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleGroup, "下载详情"); !ok {
			t.Fatal("鼠标移出后下载详情应继续显示")
		}
		s.Dispose()
	}
}

func TestRenderCompactHomeFrames(t *testing.T) {
	out := os.Getenv("ODDWARD_COMPACT_HOME_OUT")
	if out == "" {
		t.Skip("set ODDWARD_COMPACT_HOME_OUT to render production home with synthetic states")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	still := os.Getenv("ODDWARD_BACKGROUND_STILL")
	poster, err := LoadPoster("", still)
	if err != nil {
		t.Fatal(err)
	}
	accent, _ := PosterAccent("", still)
	ready := normalFixture(state.ManagedReady)
	first := normalFixture(state.ManagedUnlocated)
	first.Managed.Root = ""
	update := ready
	update.Download.Located, update.Download.Verified = true, true
	update, _ = state.Reduce(update, state.Event{Kind: state.DownloadOfferPollRequest})
	update, _ = state.Reduce(update, state.Event{Kind: state.DownloadOfferPolled, Token: update.Download.OfferRequest, Path: update.Managed.Root, Message: "1.1.0"})
	progress := downloadFixture(state.DownloadRunning, state.StageNetwork)
	progress.Download.Downloaded, progress.Download.Total = 12<<30, 18<<30
	progress.Download.Rate, progress.Download.ETA = 16<<20, 384
	start := downloadFixture(state.DownloadRunning, state.StageNetwork)
	start.Download.Downloaded, start.Download.Total = 0, 972<<20
	paused := progress
	paused.Download.Phase = state.DownloadSuspended
	pausedWarn := paused
	pausedWarn.Download.Note = "disk-full"
	verify := downloadFixture(state.DownloadVerifying, state.StageVerify)
	verify.Download.Downloaded, verify.Download.Total = 14<<30, 34<<30
	verify.Download.Rate, verify.Download.ETA = 512<<20, 38
	verify.Download.FilesDone, verify.Download.FilesTotal = 12, 48
	rebuild := downloadFixture(state.DownloadRebuilding, state.StageApply)
	rebuild.Download.Downloaded, rebuild.Download.Total = 3<<30, 4<<30
	rebuild.Download.Rate, rebuild.Download.ETA = 248<<20, 12
	rebuild.Download.FilesDone, rebuild.Download.FilesTotal = 6, 8
	commit := downloadFixture(state.DownloadCommitting, state.StageCommit)
	commit.Download.Downloaded, commit.Download.Total = 20<<30, 48<<30
	commit.Download.Rate, commit.Download.ETA = 1536<<20, 18
	commit.Download.FilesDone, commit.Download.FilesTotal = 14, 31
	for _, tc := range []struct {
		name      string
		model     state.Model
		peekLabel string
	}{
		{"01-first-install", first, ""},
		{"02-start-game", ready, ""},
		{"03-update-game", update, ""},
		{"04-downloading", progress, ""},
		{"05-details", progress, "暂停下载"},
		{"05b-details-start", start, "暂停下载"},
		{"06-paused", paused, ""},
		{"06b-paused-warn-details", pausedWarn, "继续下载"},
		{"07-verifying", verify, ""},
		{"08-verify-details", verify, "检查游戏文件"},
		{"09-rebuild-details", rebuild, "正在更新"},
		{"10-commit-details", commit, "正在更新"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.model
			m.ReducedMotion = true
			s := NewShell(m)
			defer s.Dispose()
			s.Poster, s.News, s.Accent = poster, poster, accent
			s.Dispatch(state.Event{Kind: state.NewsLoaded, Token: s.Model.NewsRequest, Rows: state.ProjectNews(officialFeed()), Banners: projectedBannerFixture()})
			tt := ui.NewTester(s.View, 1280, 720)
			if tc.peekLabel != "" {
				button, ok := tt.AccessByRole(ui.RoleButton, tc.peekLabel)
				if !ok {
					t.Fatalf("missing download action %q", tc.peekLabel)
				}
				tt.MoveTo(ui.Point{X: button.Bounds.X + button.Bounds.W/2, Y: button.Bounds.Y + button.Bounds.H/2})
				tt.Frame()
			}
			file, err := os.Create(filepath.Join(out, tc.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(file, tt.Image())
			closeErr := file.Close()
			if err != nil {
				t.Fatal(err)
			}
			if closeErr != nil {
				t.Fatal(closeErr)
			}
		})
	}
}

func TestHomeCancelRequiresConfirmation(t *testing.T) {
	m := downloadFixture(state.DownloadRunning, state.StageNetwork)
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	pause, ok := tt.AccessByRole(ui.RoleButton, "暂停下载")
	if !ok {
		t.Fatal("missing download action")
	}
	tt.MoveTo(ui.Point{X: pause.Bounds.X + pause.Bounds.W/2, Y: pause.Bounds.Y + pause.Bounds.H/2})
	tt.Frame()
	if err := tt.Click("取消任务"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "取消当前任务？"); !ok || s.Model.Download.Request != m.Download.Request {
		t.Fatal("opening confirmation must leave the running task alone")
	}
	tt.Key(0, ui.KeyEscape)
	if s.Model.Overlay != state.NoOverlay || s.Model.Download.Request != m.Download.Request {
		t.Fatal("dismissing confirmation must leave the running task alone")
	}
}

func TestHomeTransferSummaryShowsVerifyAndRebuildThroughput(t *testing.T) {
	t.Run("verify", func(t *testing.T) {
		m := downloadFixture(state.DownloadVerifying, state.StageVerify)
		m.Download.Downloaded, m.Download.Total = 14<<30, 34<<30
		m.Download.Rate, m.Download.ETA = 512<<20, 38
		m.Download.FilesDone, m.Download.FilesTotal = 12, 48
		s := NewShell(m)
		defer s.Dispose()
		tt := ui.NewTester(s.View, 1280, 720)
		primary, ok := tt.AccessByRole(ui.RoleButton, "检查游戏文件")
		if !ok {
			t.Fatalf("missing verify capsule: texts=%q", tt.Texts())
		}
		tt.MoveTo(ui.Point{X: primary.Bounds.X + primary.Bounds.W/2, Y: primary.Bounds.Y + primary.Bounds.H/2})
		tt.Frame()
		popup, ok := tt.AccessByRole(ui.RoleGroup, "下载详情")
		if !ok || popup.Bounds.W > homeTransferWidth+4 || popup.Bounds.H > 152 || popup.Bounds.Y+popup.Bounds.H >= primary.Bounds.Y {
			t.Fatalf("verify hover summary out of compact bounds: ok=%v bounds=%+v primary=%+v", ok, popup.Bounds, primary.Bounds)
		}
		for _, want := range []string{"正在校验", "512.0 MB/s", "00:38", "14.0 / 34.0 GB", "12 / 48 文件", "取消任务"} {
			if !tt.HasText(want) {
				t.Errorf("verify summary missing %q; texts=%q", want, tt.Texts())
			}
		}
		if prog, ok := tt.AccessByRole(ui.RoleProgress, "当前阶段进度"); !ok || prog.Now <= 0 {
			t.Fatalf("verify summary missing accessible progress bar: ok=%v prog=%+v", ok, prog)
		}
	})
	t.Run("rebuild", func(t *testing.T) {
		m := downloadFixture(state.DownloadRebuilding, state.StageApply)
		m.Download.Downloaded, m.Download.Total = 3<<30, 4<<30
		m.Download.Rate, m.Download.ETA = 248<<20, 12
		m.Download.FilesDone, m.Download.FilesTotal = 6, 8
		s := NewShell(m)
		defer s.Dispose()
		tt := ui.NewTester(s.View, 1280, 720)
		primary, ok := tt.AccessByRole(ui.RoleButton, "正在更新")
		if !ok {
			t.Fatalf("missing rebuild capsule: texts=%q", tt.Texts())
		}
		tt.MoveTo(ui.Point{X: primary.Bounds.X + primary.Bounds.W/2, Y: primary.Bounds.Y + primary.Bounds.H/2})
		tt.Frame()
		popup, ok := tt.AccessByRole(ui.RoleGroup, "下载详情")
		if !ok || popup.Bounds.W > homeTransferWidth+4 || popup.Bounds.H > 152 {
			t.Fatalf("rebuild hover summary out of compact bounds: ok=%v bounds=%+v", ok, popup.Bounds)
		}
		for _, want := range []string{"正在重建文件", "248.0 MB/s", "00:12", "3.0 / 4.0 GB", "6 / 8 文件"} {
			if !tt.HasText(want) {
				t.Errorf("rebuild summary missing %q; texts=%q", want, tt.Texts())
			}
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "取消任务"); ok {
			t.Error("non-cancellable rebuild stage must hide cancel action")
		}
	})
	t.Run("commit", func(t *testing.T) {
		m := downloadFixture(state.DownloadCommitting, state.StageCommit)
		m.Download.Downloaded, m.Download.Total = 20<<30, 48<<30
		m.Download.Rate, m.Download.ETA = 1536<<20, 18
		m.Download.FilesDone, m.Download.FilesTotal = 14, 31
		s := NewShell(m)
		defer s.Dispose()
		tt := ui.NewTester(s.View, 1280, 720)
		primary, ok := tt.AccessByRole(ui.RoleButton, "正在更新")
		if !ok {
			t.Fatalf("missing commit capsule: texts=%q", tt.Texts())
		}
		tt.MoveTo(ui.Point{X: primary.Bounds.X + primary.Bounds.W/2, Y: primary.Bounds.Y + primary.Bounds.H/2})
		tt.Frame()
		popup, ok := tt.AccessByRole(ui.RoleGroup, "下载详情")
		if !ok || popup.Bounds.W > homeTransferWidth+4 || popup.Bounds.H > 152 {
			t.Fatalf("commit hover summary out of compact bounds: ok=%v bounds=%+v", ok, popup.Bounds)
		}
		for _, want := range []string{"正在提交更新", "1.5 GB/s", "00:18", "20.0 / 48.0 GB", "14 / 31 文件"} {
			if !tt.HasText(want) {
				t.Errorf("commit summary missing %q; texts=%q", want, tt.Texts())
			}
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "取消任务"); ok {
			t.Error("non-cancellable commit stage must hide cancel action")
		}
	})
}

func TestHomeTransferDoesNotDisplaceAccounts(t *testing.T) {
	m := downloadFixture(state.DownloadRunning, state.StageNetwork)
	m.Download.Rate, m.Download.ETA = 16<<20, 21
	s := NewShell(m)
	defer s.Dispose()
	s.Dispatch(state.Event{Kind: state.HomeAccountsLoaded, Path: "a", Accounts: []state.SavedAccount{
		{ID: "a", Label: "138****0001"},
		{ID: "b", Label: "夜航星"},
	}})
	tt := ui.NewTester(s.View, 1280, 720)
	acct, ok := tt.AccessByRole(ui.RoleButton, "当前账号 138****0001")
	if !ok {
		t.Fatal("account row missing at rest")
	}
	tt.MoveTo(ui.Point{X: acct.Bounds.X + acct.Bounds.W/2, Y: acct.Bounds.Y + acct.Bounds.H/2})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleGroup, "下载详情"); !ok {
		t.Fatal("账号行与下载详情应同时显示")
	}
	if err := tt.Click("当前账号 138****0001"); err != nil {
		t.Fatalf("account row not clickable while transfer runs: %v", err)
	}
	if !tt.HasText("下次使用的账号") {
		t.Fatal("account popup did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	pause, ok := tt.AccessByRole(ui.RoleButton, "暂停下载")
	if !ok {
		t.Fatal("缺少暂停下载操作")
	}
	tt.MoveTo(ui.Point{X: pause.Bounds.X + pause.Bounds.W/2, Y: pause.Bounds.Y + pause.Bounds.H/2})
	tt.Frame()
	popup, ok := tt.AccessByRole(ui.RoleGroup, "下载详情")
	restored, visible := tt.AccessByRole(ui.RoleButton, "当前账号 138****0001")
	if !ok || !visible || restored.Bounds != acct.Bounds || popup.Bounds.Y+popup.Bounds.H > restored.Bounds.Y || restored.Bounds.Y+restored.Bounds.H > pause.Bounds.Y {
		t.Fatalf("详情、账号与操作应分行且悬停时位置稳定：%v %v %v", popup.Bounds, restored.Bounds, pause.Bounds)
	}
}

func TestHomeTransferSpeedHistory(t *testing.T) {
	m := downloadFixture(state.DownloadRunning, state.StageNetwork)
	m.AccentFollow = false
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	tt.Frame()
	send := func(stage state.DownloadStage, done, rate int64) {
		tt.Advance(time.Second)
		s.Dispatch(state.Event{Kind: state.DownloadProgress, Token: m.Download.Request, Stage: stage, Downloaded: done, Total: 100, Rate: rate})
		tt.Frame()
	}
	send(state.StageNetwork, 10, 1<<20)
	if tt.HasText("近 30 秒速率") {
		t.Fatal("单点不能画出趋势")
	}
	send(state.StageNetwork, 20, 2<<20)
	if !tt.HasText("近 30 秒速率") {
		t.Fatal("有效样本应产生速率曲线")
	}
	send(state.StageVerify, 1, 100<<20)
	if tt.HasText("近 30 秒速率") {
		t.Fatal("切换阶段后不应混入下载速度")
	}
}

func TestHomeTransferAlwaysVisible(t *testing.T) {
	for _, tc := range []struct {
		name  string
		phase state.DownloadPhase
		stage state.DownloadStage
		title string
	}{
		{"download", state.DownloadRunning, state.StageNetwork, "正在下载"},
		{"preload", state.DownloadRunning, state.StageNetwork, "预下载中"},
		{"verify", state.DownloadVerifying, state.StageVerify, "正在校验"},
		{"rebuild", state.DownloadRebuilding, state.StageApply, "正在重建文件"},
		{"commit", state.DownloadCommitting, state.StageCommit, "正在提交更新"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := downloadFixture(tc.phase, tc.stage)
			m.AccentFollow = false
			if tc.name == "preload" {
				m.Download.Kind = state.DownloadPreload
				m.Download.Preload = state.PreloadStateDownloading
				m.Download.PreloadVersion = "1.6.8"
			}
			m.Download.Rate, m.Download.ETA = 8<<20, 71680
			m.Download.Downloaded, m.Download.Total = 5520<<20, 12900<<20
			s := NewShell(m)
			defer s.Dispose()
			tt := ui.NewTester(s.View, 1024, 631)
			tt.Frame()
			card, ok := tt.AccessByRole(ui.RoleGroup, "下载详情")
			eta, hasTime := tt.Find("19:54:40")
			if !ok || !hasTime || eta.H < 22 || eta.X < card.Bounds.X || eta.X+eta.W > card.Bounds.X+card.Bounds.W || !tt.HasText(tc.title) || !tt.HasText("8.0 MB/s") || !tt.HasText("42.8%") || !tt.HasText("5.4 / 12.6 GB") {
				t.Fatalf("首页应常驻当前阶段及完整的长时间、进度、速率和数据量：%v %v %v", card.Bounds, eta, tt.Texts())
			}
			if tc.name == "preload" {
				if !tt.HasText("1.6.8") {
					t.Fatal("预下载开始后仍应能查看目标版本")
				}
				if _, ok := tt.AccessByRole(ui.RoleButton, "启动游戏"); !ok {
					t.Fatal("预下载挤掉启动按钮")
				}
				if _, ok := tt.AccessByRole(ui.RoleButton, "暂停预下载"); !ok {
					t.Fatal("缺少暂停预下载操作")
				}
			}
		})
	}
}

func TestHomeTransferDropsStaleFigures(t *testing.T) {
	m := downloadFixture(state.DownloadRunning, state.StageNetwork)
	m.AccentFollow = false
	m.Download.Rate, m.Download.ETA = 8<<20, 369
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	tt.Frame()
	if !tt.HasText("06:09") {
		t.Fatal("未显示剩余时间")
	}
	s.Dispatch(state.Event{Kind: state.DownloadProgress, Token: m.Download.Request, Stage: state.StageVerify, Total: 100, Downloaded: 28})
	tt.Frame()
	if tt.HasText("06:09") || tt.HasText("MB/s") || !tt.HasText("正在校验") || !tt.HasText("28.0%") {
		t.Fatalf("校验阶段应清除旧的速率和时间：%v", tt.Texts())
	}
}

func TestHomeTransferSampleExpiry(t *testing.T) {
	m := downloadFixture(state.DownloadRunning, state.StageNetwork)
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	tt.Frame()
	sample := state.Event{Kind: state.DownloadProgress, Token: m.Download.Request, Stage: state.StageNetwork, Downloaded: 512, Total: 1024, Rate: 1 << 20, ETASecs: 45}
	s.Dispatch(sample)
	tt.Advance(time.Second)
	s.Dispatch(sample)
	tt.Frame()
	if !tt.HasText("近 30 秒速率") || !tt.HasText("512 B / 1024 B") {
		t.Errorf("相同速率的两次上报应绘制平线并保留小文件字节数：%v", tt.Texts())
	}
	tt.Advance(4 * time.Second)
	sample.Token++
	s.Dispatch(sample)
	tt.Advance(2 * time.Second)
	if tt.HasText("00:45") || tt.HasText("1.0 MB/s") || tt.HasText("近 30 秒速率") || !tt.HasText("50.0%") {
		t.Errorf("过期任务不能延长样本寿命，超时只保留进度：%v", tt.Texts())
	}
	sample.Token--
	s.Dispatch(sample)
	tt.Frame()
	if !tt.HasText("00:45") || tt.HasText("近 30 秒速率") {
		t.Fatal("恢复后的第一条样本只能显示实测数字")
	}
}

func TestHomeTransferControlsWhilePlaying(t *testing.T) {
	for _, tc := range []struct {
		phase   state.DownloadPhase
		preload state.PreloadState
		button  string
		effect  state.EffectKind
	}{
		{state.DownloadRunning, state.PreloadStateDownloading, "暂停预下载", state.EffectDownloadPause},
		{state.DownloadSuspended, state.PreloadStatePaused, "继续预下载", state.EffectPreloadRun},
	} {
		t.Run(tc.button, func(t *testing.T) {
			m := downloadFixture(tc.phase, state.StageNetwork)
			m.Managed.Phase = state.ManagedRunning
			m.Download.Kind, m.Download.Preload, m.Download.GameRunning = state.DownloadPreload, tc.preload, true
			s := NewShell(m)
			defer s.Dispose()
			requests := make(chan DownloadRequest, 1)
			s.GameDownloads = downloadBackendFunc(func(ctx context.Context, req DownloadRequest, _ func(state.Event)) state.Event {
				requests <- req
				<-ctx.Done()
				return state.Event{}
			})
			tt := ui.NewTester(s.View, 1024, 631)
			tt.Frame()
			if _, ok := tt.AccessByRole(ui.RoleButton, tc.button); !ok || !tt.HasText("游戏运行中") {
				t.Fatalf("游戏运行时应保留%s：%v", tc.button, tt.Texts())
			}
			if err := tt.Click(tc.button); err != nil {
				t.Fatal(err)
			}
			req := receiveDownload(t, requests)
			if req.Kind != state.DownloadPreload || req.Effect.Kind != tc.effect || req.Effect.Token != m.Download.Request+1 {
				t.Fatalf("预下载操作错误：%+v", req)
			}
		})
	}
}

func TestHomeTransferAutoPause(t *testing.T) {
	m := downloadFixture(state.DownloadRunning, state.StageNetwork)
	m.Download.Kind, m.Download.GameRunning, m.Station.PausePreload = state.DownloadPreload, true, true
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	tt.Frame()
	if tt.HasText("暂停预下载") || !tt.HasText("游戏运行中，预下载将在游戏退出后继续") {
		t.Fatalf("自动暂停应显示恢复条件：%v", tt.Texts())
	}
}

func TestHomeTransferSurface(t *testing.T) {
	for _, prefs := range []ui.Preferences{{}, {ReduceTransparency: true}, {HighContrast: true}} {
		m := downloadFixture(state.DownloadRunning, state.StageNetwork)
		m.AccentFollow = false
		m.Download.Rate, m.Download.ETA = 8<<20, 923
		m.Download.RebuiltFiles, m.Download.RebuildFiles, m.Download.RebuiltBytes = 1, 3, 512<<20
		s := NewShell(m)
		defer s.Dispose()
		tt := ui.NewTester(s.View, 1280, 720)
		tt.SetPreferences(prefs)
		tt.Frame()
		card, ok := tt.AccessByRole(ui.RoleGroup, "下载详情")
		if !ok {
			t.Fatal("缺少进度卡")
		}
		label := fmt.Sprintf("已重建 %d/%d · %s", 1, 3, installSize(512<<20))
		if r, ok := tt.Find(label); !ok || r.X < card.Bounds.X || r.X+r.W > card.Bounds.X+card.Bounds.W+1 {
			t.Fatalf("并行进度超出卡片 %v", r)
		}
		img := tt.Image()
		x, y := int(card.Bounds.X+0.5), int(card.Bounds.Y+card.Bounds.H/2)
		edge, inner := img.RGBAAt(x, y), img.RGBAAt(x+4, y)
		if prefs.HighContrast {
			if int(edge.R)-int(inner.R) < 100 {
				t.Errorf("高对比度模式应有清晰轮廓：%v %v", edge, inner)
			}
		} else if edge != inner {
			t.Errorf("常规进度卡应无描边：%v %v", edge, inner)
		}
	}
}
