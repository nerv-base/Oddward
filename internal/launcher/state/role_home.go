// SPDX-License-Identifier: GPL-3.0-or-later

package state

import (
	"fmt"
	"time"
)

// RoleHistorySample is one previously observed role-home city-stamina reading.
// It is a plain value so it can be persisted by the system adapter and passed
// into the pure correction rule.
type RoleHistorySample struct {
	FetchedAt                   time.Time
	CityStamina, CityStaminaMax int
	DayValue                    int
	// Assumed means this sample was itself corrected to the cap, not a real
	// server reading.
	Assumed bool
}

var roleServerZone = time.FixedZone("UTC+8", 8*60*60)

// WeekReset 返回最近一次国服都市活力重置时间（北京时间周一 05:00）。
func WeekReset(now time.Time) time.Time {
	local := now.In(roleServerZone)
	daysSinceMonday := (int(local.Weekday()) + 6) % 7
	reset := time.Date(local.Year(), local.Month(), local.Day(), 5, 0, 0, 0, roleServerZone).
		AddDate(0, 0, -daysSinceMonday)
	if reset.After(local) {
		reset = reset.AddDate(0, 0, -7)
	}
	return reset
}

// CorrectRoleStatus applies the known Tajiduo 都市活力 weekly-reset correction.
//
// The server resets 都市活力 to its cap at Monday 05:00 but does not backfill
// the field until the player spends the first point. Until then it returns 0
// (for an account that ended last week at 0) or last week's leftover value.
// We keep local history so a real 0 or a real value is not mistaken for a
// missing backfill:
//
//   - if any non-assumed positive value was already read after the reset, the
//     server has recomputed this week: trust the raw value;
//   - raw 0 is trusted when last week's last real value was positive (a
//     non-zero -> zero transition proves recomputation) or when today's
//     activity is positive (the player played today);
//   - raw 0 with no such evidence, or a positive raw value that echoes a
//     reading from the two days before the reset, is treated as an
//     unbackfilled value and shown at the cap.
func CorrectRoleStatus(role CheckInRole, history []RoleHistorySample, now time.Time) CheckInRole {
	role.CityStaminaAssumed = false
	if now.IsZero() || role.CityStaminaMax <= 0 || role.CityStamina < 0 {
		return role
	}
	reset := WeekReset(now)
	maxRealSince := 0
	var prev *RoleHistorySample
	recent := map[int]bool{}
	for i := range history {
		s := history[i]
		if s.Assumed || s.FetchedAt.IsZero() || s.CityStaminaMax <= 0 || s.CityStamina < 0 {
			continue
		}
		if !s.FetchedAt.Before(reset) {
			if s.CityStamina > maxRealSince {
				maxRealSince = s.CityStamina
			}
			continue
		}
		if prev == nil || s.FetchedAt.After(prev.FetchedAt) {
			prev = &history[i]
		}
		if s.FetchedAt.After(reset.Add(-48*time.Hour)) && s.CityStamina > 0 {
			recent[s.CityStamina] = true
		}
	}
	if maxRealSince > 0 {
		return role
	}
	raw, capValue := role.CityStamina, role.CityStaminaMax
	if raw >= capValue {
		return role
	}
	if raw == 0 {
		if prev != nil && prev.CityStamina > 0 {
			return role
		}
		if role.DayValue > 0 {
			return role
		}
		role.CityStamina = capValue
		role.CityStaminaAssumed = true
		return role
	}
	if len(recent) == 0 && prev != nil && prev.CityStamina > 0 {
		recent[prev.CityStamina] = true
	}
	if recent[raw] {
		role.CityStamina = capValue
		role.CityStaminaAssumed = true
	}
	return role
}

// CurtainScoreText 仅在确认有装备时显示评分状态，区分未评分与零分。
func (ch CheckInCharacter) CurtainScoreText() string {
	if !ch.CurtainEquipped {
		return ""
	}
	if !ch.CurtainScored {
		return "空幕 未评分"
	}
	return fmt.Sprintf("空幕 %.1f · %s", ch.CurtainScore, ch.CurtainGrade)
}
