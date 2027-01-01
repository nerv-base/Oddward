// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/gacha"
	"github.com/nerv-base/Oddward/internal/gamemedia"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func TestStationCharacterInspect(t *testing.T) {
	m := gameDataFixtureModel()
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	if clickFailed(tt, "游戏数据") || clickFailed(tt, "角色 合成角色") || !tt.HasText("战斗属性") || !tt.HasText("未装备空幕") {
		t.Fatal("角色详情无法打开")
	}
	if clickFailed(tt, "返回角色列表") || !tt.HasText("角色概览") {
		t.Fatal("无法返回")
	}
}

func TestStationSettings(t *testing.T) {
	s := NewShell(gameDataFixtureModel())
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	if clickFailed(tt, "启动器设置") || clickFailed(tt, "外观") {
		t.Fatal("外观选项不可用")
	}
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RoleSwitch, "隐藏首页公告"); !ok {
		t.Fatal("缺少公告开关")
	}
}

func TestStationCover(t *testing.T) {
	for _, size := range frameSizes {
		m := gameDataFixtureModel()
		m.AccentFollow = false
		s := NewShell(m)
		defer s.Dispose()
		tt := ui.NewTester(s.View, float32(size[0]), float32(size[1]))
		if !tt.HasText("海特洛电台") || clickFailed(tt, "下一张封面") || s.Model.CoverID() != "1004" || clickFailed(tt, "收藏封面") || s.Model.Station.Favorites[0] != "1004" {
			t.Fatal("封面切换或收藏失败")
		}
	}
}

