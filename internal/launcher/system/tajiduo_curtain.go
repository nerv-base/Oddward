// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"context"
	"database/sql"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/nerv-base/Oddward/internal/curtain"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/tajiduo"
)

const (
	defaultCurtainWeightsURL = "https://yh.zzzmap.com/api/open/game-character/weight-configs"
	curtainWeightsTTL        = 4 * time.Hour
	curtainWeightsTimeout    = 8 * time.Second
	curtainWeightsMaxBytes   = 2 << 20
	roleHistoryLimit         = 64
)

// SetCurtainWeights injects the unified network client and optional override
// URL for the public 异环工坊 weight table. An empty URL uses the official
// public endpoint. Tests point this at an httptest server.
func (b *TajiduoBackend) SetCurtainWeights(client *http.Client, url string) {
	if client == nil {
		client = http.DefaultClient
	}
	if url == "" {
		url = defaultCurtainWeightsURL
	}
	b.curtainMu.Lock()
	b.curtainHTTP = client
	b.curtainURL = url
	b.curtainRetryAt = time.Time{}
	b.curtainMu.Unlock()
}

func (b *TajiduoBackend) loadCurtainWeights(ctx context.Context) (curtain.Weights, bool) {
	b.curtainMu.Lock()
	client, url := b.curtainHTTP, b.curtainURL
	if client == nil {
		b.curtainMu.Unlock()
		return nil, false
	}
	now := time.Now()
	if now.Before(b.curtainRetryAt) || (b.curtainWeights != nil && now.Sub(b.curtainWeightsAt) < curtainWeightsTTL) {
		w := b.curtainWeights
		b.curtainMu.Unlock()
		return w, w != nil
	}
	stale, staleAt := b.curtainWeights, b.curtainWeightsAt
	b.curtainMu.Unlock()
	if b.db != nil {
		var body string
		var fetchedAt int64
		if err := b.db.QueryRow(ctx, `SELECT fetched_at, body FROM curtain_weight_cache WHERE id = 1`).Scan(&fetchedAt, &body); err == nil {
			if parsed, err := curtain.ParseWeights([]byte(body)); err == nil {
				stale = parsed
				staleAt = time.Unix(0, fetchedAt).UTC()
			}
		}
	}
	if stale != nil && now.Sub(staleAt) < curtainWeightsTTL {
		b.curtainMu.Lock()
		b.curtainWeights, b.curtainWeightsAt = stale, staleAt
		b.curtainMu.Unlock()
		return stale, true
	}

	if body, ok := fetchCurtainWeights(ctx, client, url); ok {
		if parsed, err := curtain.ParseWeights(body); err == nil {
			fetched := time.Now().UTC()
			if b.db != nil {
				_, _ = b.db.Exec(ctx,
					`INSERT INTO curtain_weight_cache(id, fetched_at, body) VALUES(1, ?, ?) ON CONFLICT(id) DO UPDATE SET fetched_at = excluded.fetched_at, body = excluded.body`,
					fetched.UnixNano(), string(body))
			}
			b.curtainMu.Lock()
			b.curtainWeights, b.curtainWeightsAt = parsed, fetched
			b.curtainRetryAt = time.Time{}
			b.curtainMu.Unlock()
			return parsed, true
		}
	}
	// 取消请求不代表权重源故障。短暂退避期间仍可读取旧权重。
	if ctx.Err() == nil {
		b.curtainMu.Lock()
		if !b.curtainWeightsAt.After(staleAt) {
			b.curtainWeights, b.curtainWeightsAt = stale, staleAt
			b.curtainRetryAt = time.Now().Add(time.Minute)
		}
		b.curtainMu.Unlock()
	}
	return stale, stale != nil
}

func fetchCurtainWeights(ctx context.Context, client *http.Client, url string) ([]byte, bool) {
	reqCtx, cancel := context.WithTimeout(ctx, curtainWeightsTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Oddward")
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, curtainWeightsMaxBytes+1))
	if err != nil || len(body) > curtainWeightsMaxBytes {
		return nil, false
	}
	return body, true
}

func (b *TajiduoBackend) enrichCurtainScores(ctx context.Context, link *tajiduoLink, role *state.CheckInRole) {
	if role.Details == nil || len(role.Details.Characters) == 0 {
		return
	}
	b.curtainMu.Lock()
	enabled := b.curtainHTTP != nil
	b.curtainMu.Unlock()
	if !enabled {
		return
	}
	chars, err := tajiduo.DoRead(ctx, link.session, b.client.RoleCharacters)
	if err != nil || len(chars) == 0 {
		return
	}
	byID := make(map[string]tajiduo.RoleCharacterDetail, len(chars))
	for _, ch := range chars {
		byID[ch.ID] = ch
	}
	weights, weightsOK := b.loadCurtainWeights(ctx)
	if weightsOK {
		role.Details.CurtainReady = true
	}
	for i := range role.Details.Characters {
		c := &role.Details.Characters[i]
		detail, exists := byID[c.ID]
		if !exists {
			continue
		}
		c.Properties = toCheckInCharacterProperties(detail.Properties)
		if detail.Fork.ID != "" || detail.Fork.Name != "" {
			c.Fork = state.CheckInCharacterFork{
				ID: detail.Fork.ID, Name: detail.Fork.Name, Quality: detail.Fork.Quality,
				Level: detail.Fork.Level, MixLevel: detail.Fork.MixLevel,
				Properties: toCheckInCharacterProperties(detail.Fork.Properties),
			}
		}
		if len(detail.Suit.Core)+len(detail.Suit.Pie) == 0 {
			continue
		}
		c.CurtainEquipped = true
		if !weightsOK {
			continue
		}
		w, exists := weights[c.ID]
		if !exists {
			continue
		}
		score, ok := curtain.ScoreCharacter(w, toCurtainCharacter(detail))
		if !ok {
			continue
		}
		c.CurtainScored = true
		c.CurtainScore = score.Total
		c.CurtainGrade = score.Grade
		c.CurtainCore = math.Round(score.CoreScore*10) / 10
		c.CurtainPie = math.Round(score.PieScore*10) / 10
		c.CurtainItems = toCheckInCurtainItems(score.Items)
	}
}

