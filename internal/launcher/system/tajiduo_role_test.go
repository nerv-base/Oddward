// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"context"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func roleHomeTestPayload(city, cityMax, dayValue int, week *int) map[string]any {
	payload := map[string]any{
		"userid": "9_42", "roleid": "123", "rolename": "合成测试角色",
		"serverid": "1001", "servername": "天空之城", "lev": 61, "worldlevel": 12,
		"staminaValue": 187, "staminaMaxValue": 240,
		"citystaminaValue": city, "citystaminaMaxValue": cityMax,
		"dayvalue": dayValue,
		"characters": []any{map[string]any{
			"id": "1019", "name": "合成角色", "alev": 40, "slev": 3, "likeabilitylev": 7,
			"awakenLev": 2, "elementType": "CHARACTER_ELEMENT_TYPE_PSYCHE", "quality": "ITEM_QUALITY_ORANGE",
		}},
	}
	if week != nil {
		payload["weekcopiesremainCnt"] = *week
	}
	return payload
}

func TestRoleStatusCorrectsWeeklyCityStaminaWithHistory(t *testing.T) {
	world := newCheckInWorld(t, true)
	world.now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.Local)
	ctx := context.Background()

	world.home = roleHomeTestPayload(0, 700, 0, nil)
	role, err := world.backend.RoleStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if role.CityStamina != 700 || !role.CityStaminaAssumed {
		t.Fatalf("first lazy zero = %d assumed=%v", role.CityStamina, role.CityStaminaAssumed)
	}
	if !role.WeekRemainMissing || role.WeekRemain != 0 {
		t.Fatalf("missing week copies = %d missing=%v", role.WeekRemain, role.WeekRemainMissing)
	}

	// An assumed-only history is not evidence of a real server value.
	role, err = world.backend.RoleStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if role.CityStamina != 700 || !role.CityStaminaAssumed {
		t.Fatalf("second lazy zero = %d assumed=%v", role.CityStamina, role.CityStaminaAssumed)
	}

	// A real positive reading this week means the server recomputed the field.
	world.home = roleHomeTestPayload(500, 700, 0, nil)
	role, err = world.backend.RoleStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if role.CityStamina != 500 || role.CityStaminaAssumed {
		t.Fatalf("real value = %d assumed=%v", role.CityStamina, role.CityStaminaAssumed)
	}

	// A later zero is now trusted because a real positive value was read after reset.
	world.home = roleHomeTestPayload(0, 700, 0, nil)
	role, err = world.backend.RoleStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if role.CityStamina != 0 || role.CityStaminaAssumed {
		t.Fatalf("trusted zero = %d assumed=%v", role.CityStamina, role.CityStaminaAssumed)
	}
}

func TestRoleStatusPreservesKnownZeroWeekCopiesAndLargeAreas(t *testing.T) {
	world := newCheckInWorld(t, true)
	zero := 0
	world.home = roleHomeTestPayload(92, 120, 100, &zero)
	world.home["areaProgress"] = []any{
		map[string]any{"id": "001", "name": "桥间地", "progress": 1618, "total": 1500},
	}
	role, err := world.backend.RoleStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if role.WeekRemainMissing || role.WeekRemain != 0 {
		t.Fatalf("known zero week copies = %d missing=%v", role.WeekRemain, role.WeekRemainMissing)
	}
	if role.Details == nil || len(role.Details.Areas) != 1 || role.Details.Areas[0].Progress != 1618 {
		t.Fatalf("areas = %+v", role.Details)
	}
}

