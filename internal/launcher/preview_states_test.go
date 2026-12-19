// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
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

const previewCoverURL = "https://raw.githubusercontent.com/nerv-base/Oddward/v0.4.1/docs/screenshots/oddward-v0.4.1-cover.png"

// previewUpdate is a launcher release fixture for review frames only.
func previewUpdate(phase state.UpdatePhase, downloaded int64) state.UpdateState {
	md := previewReleaseNotesMarkdown()
	return state.UpdateState{
		Phase:                phase,
		Current:              "0.4.0",
		Version:              "0.4.1",
		Published:            "2026-12-15T06:00:00Z",
		Notes:                "Oddward v0.4.1 游戏内活动叠加层、密码登录、塔吉多资讯与顺滑转场",
		Size:                 11 << 20,
		Downloaded:           downloaded,
		ShowNotesAfterUpdate: true,
		DialogMode:           state.UpdateDialogOffer,
		NotesFrom:            "0.4.0",
		NotesTo:              "0.4.1",
		NotesStatus:          state.UpdateNotesReady,
		NotesMarkdown:        md,
		NotesSource:          "github-api",
		NotesVersions:        1,
	}
}

func previewReleaseNotesMarkdown() string {
	if raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "releases", "v0.4.1.md")); err == nil && len(raw) > 0 {
		return "# Oddward v0.4.1 — 游戏内活动叠加层、密码登录、塔吉多资讯与顺滑转场\n\n" + strings.TrimSpace(string(raw))
	}
	return "# Oddward v0.4.1\n\n![头图插画](" + previewCoverURL + ")\n\n## 这次更新了什么\n\n- **游戏内网页活动叠加层**：支持原生无痕 WebView2 承载。\n- **原生密码登录**：支持手机号密码与老虎账号密码。"
}

func preloadPreviewUpdateCover(s *Shell) {
	if art, err := LoadArtwork(filepath.Join("..", "..", "docs", "screenshots", "oddward-v0.4.1-cover.png")); err == nil && art != nil {
		s.SetUpdateNotesImage(previewCoverURL, art)
	}
}

// TestRenderMockStateFrames renders one review frame per mock state (every
// launch flow, the announcement board states, overlays and the in-memory demo
// pages). Skipped unless ODDWARD_STATES_OUT names an output directory under
// ignored artifacts/. Frames are review material only.
// previewCheckIn is a fully populated, linked check-in state with the numbers
// the status panel draws. Day is left empty so the first tick adopts the
// tester's day instead of rolling these fixtures away.
func previewCheckIn() state.CheckInState {
	stamp := time.Date(2026, 11, 17, 15, 27, 0, 0, time.Local)
	c := state.CheckInState{
		AccountID: "preview-account", RoleID: "100012345",
		Linked: true, Loaded: true, StatusPhase: state.CheckStatusReady,
		Role: state.CheckInRole{
			RoleID: "100012345", Name: "合成测试角色", Server: "天空之城",
			Level: 61, WorldLevel: 12,
			Stamina: 187, StaminaMax: 240,
			CityStamina: 92, CityStaminaMax: 120,
			DayValue: 100, WeekRemain: 2,
			LoginDays: 128, CharCount: 24,
			Achievement: 512, AchievementTotal: 900,
			FetchedAt: stamp,
		},
	}
	for k := 0; k < state.CheckInKinds; k++ {
		c.Known[k], c.Phase[k] = true, state.CheckInReady
	}
	return c
}

