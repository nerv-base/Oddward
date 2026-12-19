// SPDX-License-Identifier: GPL-3.0-or-later

// Package curtain implements the pure 空幕 (Empty Curtain) equipment score
// used by the game-data page. It consumes character equipment data from
// Tajiduo and public role weights from the 异环工坊 open API; no I/O happens
// here. Weight data is fetched and cached by the system adapter, never bundled
// into the binary or repository.
package curtain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	// FullScore is the maximum score of a complete 空幕 loadout: 35 grid
	// slots × 10 points (core 150 + drive pieces 200).
	FullScore = 350.0
	// CoreMax is the maximum score of the single core/cartridge piece.
	CoreMax = 150.0
	// CoreMainMax and CoreSubMax split the core's maximum between its main
	// stat and its four substats.
	CoreMainMax = 50.0
	CoreSubMax  = 100.0
	// PieceScorePerArea is the per-grid-slot maximum for drive pieces.
	PieceScorePerArea = 10.0
)

var (
	ErrWeightData = errors.New("curtain: invalid weight data")
)

// Property is one stat line on a character or equipment piece.
type Property struct {
	ID, Name, Value string
}

// SuitItem is one core or drive piece in a character's equipped 空幕.
type SuitItem struct {
	ID, Name                   string
	Level                      int
	MainProperties, Properties []Property
}

// Character is the equipment payload needed to score one character.
type Character struct {
	ID, Name string
	Core     []SuitItem
	Pie      []SuitItem
}

// CharacterWeights is one character's normalized workshop weight table.
type CharacterWeights struct {
	Main      map[string]float64
	Sub       map[string]float64
	Highlight map[string]bool
	Names     map[string]string
}

// Weights maps a Tajiduo character ID to its normalized weights.
type Weights map[string]CharacterWeights

// ScoredProperty is one displayed stat with its effective weight.
type ScoredProperty struct {
	Property
	Weight    float64
	Highlight bool
}

// ItemScore is the score of one equipped core or drive piece.
type ItemScore struct {
	ID             string
	Name           string
	Level          int
	Area           int
	Score          float64
	Max            float64
	Grade          string
	Core           bool
	MainProperties []ScoredProperty
	Properties     []ScoredProperty
}

// Score is the result for one character's complete equipped 空幕.
type Score struct {
	Total     float64
	Grade     string
	CoreScore float64
	PieScore  float64
	Items     []ItemScore
}

type weightPayload struct {
	Code int `json:"code"`
	Data []struct {
		ItemID       string `json:"itemId"`
		Name         string `json:"name"`
		WeightConfig struct {
			Weights []struct {
				Key       string  `json:"key"`
				Name      string  `json:"name"`
				Value     float64 `json:"value"`
				MainValue float64 `json:"main_value"`
				Highlight bool    `json:"highlight"`
			} `json:"weights"`
		} `json:"weightConfig"`
	} `json:"data"`
}

// ParseWeights parses the public 异环工坊 weight-configs response. The API
// spells the psyche damage key with one "p" while Tajiduo spells it with two;
// both are normalized to the Tajiduo spelling so lookups match.
func ParseWeights(body []byte) (Weights, error) {
	var payload weightPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrWeightData, err)
	}
	if payload.Code != 0 && payload.Code != 200 {
		return nil, fmt.Errorf("%w: code %d", ErrWeightData, payload.Code)
	}
	if len(payload.Data) == 0 {
		return nil, fmt.Errorf("%w: empty data", ErrWeightData)
	}
	out := make(Weights, len(payload.Data))
	for _, raw := range payload.Data {
		id := strings.TrimSpace(raw.ItemID)
		if id == "" {
			return nil, fmt.Errorf("%w: missing itemId", ErrWeightData)
		}
		if _, exists := out[id]; exists {
			return nil, fmt.Errorf("%w: duplicate itemId %s", ErrWeightData, id)
		}
		w := CharacterWeights{
			Main:      map[string]float64{},
			Sub:       map[string]float64{},
			Highlight: map[string]bool{},
			Names:     map[string]string{},
		}
		for _, item := range raw.WeightConfig.Weights {
			key := canonicalProperty(item.Key)
			if key == "" {
				continue
			}
			if math.IsNaN(item.Value) || math.IsInf(item.Value, 0) || math.IsNaN(item.MainValue) || math.IsInf(item.MainValue, 0) ||
				item.Value < 0 || item.MainValue < 0 {
				return nil, fmt.Errorf("%w: invalid weight for %s/%s", ErrWeightData, id, key)
			}
			if item.Name != "" {
				w.Names[key] = strings.TrimSpace(item.Name)
			}
			if item.MainValue > 0 {
				w.Main[key] = item.MainValue
			}
			if item.Value > 0 {
				w.Sub[key] = item.Value
			}
			if item.Highlight {
				w.Highlight[key] = true
			}
		}
		if len(w.Main) == 0 && len(w.Sub) == 0 {
			return nil, fmt.Errorf("%w: no weights for %s", ErrWeightData, id)
		}
		out[id] = w
	}
	return out, nil
}

func canonicalProperty(id string) string {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "damageupsychebase" {
		key = "damageuppsychebase"
	}
	return key
}