func TestRoleStatusScoresCurtainAndFallsBackToCachedWeights(t *testing.T) {
	world := newCheckInWorld(t, true)
	world.now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.Local)
	ctx := context.Background()
	world.home = roleHomeTestPayload(92, 120, 100, nil)
	world.characters = []any{map[string]any{
		"id": "1019", "name": "合成角色", "alev": 40, "slev": 3,
		"likeabilitylev": 7, "awakenLev": 2,
		"elementType": "CHARACTER_ELEMENT_TYPE_PSYCHE", "quality": "ITEM_QUALITY_ORANGE",
		"suit": map[string]any{
			"id": "suit1", "suitActivateNum": 4,
			"core": []any{map[string]any{
				"id": "chaos_orange", "name": "卡带", "lev": 20,
				"mainProperties": []any{map[string]any{"id": "critbase", "name": "暴击率", "value": "30%"}},
				"properties": []any{
					map[string]any{"id": "critdamagebase", "name": "暴击伤害", "value": "20%"},
					map[string]any{"id": "atkup", "name": "攻击力百分比", "value": "10%"},
					map[string]any{"id": "atkadd", "name": "攻击力", "value": "80"},
					map[string]any{"id": "defadd", "name": "防御力", "value": "80"},
				},
			}},
			"pie": []any{map[string]any{
				"id": "cell2_style1_1_orange", "name": "驱动块", "lev": 20,
				"properties": []any{
					map[string]any{"id": "critbase", "name": "暴击率", "value": "2%"},
					map[string]any{"id": "critdamagebase", "name": "暴击伤害", "value": "4%"},
					map[string]any{"id": "atkup", "name": "攻击力百分比", "value": "5%"},
					map[string]any{"id": "atkadd", "name": "攻击力", "value": "24"},
				},
			}},
		},
	}}
	world.weightsBody = []byte(`{"code":200,"data":[{"itemId":"1019","name":"合成角色","weightConfig":{"weights":[
		{"key":"critbase","name":"暴击率","value":1,"highlight":true,"main_value":1},
		{"key":"critdamagebase","name":"暴击伤害","value":1,"highlight":true,"main_value":1},
		{"key":"atkup","name":"攻击力百分比","value":1,"highlight":true,"main_value":1},
		{"key":"atkadd","name":"攻击力","value":1,"highlight":true,"main_value":0},
		{"key":"defadd","name":"防御力","value":0,"highlight":false,"main_value":0}
	]}}]}`)
	world.backend.SetCurtainWeights(world.server.Client(), world.server.URL+"/weights")

	role, err := world.backend.RoleStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if role.Details == nil || !role.Details.CurtainReady {
		t.Fatalf("curtain not ready: %+v", role.Details)
	}
	if len(role.Details.Characters) != 1 {
		t.Fatalf("characters = %+v", role.Details.Characters)
	}
	ch := role.Details.Characters[0]
	if !ch.CurtainEquipped || !ch.CurtainScored {
		t.Fatalf("curtain flags = %+v", ch)
	}
	// Core: main 1*50 + sub 3/4*100 = 125. Pie: 4/4*2*10 = 20. Total 145.
	if ch.CurtainCore != 125 || ch.CurtainPie != 20 || ch.CurtainScore != 145 || ch.CurtainGrade != "D" {
		t.Fatalf("score = %+v", ch)
	}
	if len(ch.CurtainItems) != 2 || !ch.CurtainItems[0].Core || ch.CurtainItems[0].Name != "卡带" ||
		len(ch.CurtainItems[0].MainProperties) != 1 || ch.CurtainItems[0].MainProperties[0].Weight != 1 ||
		len(ch.CurtainItems[0].Properties) != 4 || ch.CurtainItems[0].Properties[0].Weight != 1 {
		t.Fatalf("curtain items = %+v", ch.CurtainItems)
	}

	// A restarted backend must use the persisted weight cache when the API is down.
	world.failWeights = true
	restarted := NewTajiduoBackend(world.db, world.store, world.backend.client, nil, nil)
	defer restarted.Close()
	restarted.SetCurtainWeights(world.server.Client(), world.server.URL+"/weights")
	role, err = restarted.RoleStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if role.Details == nil || !role.Details.CurtainReady || len(role.Details.Characters) != 1 ||
		!role.Details.Characters[0].CurtainScored || role.Details.Characters[0].CurtainScore != 145 {
		t.Fatalf("cached score = %+v", role.Details)
	}
}