func TestRenderMockStateFrames(t *testing.T) {
	out := os.Getenv("ODDWARD_STATES_OUT")
	if out == "" {
		t.Skip("set ODDWARD_STATES_OUT to render mock state frames")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	still := os.Getenv("ODDWARD_BACKGROUND_STILL")
	load := func(s *Shell) {
		if art, err := LoadPoster("", still); err == nil {
			s.Poster, s.News = art, art
			if tone, ok := PosterAccent("", still); ok {
				s.Accent = tone
			}
		}
		if art, err := LoadArtwork(os.Getenv("ODDWARD_LOGO")); err == nil {
			s.Logo = art
		}
		if art, err := LoadArtwork(os.Getenv("ODDWARD_SLOGAN")); err == nil {
			s.Slogan = art
		}
	}
	loaded := func(s *Shell) {
		s.Dispatch(state.Event{Kind: state.NewsLoaded, Token: s.Model.NewsRequest, Rows: state.ProjectNews(officialFeed()), Banners: projectedBannerFixture()})
	}
	flow := func(f state.Flow, progress float64) func(*Shell, *ui.Tester) {
		return func(s *Shell, _ *ui.Tester) {
			loaded(s)
			s.Model.Flow, s.Model.Progress = f, progress
			if f == state.Failed {
				s.Model.Error = "演示失败：模拟连接中断；未发起网络请求或修改游戏文件。"
			}
		}
	}
	type frame struct {
		name  string
		setup func(*Shell, *ui.Tester)
	}
	frames := []frame{
		{"edition-install", func(s *Shell, _ *ui.Tester) {
			s.Model = normalFixture(state.ManagedReady)
			s.Model.ReducedMotion = true
			s.Model.Overlay = state.OverlayInstallPath
			s.Model.Download = state.DownloadState{Kind: state.DownloadInstall, InstallBranch: state.GameEditionHD, Phase: state.DownloadPreparing, Stage: state.StagePlanning, AwaitingConfirmation: true, Total: 45 << 30, Needed: 62 << 30, Free: 105 << 30}
		}},
		{"edition-settings", func(s *Shell, _ *ui.Tester) {
			s.Model = normalFixture(state.ManagedReady)
			s.Model.ReducedMotion = true
			s.Model.Overlay = state.GameSettings
			s.Model.Download.Branch = state.GameEditionFHD
			s.Model.Download.Current = "1.6.6"
		}},
		{"01-checking", flow(state.Checking, 0)},
		{"02-not-installed", flow(state.NotInstalled, 0)},
		{"03-update-available", flow(state.UpdateAvailable, 0)},
		{"04-downloading", func(s *Shell, tt *ui.Tester) {
			flow(state.Downloading, .43)(s, tt)
			s.Model.Transfer = state.Transfer{Downloaded: 6 << 30, Total: 14 << 30, Rate: 18 << 20}
		}},
		{"05-paused", func(s *Shell, tt *ui.Tester) {
			flow(state.Paused, .43)(s, tt)
			s.Model.Transfer = state.Transfer{Downloaded: 6 << 30, Total: 14 << 30}
		}},
		{"06-verifying", func(s *Shell, tt *ui.Tester) {
			flow(state.Verifying, .88)(s, tt)
			s.Model.Transfer = state.Transfer{Downloaded: 12 << 30, Total: 14 << 30, Rate: 420 << 20}
		}},
		{"06b-downloading-no-figures", flow(state.Downloading, .63)},
		{"07-ready", flow(state.Ready, 0)},
		{"08-launching", flow(state.Launching, 0)},
		{"09-running", flow(state.Running, 0)},
		{"10-failed", flow(state.Failed, 0)},
		{"11-news-pending", nil},
		{"12-news-unavailable", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.NewsFailed, Token: s.Model.NewsRequest, Message: "网络不可用"})
		}},
		{"13-news-activity-tab", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Dispatch(state.Event{Kind: state.SelectNewsTab, Index: 1})
		}},
		{"14-cta-hover", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			tt.Frame()
			if r, ok := tt.Find("启动游戏"); ok {
				tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			}
		}},
		{"15-media-console", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			tt.Frame()
			tt.Key(0, ui.KeyF6)
		}},
		{"16-settings", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
		}},
		{"16b-settings-appearance", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			s.selectSettingsSection(state.SettingsAppearance)
		}},
		{"16c-settings-files", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.DataDir = `C:\Users\Player\AppData\Roaming\Oddward`
			s.LocalDataDir = `C:\Users\Player\AppData\Local\Oddward`
			s.LogsDir = `C:\Users\Player\AppData\Local\Oddward\logs`
			s.OpenFolder = func(string) {}
			s.Model.Managed.Root = `D:\Games\NevernessToEverness`
			usage := state.StorageUsage{
				CoreBytes:  18<<20 + 400<<10,
				OtherBytes: 2 << 20,
				CacheBytes: [state.StorageCacheKinds]int64{
					64<<20 + 200<<10,
					38 << 20,
					12<<20 + 500<<10,
					5 << 20,
					1<<20 + 800<<10,
				},
				CacheFiles: [state.StorageCacheKinds]int{3, 146, 58, 19, 4},
			}
			s.StorageBackend = &fakeStorageBackend{usage: usage}
			s.Model.Storage = state.StorageState{
				Phase:  state.StorageReady,
				Loaded: true,
				Usage:  usage,
			}
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			s.selectSettingsSection(state.SettingsFiles)
		}},
		{"16d-settings-files-scrolled", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.DataDir = `C:\Users\Player\AppData\Roaming\Oddward`
			s.LocalDataDir = `C:\Users\Player\AppData\Local\Oddward`
			s.LogsDir = `C:\Users\Player\AppData\Local\Oddward\logs`
			s.OpenFolder = func(string) {}
			s.Model.Managed.Root = `D:\Games\NevernessToEverness`
			usage := state.StorageUsage{
				CoreBytes:  18<<20 + 400<<10,
				OtherBytes: 2 << 20,
				CacheBytes: [state.StorageCacheKinds]int64{
					64<<20 + 200<<10,
					38 << 20,
					12<<20 + 500<<10,
					5 << 20,
					1<<20 + 800<<10,
				},
				CacheFiles: [state.StorageCacheKinds]int{3, 146, 58, 19, 4},
			}
			s.StorageBackend = &fakeStorageBackend{usage: usage}
			s.Model.Storage = state.StorageState{
				Phase:  state.StorageReady,
				Loaded: true,
				Usage:  usage,
			}
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			s.selectSettingsSection(state.SettingsFiles)
			tt.Advance(time.Second)
			tt.Frame()
			tt.Scroll(ui.Point{X: 760, Y: 400}, 0, 520)
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
		}},
		{"16e-settings-tajiduo-linked", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Model.HomeAccounts.Count = 1
			s.Model.HomeAccounts.Current = "preview-account"
			s.Model.HomeAccounts.Accounts[0] = state.SavedAccount{ID: "preview-account", Label: "138****0000"}
			s.Model.Wish.Link = state.WishLinkState{
				AccountID:        "preview-account",
				RoleID:           "100012345",
				Phase:            state.WishLinked,
				AutoRecover:      true,
				AutoRecoverSaved: true,
				Keepalive:        true,
				KeepaliveSaved:   true,
			}
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			tt.Advance(time.Second)
			tt.Frame()
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 260)
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
		}},
		{"16f-settings-tajiduo-hc", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			tt.SetPreferences(ui.Preferences{HighContrast: true, ReduceTransparency: true, ReduceMotion: true})
			s.Model.HomeAccounts.Count = 1
			s.Model.HomeAccounts.Current = "preview-account"
			s.Model.HomeAccounts.Accounts[0] = state.SavedAccount{ID: "preview-account", Label: "138****0000"}
			s.Model.Wish.Link = state.WishLinkState{
				AccountID:        "preview-account",
				RoleID:           "100012345",
				Phase:            state.WishNeedsRelink,
				AutoRecover:      true,
				AutoRecoverSaved: true,
			}
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			tt.Advance(time.Second)
			tt.Frame()
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 260)
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
		}},
		{"17-scenarios", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.Scenarios})
		}},
		{"18-about", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.OpenURL = func(string) {}
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			s.selectSettingsSection(state.SettingsAbout)
		}},
		{"19-confirm-quit", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Model.Flow, s.Model.Progress = state.Downloading, .63
			s.Dispatch(state.Event{Kind: state.RequestQuit})
		}},
		{"20-wish-empty", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.WishAnalysis})
		}},
		{"21-wish-loading", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.WishAnalysis})
			s.Model.Wish = state.WishState{Phase: state.WishLoading}
		}},
		{"22-wish-ready", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.WishAnalysis})
			a := wishArchiveFixture()
			s.wish.archive, s.wish.stats, s.wish.roles = a, gacha.Statistics(a), []string{a.RoleID}
			s.WishLocation = time.FixedZone("preview-local", 8*60*60)
			s.Model.Wish = state.WishState{RoleID: a.RoleID, Phase: state.WishReady, NewCount: 6, ImportReported: true}
		}},
		{"23-wish-failed", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.WishAnalysis})
			s.Model.Wish = state.WishState{Phase: state.WishFailed, Failure: state.WishFailureIO}
		}},
		{"23b-wish-delete-confirm", func(s *Shell, _ *ui.Tester) {
			s.WishLocation = time.FixedZone("preview-local", 8*60*60)
			s.Model.Page = state.WishAnalysis
			a := wishArchiveFixture()
			s.wish.archive, s.wish.stats, s.wish.roles = a, gacha.Statistics(a), []string{a.RoleID}
			s.Model.Wish = state.WishState{RoleID: a.RoleID, Phase: state.WishReady, Confirm: state.WishConfirmation{Kind: state.WishConfirmDelete, RoleID: a.RoleID, Count: len(a.Records)}}
		}},
		{"22b-wish-linked", func(s *Shell, _ *ui.Tester) {
			s.Model.Page = state.WishAnalysis
			a := wishFeaturedArchiveFixture()
			s.wish.archive, s.wish.stats, s.wish.roles = a, gacha.Statistics(a), []string{a.RoleID}
			s.Model.Wish = state.WishState{RoleID: a.RoleID, Phase: state.WishReady, Link: state.WishLinkState{AccountID: "preview-account", Phase: state.WishLinked}}
			s.wishLink.status = "已关联塔吉多，点击更新记录获取 S 记录"
		}},
		{"35-wish-link-notice", func(s *Shell, _ *ui.Tester) {
			s.Model.Page = state.WishAnalysis
			s.Model.Wish.Link = state.WishLinkState{AccountID: "preview-account", Phase: state.WishLinking, Step: state.WishLinkNotice}
		}},
		{"36-wish-link-phone", func(s *Shell, _ *ui.Tester) {
			s.Model.Page = state.WishAnalysis
			s.Model.Wish.Link = state.WishLinkState{AccountID: "preview-account", Phase: state.WishLinking, Step: state.WishLinkPhone, Agreed: true}
		}},
		{"37-wish-link-role", func(s *Shell, _ *ui.Tester) {
			s.Model.Page = state.WishAnalysis
			s.Model.Wish.Link = state.WishLinkState{AccountID: "preview-account", Phase: state.WishLinking, Step: state.WishLinkRole, Agreed: true}
			s.wishLink.roles = []WishLinkRole{{ID: "123456", Name: "合成测试角色", Bound: true}, {ID: "654321", Name: "另一个合成角色"}}
		}},
		{"24-checkin-unlinked", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.CheckIn})
			c := previewCheckIn()
			c.Linked, c.RoleID, c.StatusPhase = false, "", state.CheckStatusIdle
			for k := 0; k < state.CheckInKinds; k++ {
				c.Known[k], c.Phase[k] = false, state.CheckInUnlinked
			}
			s.Model.CheckIn = c
		}},
		{"24b-checkin-ready", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.CheckIn})
			c := previewCheckIn()
			c.Auto[0] = true
			s.Model.CheckIn = c
		}},
		{"24c-checkin-done", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.CheckIn})
			c := previewCheckIn()
			c.Auto[0], c.Auto[1] = true, true
			for k := 0; k < state.CheckInKinds; k++ {
				c.Signed[k], c.Phase[k] = true, state.CheckInDone
				c.At[k] = time.Date(2026, 11, 17, 15, 28, 0, 0, time.Local)
			}
			c.Result[0], c.Detail[0] = state.CheckResultSuccess, "本性像素 ×60"
			c.Result[1], c.Detail[1] = state.CheckResultAlready, "服务器显示今日已签到"
			s.Model.CheckIn = c
		}},
		{"24d-checkin-partial", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.CheckIn})
			c := previewCheckIn()
			c.Auto[0] = true
			c.Signed[0], c.Phase[0] = true, state.CheckInDone
			c.Result[0], c.Detail[0] = state.CheckResultSuccess, "本性像素 ×60"
			c.At[0] = time.Date(2026, 11, 17, 15, 28, 0, 0, time.Local)
			c.Phase[1], c.Result[1], c.Failure[1] = state.CheckInFailed, state.CheckResultFailed, state.CheckInFailureOffline
			c.Detail[1] = "网络连接失败，请稍后再试"
			s.Model.CheckIn = c
		}},
		{"24e-checkin-unknown", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.CheckIn})
			c := previewCheckIn()
			c.Phase[1], c.Result[1] = state.CheckInUnknown, state.CheckResultUnverified
			c.Detail[1] = "服务器称已签到，但状态未确认"
			s.Model.CheckIn = c
		}},
		{"24f-checkin-status-failed", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.CheckIn})
			c := previewCheckIn()
			c.StatusPhase, c.StatusFailure, c.Role = state.CheckStatusFailed, state.CheckInFailureOffline, state.CheckInRole{}
			s.Model.CheckIn = c
		}},
		{"24g-gamedata-ready", func(s *Shell, _ *ui.Tester) {
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.GameData})
			c := previewCheckIn()
			c.Role.Details = &state.CheckInDetails{
				CurtainReady: true,
				Areas: []state.CheckInArea{
					{ID: "area-1", Name: "新港", Progress: 24, Total: 30},
					{ID: "area-2", Name: "米格尔区", Progress: 18, Total: 25},
					{ID: "area-3", Name: "桥间地", Progress: 11, Total: 22},
					{ID: "area-4", Name: "旧城商业街", Progress: 20, Total: 20},
				},
				Characters: []state.CheckInCharacter{
					{ID: "1001", Name: "零", ElementType: "CHARACTER_ELEMENT_TYPE_COSMOS", Quality: "ITEM_QUALITY_ORANGE", Level: 60, MixLevel: 3, Likeability: 10, Awaken: 2,
						CurtainEquipped: true, CurtainScored: true, CurtainScore: 278.5, CurtainGrade: "SSS", CurtainCore: 124.4, CurtainPie: 154.1,
						CurtainItems: []state.CheckInCurtainItem{
							{ID: "cosmos_orange", Name: "「失落光芒」", Level: 20, Score: 124.4, Max: 150, Grade: "SSS", Core: true,
								MainProperties: []state.CheckInCurtainProperty{{ID: "critbase", Name: "暴击率", Value: "30%", Weight: 1, Highlight: true}},
								Properties: []state.CheckInCurtainProperty{
									{ID: "critdamagebase", Name: "暴击伤害", Value: "20%", Weight: 1, Highlight: true},
									{ID: "atkup", Name: "攻击力百分比", Value: "12.5%", Weight: 0.8, Highlight: true},
									{ID: "atkadd", Name: "攻击力", Value: "80", Weight: 0.25},
									{ID: "defadd", Name: "防御力", Value: "80"},
								}},
							{ID: "cell3_style3_1_orange", Name: "「静默回响」", Level: 20, Area: 3, Score: 24.6, Max: 30, Grade: "SSS",
								MainProperties: []state.CheckInCurtainProperty{{ID: "atkadd", Name: "攻击力", Value: "63"}},
								Properties: []state.CheckInCurtainProperty{
									{ID: "critbase", Name: "暴击率", Value: "3%", Weight: 1, Highlight: true},
									{ID: "critdamagebase", Name: "暴击伤害", Value: "6%", Weight: 1, Highlight: true},
									{ID: "atkup", Name: "攻击力百分比", Value: "5%", Weight: 0.8, Highlight: true},
									{ID: "defadd", Name: "防御力", Value: "24"},
								}},
							{ID: "cell2_style1_1_orange", Name: "「微光」", Level: 20, Area: 2, Score: 17.1, Max: 20, Grade: "ACE",
								MainProperties: []state.CheckInCurtainProperty{{ID: "atkadd", Name: "攻击力", Value: "42"}},
								Properties: []state.CheckInCurtainProperty{
									{ID: "critbase", Name: "暴击率", Value: "2%", Weight: 1, Highlight: true},
									{ID: "critdamagebase", Name: "暴击伤害", Value: "4%", Weight: 1, Highlight: true},
									{ID: "atkadd", Name: "攻击力", Value: "24", Weight: 0.25},
									{ID: "hpmaxup", Name: "生命值百分比", Value: "3.75%"},
								}},
						},
					},
					{ID: "1002", Name: "薄荷", ElementType: "CHARACTER_ELEMENT_TYPE_NATURE", Quality: "ITEM_QUALITY_ORANGE", Level: 60, MixLevel: 2, Likeability: 8, Awaken: 1,
						CurtainEquipped: true, CurtainScored: true, CurtainScore: 253.7, CurtainGrade: "SS", CurtainCore: 110.3, CurtainPie: 143.4},
					{ID: "1003", Name: "早雾", ElementType: "CHARACTER_ELEMENT_TYPE_PSYCHE", Quality: "ITEM_QUALITY_ORANGE", Level: 50, MixLevel: 1, Likeability: 7, Awaken: 1,
						CurtainEquipped: true, CurtainScored: true, CurtainScore: 220.4, CurtainGrade: "S", CurtainCore: 98.5, CurtainPie: 121.9},
					{ID: "1004", Name: "娜娜莉", ElementType: "CHARACTER_ELEMENT_TYPE_INCANTATION", Quality: "ITEM_QUALITY_ORANGE", Level: 50, MixLevel: 4, Likeability: 9, Awaken: 3,
						CurtainEquipped: true},
					{ID: "1005", Name: "阿德勒", ElementType: "CHARACTER_ELEMENT_TYPE_CHAOS", Quality: "ITEM_QUALITY_PURPLE", Level: 40, MixLevel: 2, Likeability: 6, Awaken: 4},
					{ID: "1006", Name: "法帝娅", ElementType: "CHARACTER_ELEMENT_TYPE_LAKSHANA", Quality: "ITEM_QUALITY_PURPLE", Level: 40, MixLevel: 1, Likeability: 5, Awaken: 2},
				},
				RealEstate: state.CheckInCollection{Own: 3, Total: 9, ShowName: "新港海景公寓"},
				Vehicle:    state.CheckInCollection{Own: 4, Total: 12, ShowName: "幻影 GT"},
			}
			s.Model.CheckIn = c
			for id, rgba := range map[string]color.RGBA{
				"1001": {235, 195, 110, 255},
				"1002": {105, 210, 165, 255},
				"1003": {125, 170, 240, 255},
				"1004": {225, 120, 150, 255},
				"1005": {170, 130, 235, 255},
			} {
				if pixels, err := decodeWishIcon(bannerTestImage(t, 48, 48, false, rgba)); err == nil {
					s.wishIcons.remember(id, ui.NewBitmap(pixels))
				}
			}
		}},
		{"24h-gamedata-curtain-detail", func(s *Shell, _ *ui.Tester) {
			setupCurtainDetailPreview(t, s)
		}},
		{"24i-gamedata-curtain-detail-hc", func(s *Shell, tt *ui.Tester) {
			tt.SetPreferences(ui.Preferences{HighContrast: true, ReduceTransparency: true, ReduceMotion: true})
			setupCurtainDetailPreview(t, s)
		}},
		{"26-update-pill", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			s.Model.Update = previewUpdate(state.SelfUpdateAvailable, 0)
		}},
		{"27-update-panel", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			preloadPreviewUpdateCover(s)
			s.OpenURL = func(string) {}
			s.Model.Update = previewUpdate(state.SelfUpdateAvailable, 0)
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails})
		}},
		{"27b-update-panel-scrolled", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			preloadPreviewUpdateCover(s)
			s.OpenURL = func(string) {}
			s.Model.Update = previewUpdate(state.SelfUpdateAvailable, 0)
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails})
			tt.Advance(time.Second)
			tt.Frame()
			tt.Scroll(ui.Point{X: 780, Y: 400}, 0, 460)
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
		}},
		{"28-update-downloading", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			preloadPreviewUpdateCover(s)
			s.OpenURL = func(string) {}
			s.Model.Update = previewUpdate(state.SelfUpdateDownloading, 7<<20)
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails})
		}},
		{"29-update-ready-blocked", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			preloadPreviewUpdateCover(s)
			s.OpenURL = func(string) {}
			s.Model.Flow = state.Running
			s.Model.Update = previewUpdate(state.SelfUpdateReady, 11<<20)
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails})
		}},
		{"29b-update-post-changelog", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			preloadPreviewUpdateCover(s)
			s.OpenURL = func(string) {}
			u := previewUpdate(state.SelfUpdateCurrent, 0)
			u.Current = "0.4.1"
			u.DialogMode = state.UpdateDialogChangelog
			u.NotesFrom = "0.3.3"
			u.NotesTo = "0.4.1"
			u.NotesIncludeHistory = false
			u.NotesVersions = 2
			s.Model.Update = u
			s.Model.Overlay = state.UpdateDetails
		}},
		{"29c-update-panel-hc", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			preloadPreviewUpdateCover(s)
			s.OpenURL = func(string) {}
			tt.SetPreferences(ui.Preferences{HighContrast: true, ReduceTransparency: true, ReduceMotion: true})
			s.Model.Update = previewUpdate(state.SelfUpdateAvailable, 0)
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails})
		}},
		{"30-settings-version", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			s.Model.Update = previewUpdate(state.SelfUpdateAvailable, 0)
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			s.selectSettingsSection(state.SettingsAbout)
		}},
		{"31-network", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			s.Model.Network = state.NetworkState{Proxy: state.ProxyCustom, ProxyURL: "socks5://127.0.0.1:7890", Mirror: true, MirrorPrefix: "https://gh-proxy.com/"}
			s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
			s.selectSettingsSection(state.SettingsNetwork)
		}},
		{"32-launch-notice", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			s.Model.NormalMode, s.Model.Managed = true, normalFixture(state.ManagedReady).Managed
			s.Model.Overlay = state.LaunchNotice
		}},
		{"33-component-preparing", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			s.Model.NormalMode, s.Model.Managed = true, normalFixture(state.ManagedPreparing).Managed
			s.Dispatch(state.Event{Kind: state.ManagedProgress, Token: s.Model.Managed.Request, Downloaded: 31 << 20, Total: 72 << 20, Message: "准备本地登录窗口"})
		}},
		{"34-component-running", func(s *Shell, _ *ui.Tester) {
			loaded(s)
			s.Model.NormalMode, s.Model.Managed = true, normalFixture(state.ManagedRunning).Managed
		}},
		{"35-normal-download", func(s *Shell, _ *ui.Tester) {
			s.Model = downloadFixture(state.DownloadRunning, state.StageNetwork)
			s.Model.Download.Downloaded, s.Model.Download.Total = 6<<30, 14<<30
			s.Model.Download.Rate, s.Model.Download.ETA = 18<<20, 435
			s.Model.HomeAccounts = state.HomeAccountsState{Count: 2, Current: "a", Accounts: [state.MaxHomeAccounts]state.SavedAccount{{ID: "a", Label: "138****0000"}, {ID: "b", Label: "夜航星"}}}
			loaded(s)
		}},
		{"37-normal-running", func(s *Shell, _ *ui.Tester) {
			s.Model = downloadFixture(state.DownloadIdle, state.StageIdle)
			s.Model.Flow = state.Running
			s.Model.Download.GameRunning = true
			s.Model.Download.GameSince = time.Now().Add(-95 * time.Second)
			s.Model.HomeAccounts = state.HomeAccountsState{Count: 1, Current: "a", Accounts: [state.MaxHomeAccounts]state.SavedAccount{{ID: "a", Label: "138****0000"}}}
			loaded(s)
		}},
		{"36-normal-accounts", func(s *Shell, _ *ui.Tester) {
			s.Model = downloadFixture(state.DownloadIdle, state.StageIdle)
			s.Model.HomeAccounts = state.HomeAccountsState{Count: 2, Current: "b", Open: true, Accounts: [state.MaxHomeAccounts]state.SavedAccount{{ID: "a", Label: "138****0000"}, {ID: "b", Label: "夜航星"}}}
			loaded(s)
		}},
		{"25-no-art", func(s *Shell, _ *ui.Tester) {
			s.Poster, s.Logo, s.Slogan, s.News, s.Accent = nil, nil, nil, nil, style.Color{}
			loaded(s)
		}},
		{"38-gallery-empty", func(s *Shell, _ *ui.Tester) {
			s.Model.Page = state.Gallery
			s.Model.Gallery.Initialized = true
			s.Model.Gallery.Phase = state.GalleryReady
		}},
		{"39-gallery-grid", func(s *Shell, _ *ui.Tester) {
			setupGalleryPreviewWall(s, state.GalleryViewCanvas)
		}},
		{"46-gallery-timeline", func(s *Shell, _ *ui.Tester) {
			setupGalleryPreviewWall(s, state.GalleryViewTimeline)
		}},
		{"40-gallery-viewer", func(s *Shell, _ *ui.Tester) {
			s.WishLocation = time.FixedZone("CST", 8*3600)
			s.Model.Page = state.Gallery
			s.Model.Gallery.Initialized = true
			s.Model.Gallery.Phase = state.GalleryReady
			s.Model.Gallery.TotalCount = 4
			s.Model.Gallery.PhotoCount = 4
			s.Model.Gallery.FilteredCount = 4
			s.Model.Gallery.CachedCount = 2
			s.Model.Gallery.ExportedCount = 1
			s.Model.Gallery.ArchivedCount = 1
			s.Model.Gallery.ViewerOpen = true
			s.Model.Gallery.ViewerID = 1
			assets := sampleGalleryAssets()
			assets[0].Favorited = true
			assets[0].Tags = []string{"海特洛", "霓虹"}
			s.gallery.assets = assets
			s.gallery.rowsRev++
			fb := newFakeGalleryBackend(s.gallery.assets...)
			s.GalleryBackend = fb
			px, _ := fb.DecodeOriginal(s.ctx, s.gallery.assets[0])
			s.gallery.images.viewerAssetID = 1
			s.gallery.images.viewerBitmap = ui.NewBitmap(px)
			s.gallery.images.viewerIsFull = true
		}},
		{"41-gallery-settings", func(s *Shell, _ *ui.Tester) {
			s.WishLocation = time.FixedZone("CST", 8*3600)
			s.Model.Page = state.Gallery
			s.Model.Gallery.Initialized = true
			s.Model.Gallery.Phase = state.GalleryReady
			s.Model.Gallery.SettingsOpen = true
			s.Model.Gallery.EffectiveArchive = `C:\Users\Player\Pictures\Oddward\Gallery`
			s.Model.Gallery.TotalCount = 5
			s.Model.Gallery.PhotoCount = 4
			s.Model.Gallery.VideoCount = 1
			s.Model.Gallery.FilteredCount = 5
			s.Model.Gallery.CachedCount = 13
			s.Model.Gallery.ExportedCount = 1
			s.Model.Gallery.ArchivedCount = 13
			s.Model.Gallery.ArchiveBytes = 18_500_000 + (48 << 20)
			s.Model.Gallery.ArchivePhotoCount = 12
			s.Model.Gallery.ArchivePhotoBytes = 18_500_000
			s.Model.Gallery.ArchiveVideoCount = 1
			s.Model.Gallery.ArchiveVideoBytes = 48 << 20
			s.Model.Gallery.ArchiveFreeBytes = 186 << 30
			s.Model.Gallery.ThumbCacheBytes = 68 << 20
			s.gallery.assets = sampleGalleryAssets()
			s.gallery.rowsRev++
			fb := newFakeGalleryBackend(s.gallery.assets...)
			s.GalleryBackend = fb
			for _, a := range s.gallery.assets {
				if !a.Invalid && a.Available {
					px, _, _ := fb.DecodeThumbnail(s.ctx, a, galleryThumbEdgeL1)
					s.gallery.images.remember(galleryThumbKey{assetID: a.ID, edge: galleryThumbEdgeL1}, ui.NewBitmap(px))
				}
			}
		}},
		{"42-gallery-settings-cache", func(s *Shell, _ *ui.Tester) {
			s.WishLocation = time.FixedZone("CST", 8*3600)
			s.Model.Page = state.Gallery
			s.Model.Gallery.Initialized = true
			s.Model.Gallery.Phase = state.GalleryReady
			s.Model.Gallery.SettingsOpen = true
			s.Model.Gallery.EffectiveArchive = `C:\Users\Player\Pictures\Oddward\Gallery`
			s.Model.Gallery.TotalCount = 4
			s.Model.Gallery.FilteredCount = 4
			s.Model.Gallery.CachedCount = 2
			s.Model.Gallery.ExportedCount = 1
			s.Model.Gallery.ArchivedCount = 1
			s.Model.Gallery.MissingCount = 3
			s.Model.Gallery.ArchiveBytes = 1_825_842
			s.Model.Gallery.ArchiveFreeBytes = 186 << 30
			s.Model.Gallery.ThumbCacheBytes = 68 << 20
			s.gallery.settingsTab = gallerySettingsTabCache
			s.gallery.assets = sampleGalleryAssets()
			s.gallery.rowsRev++
			fb := newFakeGalleryBackend(s.gallery.assets...)
			s.GalleryBackend = fb
			for _, a := range s.gallery.assets {
				if !a.Invalid && a.Available {
					px, _, _ := fb.DecodeThumbnail(s.ctx, a, galleryThumbEdgeL1)
					s.gallery.images.remember(galleryThumbKey{assetID: a.ID, edge: galleryThumbEdgeL1}, ui.NewBitmap(px))
				}
			}
		}},
		{"43-gallery-video-viewer", func(s *Shell, _ *ui.Tester) {
			s.WishLocation = time.FixedZone("CST", 8*3600)
			day1 := time.Date(2026, 11, 24, 16, 49, 20, 0, time.FixedZone("CST", 8*3600))
			vid := GalleryAsset{
				ID: 5, SHA256: "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
				MediaType: GalleryMediaVideo, MIMEType: "video/mp4", ByteSize: 48 << 20,
				Width: 1920, Height: 1080, DurationMS: 130_840, VideoCodec: "H.264", AudioCodec: "AAC",
				PosterPath: `D:\Games\NTE\Selfie\100001\FFMpeg\26_11_24_16_49_20_KeyFrame.jpg`,
				ModifiedAt: day1, DisplayTime: day1,
				FileName:    "26_11_24_16_49_0123456789abcdef.mp4",
				PrimaryPath: `D:\Games\NTE\Selfie\100001\FFMpeg\26_11_24_16_49_0123456789abcdef.mp4`,
				UIDs:        []string{"100001"}, HasCached: true, HasArchived: true, Available: true,
				Favorited: true, Tags: []string{"实机录屏", "夜景"},
			}
			s.Model.Page = state.Gallery
			s.Model.Gallery.Initialized = true
			s.Model.Gallery.Phase = state.GalleryReady
			s.Model.Gallery.TotalCount = 1
			s.Model.Gallery.VideoCount = 1
			s.Model.Gallery.FilteredCount = 1
			s.Model.Gallery.ViewerOpen = true
			s.Model.Gallery.ViewerID = 5
			s.gallery.assets = []GalleryAsset{vid}
			s.gallery.rowsRev++
			fb := newFakeGalleryBackend(vid)
			s.GalleryBackend = fb
			px, _, _ := fb.DecodeThumbnail(s.ctx, vid, galleryThumbEdgeL1)
			s.gallery.images.remember(galleryThumbKey{assetID: 5, edge: galleryThumbEdgeL1}, ui.NewBitmap(px))
		}},
		{"44-gallery-album-modal", func(s *Shell, _ *ui.Tester) {
			s.WishLocation = time.FixedZone("CST", 8*3600)
			s.Model.Page = state.Gallery
			s.Model.Gallery.Initialized = true
			s.Model.Gallery.Phase = state.GalleryReady
			s.Model.Gallery.TotalCount = 4
			s.Model.Gallery.PhotoCount = 4
			s.Model.Gallery.FilteredCount = 4
			s.Model.Gallery.AlbumModalOpen = true
			s.Model.Gallery.AlbumModalAssetID = 1
			assets := sampleGalleryAssets()
			assets[0].AlbumIDs = []int64{1}
			s.gallery.assets = assets
			s.gallery.albums = []GalleryAlbum{
				{ID: 1, Name: "海特洛夜景", Count: 14},
				{ID: 2, Name: "城市雨天", Count: 8},
				{ID: 3, Name: "角色留影", Count: 21},
			}
			s.gallery.rowsRev++
			fb := newFakeGalleryBackend(assets...)
			s.GalleryBackend = fb
			for _, a := range assets {
				if !a.Invalid && a.Available {
					px, _, _ := fb.DecodeThumbnail(s.ctx, a, galleryThumbEdgeL1)
					s.gallery.images.remember(galleryThumbKey{assetID: a.ID, edge: galleryThumbEdgeL1}, ui.NewBitmap(px))
				}
			}
		}},
		{"45-gallery-tag-modal", func(s *Shell, _ *ui.Tester) {
			s.WishLocation = time.FixedZone("CST", 8*3600)
			s.Model.Page = state.Gallery
			s.Model.Gallery.Initialized = true
			s.Model.Gallery.Phase = state.GalleryReady
			s.Model.Gallery.TotalCount = 4
			s.Model.Gallery.PhotoCount = 4
			s.Model.Gallery.FilteredCount = 4
			s.Model.Gallery.TagModalOpen = true
			s.Model.Gallery.TagModalAssetID = 1
			assets := sampleGalleryAssets()
			assets[0].Tags = []string{"海特洛", "霓虹"}
			s.gallery.assets = assets
			s.gallery.tags = []GalleryTag{
				{ID: 1, Name: "海特洛", Count: 12},
				{ID: 2, Name: "霓虹", Count: 7},
				{ID: 3, Name: "实机录屏", Count: 3},
				{ID: 4, Name: "街拍", Count: 9},
			}
			s.gallery.rowsRev++
			fb := newFakeGalleryBackend(assets...)
			s.GalleryBackend = fb
			for _, a := range assets {
				if !a.Invalid && a.Available {
					px, _, _ := fb.DecodeThumbnail(s.ctx, a, galleryThumbEdgeL1)
					s.gallery.images.remember(galleryThumbKey{assetID: a.ID, edge: galleryThumbEdgeL1}, ui.NewBitmap(px))
				}
			}
		}},
		{"47-playtime-home-popover", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Model.NormalMode = true
			s.Model.Managed.Phase = state.ManagedReady
			s.Model.Managed.Root = `D:\Games\NTE`
			s.Model.CheckIn = previewCheckIn()
			s.Model.HomeAccounts.Count = 1
			s.Model.HomeAccounts.Current = "preview-acc"
			s.Model.HomeAccounts.Accounts[0] = state.SavedAccount{ID: "preview-acc", Label: "138****8888"}
			now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
			s.now = now
			s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(now, false))
			tt.Advance(20 * time.Millisecond)
			_ = tt.Click("查看游戏时长")
			tt.Advance(200 * time.Millisecond)
		}},
		{"48-playtime-home-running", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Model.NormalMode = true
			s.Model.Managed.Phase = state.ManagedRunning
			s.Model.Managed.Root = `D:\Games\NTE`
			s.Model.CheckIn = previewCheckIn()
			now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
			s.now = now
			s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(now, true))
			tt.Advance(20 * time.Millisecond)
		}},
		{"49-playtime-dialog-overview-heatmap", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Model.NormalMode = true
			s.Model.Managed.Phase = state.ManagedReady
			s.Model.Managed.Root = `D:\Games\NTE`
			now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
			s.now = now
			s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(now, true))
			s.Model.Overlay = state.OverlayPlayTime
			s.Model.PlayTime.SelectedYear = 2026
			s.Model.PlayTime.SelectedMonth = 12
			s.Model.PlayTime.SelectedDate = "2026-12-15"
			s.markDirty(dirtyAll)
			tt.Advance(220 * time.Millisecond)
		}},
		{"50-playtime-dialog-overview-calendar", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Model.NormalMode = true
			s.Model.Managed.Phase = state.ManagedReady
			s.Model.Managed.Root = `D:\Games\NTE`
			now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
			s.now = now
			s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(now, false))
			s.Model.Overlay = state.OverlayPlayTime
			s.Model.PlayTime.ChartRange = state.PlayTimeRange30Days
			s.Model.PlayTime.CalendarMode = state.PlayTimeCalMonth
			s.Model.PlayTime.SelectedYear = 2026
			s.Model.PlayTime.SelectedMonth = 12
			s.Model.PlayTime.SelectedDate = "2026-12-15"
			s.markDirty(dirtyAll)
			tt.Advance(220 * time.Millisecond)
		}},
		{"51-playtime-dialog-records", func(s *Shell, tt *ui.Tester) {
			loaded(s)
			s.Model.NormalMode = true
			s.Model.Managed.Phase = state.ManagedReady
			s.Model.Managed.Root = `D:\Games\NTE`
			now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
			s.now = now
			s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(now, true))
			s.Model.Overlay = state.OverlayPlayTime
			s.Model.PlayTime.Tab = state.PlayTimeTabRecords
			s.Model.PlayTime.ConfirmDeleteID = 103
			s.markDirty(dirtyAll)
			tt.Advance(220 * time.Millisecond)
		}},
	}
	only := os.Getenv("ODDWARD_STATES_ONLY")
	for _, f := range frames {
		if only != "" && !strings.HasPrefix(f.name, only) {
			continue
		}
		m := settled(state.Ready)
		m.ReducedMotion = true
		s := NewShell(m)
		load(s)
		tt := ui.NewTester(s.View, 1280, 720)
		if f.setup != nil {
			f.setup(s, tt)
			s.syncFormSignals()
			s.markDirty(dirtyAll)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		file, err := os.Create(filepath.Join(out, f.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, tt.Image()); err != nil {
			t.Fatal(err)
		}
		file.Close()
		s.Dispose()
	}
}

func setupGalleryPreviewWall(s *Shell, mode state.GalleryViewMode) {
	tz := time.FixedZone("CST", 8*3600)
	s.WishLocation = tz
	s.Model.Page = state.Gallery
	s.Model.Gallery.Initialized = true
	s.Model.Gallery.Phase = state.GalleryReady
	s.Model.Gallery.Watching = true
	s.Model.Gallery.ViewMode = mode

	day1 := time.Date(2026, 11, 24, 16, 52, 2, 0, tz)
	day2 := time.Date(2026, 11, 23, 21, 14, 0, 0, tz)
	assets := []GalleryAsset{
		{
			ID: 1, SHA256: "01aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			MIMEType: "image/png", ByteSize: 2_140_000, Width: 1920, Height: 1080,
			ModifiedAt: day1, DisplayTime: day1, FileName: "26_11_24_16_52_02.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_24_16_52_02.png`,
			UIDs:        []string{"100001"}, HasCached: true, HasArchived: true, Available: true,
			Favorited: true, Tags: []string{"海特洛", "霓虹"},
		},
		{
			ID: 2, SHA256: "02bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			MediaType: GalleryMediaVideo, MIMEType: "video/mp4", ByteSize: 48 << 20,
			Width: 1920, Height: 1080, DurationMS: 130_840, VideoCodec: "H.264", AudioCodec: "AAC",
			PosterPath: `D:\Games\NTE\Selfie\100001\FFMpeg\26_11_24_16_49_20_KeyFrame.jpg`,
			ModifiedAt: day1.Add(-3 * time.Minute), DisplayTime: day1.Add(-3 * time.Minute),
			FileName:    "26_11_24_16_49_0123.mp4",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\FFMpeg\26_11_24_16_49_0123.mp4`,
			UIDs:        []string{"100001"}, HasCached: true, HasArchived: true, Available: true,
			Favorited: true, Tags: []string{"实机录屏", "夜景"},
		},
		{
			ID: 3, SHA256: "03cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
			MIMEType: "image/png", ByteSize: 4_885_173, Width: 2642, Height: 1555,
			ModifiedAt: day1.Add(-8 * time.Minute), DisplayTime: day1.Add(-8 * time.Minute),
			FileName:    "26_11_24_16_44_20.png",
			PrimaryPath: `C:\Users\Player\Pictures\NevernessToEverness\26_11_24_16_44_20.png`,
			HasExported: true, Available: true, Tags: []string{"街拍"},
		},
		{
			ID: 4, SHA256: "04dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
			MIMEType: "image/png", ByteSize: 1_920_000, Width: 1280, Height: 720,
			ModifiedAt: day1.Add(-15 * time.Minute), DisplayTime: day1.Add(-15 * time.Minute),
			FileName:    "26_11_24_16_37_11.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_24_16_37_11.png`,
			UIDs:        []string{"100001"}, HasCached: true, HasArchived: true, Available: true,
		},
		{
			ID: 5, SHA256: "05eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
			MIMEType: "image/png", ByteSize: 2_310_000, Width: 1080, Height: 1440,
			ModifiedAt: day1.Add(-24 * time.Minute), DisplayTime: day1.Add(-24 * time.Minute),
			FileName:    "26_11_24_16_28_09.png",
			PrimaryPath: `D:\Games\NTE\Selfie\200002\ScreenShots\26_11_24_16_28_09.png`,
			UIDs:        []string{"200002"}, HasCached: true, Available: true, Favorited: true,
		},
		{
			ID: 6, SHA256: "06ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
			MIMEType: "image/png", ByteSize: 1_760_000, Width: 1920, Height: 1080,
			ModifiedAt: day1.Add(-38 * time.Minute), DisplayTime: day1.Add(-38 * time.Minute),
			FileName:    "26_11_24_16_14_55.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_24_16_14_55.png`,
			UIDs:        []string{"100001"}, HasCached: true, HasArchived: true, Available: true,
		},
		{
			ID: 7, SHA256: "07aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			MIMEType: "image/png", ByteSize: 2_480_000, Width: 1920, Height: 1080,
			ModifiedAt: day2, DisplayTime: day2, FileName: "26_11_23_21_14_00.png",
			PrimaryPath: `D:\Games\NTE\Selfie\200002\ScreenShots\26_11_23_21_14_00.png`,
			UIDs:        []string{"200002"}, HasCached: true, Available: true,
		},
		{
			ID: 8, SHA256: "08bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			MediaType: GalleryMediaVideo, MIMEType: "video/mp4", ByteSize: 32 << 20,
			Width: 1920, Height: 1080, DurationMS: 45_200, VideoCodec: "H.264", AudioCodec: "AAC",
			ModifiedAt: day2.Add(-6 * time.Minute), DisplayTime: day2.Add(-6 * time.Minute),
			FileName:    "26_11_23_21_08_12.mp4",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\FFMpeg\26_11_23_21_08_12.mp4`,
			UIDs:        []string{"100001"}, HasCached: true, Available: true,
		},
		{
			ID: 9, SHA256: "09cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
			MIMEType: "image/png", ByteSize: 3_120_000, Width: 2560, Height: 1440,
			ModifiedAt: day2.Add(-14 * time.Minute), DisplayTime: day2.Add(-14 * time.Minute),
			FileName:    "26_11_23_21_00_33.png",
			PrimaryPath: `C:\Users\Player\Pictures\NevernessToEverness\26_11_23_21_00_33.png`,
			HasExported: true, HasArchived: true, Available: true, Favorited: true,
		},
		{
			ID: 10, SHA256: "10dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
			MIMEType: "image/png", ByteSize: 1_890_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-22 * time.Minute), DisplayTime: day2.Add(-22 * time.Minute),
			FileName:    "26_11_23_20_52_19.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_23_20_52_19.png`,
			UIDs:        []string{"100001"}, HasCached: true, Available: true,
		},
		{
			ID: 11, SHA256: "11eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
			MIMEType: "image/png", ByteSize: 1_650_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-35 * time.Minute), DisplayTime: day2.Add(-35 * time.Minute),
			FileName:    "26_11_23_20_39_44.png",
			PrimaryPath: `D:\Games\NTE\Selfie\200002\ScreenShots\26_11_23_20_39_44.png`,
			UIDs:        []string{"200002"}, HasCached: true, HasArchived: true, Available: true,
		},
		{
			ID: 12, SHA256: "12ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
			MIMEType: "image/png", ByteSize: 2_050_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-48 * time.Minute), DisplayTime: day2.Add(-48 * time.Minute),
			FileName:    "26_11_23_20_26_10.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_23_20_26_10.png`,
			UIDs:        []string{"100001"}, HasCached: true, Available: true,
		},
		{
			ID: 13, SHA256: "13aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			MIMEType: "image/png", ByteSize: 2_210_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-55 * time.Minute), DisplayTime: day2.Add(-55 * time.Minute),
			FileName:    "26_11_23_20_19_05.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_23_20_19_05.png`,
			UIDs:        []string{"100001"}, HasCached: true, Available: true,
		},
		{
			ID: 14, SHA256: "14bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			MIMEType: "image/png", ByteSize: 1_940_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-64 * time.Minute), DisplayTime: day2.Add(-64 * time.Minute),
			FileName:    "26_11_23_20_10_42.png",
			PrimaryPath: `D:\Games\NTE\Selfie\200002\ScreenShots\26_11_23_20_10_42.png`,
			UIDs:        []string{"200002"}, HasCached: true, HasArchived: true, Available: true, Favorited: true,
		},
		{
			ID: 15, SHA256: "15cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
			MIMEType: "image/png", ByteSize: 1_880_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-75 * time.Minute), DisplayTime: day2.Add(-75 * time.Minute),
			FileName:    "26_11_23_19_59_11.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_23_19_59_11.png`,
			UIDs:        []string{"100001"}, HasCached: true, Available: true,
		},
		{
			ID: 16, SHA256: "16dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
			MIMEType: "image/png", ByteSize: 2_390_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-86 * time.Minute), DisplayTime: day2.Add(-86 * time.Minute),
			FileName:    "26_11_23_19_48_28.png",
			PrimaryPath: `D:\Games\NTE\Selfie\200002\ScreenShots\26_11_23_19_48_28.png`,
			UIDs:        []string{"200002"}, HasCached: true, Available: true,
		},
		{
			ID: 17, SHA256: "17eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
			MIMEType: "image/png", ByteSize: 2_540_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-98 * time.Minute), DisplayTime: day2.Add(-98 * time.Minute),
			FileName:    "26_11_23_19_36_14.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_23_19_36_14.png`,
			UIDs:        []string{"100001"}, HasCached: true, HasArchived: true, Available: true,
		},
		{
			ID: 18, SHA256: "18ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
			MIMEType: "image/png", ByteSize: 1_780_000, Width: 1920, Height: 1080,
			ModifiedAt: day2.Add(-112 * time.Minute), DisplayTime: day2.Add(-112 * time.Minute),
			FileName:    "26_11_23_19_22_03.png",
			PrimaryPath: `D:\Games\NTE\Selfie\100001\ScreenShots\26_11_23_19_22_03.png`,
			UIDs:        []string{"100001"}, HasCached: true, Available: true,
		},
	}
	s.Model.Gallery.TotalCount = len(assets)
	s.Model.Gallery.PhotoCount = 16
	s.Model.Gallery.VideoCount = 2
	s.Model.Gallery.FavoriteCount = 5
	s.Model.Gallery.FilteredCount = len(assets)
	s.Model.Gallery.CachedCount = 16
	s.Model.Gallery.ExportedCount = 2
	s.Model.Gallery.ArchivedCount = 8
	s.Model.Gallery.ArchiveBytes = 12_500_000 + (48 << 20)
	s.Model.Gallery.ArchivePhotoCount = 5
	s.Model.Gallery.ArchivePhotoBytes = 12_500_000
	s.Model.Gallery.ArchiveVideoCount = 1
	s.Model.Gallery.ArchiveVideoBytes = 48 << 20
	s.Model.Gallery.ArchiveFreeBytes = 186 << 30
	s.gallery.assets = assets
	s.gallery.uids = []string{"100001", "200002"}
	s.gallery.albums = []GalleryAlbum{{ID: 1, Name: "海特洛夜景", Count: 5}, {ID: 2, Name: "角色合影", Count: 3}}
	s.gallery.tags = []GalleryTag{{ID: 1, Name: "海特洛", Count: 4}, {ID: 2, Name: "夜景", Count: 3}, {ID: 3, Name: "霓虹", Count: 2}}
	s.gallery.hasUnknownUID = true
	s.gallery.rowsRev++
	fb := newFakeGalleryBackend(s.gallery.assets...)
	s.GalleryBackend = fb
	for _, a := range s.gallery.assets {
		if !a.Invalid && a.Available {
			px, _, _ := fb.DecodeThumbnail(s.ctx, a, galleryThumbEdgeL1)
			s.gallery.images.remember(galleryThumbKey{assetID: a.ID, edge: galleryThumbEdgeL1}, ui.NewBitmap(px))
		}
	}
}