func toCheckInCharacterProperties(props []tajiduo.RoleCharacterProperty) []state.CheckInCharacterProperty {
	if len(props) == 0 {
		return nil
	}
	out := make([]state.CheckInCharacterProperty, 0, len(props))
	for _, p := range props {
		out = append(out, state.CheckInCharacterProperty{ID: p.ID, Name: p.Name, Value: p.Value})
	}
	return out
}

func toCheckInCurtainItems(items []curtain.ItemScore) []state.CheckInCurtainItem {
	out := make([]state.CheckInCurtainItem, 0, len(items))
	for _, item := range items {
		out = append(out, state.CheckInCurtainItem{
			ID: item.ID, Name: item.Name, Level: item.Level, Area: item.Area,
			Score: math.Round(item.Score*10) / 10, Max: item.Max,
			Grade: item.Grade, Core: item.Core,
			MainProperties: toCheckInCurtainProperties(item.MainProperties),
			Properties:     toCheckInCurtainProperties(item.Properties),
		})
	}
	return out
}

func toCheckInCurtainProperties(props []curtain.ScoredProperty) []state.CheckInCurtainProperty {
	out := make([]state.CheckInCurtainProperty, 0, len(props))
	for _, prop := range props {
		out = append(out, state.CheckInCurtainProperty{
			ID: prop.ID, Name: prop.Name, Value: prop.Value,
			Weight: prop.Weight, Highlight: prop.Highlight,
		})
	}
	return out
}

func toCurtainCharacter(d tajiduo.RoleCharacterDetail) curtain.Character {
	convertItems := func(items []tajiduo.RoleCharacterSuitItem) []curtain.SuitItem {
		out := make([]curtain.SuitItem, 0, len(items))
		for _, item := range items {
			out = append(out, curtain.SuitItem{
				ID: item.ID, Name: item.Name, Level: item.Level,
				MainProperties: toCurtainProperties(item.MainProperties),
				Properties:     toCurtainProperties(item.Properties),
			})
		}
		return out
	}
	return curtain.Character{
		ID: d.ID, Name: d.Name,
		Core: convertItems(d.Suit.Core),
		Pie:  convertItems(d.Suit.Pie),
	}
}

func toCurtainProperties(props []tajiduo.RoleCharacterProperty) []curtain.Property {
	out := make([]curtain.Property, 0, len(props))
	for _, prop := range props {
		out = append(out, curtain.Property{ID: prop.ID, Name: prop.Name, Value: prop.Value})
	}
	return out
}

func (b *TajiduoBackend) loadRoleHistory(ctx context.Context, accountID, roleID string) []state.RoleHistorySample {
	if b.db == nil || accountID == "" || roleID == "" {
		return nil
	}
	rows, err := b.db.Query(ctx,
		`SELECT fetched_at, city_stamina, city_stamina_max, day_value
		 FROM role_home_history WHERE account_id = ? AND role_id = ? AND assumed = 0
		 ORDER BY fetched_at DESC, id DESC LIMIT ?`,
		accountID, roleID, roleHistoryLimit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []state.RoleHistorySample
	for rows.Next() {
		var fetchedAt int64
		var city, cityMax, day int
		if err := rows.Scan(&fetchedAt, &city, &cityMax, &day); err != nil {
			return nil
		}
		out = append(out, state.RoleHistorySample{
			FetchedAt:   time.Unix(0, fetchedAt).UTC(),
			CityStamina: city, CityStaminaMax: cityMax, DayValue: day,
		})
	}
	if err := rows.Err(); err != nil {
		return nil
	}
	return out
}

func (b *TajiduoBackend) saveRoleHistory(ctx context.Context, accountID, roleID string, sample state.RoleHistorySample) {
	if b.db == nil || accountID == "" || roleID == "" || sample.Assumed || sample.FetchedAt.IsZero() || sample.CityStaminaMax <= 0 {
		return
	}
	_ = b.db.Tx(ctx, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO role_home_history(account_id, role_id, fetched_at, city_stamina, city_stamina_max, day_value, assumed)
			 VALUES(?, ?, ?, ?, ?, ?, 0)`,
			accountID, roleID, sample.FetchedAt.UTC().UnixNano(), sample.CityStamina, sample.CityStaminaMax, sample.DayValue); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`DELETE FROM role_home_history
			 WHERE account_id = ? AND role_id = ?
			   AND id NOT IN (
			     SELECT id FROM role_home_history
			     WHERE account_id = ? AND role_id = ? AND assumed = 0
			     ORDER BY fetched_at DESC, id DESC LIMIT ?
			   )`,
			accountID, roleID, accountID, roleID, roleHistoryLimit)
		return err
	})
}
