// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/gamemedia"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func gameDataFixtureModel() state.Model {
	m := normalFixture(state.ManagedReady)
	m.CheckIn = state.CheckInState{
		AccountID: "acct", RoleID: "218020980063", Loaded: true, Linked: true,
		StatusPhase: state.CheckStatusReady,
		Role: state.CheckInRole{
			RoleID: "218020980063", Name: "小小绫波丽", Server: "天空之城",
			Level: 61, WorldLevel: 12, Stamina: 187, StaminaMax: 240,
			CityStamina: 92, CityStaminaMax: 120, DayValue: 100, WeekRemain: 2,
			LoginDays: 128, CharCount: 24, Achievement: 512, AchievementTotal: 900,
			FetchedAt: time.Now(),
			Details: &state.CheckInDetails{
				Areas: []state.CheckInArea{{ID: "area-1", Name: "新港", Progress: 12, Total: 30}},
				Characters: []state.CheckInCharacter{{
					ID: "1019", Name: "合成角色", ElementType: "CHARACTER_ELEMENT_TYPE_PSYCHE",
					Quality: "ITEM_QUALITY_ORANGE", Level: 40, MixLevel: 3, Likeability: 7, Awaken: 2,
				}},
				RealEstate: state.CheckInCollection{Own: 3, Total: 9, ShowName: "小屋"},
				Vehicle:    state.CheckInCollection{Own: 2, Total: 5, ShowName: "载具"},
			},
		},
	}
	return m
}

func TestGameDataFullAvatar(t *testing.T) {
	for _, follow := range []bool{false, true} {
		t.Run(map[bool]string{false: "radio", true: "follow"}[follow], func(t *testing.T) {
			m := gameDataFixtureModel()
			m.AccentFollow = follow
			m.Page = state.GameData
			m.CheckIn.Role.Details.Characters = append(m.CheckIn.Role.Details.Characters, state.CheckInCharacter{ID: "1004", Name: "安魂曲"})
			s := NewShell(m)
			defer s.Dispose()
			s.WishImages = gameDataMapImageSource{images: map[string][]byte{"1004": bannerTestImage(t, 256, 256, false, color.RGBA{200, 120, 70, 255})}}
			s.wishIcons.remember("1004", ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 96, 96))))
			tt := ui.NewTester(s.View, 1280, 720)
			waitCheckIn(t, tt, func() bool {
				img := s.wishIcons.cache[portraitKeyPrefix+"1004"]
				if img == nil {
					return false
				}
				w, h := img.Size()
				return w == 256 && h == 256
			})
			if img := s.gameDataProjection().Image("1004"); img != s.wishIcons.cache[portraitKeyPrefix+"1004"] {
				t.Fatal("数据页未使用高清头像")
			}
			if w, h := s.wishIcon("1004").Size(); w != 96 || h != 96 {
				t.Fatal("抽卡缩略图缓存被覆盖")
			}
		})
	}
}

func TestGameDataPageShowsRoleHomeDetails(t *testing.T) {
	s := NewShell(gameDataFixtureModel())
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	if err := tt.Click("游戏数据"); err != nil || s.Model.Page != state.GameData {
		t.Fatalf("game data page unreachable: %v page=%v", err, s.Model.Page)
	}
	tt.Frame()
	for _, want := range []string{"游戏数据", "角色概览", "角色收集", "区域探索", "房产与载具", "合成角色", "新港", "小屋", "载具"} {
		if !tt.HasText(want) {
			t.Fatalf("game data page missing %q", want)
		}
	}
}

func TestGameDataCharacterAvatarsLoadAndFallback(t *testing.T) {
	// Without an image source, each character entry still exposes a clean fallback avatar.
	s := NewShell(gameDataFixtureModel())
	tt := ui.NewTester(s.View, 1280, 720)
	if err := tt.Click("游戏数据"); err != nil || s.Model.Page != state.GameData {
		t.Fatalf("game data page unreachable: %v page=%v", err, s.Model.Page)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleImage, "合成角色，头像不可用"); !ok {
		t.Fatal("missing character avatar fallback image when no image source is wired")
	}
	s.Dispose()

	// 封面立绘与头像可能并发加载。只提供头像，确认立绘缺失时也能替换占位图。
	s = NewShell(gameDataFixtureModel())
	defer s.Dispose()
	s.WishImages = gameDataMapImageSource{images: map[string][]byte{
		"1019": bannerTestImage(t, 48, 48, false, color.RGBA{220, 140, 70, 255}),
	}}
	tt = ui.NewTester(s.View, 1280, 720)
	if err := tt.Click("游戏数据"); err != nil || s.Model.Page != state.GameData {
		t.Fatalf("game data page unreachable: %v page=%v", err, s.Model.Page)
	}
	tt.Frame()
	waitCheckIn(t, tt, func() bool {
		return s.wishIcons.cache[portraitKeyPrefix+"1019"] != nil
	})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleImage, "合成角色，头像不可用"); ok {
		t.Fatal("fallback placeholder remained visible after character avatar loaded")
	}
	if _, ok := tt.AccessByRole(ui.RoleImage, "合成角色"); !ok {
		t.Fatal("loaded character avatar label missing")
	}
	if err := tt.Click("主页"); err != nil {
		t.Fatalf("could not leave game data page: %v", err)
	}
	tt.Frame()
	if s.wishIconsEnabled() {
		t.Fatal("icon loader stayed enabled after leaving game data page")
	}
}