func setupCurtainDetailPreview(t *testing.T, s *Shell) {
	t.Helper()
	s.Dispatch(state.Event{Kind: state.Navigate, Page: state.GameData})
	c := previewCheckIn()
	c.Role.Details = &state.CheckInDetails{
		CurtainReady: true,
		Areas: []state.CheckInArea{
			{ID: "area-1", Name: "新港", Progress: 24, Total: 30},
			{ID: "area-2", Name: "米格尔区", Progress: 18, Total: 25},
		},
		Characters: []state.CheckInCharacter{
			{ID: "1001", Name: "妮夏", ElementType: "CHARACTER_ELEMENT_TYPE_PSYCHE", Quality: "ITEM_QUALITY_ORANGE", Level: 80, MixLevel: 0, Likeability: 10, Awaken: 1,
				Properties: []state.CheckInCharacterProperty{
					{ID: "hpmax", Name: "生命值", Value: "24,507.2"},
					{ID: "atk", Name: "攻击力", Value: "2,394.2"},
					{ID: "def", Name: "防御力", Value: "975.8"},
					{ID: "critbase", Name: "暴击率", Value: "44.6%"},
					{ID: "critdamagebase", Name: "暴击伤害", Value: "102%"},
					{ID: "damageupall", Name: "通用伤害增强", Value: "14%"},
					{ID: "damageuppsychebase", Name: "魂属性异能伤害增强", Value: "0%"},
					{ID: "damageupmindbase", Name: "心灵伤害增强", Value: "37.5%"},
				},
				Fork: state.CheckInCharacterFork{
					ID: "fork_wushoutieyu", Name: "e8=Q#", Quality: "ITEM_QUALITY_ORANGE",
					Level: 70, MixLevel: 0,
				},
				CurtainEquipped: true, CurtainScored: true, CurtainScore: 253.7, CurtainGrade: "SS", CurtainCore: 103.3, CurtainPie: 150.4,
				CurtainItems: []state.CheckInCurtainItem{
					{ID: "psyche_orange", Name: "「静谧山庄」", Level: 20, Score: 103.3, Max: 150, Grade: "SS", Core: true,
						MainProperties: []state.CheckInCurtainProperty{{ID: "damageupmindbase", Name: "心灵伤害增强", Value: "37.5%", Weight: 1, Highlight: true}},
						Properties: []state.CheckInCurtainProperty{
							{ID: "hpmaxup", Name: "生命值百分比", Value: "12.5%", Weight: 0.8, Highlight: true},
							{ID: "atkup", Name: "攻击力百分比", Value: "12.5%", Weight: 0.2},
							{ID: "damageupall", Name: "通用伤害增强", Value: "10%", Weight: 1, Highlight: true},
							{ID: "critdamagebase", Name: "暴击伤害", Value: "20%", Weight: 1, Highlight: true},
						}},
					{ID: "cell2_style1_1_orange", Name: "II型驱动", Level: 20, Area: 2, Score: 10.8, Max: 20, Grade: "S",
						Properties: []state.CheckInCurtainProperty{
							{ID: "atkup", Name: "攻击力百分比", Value: "2.5%"},
							{ID: "critbase", Name: "暴击率", Value: "2%", Weight: 1, Highlight: true},
							{ID: "hpmaxup", Name: "生命值百分比", Value: "2.5%", Weight: 0.8, Highlight: true},
							{ID: "atkadd", Name: "攻击力", Value: "16"},
						}},
					{ID: "cell2_style1_1_orange", Name: "II型驱动", Level: 20, Area: 2, Score: 14.3, Max: 20, Grade: "SSS",
						Properties: []state.CheckInCurtainProperty{
							{ID: "unbalintensitybase", Name: "倾陷强度", Value: "12"},
							{ID: "critdamagebase", Name: "暴击伤害", Value: "4%", Weight: 1, Highlight: true},
							{ID: "critbase", Name: "暴击率", Value: "2%", Weight: 1, Highlight: true},
							{ID: "atkadd", Name: "攻击力", Value: "16"},
						}},
					{ID: "cell4_style2_1_orange", Name: "IV型驱动", Level: 20, Area: 4, Score: 31.1, Max: 40, Grade: "SSS",
						Properties: []state.CheckInCurtainProperty{
							{ID: "critbase", Name: "暴击率", Value: "4%", Weight: 1, Highlight: true},
							{ID: "atkup", Name: "攻击力百分比", Value: "5%"},
							{ID: "defup", Name: "防御力百分比", Value: "7%"},
							{ID: "critdamagebase", Name: "暴击伤害", Value: "8%", Weight: 1, Highlight: true},
						}},
					{ID: "cell4_style1_1_orange", Name: "IV型驱动", Level: 20, Area: 4, Score: 31.1, Max: 40, Grade: "SSS",
						Properties: []state.CheckInCurtainProperty{
							{ID: "atkup", Name: "攻击力百分比", Value: "5%"},
							{ID: "critdamagebase", Name: "暴击伤害", Value: "8%", Weight: 1, Highlight: true},
							{ID: "hpmaxup", Name: "生命值百分比", Value: "5%", Weight: 0.8, Highlight: true},
							{ID: "critbase", Name: "暴击率", Value: "4%", Weight: 1, Highlight: true},
						}},
					{ID: "cell2_style2_1_orange", Name: "II型驱动", Level: 20, Area: 2, Score: 15.2, Max: 20, Grade: "SSS",
						Properties: []state.CheckInCurtainProperty{
							{ID: "critbase", Name: "暴击率", Value: "2%", Weight: 1, Highlight: true},
							{ID: "atkup", Name: "攻击力百分比", Value: "2.5%"},
							{ID: "damageupall", Name: "通用伤害增强", Value: "2%", Weight: 1, Highlight: true},
							{ID: "atkadd", Name: "攻击力", Value: "16"},
						}},
					{ID: "cell2_style2_1_orange", Name: "II型驱动", Level: 20, Area: 2, Score: 13.7, Max: 20, Grade: "SS",
						Properties: []state.CheckInCurtainProperty{
							{ID: "critdamagebase", Name: "暴击伤害", Value: "4%", Weight: 1, Highlight: true},
							{ID: "hpmaxup", Name: "生命值百分比", Value: "2.5%", Weight: 0.8, Highlight: true},
							{ID: "defadd", Name: "防御力", Value: "24"},
							{ID: "atkadd", Name: "攻击力", Value: "16"},
						}},
					{ID: "cell4_style5_1_orange", Name: "IV型驱动", Level: 20, Area: 4, Score: 34.3, Max: 40, Grade: "ACE",
						Properties: []state.CheckInCurtainProperty{
							{ID: "critbase", Name: "暴击率", Value: "4%", Weight: 1, Highlight: true},
							{ID: "critdamagebase", Name: "暴击伤害", Value: "8%", Weight: 1, Highlight: true},
							{ID: "damageupall", Name: "通用伤害增强", Value: "4%", Weight: 1, Highlight: true},
							{ID: "atkadd", Name: "攻击力", Value: "32"},
						}},
				},
			},
			{ID: "1002", Name: "薄荷", ElementType: "CHARACTER_ELEMENT_TYPE_NATURE", Quality: "ITEM_QUALITY_ORANGE", Level: 60, MixLevel: 2, Likeability: 8, Awaken: 1,
				CurtainEquipped: true, CurtainScored: true, CurtainScore: 278.5, CurtainGrade: "SSS", CurtainCore: 124.4, CurtainPie: 154.1},
			{ID: "1003", Name: "早雾", ElementType: "CHARACTER_ELEMENT_TYPE_COSMOS", Quality: "ITEM_QUALITY_ORANGE", Level: 50, MixLevel: 1, Likeability: 7, Awaken: 1,
				CurtainEquipped: true, CurtainScored: true, CurtainScore: 220.4, CurtainGrade: "S", CurtainCore: 98.5, CurtainPie: 121.9},
			{ID: "1004", Name: "娜娜莉", ElementType: "CHARACTER_ELEMENT_TYPE_INCANTATION", Quality: "ITEM_QUALITY_ORANGE", Level: 50, MixLevel: 4, Likeability: 9, Awaken: 3,
				CurtainEquipped: true},
		},
		RealEstate: state.CheckInCollection{Own: 3, Total: 9, ShowName: "新港海景公寓"},
		Vehicle:    state.CheckInCollection{Own: 4, Total: 12, ShowName: "幻影 GT"},
	}
	c.CurtainDetailRoleID = "1001"
	s.Model.CheckIn = c
	for id, rgba := range map[string]color.RGBA{
		"1001": {125, 170, 240, 255},
		"1002": {105, 210, 165, 255},
		"1003": {235, 195, 110, 255},
		"1004": {225, 120, 150, 255},
	} {
		if pixels, err := decodeWishIcon(bannerTestImage(t, 64, 64, false, rgba)); err == nil {
			s.wishIcons.remember(id, ui.NewBitmap(pixels))
		}
	}
	// Synthetic transparent-background silhouette icons for previewing 角色立绘 & 空幕 & 弧盘 artwork.
	s.wishIcons.remember(gamemedia.DetailKey("1001"), ui.NewBitmap(syntheticCharacterBanner(color.RGBA{135, 168, 255, 255})))
	s.wishIcons.remember("fork_wushoutieyu", ui.NewBitmap(syntheticArcIcon(color.RGBA{255, 196, 98, 255})))
	s.wishIcons.remember(gamemedia.DriveKey("psyche_orange"), ui.NewBitmap(syntheticCoreIcon(color.RGBA{255, 194, 92, 255})))
	s.wishIcons.remember(gamemedia.DriveKey("cell2_style1_1_orange"), ui.NewBitmap(syntheticPolyominoIcon([][2]int{{0, 0}, {1, 0}}, color.RGBA{255, 198, 102, 255})))
	s.wishIcons.remember(gamemedia.DriveKey("cell2_style2_1_orange"), ui.NewBitmap(syntheticPolyominoIcon([][2]int{{0, 0}, {0, 1}}, color.RGBA{255, 198, 102, 255})))
	s.wishIcons.remember(gamemedia.DriveKey("cell4_style1_1_orange"), ui.NewBitmap(syntheticPolyominoIcon([][2]int{{0, 0}, {0, 1}, {0, 2}, {0, 3}}, color.RGBA{255, 176, 82, 255})))
	s.wishIcons.remember(gamemedia.DriveKey("cell4_style2_1_orange"), ui.NewBitmap(syntheticPolyominoIcon([][2]int{{0, 0}, {0, 1}, {1, 1}, {2, 1}}, color.RGBA{255, 186, 86, 255})))
	s.wishIcons.remember(gamemedia.DriveKey("cell4_style5_1_orange"), ui.NewBitmap(syntheticPolyominoIcon([][2]int{{0, 0}, {1, 0}, {2, 0}, {3, 0}}, color.RGBA{255, 194, 96, 255})))
	if dir := os.Getenv("ODDWARD_PREVIEW_CHAR_ASSETS_DIR"); dir != "" {
		loadOpt := func(key, file string, edge int) {
			if raw, err := os.ReadFile(filepath.Join(dir, file)); err == nil {
				if px, err := decodeWishIconAt(raw, edge); err == nil {
					s.wishIcons.remember(key, ui.NewBitmap(px))
				}
			}
		}
		loadOpt(gamemedia.DetailKey("1001"), "detail-1078.png", wishDetailDecodeEdge)
		loadOpt("1001", "avatar-1004.png", wishIconDecodeEdge)
		loadOpt("fork_wushoutieyu", "fork-fork_wushoutieyu.png", wishIconDecodeEdge)
		loadOpt(gamemedia.DriveKey("psyche_orange"), "drive-psyche_orange.png", wishIconDecodeEdge)
		loadOpt(gamemedia.DriveKey("cell2_style1_1_orange"), "drive-cell2_style1_1_orange.png", wishIconDecodeEdge)
		loadOpt(gamemedia.DriveKey("cell2_style2_1_orange"), "drive-cell2_style2_1_orange.png", wishIconDecodeEdge)
		loadOpt(gamemedia.DriveKey("cell4_style1_1_orange"), "drive-cell4_style1_1_orange.png", wishIconDecodeEdge)
		loadOpt(gamemedia.DriveKey("cell4_style2_1_orange"), "drive-cell4_style2_1_orange.png", wishIconDecodeEdge)
		loadOpt(gamemedia.DriveKey("cell4_style5_1_orange"), "drive-cell4_style5_1_orange.png", wishIconDecodeEdge)
	}
}

