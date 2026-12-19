// SPDX-License-Identifier: GPL-3.0-or-later

package state

import "testing"

func TestCurtainDetailFencesAndCloses(t *testing.T) {
	m := checkInFixture(t)
	m.CheckIn.Role.Details = &CheckInDetails{Characters: []CheckInCharacter{
		{ID: "1001", Name: "甲"},
		{ID: "1002", Name: "乙"},
	}}
	if next, _ := Reduce(m, Event{Kind: CurtainDetailOpen, CurtainRoleID: "1001"}); next.CheckIn.CurtainDetailRoleID != "" {
		t.Fatal("detail opened off the game-data page")
	}
	m.Page = GameData
	m, _ = Reduce(m, Event{Kind: CurtainDetailOpen, CurtainRoleID: "1001"})
	if m.CheckIn.CurtainDetailRoleID != "1001" {
		t.Fatalf("detail role = %q", m.CheckIn.CurtainDetailRoleID)
	}
	if next, _ := Reduce(m, Event{Kind: CurtainDetailOpen, CurtainRoleID: "9999"}); next.CheckIn.CurtainDetailRoleID != "1001" {
		t.Fatal("unknown character replaced the open detail")
	}
	m, _ = Reduce(m, Event{Kind: CurtainDetailClose})
	if m.CheckIn.CurtainDetailRoleID != "" {
		t.Fatal("close did not clear the detail")
	}

	m, _ = Reduce(m, Event{Kind: CurtainDetailOpen, CurtainRoleID: "1001"})
	m, _ = Reduce(m, Event{Kind: Navigate, Page: Home})
	if m.Page != Home || m.CheckIn.CurtainDetailRoleID != "" {
		t.Fatalf("navigate away left detail open: page=%v role=%q", m.Page, m.CheckIn.CurtainDetailRoleID)
	}

	m.Page = GameData
	m, _ = Reduce(m, Event{Kind: CurtainDetailOpen, CurtainRoleID: "1001"})
	// A status refresh that no longer contains the character closes the dialog.
	req, fx := Reduce(m, Event{Kind: CheckInStatusRequested})
	if len(fx) != 1 {
		t.Fatalf("status request effects = %v", fx)
	}
	req, _ = Reduce(req, Event{Kind: CheckInStatusLoaded, Token: fx[0].Token, Check: CheckInPayload{Role: CheckInRole{
		RoleID: "123", Name: "新角色", Details: &CheckInDetails{Characters: []CheckInCharacter{{ID: "1002", Name: "乙"}}},
	}}})
	if req.CheckIn.CurtainDetailRoleID != "" {
		t.Fatal("status refresh with removed character kept the detail open")
	}
}
