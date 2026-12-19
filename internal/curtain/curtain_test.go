// SPDX-License-Identifier: GPL-3.0-or-later

package curtain

import (
	"errors"
	"math"
	"testing"
)

func sampleWeightsJSON() []byte {
	return []byte(`{
		"code": 200,
		"data": [
			{
				"itemId": "1004",
				"name": "安魂曲",
				"weightConfig": {
					"weights": [
						{"key":"critbase","name":"暴击率","value":1,"highlight":true,"main_value":1},
						{"key":"critdamagebase","name":"暴击伤害","value":1,"highlight":true,"main_value":1},
						{"key":"atkup","name":"攻击力百分比","value":0.5,"highlight":true,"main_value":0.8},
						{"key":"atkadd","name":"攻击力","value":0.25,"highlight":false,"main_value":0},
						{"key":"damageupgeneralbase","name":"通用伤害增强","value":0.5,"highlight":true,"main_value":0},
						{"key":"damageupsychebase","name":"魂属性异能伤害增强","value":0.75,"highlight":true,"main_value":0.7}
					]
				}
			}
		]
	}`)
}

func TestParseWeightsNormalizesAndValidates(t *testing.T) {
	w, err := ParseWeights(sampleWeightsJSON())
	if err != nil {
		t.Fatal(err)
	}
	cw, ok := w["1004"]
	if !ok {
		t.Fatal("character 1004 missing")
	}
	if cw.Main["critbase"] != 1 || cw.Main["atkup"] != 0.8 || cw.Main["damageuppsychebase"] != 0.7 {
		t.Fatalf("main = %+v", cw.Main)
	}
	if cw.Sub["damageuppsychebase"] != 0.75 {
		t.Fatalf("aliased sub = %+v", cw.Sub)
	}
	if !cw.Highlight["critbase"] || cw.Highlight["atkadd"] {
		t.Fatalf("highlight = %+v", cw.Highlight)
	}
	if cw.Names["critbase"] != "暴击率" {
		t.Fatalf("names = %+v", cw.Names)
	}

	for name, body := range map[string]string{
		"bad json":   `{`,
		"bad code":   `{"code":500,"data":[{"itemId":"1","weightConfig":{"weights":[{"key":"critbase","value":1}]}}]}`,
		"empty data": `{"code":200,"data":[]}`,
		"no weights": `{"code":200,"data":[{"itemId":"1","weightConfig":{"weights":[]}}]}`,
		"duplicate":  `{"code":200,"data":[{"itemId":"1","weightConfig":{"weights":[{"key":"critbase","value":1}]}},{"itemId":"1","weightConfig":{"weights":[{"key":"atkup","value":1}]}}]}`,
		"negative":   `{"code":200,"data":[{"itemId":"1","weightConfig":{"weights":[{"key":"critbase","value":-1}]}}]}`,
	} {
		if _, err := ParseWeights([]byte(body)); !errors.Is(err, ErrWeightData) {
			t.Fatalf("%s: err = %v, want ErrWeightData", name, err)
		}
	}
}

