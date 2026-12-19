// SPDX-License-Identifier: GPL-3.0-or-later

package state

import (
	"testing"
	"time"
)

func localTime(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.Local)
}

func TestWeekResetUsesMondayFiveLocal(t *testing.T) {
	// 2026-12-18 is a Friday.
	reset := WeekReset(localTime(2026, 12, 18, 12, 0))
	want := localTime(2026, 12, 14, 5, 0)
	if !reset.Equal(want) {
		t.Fatalf("WeekReset = %v, want %v", reset, want)
	}
	// Monday before 05:00 still belongs to last week's reset.
	reset = WeekReset(localTime(2026, 12, 14, 4, 59))
	want = localTime(2026, 12, 7, 5, 0)
	if !reset.Equal(want) {
		t.Fatalf("WeekReset before boundary = %v, want %v", reset, want)
	}
	reset = WeekReset(localTime(2026, 12, 14, 5, 0))
	want = localTime(2026, 12, 14, 5, 0)
	if !reset.Equal(want) {
		t.Fatalf("WeekReset at boundary = %v, want %v", reset, want)
	}
}

func TestCorrectRoleStatusCityStaminaWeeklyLazyReset(t *testing.T) {
	now := localTime(2026, 12, 18, 12, 0)
	reset := WeekReset(now)
	base := func(value, maxValue, dayValue int) CheckInRole {
		return CheckInRole{CityStamina: value, CityStaminaMax: maxValue, DayValue: dayValue, FetchedAt: now}
	}

	t.Run("zero with no evidence is shown at cap", func(t *testing.T) {
		got := CorrectRoleStatus(base(0, 700, 0), nil, now)
		if got.CityStamina != 700 || !got.CityStaminaAssumed {
			t.Fatalf("corrected = %+v", got)
		}
	})
	t.Run("today activity trusts real zero", func(t *testing.T) {
		got := CorrectRoleStatus(base(0, 700, 100), nil, now)
		if got.CityStamina != 0 || got.CityStaminaAssumed {
			t.Fatalf("corrected = %+v", got)
		}
	})
	t.Run("positive last week trusts zero transition", func(t *testing.T) {
		history := []RoleHistorySample{{FetchedAt: reset.Add(-time.Hour), CityStamina: 320, CityStaminaMax: 700}}
		got := CorrectRoleStatus(base(0, 700, 0), history, now)
		if got.CityStamina != 0 || got.CityStaminaAssumed {
			t.Fatalf("corrected = %+v", got)
		}
	})
	t.Run("zero last week and no activity still assumes cap", func(t *testing.T) {
		history := []RoleHistorySample{{FetchedAt: reset.Add(-time.Hour), CityStamina: 0, CityStaminaMax: 700}}
		got := CorrectRoleStatus(base(0, 700, 0), history, now)
		if got.CityStamina != 700 || !got.CityStaminaAssumed {
			t.Fatalf("corrected = %+v", got)
		}
	})
	t.Run("real positive value this week trusts raw zero later", func(t *testing.T) {
		history := []RoleHistorySample{
			{FetchedAt: reset.Add(time.Hour), CityStamina: 500, CityStaminaMax: 700},
		}
		got := CorrectRoleStatus(base(0, 700, 0), history, now)
		if got.CityStamina != 0 || got.CityStaminaAssumed {
			t.Fatalf("corrected = %+v", got)
		}
	})
	t.Run("echo of last week value is assumed full", func(t *testing.T) {
		history := []RoleHistorySample{{FetchedAt: reset.Add(-6 * time.Hour), CityStamina: 256, CityStaminaMax: 700}}
		got := CorrectRoleStatus(base(256, 700, 0), history, now)
		if got.CityStamina != 700 || !got.CityStaminaAssumed {
			t.Fatalf("corrected = %+v", got)
		}
	})
	t.Run("fresh positive value is trusted", func(t *testing.T) {
		history := []RoleHistorySample{{FetchedAt: reset.Add(-6 * time.Hour), CityStamina: 256, CityStaminaMax: 700}}
		got := CorrectRoleStatus(base(180, 700, 0), history, now)
		if got.CityStamina != 180 || got.CityStaminaAssumed {
			t.Fatalf("corrected = %+v", got)
		}
	})
	t.Run("assumed history does not count as real evidence", func(t *testing.T) {
		history := []RoleHistorySample{{FetchedAt: reset.Add(-time.Hour), CityStamina: 700, CityStaminaMax: 700, Assumed: true}}
		got := CorrectRoleStatus(base(0, 700, 0), history, now)
		if got.CityStamina != 700 || !got.CityStaminaAssumed {
			t.Fatalf("corrected = %+v", got)
		}
	})
	t.Run("full value and missing week flag are preserved", func(t *testing.T) {
		role := base(700, 700, 0)
		role.WeekRemainMissing = true
		got := CorrectRoleStatus(role, nil, now)
		if got.CityStamina != 700 || got.CityStaminaAssumed || !got.WeekRemainMissing {
			t.Fatalf("corrected = %+v", got)
		}
	})
}
