// SPDX-License-Identifier: GPL-3.0-or-later
package tajiduo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func encode(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Error(err)
	}
}

func TestGameSignStateReadsServerAnswer(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/apihub/awapi/signin/state" || r.Method != http.MethodGet {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("gameId"); got != gameID {
			t.Errorf("gameId = %q", got)
		}
		if r.Header.Get("authorization") != "access-secret" || r.Header.Get("deviceid") == "" {
			t.Error("missing auth headers")
		}
		reply(w, map[string]any{"day": 17, "days": 16, "month": 11, "reSignCnt": 1, "todaySign": true})
	})
	st, err := c.GameSignState(context.Background(), testAccess())
	if err != nil {
		t.Fatal(err)
	}
	if st.Day != 17 || st.Days != 16 || st.Month != 11 || st.ReSignCnt != 1 || !st.TodaySign {
		t.Fatalf("state = %+v", st)
	}
}
func TestGameSignStateRejectsMissingFields(t *testing.T) {
	for name, data := range map[string]any{
		"no todaySign": map[string]any{"day": 1, "days": 1, "month": 1, "reSignCnt": 0},
		"no days":      map[string]any{"day": 1, "month": 1, "reSignCnt": 0, "todaySign": false},
		"day text":     map[string]any{"day": "1", "days": 1, "month": 1, "reSignCnt": 0, "todaySign": false},
		"day range":    map[string]any{"day": 32, "days": 1, "month": 1, "reSignCnt": 0, "todaySign": false},
	} {
		t.Run(name, func(t *testing.T) {
			c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, data) })
			if _, err := c.GameSignState(context.Background(), testAccess()); !errors.Is(err, ErrProtocolChanged) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
func TestGameSignSendsRoleAndDisambiguatesAlready(t *testing.T) {
	var calls atomic.Int32
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/apihub/awapi/sign" || r.Method != http.MethodPost {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		r.ParseForm()
		if r.Form.Get("roleId") != "123" || r.Form.Get("gameId") != gameID {
			t.Errorf("form = %v", r.Form)
		}
		encode(t, w, map[string]any{"code": 1001, "msg": "今日已签到，请勿重复签到"})
	})
	err := c.GameSign(context.Background(), testAccess())
	if !errors.Is(err, ErrAlreadySigned) {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
}
func TestGameSignSuccess(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		encode(t, w, map[string]any{"code": 0, "data": map[string]any{}})
	})
	if err := c.GameSign(context.Background(), testAccess()); err != nil {
		t.Fatal(err)
	}
}
func TestGameSignRejectsUnclassifiedBusinessCode(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		encode(t, w, map[string]any{"code": 2005, "msg": "系统繁忙"})
	})
	if err := c.GameSign(context.Background(), testAccess()); !errors.Is(err, ErrProtocolChanged) {
		t.Fatalf("err = %v", err)
	}
}
func TestGameSignAuthExpiryIsTyped(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		encode(t, w, map[string]any{"code": 401, "msg": "token expired"})
	})
	if err := c.GameSign(context.Background(), testAccess()); !errors.Is(err, ErrAuthExpired) {
		t.Fatalf("err = %v", err)
	}
}
func TestGameSignRequiresRole(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") })
	a := testAccess()
	a.RoleID = ""
	if err := c.GameSign(context.Background(), a); !errors.Is(err, ErrNoBoundRole) {
		t.Fatalf("err = %v", err)
	}
}
func TestCommunitySignStateReadsBareBoolean(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/apihub/api/getSignState" || r.URL.Query().Get("communityId") != communityID {
			t.Errorf("got %s %v", r.URL.Path, r.URL.Query())
		}
		reply(w, true)
	})
	signed, err := c.CommunitySignState(context.Background(), testAccess())
	if err != nil || !signed {
		t.Fatalf("signed=%v err=%v", signed, err)
	}
}
func TestCommunitySignStateRejectsObject(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"signed": true})
	})
	if _, err := c.CommunitySignState(context.Background(), testAccess()); !errors.Is(err, ErrProtocolChanged) {
		t.Fatalf("err = %v", err)
	}
}
func TestCommunitySignSendsCommunityAndReadsReward(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/apihub/api/signin" || r.Method != http.MethodPost {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		r.ParseForm()
		if r.Form.Get("communityId") != communityID {
			t.Errorf("communityId = %q", r.Form.Get("communityId"))
		}
		reply(w, map[string]any{"exp": 10, "goldCoin": 5})
	})
	rw, err := c.CommunitySign(context.Background(), testAccess())
	if err != nil {
		t.Fatal(err)
	}
	if !rw.Known || rw.Exp != 10 || rw.Coin != 5 {
		t.Fatalf("reward = %+v", rw)
	}
}
func TestCommunitySignAlreadySigned(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		encode(t, w, map[string]any{"code": 1002, "msg": "今天已经签到过了"})
	})
	if _, err := c.CommunitySign(context.Background(), testAccess()); !errors.Is(err, ErrAlreadySigned) {
		t.Fatalf("err = %v", err)
	}
}
func TestGameRewardsKeepTheirSlotPositions(t *testing.T) {
	cases := map[string]any{
		"list": []any{
			map[string]any{"icon": "a.png", "name": "金币", "num": 30},
			map[string]any{"icon": "", "name": "", "num": 0},
			map[string]any{"icon": "b.png", "name": "经验", "num": 5},
		},
		"wrapper": map[string]any{"rewards": []any{map[string]any{"name": "金币", "num": 30}}},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/apihub/awapi/sign/rewards" || r.URL.Query().Get("roleId") != "123" {
					t.Errorf("got %s %v", r.URL.Path, r.URL.Query())
				}
				reply(w, data)
			})
			got, err := c.GameRewards(context.Background(), testAccess())
			if err != nil {
				t.Fatal(err)
			}
			// The caller indexes this list by the day of the month, so an empty
			// slot has to keep its position instead of being dropped.
			if name == "list" {
				if len(got) != 3 {
					t.Fatalf("rewards = %+v, want one entry per server slot", got)
				}
				if got[0].Item != "金币" || got[0].Count != 30 || got[2].Item != "经验" || got[2].Count != 5 {
					t.Fatalf("rewards = %+v", got)
				}
			} else if len(got) != 1 || got[0].Item != "金币" || got[0].Count != 30 {
				t.Fatalf("rewards = %+v", got)
			}
		})
	}
}
func homePayload() map[string]any {
	return map[string]any{
		"userid": "9_42", "roleid": "123", "rolename": "夜莺", "serverid": "2001", "servername": "官服",
		"avatar": "https://example.invalid/a.png", "lev": 60, "worldlevel": 9, "tycoonLevel": 4,
		"roleloginDays": 88, "charidCnt": 27, "staminaValue": 240, "staminaMaxValue": 240,
		"citystaminaValue": 100, "citystaminaMaxValue": 160, "dayvalue": 100, "weekcopiesremainCnt": 2,
		"achieveProgress": map[string]any{"achievementCnt": 120, "total": 300},
		"areaProgress":    []any{}, "realestate": map[string]any{}, "vehicle": map[string]any{},
		"characters": []any{},
	}
}
func TestRoleHomeParsesStatus(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/apihub/awapi/yh/roleHome" || r.URL.Query().Get("roleId") != "123" {
			t.Errorf("got %s %v", r.URL.Path, r.URL.Query())
		}
		reply(w, homePayload())
	})
	home, err := c.RoleHome(context.Background(), testAccess())
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case home.RoleName != "夜莺" || home.ServerName != "官服":
		t.Errorf("identity = %+v", home)
	case home.Level != 60 || home.WorldLevel != 9 || home.TycoonLevel != 4:
		t.Errorf("levels = %+v", home)
	case home.Stamina != 240 || home.StaminaMax != 240:
		t.Errorf("stamina = %d/%d", home.Stamina, home.StaminaMax)
	case home.CityStamina != 100 || home.CityStaminaMax != 160:
		t.Errorf("city = %d/%d", home.CityStamina, home.CityStaminaMax)
	case home.DayValue != 100 || home.WeekCopiesRemain != 2 || !home.WeekCopiesKnown:
		t.Errorf("activity = %d week = %d known=%v", home.DayValue, home.WeekCopiesRemain, home.WeekCopiesKnown)
	case home.Achievement != 120 || home.AchievementTotal != 300:
		t.Errorf("achievements = %d/%d", home.Achievement, home.AchievementTotal)
	case !home.FetchedAt.Equal(testTime):
		t.Errorf("fetched = %v", home.FetchedAt)
	}
}
func TestRoleHomeTreatsAbsentZeroCountersAsZero(t *testing.T) {
	// Proto3 JSON omits scalar integer fields when their value is zero (for
	// example dayvalue before daily tasks, spent stamina/city stamina, or zero
	// remaining weekly clears). Missing zeroable counters must parse as 0,
	// while a present counter with a wrong type is still a protocol change.
	t.Run("zero dayvalue with live values", func(t *testing.T) {
		payload := homePayload()
		payload["staminaValue"] = 171
		payload["citystaminaValue"] = 700
		payload["citystaminaMaxValue"] = 700
		payload["weekcopiesremainCnt"] = 3
		delete(payload, "dayvalue")
		c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, payload) })
		home, err := c.RoleHome(context.Background(), testAccess())
		if err != nil {
			t.Fatalf("absent dayvalue rejected: %v", err)
		}
		if home.Stamina != 171 || home.CityStamina != 700 || home.CityStaminaMax != 700 || home.DayValue != 0 || home.WeekCopiesRemain != 3 {
			t.Fatalf("home = %+v", home)
		}
	})

	t.Run("all zeroable counters omitted", func(t *testing.T) {
		payload := homePayload()
		for _, key := range []string{"worldlevel", "staminaValue", "citystaminaValue", "dayvalue", "weekcopiesremainCnt"} {
			delete(payload, key)
		}
		payload["achieveProgress"] = map[string]any{"total": 300}
		payload["areaProgress"] = []any{map[string]any{"id": "a1", "name": "新港", "total": 30}}
		payload["realestate"] = map[string]any{"total": 9}
		payload["vehicle"] = map[string]any{"total": 5}
		c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, payload) })
		home, err := c.RoleHome(context.Background(), testAccess())
		if err != nil {
			t.Fatalf("absent zero counters rejected: %v", err)
		}
		if home.WorldLevel != 0 || home.Stamina != 0 || home.CityStamina != 0 || home.DayValue != 0 || home.WeekCopiesRemain != 0 || home.WeekCopiesKnown {
			t.Fatalf("zero counters = %+v", home)
		}
		if home.Achievement != 0 || home.AchievementTotal != 300 {
			t.Fatalf("achievements = %d/%d", home.Achievement, home.AchievementTotal)
		}
		if len(home.Areas) != 1 || home.Areas[0].Progress != 0 || home.Areas[0].Total != 30 {
			t.Fatalf("areas = %+v", home.Areas)
		}
		if home.RealEstate.Own != 0 || home.RealEstate.Total != 9 || home.Vehicle.Own != 0 || home.Vehicle.Total != 5 {
			t.Fatalf("collections = %+v %+v", home.RealEstate, home.Vehicle)
		}
	})

	t.Run("present non-integer counter still fails", func(t *testing.T) {
		for _, key := range []string{"dayvalue", "staminaValue", "citystaminaValue", "weekcopiesremainCnt"} {
			payload := homePayload()
			payload[key] = "0"
			c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, payload) })
			if _, err := c.RoleHome(context.Background(), testAccess()); !errors.Is(err, ErrProtocolChanged) {
				t.Fatalf("%s as string: err = %v, want ErrProtocolChanged", key, err)
			}
		}
	})
}

