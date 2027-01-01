// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/gacha"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/uitext"
)

func init() {
	uitext.Register()
}

func TestLauncherLocales(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	m.AccentFollow = false
	m.ReducedMotion = true
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	defer tt.SetLocale("")
	for _, v := range []struct{ tag, launch, settings, lang string }{
		{"en", "Launch", "Launcher settings", "Launcher language"},
		{"ja", "ゲーム開始", "ランチャー設定", "ランチャーの言語"},
		{"ko", "게임 시작", "런처 설정", "런처 언어"},
		{"zh-Hant", "啟動遊戲", "啟動器設定", "啟動器語言"},
		{"zh-Hans", "启动游戏", "启动器设置", "启动器语言"},
	} {
		tt.SetLocale(v.tag)
		tt.Advance(time.Second)
		if _, ok := tt.AccessByRole(ui.RoleButton, v.launch); !ok {
			t.Fatalf("%s 缺少启动按钮 %v", v.tag, tt.Texts())
		}
		if clickFailed(tt, v.settings) || !tt.HasText(v.lang) {
			t.Fatalf("%s 语言设置不可达 %v", v.tag, tt.Texts())
		}
		s.Dispatch(state.Event{Kind: state.Navigate, Page: state.Home})
		tt.Frame()
	}
}

func TestLanguagePickerDispatch(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	m.Page = state.LauncherSettings
	m.ReducedMotion = true
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	tt.SetSystemMenus(true)
	changed := "unset"
	s.SetLanguage = func(tag string) { changed = tag }
	if clickFailed(tt, "启动器语言 · 跟随系统") {
		t.Fatal("无法打开语言菜单")
	}
	if err := tt.ChooseMenuItem("日本語"); err != nil {
		t.Fatal(err)
	}
	if changed != "ja" || s.Model.Station.Language != "ja" {
		t.Fatalf("未应用选择 %q", changed)
	}
}

func TestTextFieldMenuFollowsLocale(t *testing.T) {
	s := NewShell(settled(state.Ready))
	defer s.Dispose()
	tt := ui.NewTester(func() {
		s.textField(ui.NewSignal("Oddward")).Label("名称")
	}, 400, 300)
	defer tt.Close()
	defer tt.SetLocale("")
	for _, tc := range []struct{ tag, paste string }{
		{"zh-Hans", "粘贴"}, {"zh-Hant", "貼上"}, {"ja", "ペースト"}, {"en", "Paste"},
	} {
		tt.SetLocale(tc.tag)
		if err := tt.RightClick("名称"); err != nil {
			t.Fatal(err)
		}
		if menu := tt.Menu(); !slices.Contains(menu, tc.paste) {
			t.Errorf("%s 输入框菜单缺少 %q，实际为 %q", tc.tag, tc.paste, menu)
		}
		tt.CloseMenu()
	}
}