func stationBitmap(t *testing.T, file string) *ui.Bitmap {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("ODDWARD_PREVIEW_CHAR_ASSETS_DIR"), file))
	if err != nil {
		return nil
	}
	if file == "poster" {
		img, err := LoadPoster("", filepath.Join(os.Getenv("ODDWARD_PREVIEW_CHAR_ASSETS_DIR"), file))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	if strings.HasPrefix(file, "image-") && len(raw) > 32 {
		raw = raw[32:]
	}
	img, err := decodeArtwork(raw, 1024)
	if err != nil {
		t.Fatal(err)
	}
	return ui.NewBitmap(img)
}
func stationPortraits(t *testing.T, s *Shell) {
	for _, id := range []string{"1078", "1004", "1052", "1055"} {
		if img := stationBitmap(t, "avatar-"+id+".png"); img != nil {
			s.wishIcons.remember(id, img)
			s.wishIcons.remember(portraitKeyPrefix+id, img)
		}
		if img := stationBitmap(t, "detail-"+id+".png"); img != nil {
			s.wishIcons.remember(gamemedia.DetailKey(id), img)
		}
	}
}
func TestRenderStation(t *testing.T) {
	out := os.Getenv("ODDWARD_STATION_OUT")
	if out == "" {
		t.Skip("指定预览目录")
	}
	m := gameDataFixtureModel()
	m.AccentFollow = false
	ch := &m.CheckIn.Role.Details.Characters[0]
	for i := range m.CheckIn.Phase {
		m.CheckIn.Phase[i] = state.CheckInReady
		m.CheckIn.Known[i] = true
	}
	m.CheckIn.Role.Details.RealEstate = state.CheckInCollection{Own: 3, Total: 7, ShowID: "bigword_LL_1", ShowName: "伊登公寓"}
	m.CheckIn.Role.Details.Vehicle.ShowID = "vehicle043"
	m.CheckIn.Role.Details.Vehicle.ShowName = "「热风」"
	m.CheckIn.Role.Details.Areas[0].Name = "桥间地"
	ch.ID = "1078"
	ch.Name = "妮夏"
	ch.Level = 80
	ch.Properties = []state.CheckInCharacterProperty{{Name: "生命值", Value: "24,592"}, {Name: "攻击力", Value: "2,394"}, {Name: "防御力", Value: "974"}}
	ch.Properties = append(ch.Properties, state.CheckInCharacterProperty{Name: "暴击率", Value: "44.6%"}, state.CheckInCharacterProperty{Name: "暴击伤害", Value: "102%"}, state.CheckInCharacterProperty{Name: "通用伤害加成", Value: "14%"}, state.CheckInCharacterProperty{Name: "技能伤害加成", Value: "0%"}, state.CheckInCharacterProperty{Name: "心灵伤害加成", Value: "37.5%"})
	ch.Fork = state.CheckInCharacterFork{ID: "fork_wushoutieyu", Name: "焰魂狂飙", Level: 70}
	ch.CurtainCore = 100.5
	ch.CurtainPie = 153.2
	ch.CurtainEquipped = true
	ch.CurtainScored = true
	ch.CurtainScore = 253.7
	ch.CurtainGrade = "SS"
	ch.CurtainItems = []state.CheckInCurtainItem{{Core: true, ID: "psyche_orange", Name: "「恶魔之血：诅咒」", Level: 20}}
	for i, id := range []string{"cell2_style2_1_orange", "cell2_style1_1_orange", "cell4_style1_1_orange", "cell4_style5_1_orange", "cell4_style2_1_orange", "cell4_style1_1_orange"} {
		ch.CurtainItems = append(ch.CurtainItems, state.CheckInCurtainItem{ID: id, Area: []int{2, 2, 4, 4, 4, 4}[i], Name: "传说驱动块", Level: 20, Grade: "SS", Score: 14.3, Max: 20, MainProperties: []state.CheckInCurtainProperty{{Name: "固定防御", Value: "+12"}}, Properties: []state.CheckInCurtainProperty{{Name: "暴击率", Value: "+4%", Weight: 1, Highlight: true}, {Name: "暴击伤害", Value: "+2%", Weight: 1, Highlight: true}, {Name: "攻击力", Value: "+16"}}})
	}
	m.CheckIn.Role.Details.Characters = append(m.CheckIn.Role.Details.Characters, state.CheckInCharacter{ID: "1052", Name: "浔", Level: 50}, state.CheckInCharacter{ID: "1055", Name: "九原", Level: 70}, state.CheckInCharacter{ID: "1004", Name: "安魂曲", Level: 80})
	m.Download.Located, m.Download.Verified = true, true
	m, _ = state.Reduce(m, state.Event{Kind: state.DownloadOfferPollRequest})
	m, _ = state.Reduce(m, state.Event{Kind: state.DownloadOfferPolled, Token: m.Download.OfferRequest, Path: m.Managed.Root, Body: "1.5.0", Enabled: true})
	s := NewShell(m)
	defer s.Dispose()
	s.Dispatch(state.Event{Kind: state.HomeAccountsLoaded, Path: "preview-account", Accounts: []state.SavedAccount{{ID: "preview-account", Label: "夜航星"}, {ID: "preview-second", Label: "晴空"}}})
	s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(time.Now(), false))
	s.Dispatch(state.Event{Kind: state.NewsRequested})
	s.Dispatch(state.Event{Kind: state.NewsLoaded, Token: s.Model.NewsRequest, Rows: state.ProjectNews(officialFeed()), Banners: projectedBannerFixture()})
	s.News = stationBitmap(t, "image-00-0")
	for _, it := range ch.CurtainItems {
		s.wishIcons.remember(gamemedia.DriveKey(it.ID), stationBitmap(t, "drive-"+it.ID+".png"))
	}
	s.wishIcons.remember(ch.Fork.ID, stationBitmap(t, "fork-"+ch.Fork.ID+".png"))
	stationPortraits(t, s)
	now := time.Date(2026, 12, 22, 19, 0, 0, 0, time.Local)
	s.Model.Station.Notices[0] = state.StationNotice{Title: state.NoticeDownloadDone, At: now.Add(-28 * time.Minute)}
	s.Model.Station.Notices[1] = state.StationNotice{Title: state.NoticeRelink, Page: state.WishAnalysis, At: now.Add(-172 * time.Minute)}
	s.Model.Station.Notices[2] = state.StationNotice{Title: state.NoticeEnergy, Page: state.GameData, At: now.Add(-410 * time.Minute), Read: true}
	s.Model.Station.Notices[3] = state.StationNotice{Title: state.NoticeUpdate, Page: state.LauncherSettings, At: now.Add(-22 * time.Hour), Read: true}
	tt := ui.NewTesterWith(s.View, 1280, 720, ui.TesterOptions{Now: now})
	for _, step := range []struct {
		name    string
		buttons []string
	}{
		{"home", nil}, {"notifications", []string{"通知中心"}},
		{"notices-read", []string{"全部已读"}},
		{"notices-empty", []string{"关闭通知", "通知中心"}},
		{"checkin", []string{"关闭通知", "每日签到"}}, {"data", []string{"游戏数据"}}, {"record", []string{"角色 妮夏", "查看第 2 件装备 传说驱动块"}}, {"about", []string{"启动器设置", "关于"}},
	} {
		if step.name == "notices-empty" {
			clear(s.Model.Station.Notices[:])
		}
		for _, b := range step.buttons {
			if clickFailed(tt, b) {
				t.Fatal(b)
			}
		}
		tt.MoveTo(ui.Point{X: 860, Y: 9})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		renderStationLanguages(t, tt, out, step.name)
		f, err := os.Create(filepath.Join(out, step.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestStationWindowDoesNotAutoHideWithoutTrayHost(t *testing.T) {
	s := NewShell(gameDataFixtureModel())
	defer s.Dispose()
	hidden, shown := 0, 0
	s.HideWindow = func() { hidden++ }
	s.ShowWindow = func() { shown++ }
	s.TrayAvailable = func() bool { return false }
	s.Model.Station.HideOnLaunch = true
	s.Model.Station.RestoreOnExit = false
	s.Model.Managed.Phase = state.ManagedStarting
	s.Dispatch(state.Event{Kind: state.ManagedHostStarted, Token: s.Model.Managed.Request})
	if hidden != 0 {
		t.Fatalf("auto-hide stranded the window without a tray host: hidden=%d", hidden)
	}
	s.Dispatch(state.Event{Kind: state.ManagedHostExited, Token: s.Model.Managed.Request})
	if shown != 0 {
		t.Fatalf("window was not hidden yet tried to restore: shown=%d", shown)
	}
}

func TestStationWindowOwnership(t *testing.T) {
	s := NewShell(gameDataFixtureModel())
	defer s.Dispose()
	hidden, shown := 0, 0
	s.HideWindow = func() { hidden++ }
	s.ShowWindow = func() { shown++ }
	s.Model.Station.HideOnLaunch = true
	s.Model.Station.RestoreOnExit = true
	s.Model.Managed.Phase = state.ManagedStarting
	s.Dispatch(state.Event{Kind: state.ManagedHostStarted, Token: s.Model.Managed.Request})
	s.Dispatch(state.Event{Kind: state.ManagedHostExited, Token: s.Model.Managed.Request})
	if hidden != 1 || shown != 1 {
		t.Fatalf("收起 %d，恢复 %d", hidden, shown)
	}
	s.Model.Managed.Phase = state.ManagedStarting
	s.Dispatch(state.Event{Kind: state.ManagedHostStarted, Token: s.Model.Managed.Request})
	s.WindowOperated()
	s.Dispatch(state.Event{Kind: state.ManagedHostExited, Token: s.Model.Managed.Request})
	if hidden != 2 || shown != 1 {
		t.Fatal("手动操作覆盖自动恢复")
	}
}

type stationReceiver struct{ ids chan string }

func (stationReceiver) ValidReport(message, details string) bool { return true }
func (stationReceiver) Available() bool                          { return true }
func (stationReceiver) Active(context.Context) error             { return nil }
func (stationReceiver) Clear() error                             { return nil }
func (b stationReceiver) ReportDetails(_ context.Context, code, id, message, diagnostics, log string) (string, error) {
	b.ids <- id
	return id, nil
}

func TestStationReportPreview(t *testing.T) {
	s := NewShell(gameDataFixtureModel())
	defer s.Dispose()
	fake := stationReceiver{make(chan string, 1)}
	s.Telemetry = fake
	s.syncStation()
	s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
	s.selectSettingsSection(state.SettingsAbout)
	tt := ui.NewTester(s.View, 1280, 720)
	tt.Advance(time.Second)
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "参与匿名使用统计"); !ok || sw.Disabled || sw.Checked {
		t.Fatal("有可用服务时统计开关应可操作且默认关闭")
	}
	s.Dispatch(state.Event{Kind: state.StationReport, StationIndex: 2})
	tt.Frame()
	if len(s.station.reportID) != 32 || len(fake.ids) != 0 {
		t.Fatal("应在提交前生成并预览独立编号")
	}
	if clickFailed(tt, "确认提交") {
		t.Fatal("报告预览不可提交")
	}
	select {
	case id := <-fake.ids:
		if id != s.station.reportID {
			t.Fatal("提交编号偏离预览")
		}
	case <-time.After(time.Second):
		t.Fatal("没有报告")
	}
	waitFor(t, tt, "报告回执", func() bool { return s.Model.Station.Receipt == s.station.reportID })
	tt.Scroll(ui.Point{X: 830, Y: 450}, 0, 500)
	tt.Frame()
	if clickFailed(tt, "完成") || s.Model.Station.ReportCode != "" {
		t.Fatal("无法退出报告回执")
	}
}

func TestNoticeTimeline(t *testing.T) {
	now := time.Date(2026, 12, 22, 18, 40, 0, 0, time.Local)
	m := gameDataFixtureModel()
	m.AccentFollow = false
	m.Station.Notices[0] = state.StationNotice{Title: state.NoticeDownloadDone, At: now.Add(-8 * time.Minute)}
	m.Station.Notices[1] = state.StationNotice{Title: state.NoticeRelink, Page: state.WishAnalysis, At: now.AddDate(0, 0, -1), Read: true}
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTesterWith(s.View, 1280, 720, ui.TesterOptions{Now: now})
	if err := tt.Click("通知中心"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	closeRect, _ := tt.Find("关闭通知")
	for _, label := range []string{"通知设置", "全部已读"} {
		r, ok := tt.Find(label)
		if !ok || !near(r.Y+r.H/2, closeRect.Y+closeRect.H/2, 4) {
			t.Errorf("%s 应在标题行，实际 %v", label, r)
		}
	}
	for _, text := range []string{"今天", "昨天", "18:32", "18:40", "游戏主页", "查看抽卡档案"} {
		if !tt.HasText(text) {
			t.Errorf("缺少通知信息 %s", text)
		}
	}
	if err := tt.Click("全部已读"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if _, ok := tt.Find("全部已读"); ok {
		t.Error("没有未读消息时应隐藏批量操作")
	}
}

func TestStationNotifications(t *testing.T) {
	m := gameDataFixtureModel()
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	if clickFailed(tt, "通知中心") || !tt.HasText("暂无新通知") {
		t.Fatal("通知中心入口不可用")
	}
	tt.Advance(time.Second)
	if s.Model.Page != m.Page || s.Model.Overlay == state.NoOverlay {
		t.Fatal("通知中心应在当前页打开侧栏")
	}
	if r, ok := tt.Find("关闭通知"); !ok || r.X < 1100 {
		t.Fatalf("通知关闭按钮位置错误：%v", r)
	}
	if clickFailed(tt, "关闭通知") || s.Model.Overlay != state.NoOverlay || s.Model.Page != m.Page {
		t.Fatal("未返回原页面")
	}
	tt.Advance(time.Second)
	s.Model.Station.Notices[0] = state.StationNotice{Title: "游戏资源任务已完成"}
	if clickFailed(tt, "通知中心") || clickFailed(tt, "全部已读") || s.Model.Station.Unread() || !tt.HasText("游戏资源任务已完成") {
		t.Fatal("标记已读后应保留通知")
	}
	if clickFailed(tt, "游戏资源任务已完成") || s.Model.Overlay != state.NoOverlay || s.Model.Page != state.Home {
		t.Fatal("通知没有返回对应页面")
	}
	tt.Advance(time.Second)
	if clickFailed(tt, "通知中心") || clickFailed(tt, "通知设置") || s.Model.Page != state.LauncherSettings || s.Model.SettingsSection != state.SettingsNotifications {
		t.Fatal("未进入通知偏好")
	}
}

func TestStationClassicTheme(t *testing.T) {
	m := gameDataFixtureModel()
	m.AccentFollow = false
	s := NewShell(m)
	defer s.Dispose()
	if s.tone() != radioAccent {
		t.Fatal("电台主题应使用薄荷色")
	}
	s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
	s.Dispatch(state.Event{Kind: state.StationClassic})
	s.Dispatch(state.Event{Kind: state.Navigate, Page: state.Home})
	if s.tone() != defaultAccent || s.radioHome() {
		t.Fatal("经典配色未恢复")
	}
}

func TestRenderLibrary(t *testing.T) {
	out := os.Getenv("ODDWARD_STATION_OUT")
	if out == "" {
		t.Skip("指定预览目录")
	}
	for _, name := range []string{"film", "playtime", "usage", "trend", "network", "game", "general"} {
		s := NewShell(normalFixture(state.ManagedReady))
		s.Model.ReducedMotion = true
		s.Model.AccentFollow = false
		s.Model.Station.Classic = false
		switch name {
		case "film":
			setupGalleryPreviewWall(s, state.GalleryViewFilm)
			for i, file := range []string{"poster", "image-00-0", "image-01-0", "image-03-0", "image-06-0", "detail-1078.png", "detail-1004.png"} {
				if img := stationBitmap(t, file); img != nil {
					for _, edge := range []int{galleryThumbEdgeL1, galleryThumbEdgeL2} {
						s.gallery.images.remember(galleryThumbKey{assetID: int64(i + 1), edge: edge}, img)
					}
				}
			}
		case "playtime":
			snap := samplePlayTimeSnapshot(time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local), false)
			for h, v := range []int{3, 0, 0, 0, 0, 0, 0, 1, 4, 0, 0, 2, 6, 0, 4, 2, 0, 5, 10, 20, 22, 30, 19, 10} {
				snap.Summary.Hourly[h] = time.Duration(v) * time.Minute
			}
			s.SetPlayTimeSnapshot(snap)
			s.Model.Overlay = state.OverlayPlayTime
		case "trend":
			s.Model.Page = state.WishAnalysis
			a := wishArchiveFixture()
			a.Records = nil
			ids := []string{"1078", "1078", "1052", "1055", "1004"}
			s.wish.catalog.Items = map[string]gacha.Item{}
			for i, v := range []int{75, 90, 32, 48, 14, 78, 62, 28, 87, 40} {
				id := ids[i%5]
				s.wish.catalog.Items[id] = gacha.Item{Name: []string{"妮夏", "妮夏", "浔", "九原", "安魂曲"}[i%5]}
				a.Records = append(a.Records, gacha.Record{ItemID: id, Pool: gacha.Limited, Pity: v, At: time.Date(2026, 11, 15-i*10, 12, 0, 0, 0, time.Local)})
			}
			a.Snapshots = nil
			stationPortraits(t, s)
			s.wish.archive, s.wish.stats, s.wish.roles = a, gacha.Statistics(a), []string{a.RoleID}
			s.Model.Wish = state.WishState{RoleID: a.RoleID, Phase: state.WishReady, Link: state.WishLinkState{AccountID: "fixture", RoleID: a.RoleID, Phase: state.WishLinked}}
		case "general":
			s.Model.Page = state.LauncherSettings
		case "network":

			s.NetworkForm.Proxy = state.ProxyCustom
			s.NetworkForm.ProxyURL = "socks5://localhost:1234"
			s.Model.Page = state.LauncherSettings
			s.Model.SettingsSection = state.SettingsNetwork
			s.CheckConnectivity = func(context.Context) [4]bool { return [4]bool{} }
			s.Model.Library = state.LibraryState{Task: state.LibraryProbe, Completed: true, Result: state.LibraryResult{Services: [4]bool{true, true, false, true}}}
		default:
			s.Model.Overlay = state.GameSettings
			s.Poster = stationBitmap(t, "poster")
			s.Model.Managed.Root = "D:/Games/NTE"
			s.Model.Download.Current = "1.6.8"
			s.Model.Download.Preload = state.PreloadStateAvailable
			s.Model.Download.Branch = state.GameEditionFHD
			s.GameUsage = func(context.Context, string) ([5]int64, [5]int64, error) { return [5]int64{}, [5]int64{}, nil }
			s.MigrateGame = func(context.Context, string, string, func(int64, int64)) error { return nil }
			if name == "usage" {
				sizes := [5]int64{65 << 30, 13 << 30, 3 << 30, 4 << 30, 2 << 30}
				s.Model.Library = state.LibraryState{Task: state.LibraryUsage, Source: s.Model.Managed.Root, Completed: true, Result: state.LibraryResult{Logical: sizes, Allocated: sizes}}
			}
		}
		tt := ui.NewTesterWith(s.View, 1280, 720, ui.TesterOptions{Now: time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)})
		tt.Frame()
		tt.Advance(time.Second)
		if name == "network" {
			tt.MoveTo(ui.Point{X: 900, Y: 10})
		}
		if name == "usage" {
			tt.Scroll(ui.Point{X: 640, Y: 410}, 0, 250)
		}
		tt.Frame()
		renderStationLanguages(t, tt, out, name)
		f, err := os.Create(filepath.Join(out, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		s.Dispose()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestLibraryActions(t *testing.T) {
	s := NewShell(normalFixture(state.ManagedReady))
	defer s.Dispose()
	s.Model.Managed.Root = "source"
	s.Model.ReducedMotion = true
	s.Model.Overlay = state.GameSettings
	s.PickLibraryTarget = func(context.Context) (string, error) { return "target", nil }
	calls := make(chan struct{}, 3)
	s.ScreenshotFolder = func(context.Context, string) (string, error) { return "photos", nil }
	s.OpenFolder = func(string) {}
	s.MigrateGame = func(ctx context.Context, source, target string, progress func(int64, int64)) error {
		if source != "source" || target != "target" {
			t.Errorf("路径错误 %s %s", source, target)
		}
		calls <- struct{}{}
		progress(1024, 2048)
		return nil
	}
	tt := ui.NewTester(s.View, 1280, 720)
	tt.Frame()
	if _, ok := tt.Find("截图目录"); !ok {
		t.Fatal("截图目录入口缺失")
	}
	if err := tt.Click("迁移目录"); err != nil {
		t.Fatal(err)
	}
	settleGallery(t, tt, func() bool { return s.Model.Library.Confirm })
	if _, ok := tt.AccessByRole(ui.RoleAlertDialog, "游戏资源"); !ok {
		t.Error("迁移目录应弹窗确认")
	}
	if len(calls) != 0 {
		t.Fatal("预览期间写入")
	}
	tt.Scroll(ui.Point{X: 640, Y: 410}, 0, 260)
	tt.Frame()
	if err := tt.Click("确认迁移"); err != nil {
		t.Fatal(err)
	}
	settleGallery(t, tt, func() bool { return !s.Model.Library.Busy })
	if len(calls) != 1 || s.Model.Managed.Root != "target" || !s.Model.Library.Completed {
		t.Fatalf("迁移确认后状态 %+v calls=%d overlay=%d", s.Model.Library, len(calls), s.Model.Overlay)
	}
}

func TestStationRolePrivacy(t *testing.T) {
	m := gameDataFixtureModel()
	m.Station.Privacy = true
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	for _, name := range []string{"游戏数据", "每日签到"} {
		if clickFailed(tt, name) {
			t.Fatal(name)
		}
		tt.Advance(time.Second)
		for _, label := range tt.Texts() {
			if strings.Contains(label, m.CheckIn.RoleID) || strings.Contains(label, m.CheckIn.Role.Name) {
				t.Fatalf("%s 仍显示角色身份", name)
			}
		}
	}
	if s.Model.CheckIn.RoleID != m.CheckIn.RoleID || s.Model.CheckIn.Role.Name != m.CheckIn.Role.Name {
		t.Fatal("隐私模式改变了原始角色信息")
	}
}

func TestPosterAndRadioPageLayoutsMatch(t *testing.T) {
	for _, tc := range []struct {
		page   state.Page
		label  string
		role   ui.AccessRole
		action string
	}{
		{state.GameData, "角色 合成角色", ui.RoleButton, "刷新"},
		{state.CheckIn, "海特洛市民凭证", ui.RoleText, "刷新状态"},
		{state.WishAnalysis, "限定卡池", ui.RoleButton, "塔吉多关联"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			var radio ui.Rect
			for _, follow := range []bool{false, true} {
				m := gameDataFixtureModel()
				m.Page, m.AccentFollow = tc.page, follow
				s := NewShell(m)
				defer s.Dispose()
				if tc.page == state.WishAnalysis {
					a := wishArchiveFixture()
					s.wish.archive, s.wish.stats, s.wish.roles = a, gacha.Statistics(a), []string{a.RoleID}
					s.Model.Wish = state.WishState{RoleID: a.RoleID, Phase: state.WishReady,
						Link: state.WishLinkState{AccountID: "acct", RoleID: a.RoleID, Phase: state.WishLinked}}
				}
				tt := ui.NewTester(s.View, 1280, 720)
				bell, bellOK := tt.Find("通知中心")
				action, actionOK := tt.Find(tc.action)
				if !bellOK || !actionOK || action.Y < bell.Y+bell.H {
					t.Errorf("页眉操作 %s 应避开通知中心，操作 %v，通知 %v", tc.action, action, bell)
				}
				item, ok := tt.AccessByRole(tc.role, tc.label)
				if !ok {
					t.Fatalf("主视觉取色=%t，缺少 %s", follow, tc.label)
				}
				if !follow {
					radio = item.Bounds
				} else if item.Bounds != radio {
					t.Errorf("主视觉与电台布局不同，主视觉 %v，电台 %v", item.Bounds, radio)
				}
			}
		})
	}
}

func TestStationResourceLayout(t *testing.T) {
	m := gameDataFixtureModel()
	m.AccentFollow = false
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	home, _ := tt.Find("游戏主页")
	if home.Y < 100 {
		t.Errorf("标志下方未给分隔线留出空间 %+v", home)
	}
	if !clickFailed(tt, "游戏数据") {
		hero, ok := tt.Find("角色 合成角色")
		if !ok || hero.Y > 195 || hero.H < 245 {
			t.Errorf("角色封面应紧接标题栏 %+v", hero)
		}
	} else {
		t.Fatal("游戏数据不可达")
	}
	if !tt.HasText("UID 218020980063") || !strings.Contains(strings.Join(tt.Texts(), " "), "成就 512/900") {
		t.Error("游戏信息需直接显示 UID 和成就")
	}
	for _, page := range []string{"游戏数据", "每日签到"} {
		if page == "每日签到" && clickFailed(tt, page) {
			t.Fatal(page)
		}
		dial, ok := tt.Find("本性像素图标")
		if !ok || dial.W < 48 || dial.H < 48 {
			t.Errorf("%s 缺少体力仪表 %+v", page, dial)
		}
	}
	if clickFailed(tt, "启动器设置") {
		t.Fatal("设置不可达")
	}
	tab, ok := tt.AccessByRole(ui.RoleTab, "常规")
	if !ok || tab.Bounds.H < 48 {
		t.Errorf("设置导航过于紧凑 %+v", tab.Bounds)
	}
	hide, hideOK := tt.Find("游戏启动后收起窗口")
	restore, restoreOK := tt.Find("游戏退出后恢复窗口")
	if !hideOK || !restoreOK || restore.Y-hide.Y < 88 {
		t.Errorf("常规设置行距过小 %+v %+v", hide, restore)
	}
}

func TestStationControlsFollowWindowSize(t *testing.T) {
	m := gameDataFixtureModel()
	m.AccentFollow = false
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			s.quietIconButton("back", "返回", "\uE72B", false).Style(style.AlignSelf(style.Start))
			s.roleResourceGrid2x2(m.CheckIn.Role, s.toneText())
		})
	}, 1280, 720)
	defer tt.Close()
	widths := func() (float32, float32) {
		t.Helper()
		button, ok := tt.AccessByRole(ui.RoleButton, "返回")
		dial, found := tt.Find("本性像素图标")
		if !ok || !found {
			t.Fatal("未找到返回按钮或资源仪表")
		}
		return button.Bounds.W, dial.W
	}
	button, dial := widths()
	tt.Resize(1024, 631)
	if b, d := widths(); b >= button || d >= dial {
		t.Errorf("窄窗应收起按钮图标并缩小仪表，宽度 %v/%v → %v/%v", button, dial, b, d)
	}
	tt.Resize(1280, 720)
	if b, d := widths(); b != button || d != dial {
		t.Errorf("恢复宽窗后宽度为 %v/%v", b, d)
	}
}

func TestStationSleeveFollowsContrast(t *testing.T) {
	tt := ui.NewTester(func() { stationSleeve(paper, albumBlue, stationDusk) }, 320, 180)
	defer tt.Close()
	before := tt.Image().RGBAAt(16, 16)
	want := color.RGBA{albumBase.R, albumBase.G, albumBase.B, 255}
	if sameColor(before, want, 1) {
		t.Fatal("常规模式应显示渐变封面")
	}
	for _, prefs := range []ui.Preferences{{HighContrast: true}, {ReduceTransparency: true}} {
		tt.SetPreferences(prefs)
		if got := tt.Image().RGBAAt(16, 16); !sameColor(got, want, 1) {
			t.Errorf("偏好 %+v 下未切换到不透明底色 %v", prefs, got)
		}
		tt.SetPreferences(ui.Preferences{})
		if got := tt.Image().RGBAAt(16, 16); !sameColor(got, before, 1) {
			t.Errorf("未恢复渐变封面 %v", got)
		}
	}
}

func TestStationAlbumLayout(t *testing.T) {
	for _, size := range frameSizes {
		m := gameDataFixtureModel()
		m.AccentFollow = false
		ch := &m.CheckIn.Role.Details.Characters[0]
		ch.CurtainItems = []state.CheckInCurtainItem{{Core: true, Name: "中心"}, {Area: 4, Name: "外圈"}}
		s := NewShell(m)
		defer s.Dispose()
		tt := ui.NewTester(s.View, float32(size[0]), float32(size[1]))
		if btn, ok := tt.AccessByRole(ui.RoleButton, state.Present(m).Primary); !ok || btn.Bounds.H < 66 {
			t.Errorf("启动按钮过小 %+v", btn.Bounds)
		}
		if clickFailed(tt, "游戏数据") || clickFailed(tt, "角色 合成角色") {
			t.Fatal("未进入角色档案")
		}
		portrait, ok := tt.Find("角色档案封面")
		score, _ := tt.Find("空幕评分")
		disc, _ := tt.Find("查看第 1 件装备 中心")
		if !ok || portrait.W < float32(size[0])*.39 || score.X <= disc.X || score.Y >= disc.Y {
			t.Errorf("封面与右上评分位置不符 %+v %+v %+v", portrait, score, disc)
		}
		if clickFailed(tt, "查看第 2 件装备 外圈") || s.Model.Station.Record.Piece != 1 {
			t.Fatal("唱盘无法选中装备")
		}
	}
}

func TestStationWishAlbum(t *testing.T) {
	s := NewShell(normalFixture(state.ManagedReady))
	defer s.Dispose()
	s.Model.AccentFollow = false
	s.Model.Page = state.WishAnalysis
	a := wishArchiveFixture()
	s.wish.archive, s.wish.stats, s.wish.roles = a, gacha.Statistics(a), []string{a.RoleID}
	s.Model.Wish = state.WishState{RoleID: a.RoleID, Phase: state.WishReady}
	tt := ui.NewTester(s.View, 1280, 720)
	trend, ok := tt.Find("每次出 S 的抽数")
	rows, found := tt.Find("出 S 记录")
	if !ok || !found || rows.X < trend.X+500 {
		t.Fatal("缺少左侧趋势和右侧记录")
	}
	tab, ok := tt.Find("限定卡池")
	if !ok || tab.Y > 130 || tab.X < stationLeft {
		t.Errorf("卡池应紧接页眉分隔线 %+v", tab)
	}
	if tab.W < 149 || tab.H != 44 {
		t.Errorf("卡池页签应高 44 像素，最小宽度为 149 像素 %+v", tab)
	}
	// 半圆端点的中线应填色，靠近四角处仍露出页面背景。
	img := tt.Image()
	for _, x := range []int{int(tab.X) + 4, int(tab.X+tab.W) - 5} {
		bg := img.RGBAAt(x, int(tab.Y)-3)
		if sameColor(img.RGBAAt(x, int(tab.Y+tab.H/2)), bg, 5) {
			t.Errorf("卡池选中底色未延伸到端点 x=%d", x)
		}
		for _, y := range []int{int(tab.Y) + 4, int(tab.Y+tab.H) - 5} {
			if !sameColor(img.RGBAAt(x, y), bg, 3) {
				t.Errorf("卡池页签两端应为半圆，角点 (%d, %d) 被填色", x, y)
			}
		}
	}
	if clickFailed(tt, "弧盘池") || s.Model.Wish.AlbumPool != 2 {
		t.Fatal("切换卡池")
	}
	row := s.ensureWishPoolRows(s.wishProjection())[2][1]
	if clickFailed(tt, row.label) || s.Model.Wish.AlbumRow != 1 {
		t.Fatal("选择记录")
	}
	if clickFailed(tt, "限定卡池") || s.Model.Wish.AlbumRow != 0 {
		t.Fatal("切换卡池需复位")
	}
	tt.SetLocale("en")
	defer tt.SetLocale("")
	tt.Advance(time.Second)
	for _, v := range tt.Texts() {
		if strings.Contains(v, " 抽") {
			t.Errorf("旧语言抽数缓存 %q", v)
			break
		}
	}

}

func TestStationTimeAndFilm(t *testing.T) {
	for _, item := range []struct {
		name  string
		label string
	}{{"time", "最常游玩时段"}, {"film", "底片信息"}} {
		s := NewShell(normalFixture(state.ManagedReady))
		defer s.Dispose()
		s.Model.AccentFollow = false
		if item.name == "time" {
			s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(time.Now(), false))
			s.Model.Overlay = state.OverlayPlayTime
		} else {
			setupGalleryPreviewWall(s, state.GalleryViewFilm)
		}
		tt := ui.NewTester(s.View, 1280, 720)
		tt.Advance(time.Second)
		if item.name == "time" {
			title, _ := tt.Find("导出 JSON")
			tabs, _ := tt.Find("统计概览")
			if tabs.Y < title.Y+title.H || tabs.Y < 112 {
				t.Errorf("时长页签应在标题下方 %v %v", title, tabs)
			}
			heatmap, found := tt.AccessByRole(ui.RoleGroup, "年度活跃热力图")
			if !found || heatmap.Bounds.H < 114 || heatmap.Bounds.Y+heatmap.Bounds.H > 680 {
				t.Errorf("年度热力图应充分利用可用高度 %+v", heatmap.Bounds)
			}
			month, ok := tt.Find("月度日历")
			if !ok || month.Y != tabs.Y || clickFailed(tt, "月度日历") {
				t.Fatal("月历应与统计概览并列")
			}
			tt.Advance(time.Second)
			if _, found := tt.Find("最常游玩时段"); found || clickFailed(tt, "统计概览") {
				t.Fatal("月历应独占内容区且可返回概览")
			}
			tt.Advance(time.Second)
			tt.Resize(1024, 631)
			tt.SetLocale("en")
			tt.Advance(time.Second)
			matrix, ok := tt.AccessByRole(ui.RoleGroup, "Yearly Activity Heatmap")
			if !ok || matrix.Bounds.Y+matrix.Bounds.H > 590 {
				t.Errorf("小窗热力图末行越过了内容区 %+v", matrix.Bounds)
			}
			for _, v := range tt.Texts() {
				if strings.Contains(v, "小时") || strings.Contains(v, "分钟") {
					t.Errorf("未翻译时长 %s", v)
					break
				}
			}
			tt.SetLocale("")
		}
		if _, ok := tt.Find(item.label); !ok {
			t.Error(item.label)
		}
	}
}