func TestRoleHomeDistinguishesPresentZeroWeekCopies(t *testing.T) {
	payload := homePayload()
	payload["weekcopiesremainCnt"] = 0
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, payload) })
	home, err := c.RoleHome(context.Background(), testAccess())
	if err != nil {
		t.Fatal(err)
	}
	if !home.WeekCopiesKnown || home.WeekCopiesRemain != 0 {
		t.Fatalf("present zero week copies = %d known=%v", home.WeekCopiesRemain, home.WeekCopiesKnown)
	}
	// A null value is treated like an omitted save-backed field, not a real zero.
	payload["weekcopiesremainCnt"] = nil
	c = fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, payload) })
	home, err = c.RoleHome(context.Background(), testAccess())
	if err != nil {
		t.Fatal(err)
	}
	if home.WeekCopiesKnown || home.WeekCopiesRemain != 0 {
		t.Fatalf("null week copies = %d known=%v", home.WeekCopiesRemain, home.WeekCopiesKnown)
	}
}

func TestRoleHomeKeepsAreaProgressAboveTotal(t *testing.T) {
	payload := homePayload()
	payload["areaProgress"] = []any{
		map[string]any{"id": "001", "name": "桥间地", "progress": 1618, "total": 1500},
		map[string]any{"id": "002", "name": "未闻浦", "progress": 641, "total": 650},
	}
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, payload) })
	home, err := c.RoleHome(context.Background(), testAccess())
	if err != nil {
		t.Fatal(err)
	}
	if len(home.Areas) != 2 || home.Areas[0].Progress != 1618 || home.Areas[0].Total != 1500 {
		t.Fatalf("areas = %+v", home.Areas)
	}
}