func TestGameNameLocales(t *testing.T) {
	m := gameDataFixtureModel()
	m.AccentFollow = false
	m.ReducedMotion = true
	m.CheckIn.Role.Details.RealEstate.ShowName = "伊登公寓"
	m.CheckIn.Role.Details.Vehicle.ShowName = "热风"
	m.CheckIn.Role.Details.Areas[0].Name = "桥间地"
	ch := &m.CheckIn.Role.Details.Characters[0]
	ch.ID, ch.Name = "1004", "安魂曲"
	ch.Fork = state.CheckInCharacterFork{ID: "fork_wushoutieyu", Name: "焰魂狂飙"}
	ch.CurtainItems = []state.CheckInCurtainItem{{Core: true, ID: "psyche_orange", Name: "「恶魔之血：诅咒」"}}
	ch.CurtainEquipped = true
	ch.Fork.Properties = []state.CheckInCharacterProperty{{Name: "充能效率", Value: "5%"}}
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	defer tt.SetLocale("")
	catalog := gacha.Catalog{Items: map[string]gacha.Item{
		"1004":             {Name: "安魂曲角色卡"},
		"fork_wushoutieyu": {Name: "焰魂狂飙"},
		"9999":             {Name: "未发布角色"},
	}}
	for _, v := range []struct{ tag, cover, character, arc string }{
		{"en", "Nitsa", "Lacrimosa", "Raging Flames"},
		{"ja", "ニーシャ", "レクイエム", "炎魂ハリケーン"},
		{"ko", "니샤", "라크리모사", "염혼의 질주"},
		{"zh-Hant", "妮夏", "安魂曲", "焰魂狂飆"},
		{"zh-Hans", "妮夏", "安魂曲", "焰魂狂飙"},
	} {
		tt.SetLocale(v.tag)
		tt.Advance(time.Second)
		if uitext.EstateName("unknown", "自定义") != "自定义" || uitext.VehicleName("", "伊登公寓") != "伊登公寓" {
			t.Error("未知名称被误译")
		}
		if uitext.EstateName("BIGWORD_LL_1", "") != Localize("伊登公寓") || uitext.VehicleName("Vehicle043", "") != Localize("「热风」") {
			t.Error("展示编号没有解析到名称")
		}
		if uitext.EstateName("bigword_LL_1", "旧名称") != Localize("伊登公寓") || uitext.VehicleName("Vehicle012", "") != "Dominus S" {
			t.Error("应优先使用展示编号")
		}
		if !tt.HasText(v.cover) {
			t.Errorf("%s 封面缺少 %s", v.tag, v.cover)
		}
		for id, want := range map[string]string{"1004": v.character, "fork_wushoutieyu": v.arc, "9999": "未发布角色"} {
			if got, known := wishItemName(catalog, id); !known || got != want {
				t.Errorf("%s %s 得到 %s，期望 %s", v.tag, id, got, want)
			}
		}
		if got, known := wishItemName(catalog, "1019"); known || got != "1019" {
			t.Error("无目录记录应保留原始编号")
		}
	}
	tt.SetLocale("en")
	tt.Advance(time.Second)
	if clickFailed(tt, Localize("游戏数据")) {
		t.Fatal("游戏数据入口不可达")
	}
	for _, name := range []string{"Eden Apartments", "Sirocco"} {
		if !tt.HasText(Localize("当前展示 ") + name) {
			t.Errorf("未显示 %s", name)
		}
	}
	if !tt.HasText("Bridge Crossings") {
		t.Error("区域名称未翻译")
	}
	if clickFailed(tt, Localize("角色 ")+"Lacrimosa") {
		t.Fatal("本地化角色入口不可达")
	}
	for _, want := range []string{"Lacrimosa", "Raging Flames", "Devil's Blood: Curse", "Charge Efficiency"} {
		if !tt.HasText(want) {
			t.Errorf("档案缺少 %s", want)
		}
	}
	tt.SetLocale("ja")
	tt.Advance(time.Second)
	if !tt.HasText("レクイエム") || !tt.HasText("炎魂ハリケーン") || ch.Name != "安魂曲" || ch.Fork.Name != "焰魂狂飙" || ch.CurtainItems[0].Name != "「恶魔之血：诅咒」" {
		t.Error("切换语言后档案未刷新或改写了来源数据")
	}
}

func TestLocalizedStatusFeedback(t *testing.T) {
	s := NewShell(normalFixture(state.ManagedReady))
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1024, 631)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	var page checkInPageData
	page.Phase[0] = state.CheckInDone
	page.Detail[0] = "经验 +12 · 金币 +80"
	if got, _, _ := s.checkInDetailLine(page, 0); !strings.Contains(got, "EXP +12 · Coins +80") {
		t.Errorf("签到奖励未翻译 %q", got)
	}
	for source, want := range map[string]string{
		"官方资源清单缺少目标语言文件: 无效清单文件 音频/ko.pak":     "Invalid manifest file: 音频/ko.pak",
		"语音资源目录格式异常或无法解密: 资源 ko 缺少 Windows 文件": "Missing Windows file for ko",
		"语音资源路径不安全: 重复语音路径 abc":                "Duplicate voice path: abc",
		"磁盘空间不足，无法下载更新：需要 350 MB，可用 125 MB":    "Required: 350 MB · Available: 125 MB",
		"无法启动游戏：游戏或登录组件仍在运行，请先退出":              "Close the game and sign-in components first.",
		"游戏运行中，预下载限速上限为 512 KiB/s":             "512 KiB/s",
		"网络设置未保存：未知错误 abc":                     "Network settings not saved: 未知错误 abc",
		"自定义：服务器显示今日已签到":                       "自定义：服务器显示今日已签到",
	} {
		if got := versionDetail(source, ""); !strings.Contains(got, want) || (got == source && source != want) {
			t.Errorf("%s => %s", source, got)
		}
	}
	for _, source := range []string{"代理地址不能包含账号密码", "统计服务未确认接收", "服务器显示今日已签到", "游戏正在运行，无法删除当前进行中的记录", "磁盘空间不足，请释放空间后重试", "无法确认游戏进程状态，请稍后重试。"} {
		if Localize(source) == source {
			t.Error(source)
		}
	}
}