func syntheticCharacterBanner(accent color.RGBA) *image.RGBA {
	w, h := 512, 322
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			// Atmospheric studio backdrop gradient.
			r := uint8(24 + fx*28 + (1-fy)*22)
			g := uint8(26 + fx*22 + (1-fy)*18)
			b := uint8(38 + (1-fx)*26)
			// Soft golden key light halo behind silhouette.
			dx, dy := (fx-0.42)*1.6, fy-0.44
			d := dx*dx + dy*dy
			if d < 0.30 {
				glow := (1 - d/0.30) * 0.55
				r = uint8(min(255, float64(r)+float64(accent.R)*glow))
				g = uint8(min(255, float64(g)+float64(accent.G)*glow))
				b = uint8(min(255, float64(b)+float64(accent.B)*glow))
			}
			// Stylized editorial shoulder + head silhouette.
			hx, hy := (fx-0.44)*1.6, fy-0.36
			head := hx*hx+hy*hy < 0.032
			sx, sy := (fx-0.44)*1.1, fy-0.96
			shoulders := sy > -0.42 && sx*sx*1.4+sy*sy*0.9 < 0.22
			if head || shoulders {
				r = uint8(min(255, float64(r)*0.35+float64(accent.R)*0.22+32))
				g = uint8(min(255, float64(g)*0.35+float64(accent.G)*0.20+34))
				b = uint8(min(255, float64(b)*0.35+float64(accent.B)*0.18+46))
			}
			img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
		}
	}
	return img
}