func TestRoleCharactersParsesSuit(t *testing.T) {
	payload := []any{
		map[string]any{
			"id": "1004", "name": "安魂曲", "alev": 80, "slev": 2,
			"likeabilitylev": 545, "awakenLev": 3,
			"elementType": "CHARACTER_ELEMENT_TYPE_CHAOS", "quality": "ITEM_QUALITY_ORANGE",
			"properties": []any{
				map[string]any{"id": "hpmax", "name": "生命值", "value": "18420"},
				map[string]any{"id": "atk", "name": "攻击力", "value": 2680},
				map[string]any{"id": "critbase", "name": "暴击率", "value": "72.4%"},
			},
			"fork": map[string]any{
				"id": "fork_wushoutieyu", "name": "无首铁羽", "quality": "ITEM_QUALITY_ORANGE",
				"lev": 60, "slev": 2,
				"properties": []any{
					map[string]any{"id": "atk", "name": "攻击力", "value": "542"},
				},
			},
			"suit": map[string]any{
				"id": "suit1", "suitActivateNum": 4,
				"core": []any{map[string]any{
					"id": "chaos_orange", "name": "卡带", "lev": 20,
					"mainProperties": []any{map[string]any{"id": "critbase", "name": "暴击率", "value": "30%"}},
					"properties":     []any{map[string]any{"id": "atkadd", "name": "攻击力", "value": "80"}},
				}},
				"pie": []any{map[string]any{
					"id": "cell2_style1_1_orange", "name": "驱动块", "lev": 15,
					"properties": []any{map[string]any{"id": "critbase", "name": "暴击率", "value": "2%"}},
				}},
			},
		},
		map[string]any{"id": "1019", "name": "无装备", "fork": map[string]any{"id": ""}, "suit": map[string]any{"suitActivateNum": 0}},
	}
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/apihub/awapi/yh/characters" || r.URL.Query().Get("roleId") != "123" {
			t.Errorf("got %s %v", r.URL.Path, r.URL.Query())
		}
		reply(w, payload)
	})
	list, err := c.RoleCharacters(context.Background(), testAccess())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("characters = %d", len(list))
	}
	ch := list[0]
	if ch.ID != "1004" || ch.Name != "安魂曲" || ch.Level != 80 || ch.Awaken != 3 ||
		ch.Suit.ID != "suit1" || ch.Suit.ActivateNum != 4 || len(ch.Suit.Core) != 1 || len(ch.Suit.Pie) != 1 {
		t.Fatalf("character = %+v", ch)
	}
	if len(ch.Properties) != 3 || ch.Properties[0].Name != "生命值" || ch.Properties[1].Value != "2680" || ch.Properties[2].Value != "72.4%" {
		t.Fatalf("properties = %+v", ch.Properties)
	}
	if ch.Fork.ID != "fork_wushoutieyu" || ch.Fork.Name != "无首铁羽" || ch.Fork.Level != 60 || ch.Fork.MixLevel != 2 || len(ch.Fork.Properties) != 1 {
		t.Fatalf("fork = %+v", ch.Fork)
	}
	if ch.Suit.Core[0].MainProperties[0].ID != "critbase" || ch.Suit.Pie[0].Level != 15 {
		t.Fatalf("suit items = %+v", ch.Suit)
	}
	if list[1].Suit.ID != "" || len(list[1].Suit.Core) != 0 || len(list[1].Suit.Pie) != 0 || list[1].Fork.ID != "" || len(list[1].Properties) != 0 {
		t.Fatalf("empty suit/fork/props = %+v", list[1])
	}
}