func TestRoleStatusPopulatesCharacterPanelAndForkEvenWithoutWeights(t *testing.T) {
	world := newCheckInWorld(t, true)
	world.now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.Local)
	world.home = roleHomeTestPayload(92, 120, 100, nil)
	world.characters = []any{map[string]any{
		"id": "1019", "name": "合成角色", "alev": 60, "slev": 3,
		"likeabilitylev": 7, "awakenLev": 2,
		"elementType": "CHARACTER_ELEMENT_TYPE_PSYCHE", "quality": "ITEM_QUALITY_ORANGE",
		"properties": []any{
			map[string]any{"id": "hpmax", "name": "生命值", "value": "18420"},
			map[string]any{"id": "atk", "name": "攻击力", "value": "2680"},
		},
		"fork": map[string]any{
			"id": "fork_wushoutieyu", "name": "无首铁羽", "quality": "ITEM_QUALITY_ORANGE",
			"lev": 60, "slev": 2,
			"properties": []any{map[string]any{"id": "atk", "name": "攻击力", "value": "542"}},
		},
	}}
	world.failWeights = true
	world.backend.SetCurtainWeights(world.server.Client(), world.server.URL+"/weights")

	role, err := world.backend.RoleStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if role.Details == nil || len(role.Details.Characters) != 1 {
		t.Fatalf("details = %+v", role.Details)
	}
	if role.Details.CurtainReady {
		t.Fatal("curtain should stay unready when weights are unavailable")
	}
	ch := role.Details.Characters[0]
	if len(ch.Properties) != 2 || ch.Properties[0].Name != "生命值" || ch.Properties[1].Value != "2680" {
		t.Fatalf("properties = %+v", ch.Properties)
	}
	if ch.Fork.ID != "fork_wushoutieyu" || ch.Fork.Name != "无首铁羽" || ch.Fork.Level != 60 || ch.Fork.MixLevel != 2 {
		t.Fatalf("fork = %+v", ch.Fork)
	}
}

func TestRoleHistoryRetainsLastServerSample(t *testing.T) {
	b := newCheckInWorld(t, true).backend
	ctx := context.Background()
	sample := state.RoleHistorySample{FetchedAt: time.Unix(1700000000, 0), CityStamina: 256, CityStaminaMax: 700}
	b.saveRoleHistory(ctx, "test", "123", sample)
	sample.Assumed = true
	sample.CityStamina = 700
	for range roleHistoryLimit {
		sample.FetchedAt = sample.FetchedAt.Add(time.Minute)
		b.saveRoleHistory(ctx, "test", "123", sample)
	}
	if got := b.loadRoleHistory(ctx, "test", "123"); len(got) != 1 || got[0].CityStamina != 256 || got[0].Assumed {
		t.Fatalf("周重置后必须保留上次真实读数，现有 %d 条", len(got))
	}
}

func TestCurtainWeightsBackoffUsesExpiredCache(t *testing.T) {
	world := newCheckInWorld(t, true)
	ctx := context.Background()
	body := `{"code":200,"data":[{"itemId":"1019","weightConfig":{"weights":[{"key":"crit","value":1}]}}]}`
	if _, err := world.db.Exec(ctx, `INSERT INTO curtain_weight_cache(id,fetched_at,body) VALUES(1,?,?)`, time.Now().Add(-2*curtainWeightsTTL).UnixNano(), body); err != nil {
		t.Fatal(err)
	}
	world.failWeights = true
	world.backend.SetCurtainWeights(world.server.Client(), world.server.URL+"/weights")
	for range 2 {
		weights, ok := world.backend.loadCurtainWeights(ctx)
		if !ok || weights["1019"].Sub["crit"] != 1 {
			t.Fatal("权重源故障时应使用已有缓存")
		}
	}
	world.mu.Lock()
	defer world.mu.Unlock()
	if world.weightRequests != 1 {
		t.Fatalf("连续刷新发起了 %d 次权重请求", world.weightRequests)
	}
}