type gameDataMapImageSource struct {
	images map[string][]byte
}

func (m gameDataMapImageSource) Image(_ context.Context, id string) ([]byte, error) {
	if data, ok := m.images[id]; ok {
		return data, nil
	}
	return nil, gamemedia.ErrNotFound
}

func TestGameDataCharacterRosterDrainsTailQueueWithPartialMissing(t *testing.T) {
	m := gameDataFixtureModel()
	m.CheckIn.Role.Details.Characters = []state.CheckInCharacter{
		{ID: "1001", Name: "零", ElementType: "CHARACTER_ELEMENT_TYPE_COSMOS", Quality: "ITEM_QUALITY_ORANGE", Level: 60},
		{ID: "1002", Name: "薄荷", ElementType: "CHARACTER_ELEMENT_TYPE_NATURE", Quality: "ITEM_QUALITY_ORANGE", Level: 60},
		{ID: "1003", Name: "早雾", ElementType: "CHARACTER_ELEMENT_TYPE_PSYCHE", Quality: "ITEM_QUALITY_ORANGE", Level: 50},
		{ID: "1004", Name: "娜娜莉", ElementType: "CHARACTER_ELEMENT_TYPE_INCANTATION", Quality: "ITEM_QUALITY_ORANGE", Level: 50},
		{ID: "1005", Name: "阿德勒", ElementType: "CHARACTER_ELEMENT_TYPE_CHAOS", Quality: "ITEM_QUALITY_PURPLE", Level: 40},
		{ID: "1006", Name: "法帝娅", ElementType: "CHARACTER_ELEMENT_TYPE_LAKSHANA", Quality: "ITEM_QUALITY_PURPLE", Level: 40},
	}
	pngBytes := bannerTestImage(t, 48, 48, false, color.RGBA{120, 180, 220, 255})
	s := NewShell(m)
	defer s.Dispose()
	s.WishImages = gameDataMapImageSource{images: map[string][]byte{
		"1001": pngBytes,
		// 1002 intentionally missing (404) to prove one missing icon does not stall tail loads.
		"1003": pngBytes,
		"1004": pngBytes,
		"1005": pngBytes,
		"1006": pngBytes,
	}}
	tt := ui.NewTester(s.View, 1280, 720)
	if err := tt.Click("游戏数据"); err != nil || s.Model.Page != state.GameData {
		t.Fatalf("game data page unreachable: %v page=%v", err, s.Model.Page)
	}
	waitCheckIn(t, tt, func() bool {
		for _, id := range []string{"1001", "1003", "1004", "1005", "1006"} {
			if s.wishIcons.cache[portraitKeyPrefix+id] == nil {
				return false
			}
		}
		return true
	})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleImage, "薄荷，头像不可用"); !ok {
		t.Fatal("missing character portrait must keep fallback placeholder")
	}
	for _, loaded := range []string{"零", "早雾", "娜娜莉", "阿德勒", "法帝娅"} {
		if _, ok := tt.AccessByRole(ui.RoleImage, loaded+"，头像不可用"); ok {
			t.Fatalf("%q remained on fallback placeholder after avatar loaded", loaded)
		}
	}
}

func TestGameDataPageShowsCurtainScoresAndCorrectionNotes(t *testing.T) {
	m := gameDataFixtureModel()
	m.CheckIn.Role.CityStaminaAssumed = true
	m.CheckIn.Role.WeekRemainMissing = true
	m.CheckIn.Role.Details.CurtainReady = true
	m.CheckIn.Role.Details.Characters = []state.CheckInCharacter{
		{
			ID: "1019", Name: "评分角色", ElementType: "CHARACTER_ELEMENT_TYPE_PSYCHE",
			Quality: "ITEM_QUALITY_ORANGE", Level: 80,
			CurtainEquipped: true, CurtainScored: true,
			CurtainScore: 278.5, CurtainGrade: "SSS", CurtainCore: 124.4, CurtainPie: 154.1,
		},
		{ID: "1020", Name: "未评分角色", Quality: "ITEM_QUALITY_PURPLE", CurtainEquipped: true},
		{ID: "1021", Name: "未装备角色", Quality: "ITEM_QUALITY_BLUE"},
	}
	s := NewShell(m)
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	if err := tt.Click("游戏数据"); err != nil || s.Model.Page != state.GameData {
		t.Fatalf("game data page unreachable: %v page=%v", err, s.Model.Page)
	}
	tt.Frame()
	for _, want := range []string{
		"空幕 278.5 · SSS", "空幕 未评分",
		"异环工坊",
		"都市活力为周重置字段", "周本剩余来自游戏存档",
	} {
		if !tt.HasText(want) {
			t.Fatalf("game data page missing %q", want)
		}
	}
}