func TestRoleHomeAllowsOverflowButRejectsIdentity(t *testing.T) {
	overflow := homePayload()
	overflow["staminaValue"] = 300 // Beyond the cap: real overflow, keep it.
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, overflow) })
	home, err := c.RoleHome(context.Background(), testAccess())
	if err != nil || home.Stamina != 300 || home.StaminaMax != 240 {
		t.Fatalf("home = %+v err = %v", home, err)
	}

	for name, mutate := range map[string]func(map[string]any){
		"other user":  func(m map[string]any) { m["userid"] = "9_99" },
		"other role":  func(m map[string]any) { m["roleid"] = "999" },
		"no role":     func(m map[string]any) { m["rolename"] = " " },
		"day range":   func(m map[string]any) { m["dayvalue"] = 101 },
		"week range":  func(m map[string]any) { m["weekcopiesremainCnt"] = 4 },
		"no stamina":  func(m map[string]any) { delete(m, "staminaMaxValue") },
		"zero max":    func(m map[string]any) { m["citystaminaMaxValue"] = 0 },
		"level range": func(m map[string]any) { m["lev"] = 5000 },
	} {
		t.Run(name, func(t *testing.T) {
			payload := homePayload()
			mutate(payload)
			c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, payload) })
			_, err := c.RoleHome(context.Background(), testAccess())
			want := ErrProtocolChanged
			if name == "other user" || name == "other role" {
				want = ErrIdentityMismatch
			}
			if !errors.Is(err, want) {
				t.Fatalf("err = %v want %v", err, want)
			}
		})
	}
}
func TestRoleHomeOmitsAbsentDecorations(t *testing.T) {
	payload := homePayload()
	for _, key := range []string{"serverid", "servername", "avatar", "tycoonLevel", "roleloginDays", "charidCnt", "achieveProgress"} {
		delete(payload, key)
	}
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { reply(w, payload) })
	home, err := c.RoleHome(context.Background(), testAccess())
	if err != nil {
		t.Fatal(err)
	}
	if home.ServerName != "" || home.TycoonLevel != 0 || home.LoginDays != 0 || home.AchievementTotal != 0 {
		t.Fatalf("absent fields invented: %+v", home)
	}
}
func TestSignWriteRejectsNonSuccessStatus(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		encode(t, w, map[string]any{"code": 0, "data": map[string]any{}})
	})
	if err := c.GameSign(context.Background(), testAccess()); !errors.Is(err, ErrProtocolChanged) {
		t.Fatalf("err = %v", err)
	}
}
func TestWriteSignKeepsServerMessageOut(t *testing.T) {
	var seen string
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		encode(t, w, map[string]any{"code": 9, "msg": "详见 " + strings.Repeat("x", 32)})
	})
	err := c.GameSign(context.Background(), testAccess())
	seen = err.Error()
	if strings.Contains(seen, "xxx") || strings.Contains(seen, "access-secret") {
		t.Fatalf("error leaks upstream text: %q", seen)
	}
}