func TestStationUnusualEquipment(t *testing.T) {
	for _, items := range [][]state.CheckInCurtainItem{
		{{Core: true}, {Core: true}},
		{{Area: 1}, {Area: 3}},
		{{Area: 12}, {Area: 10}},
	} {
		m := gameDataFixtureModel()
		m.AccentFollow = false
		m.CheckIn.Role.Details.Characters[0].CurtainItems = items
		s := NewShell(m)
		defer s.Dispose()
		tt := ui.NewTester(s.View, 1024, 631)
		if clickFailed(tt, "游戏数据") || clickFailed(tt, "角色 合成角色") || clickFailed(tt, "02  "+gearCaption(items[1])+"  ") || s.Model.Station.Record.Piece != 1 {
			t.Fatalf("异形组合无法选中第二件装备 %v", items)
		}
	}
}

func renderStationLanguages(t *testing.T, tt *ui.Tester, out, name string) {
	if os.Getenv("ODDWARD_LOCALE_PREVIEW") == "" {
		return
	}
	defer tt.SetLocale("")
	save := func(suffix string) {
		tt.Advance(time.Second)
		tt.Frame()
		f, err := os.Create(filepath.Join(out, name+suffix+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, tag := range []string{"en", "ja", "ko", "zh-Hant", "zh-Hans"} {
		tt.SetLocale(tag)
		tt.Resize(1024, 631)
		save("-small-" + tag)
		tt.Resize(1280, 720)
		save("-" + tag)
	}
}

func TestStationNewsControls(t *testing.T) {
	for _, w := range []float32{1024, 1280} {
		m := normalFixture(state.ManagedReady)
		m.AccentFollow = false
		m.ReducedMotion = true
		s := NewShell(m)
		defer s.Dispose()
		s.Dispatch(state.Event{Kind: state.NewsRequested})
		s.Dispatch(state.Event{Kind: state.NewsLoaded, Token: s.Model.NewsRequest, Rows: state.ProjectNews(officialFeed()), Banners: projectedBannerFixture()})
		tt := ui.NewTester(s.View, w, 631)
		if clickFailed(tt, "下一张公告") || s.Model.NewsIndex != 1 || clickFailed(tt, "上一张公告") || s.Model.NewsIndex != 0 {
			t.Fatalf("公告切换不可用 %v", w)
		}
	}
}

func TestStationNetworkSections(t *testing.T) {
	m := gameDataFixtureModel()
	m.AccentFollow = false
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	for _, name := range []string{"启动器设置", "下载与网络"} {
		if clickFailed(tt, name) {
			t.Fatal(name)
		}
		tt.Advance(time.Second)
	}
	var last float32
	for _, label := range []string{"传输策略", "游戏期间", "代理与镜像", "暂存目录"} {
		box, ok := tt.Find(label)
		if !ok || box.Y <= last {
			t.Errorf("缺少自上而下的网络分区 %s %+v", label, box)
		}
		last = box.Y
	}
	if _, ok := tt.AccessByRole(ui.RoleTabList, "下载与网络"); ok || !tt.HasText("不限速") || !tt.HasText("更新与预下载") {
		t.Fatal("网络配置应全部位于同一页，预下载可不限速")
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "提前准备游戏文件"); !ok || sw.Checked {
		t.Fatal("缺少默认关闭的准备开关")
	}
	scrollNetworkTo(t, tt, "不限速")
	if s.Model.Station.GameLimitKiB != 0 || clickFailed(tt, "512 KiB/s") || s.Model.Station.GameLimitKiB != 512 || clickFailed(tt, "不限速") || s.Model.Station.GameLimitKiB != 0 {
		t.Fatal("预下载应能从默认不限速切到自选上限并取消")
	}
}

func TestStationDiagnostics(t *testing.T) {
	m := gameDataFixtureModel()
	m.AccentFollow = false
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	if clickFailed(tt, "启动器设置") {
		t.Fatal("设置不可达")
	}
	tt.Advance(time.Second)
	if !tt.HasText("启动器语言") || tt.HasText("诊断与反馈") {
		t.Error("常规设置标题或入口错误")
	}
	if clickFailed(tt, "外观") {
		t.Fatal("外观不可达")
	}
	tt.Advance(time.Second)
	if tt.HasText("主视觉光学主题") {
		t.Error("外观仍有取色说明卡")
	}
	if clickFailed(tt, "关于") {
		t.Fatal("关于不可达")
	}
	tt.Advance(time.Second)
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "参与匿名使用统计"); !ok || !sw.Disabled || sw.Checked || !tt.HasText("上报问题") {
		t.Error("未配置服务时应在关于显示关闭且禁用的统计开关及问题上报入口")
	}
	if !tt.HasText("版本、使用统计、问题上报与开源许可") {
		t.Error("关于摘要未说明统计和问题上报入口")
	}
	s.Dispatch(state.Event{Kind: state.StationReport, StationIndex: 2})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleAlertDialog, "上报问题"); !ok {
		t.Fatal("预览必须弹窗确认")
	}
	if btn, ok := tt.AccessByRole(ui.RoleButton, "确认提交"); !ok || !btn.Disabled {
		t.Fatal("没有服务时应禁用提交")
	}
	if !tt.HasText("当前构建未配置可用的统计服务。") {
		t.Fatal("需要说明禁用原因")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.Model.Station.ReportCode != "" || s.Model.Page != state.LauncherSettings || s.Model.SettingsSection != state.SettingsAbout {
		t.Fatal("取消报告应留在关于页")
	}

}

func TestStationManagementActions(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	m.AccentFollow = false
	m.Managed.Root = "D:/Games/NTE"
	m.Download.Preload = state.PreloadStateAvailable
	m.Overlay = state.GameSettings
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	tt.SetLocale("en")
	defer tt.SetLocale("")
	tt.Advance(time.Second)
	panel, _ := tt.AccessByRole(ui.RoleDialog, Localize("游戏设置"))
	edge := panel.Bounds.X + panel.Bounds.W*.56
	if locate, ok := tt.Find("Locate Game"); !ok || locate.X+locate.W > edge {
		t.Errorf("窄窗定位按钮应避开唱片 %+v", locate)
	}
	var right float32
	for _, name := range []string{"Open Install Folder", "Verify again", "Preload management"} {
		box, ok := tt.Find(name)
		if !ok || box.X < right || box.X+box.W > edge {
			t.Errorf("管理操作越界 %s %+v", name, box)
		}
		right = box.X + box.W
	}
	if clickFailed(tt, "Preload management") || s.Model.SettingsSection != state.SettingsNetwork || !s.Model.ShowMaintenance {
		t.Fatal("预下载入口未跳转到维护操作")
	}
	tt.Advance(time.Second)
	tt.Frame()
	box, ok := tt.Find(Localize("暂存目录"))
	if !ok || box.Y < 0 || box.Y+box.H > 631 {
		t.Errorf("暂存目录标题不在视口内 %+v", box)
	}
}

func TestStationGameSections(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	m.AccentFollow = false
	m.Managed.Root = "D:/Games/NTE"
	m.Overlay = state.GameSettings
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	tt.Advance(time.Second)
	panel, ok := tt.AccessByRole(ui.RoleDialog, "游戏设置")
	if !ok || panel.Bounds.Y < 30 || panel.Bounds.X < 80 || !near(panel.Bounds.X*2+panel.Bounds.W, 1280, 2) {
		t.Errorf("游戏设置必须是居中弹窗 %+v", panel.Bounds)
	}
	if b, ok := tt.Find("下载与网络"); !ok || b.Y >= panel.Bounds.Y+100 {
		t.Error("游戏管理标题栏缺少下载与网络入口")
	}
	if b, ok := tt.Find("定位游戏"); !ok || b.X+b.W > panel.Bounds.X+panel.Bounds.W*.56 {
		t.Errorf("定位按钮应在唱片左侧 %+v", b)
	}
	if tt.HasText("中文") || clickFailed(tt, "管理语音包") {
		t.Fatal("语音包列表应在二级页面显示")
	}
	tt.Advance(time.Second)
	if !tt.HasText("中文") {
		t.Errorf("未显示可用语音 open=%t, %v", s.Model.VoicePack.DetailsOpen, tt.Texts())
	}
	if tt.HasText("画质资源") || clickFailed(tt, "返回") {
		t.Fatal("语音包二级页面无法返回游戏管理")
	}
	if clickFailed(tt, "下载与网络") || s.Model.Page != state.LauncherSettings || s.Model.SettingsSection != state.SettingsNetwork || s.Model.ShowMaintenance {
		t.Fatal("下载与网络未打开传输策略")
	}
}

func TestStationAccountMenu(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	m.AccentFollow = false
	m.ReducedMotion = true
	s := NewShell(m)
	defer s.Dispose()
	s.HomeAccountUse = func(context.Context, string) error { return nil }
	tt := ui.NewTester(s.View, 1024, 631)
	if clickFailed(tt, "游戏账号") || !tt.HasText("还没有已保存的游戏账号") {
		t.Fatal("没有已保存账号时应能查看添加方式")
	}
	s.Dispatch(state.Event{Kind: state.HomeAccountsLoaded, Accounts: []state.SavedAccount{{ID: "a", Label: "星夜"}, {ID: "b", Label: "清晨"}}, Path: "a"})
	tt.Frame()
	if clickFailed(tt, "清晨") || s.Model.HomeAccounts.Current != "b" || s.Model.HomeAccounts.Open {
		t.Fatalf("账号切换失败 open=%t current=%s %v", s.Model.HomeAccounts.Open, s.Model.HomeAccounts.Current, tt.Texts())
	}
}

func TestStationStoragePopup(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	m.AccentFollow = false
	m.Managed.Root = "source"
	m.Overlay = state.GameSettings
	m.Library = state.LibraryState{Task: state.LibraryUsage, Completed: true, Source: m.Managed.Root}
	s := NewShell(m)
	defer s.Dispose()
	s.GameUsage = func(context.Context, string) ([5]int64, [5]int64, error) { return [5]int64{}, [5]int64{}, nil }
	tt := ui.NewTester(s.View, 1280, 720)
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "游戏存储占用"); !ok {
		t.Error("统计结果应独立显示")
	}
	s.Dispatch(state.Event{Kind: state.Dismiss})
	if s.Model.Overlay != state.GameSettings || s.Model.Library.Completed {
		t.Error("退出统计应返回游戏设置")
	}
}

func TestVoiceMenuClosePanel(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	m.AccentFollow = false
	m.Managed.Root = "source"
	m.ReducedMotion = true
	m.Overlay = state.GameSettings
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	if clickFailed(tt, "管理语音包") || clickFailed(tt, "关闭面板") || s.Model.Overlay != state.NoOverlay || s.Model.VoicePack.DetailsOpen {
		t.Fatal("关闭面板应同时退出语音包二级页面和游戏管理")
	}
}

func TestStationManagementArtwork(t *testing.T) {
	sample := func(withPoster bool) color.Color {
		m := normalFixture(state.ManagedReady)
		m.AccentFollow = false
		m.Managed.Root = "D:/Games/NTE"
		m.Overlay = state.GameSettings
		s := NewShell(m)
		defer s.Dispose()
		if withPoster {
			img := image.NewRGBA(image.Rect(0, 0, 32, 32))
			for y := range 32 {
				for x := range 32 {
					img.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
				}
			}
			s.Poster = ui.NewBitmap(img)
		}
		tt := ui.NewTester(s.View, 1280, 720)
		tt.Advance(time.Second)
		return tt.Image().At(940, 200)
	}
	if sample(true) != sample(false) {
		t.Fatal("游戏管理唱片被主视觉覆盖")
	}
}