func syntheticArcIcon(accent color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	cx, cy := 48, 48
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			dx, dy := x-cx, y-cy
			d2 := dx*dx + dy*dy
			if d2 <= 36*36 && d2 >= 24*24 {
				img.SetRGBA(x, y, accent)
			} else if d2 < 24*24 && d2 >= 10*10 {
				img.SetRGBA(x, y, color.RGBA{34, 38, 52, 235})
			} else if d2 < 10*10 && d2 >= 5*5 {
				img.SetRGBA(x, y, color.RGBA{240, 244, 250, 220})
			}
		}
	}
	return img
}

func syntheticCoreIcon(accent color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	body := color.RGBA{34, 38, 52, 255}
	rim := accent
	fillRect := func(x0, y0, x1, y1 int, col color.RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.SetRGBA(x, y, col)
			}
		}
	}
	fillRect(10, 18, 86, 78, rim)
	fillRect(13, 21, 83, 75, body)
	fillRect(18, 26, 78, 36, accent)
	fillRect(24, 44, 42, 62, color.RGBA{240, 244, 250, 220})
	fillRect(54, 44, 72, 62, color.RGBA{240, 244, 250, 220})
	fillRect(29, 49, 37, 57, body)
	fillRect(59, 49, 67, 57, body)
	return img
}

func syntheticPolyominoIcon(cells [][2]int, accent color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	maxX, maxY := 0, 0
	for _, c := range cells {
		if c[0] > maxX {
			maxX = c[0]
		}
		if c[1] > maxY {
			maxY = c[1]
		}
	}
	cols, rows := maxX+1, maxY+1
	step := 24
	totalW, totalH := cols*step, rows*step
	ox, oy := (96-totalW)/2, (96-totalH)/2
	inner := color.RGBA{uint8(int(accent.R) / 2), uint8(int(accent.G) / 2), uint8(int(accent.B) / 2), 235}
	for _, c := range cells {
		x0, y0 := ox+c[0]*step+2, oy+c[1]*step+2
		x1, y1 := x0+step-4, y0+step-4
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x < x0+2 || x >= x1-2 || y < y0+2 || y >= y1-2 {
					img.SetRGBA(x, y, accent)
				} else {
					img.SetRGBA(x, y, inner)
				}
			}
		}
	}
	return img
}