func TestScoreCharacterMatchesWorkshopFormula(t *testing.T) {
	w, err := ParseWeights(sampleWeightsJSON())
	if err != nil {
		t.Fatal(err)
	}
	c := Character{
		ID: "1004", Name: "安魂曲",
		Core: []SuitItem{{
			ID: "chaos_orange", Name: "卡带", Level: 20,
			MainProperties: []Property{{ID: "critbase", Name: "暴击率", Value: "30%"}},
			Properties: []Property{
				{ID: "critdamagebase", Name: "暴击伤害", Value: "20%"},
				{ID: "atkup", Name: "攻击力百分比", Value: "12.5%"},
				{ID: "atkadd", Name: "攻击力", Value: "80"},
				{ID: "defadd", Name: "防御力", Value: "80"},
			},
		}},
		Pie: []SuitItem{
			{
				ID: "cell2_style1_1_orange", Name: "驱动块", Level: 20,
				Properties: []Property{
					{ID: "critbase", Name: "暴击率", Value: "2%"},
					{ID: "critdamagebase", Name: "暴击伤害", Value: "4%"},
					{ID: "atkadd", Name: "攻击力", Value: "24"},
					{ID: "defadd", Name: "防御力", Value: "24"},
				},
			},
			{
				ID: "cell3_style1_1_purple", Name: "紫色驱动块", Level: 15,
				Properties: []Property{
					{ID: "critbase", Name: "暴击率", Value: "2%"},
					{ID: "atkup", Name: "攻击力百分比", Value: "5%"},
					{ID: "damageupgeneralbase", Name: "通用伤害增强", Value: "3%"},
					{ID: "defadd", Name: "防御力", Value: "18"},
				},
			},
		},
	}
	score, ok := ScoreCharacter(w["1004"], c)
	if !ok {
		t.Fatal("score unavailable")
	}
	// Top four substat weights: 1 + 1 + 0.75 + 0.5 = 3.25.
	// Core main=1, sub=1+0.5+0.25=1.75, quality orange=1:
	//   50 + 1.75/3.25*100 = 103.846...
	// Pie cell2: sub=1+1+0.25=2.25, area 2, q=1:
	//   2.25/3.25*20 = 13.846...
	// Pie cell3 purple: sub=1+0.5+0.5=2, area 3, q=0.8:
	//   2/3.25*30*0.8 = 14.769...
	wantCore := 50 + 1.75/3.25*100
	wantPie := 2.25/3.25*20 + 2.0/3.25*30*0.8
	wantTotal := math.Round((wantCore+wantPie)*10) / 10
	if math.Abs(score.CoreScore-wantCore) > 1e-9 || math.Abs(score.PieScore-wantPie) > 1e-9 {
		t.Fatalf("core/pie = %v/%v want %v/%v", score.CoreScore, score.PieScore, wantCore, wantPie)
	}
	if math.Abs(score.Total-wantTotal) > 1e-9 {
		t.Fatalf("total = %v want %v", score.Total, wantTotal)
	}
	if score.Grade != "D" {
		t.Fatalf("grade = %q, want D for a partial synthetic suit", score.Grade)
	}
	if len(score.Items) != 3 || score.Items[0].Grade != "SS" || score.Items[1].Grade != "SS" || score.Items[2].Grade != "A" {
		t.Fatalf("items = %+v", score.Items)
	}
}

func TestScoreCharacterRequiresEquipmentAndWeights(t *testing.T) {
	w, err := ParseWeights(sampleWeightsJSON())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ScoreCharacter(w["1004"], Character{ID: "1004"}); ok {
		t.Fatal("character without suit must not score")
	}
	if _, ok := ScoreCharacter(CharacterWeights{}, Character{ID: "1004", Core: []SuitItem{{ID: "chaos_orange"}}}); ok {
		t.Fatal("character without weights must not score")
	}
}

func TestTotalGradeBands(t *testing.T) {
	for total, want := range map[float64]string{
		280: "ACE", 279.9: "SSS",
		260: "SSS", 259.9: "SS",
		240: "SS", 239.9: "S",
		220: "S", 219.9: "A",
		200: "A", 199.9: "B",
		180: "B", 179.9: "C",
		160: "C", 159.9: "D",
	} {
		if got := TotalGrade(total); got != want {
			t.Errorf("TotalGrade(%v) = %q, want %q", total, got, want)
		}
	}
}

func TestScoreCharacterUsesSuitSlotsAndPropertyAliases(t *testing.T) {
	w := CharacterWeights{
		Main: map[string]float64{"critbase": 1}, Sub: map[string]float64{"atk": 1},
		Highlight: map[string]bool{"critbase": true, "atk": true},
	}
	c := Character{
		Core: []SuitItem{{ID: "cell_orange", MainProperties: []Property{{ID: "crit", Value: "30%"}}}},
		Pie:  []SuitItem{{ID: "CELL2_style1_orange", Properties: []Property{{ID: "atkbase", Value: "10%"}}}},
	}
	score, ok := ScoreCharacter(w, c)
	if !ok || len(score.Items) != 2 || !score.Items[0].Core || score.Items[1].Core || score.CoreScore != 50 || score.PieScore != 20 {
		t.Fatalf("卡带与驱动块应按装备栏计分 %v", score)
	}
	if !score.Items[0].MainProperties[0].Highlight || !score.Items[1].Properties[0].Highlight {
		t.Fatal("词条别名应同时匹配权重和高亮")
	}
}