func weightFor(propID string, weights map[string]float64) float64 {
	key := canonicalProperty(propID)
	if key == "" || len(weights) == 0 {
		return 0
	}
	if v := weights[key]; v > 0 {
		return v
	}
	if v := weights[strings.Replace(key, "base", "", 1)]; v > 0 {
		return v
	}
	if v := weights[key+"base"]; v > 0 {
		return v
	}
	return 0
}

// ScoreCharacter computes the 350-point workshop score for one character.
// It returns false when the character has no equipped 空幕, has no usable
// weights, or the weights have no positive substat values.
func ScoreCharacter(w CharacterWeights, c Character) (Score, bool) {
	items := make([]SuitItem, 0, len(c.Core)+len(c.Pie))
	items = append(items, c.Core...)
	items = append(items, c.Pie...)
	if len(items) == 0 || (len(w.Main) == 0 && len(w.Sub) == 0) {
		return Score{}, false
	}
	topSub := make([]float64, 0, len(w.Sub))
	for _, v := range w.Sub {
		if v > 0 {
			topSub = append(topSub, v)
		}
	}
	if len(topSub) == 0 {
		return Score{}, false
	}
	// Sum the four highest substat weights as the theoretical maximum.
	for i := 0; i < len(topSub); i++ {
		for j := i + 1; j < len(topSub); j++ {
			if topSub[j] > topSub[i] {
				topSub[i], topSub[j] = topSub[j], topSub[i]
			}
		}
	}
	if len(topSub) > 4 {
		topSub = topSub[:4]
	}
	maxWeight := 0.0
	for _, v := range topSub {
		maxWeight += v
	}
	if maxWeight <= 0 {
		return Score{}, false
	}

	var out Score
	for _, item := range items {
		core := !strings.HasPrefix(item.ID, "cell")
		area := 0
		if !core {
			area = pieceArea(item.ID)
		}
		q := qualityFactor(item.ID)
		subWeight := 0.0
		subProps := make([]ScoredProperty, 0, len(item.Properties))
		for _, prop := range item.Properties {
			weight := weightFor(prop.ID, w.Sub)
			subProps = append(subProps, ScoredProperty{
				Property: prop, Weight: weight,
				Highlight: w.Highlight[canonicalProperty(prop.ID)],
			})
			if strings.TrimSpace(prop.Value) == "" {
				continue
			}
			subWeight += weight
		}
		var score, max float64
		mainProps := make([]ScoredProperty, 0, len(item.MainProperties))
		if core {
			mainWeight := 0.0
			for _, prop := range item.MainProperties {
				weight := weightFor(prop.ID, w.Main)
				mainProps = append(mainProps, ScoredProperty{
					Property: prop, Weight: weight,
					Highlight: w.Highlight[canonicalProperty(prop.ID)],
				})
				if weight > mainWeight {
					mainWeight = weight
				}
			}
			score = (mainWeight*CoreMainMax + subWeight/maxWeight*CoreSubMax) * q
			max = CoreMax
			out.CoreScore += clampScore(score, max)
		} else {
			for _, prop := range item.MainProperties {
				mainProps = append(mainProps, ScoredProperty{Property: prop})
			}
			score = (subWeight / maxWeight * float64(area) * PieceScorePerArea) * q
			max = float64(area) * PieceScorePerArea
			out.PieScore += clampScore(score, max)
		}
		score = clampScore(score, max)
		out.Items = append(out.Items, ItemScore{
			ID: item.ID, Name: item.Name, Level: item.Level, Area: area,
			Score: score, Max: max, Grade: pieceGrade(score, max), Core: core,
			MainProperties: mainProps, Properties: subProps,
		})
	}
	out.Total = math.Round(clampScore(out.CoreScore+out.PieScore, FullScore)*10) / 10
	out.Grade = TotalGrade(out.Total)
	return out, true
}

func pieceArea(id string) int {
	rest := strings.TrimPrefix(id, "cell")
	prefix, _, _ := strings.Cut(rest, "_")
	n, err := strconv.Atoi(prefix)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func qualityFactor(id string) float64 {
	lower := strings.ToLower(id)
	if strings.Contains(lower, "orange") || strings.Contains(lower, "gold") {
		return 1.0
	}
	if strings.Contains(lower, "purple") {
		return 0.8
	}
	return 0.6
}

func clampScore(score, max float64) float64 {
	if score < 0 {
		return 0
	}
	if max >= 0 && score > max {
		return max
	}
	return score
}

func pieceGrade(score, max float64) string {
	if max <= 0 {
		return "D"
	}
	ratio := score / max
	switch {
	case ratio >= 0.8:
		return "ACE"
	case ratio >= 0.7:
		return "SSS"
	case ratio >= 0.6:
		return "SS"
	case ratio >= 0.5:
		return "S"
	case ratio >= 0.4:
		return "A"
	case ratio >= 0.3:
		return "B"
	case ratio >= 0.2:
		return "C"
	default:
		return "D"
	}
}

// TotalGrade maps the 350-point total to the fixed grade bands used by the
// community calculator (ACE≥280, SSS≥260, SS≥240, S≥220, A≥200, B≥180,
// C≥160, D<160).
func TotalGrade(total float64) string {
	switch {
	case total >= 280:
		return "ACE"
	case total >= 260:
		return "SSS"
	case total >= 240:
		return "SS"
	case total >= 220:
		return "S"
	case total >= 200:
		return "A"
	case total >= 180:
		return "B"
	case total >= 160:
		return "C"
	default:
		return "D"
	}
}
