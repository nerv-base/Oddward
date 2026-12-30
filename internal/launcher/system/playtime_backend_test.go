// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/broker"
	"github.com/nerv-base/Oddward/internal/database/dbtest"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/playtime"
	"github.com/nerv-base/Oddward/internal/process"
)

type trackedSessionFake struct {
	identity process.Identity
	version  string
	release  chan struct{}
	code     uint32
	err      error
	closed   int
}

func (f *trackedSessionFake) Identity() process.Identity { return f.identity }
func (f *trackedSessionFake) InstalledVersion() string   { return f.version }
func (f *trackedSessionFake) Wait(ctx context.Context) (uint32, error) {
	select {
	case <-f.release:
		return f.code, f.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}
func (f *trackedSessionFake) Close() error {
	f.closed++
	return nil
}

type manualGame struct {
	*trackedSessionFake
	closeErr error
}

func (g *manualGame) CanCloseGame() bool              { return true }
func (g *manualGame) CloseGame(context.Context) error { return g.closeErr }

func TestCloseGameOnlySettlesPlayTimeOnObservedExit(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	backend, err := newPlayTimeBackend(ctx, dbtest.Open(t), func() time.Time { return now }, time.UTC, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	for i := 1; i <= 2; i++ {
		game := &manualGame{trackedSessionFake: &trackedSessionFake{identity: process.Identity{PID: 42, CreationTime: uint64(i)}, release: make(chan struct{})}}
		s := NewGameSession(ctx, game, backend)
		control, ok := s.(launcher.GameCloser)
		if !ok || !control.CanCloseGame() {
			t.Fatal("计时包装丢失关闭能力")
		}
		game.closeErr = process.ErrIdentityMismatch
		if !errors.Is(control.CloseGame(ctx), launcher.ErrGameOwnership) {
			t.Fatal("身份错误未传递")
		}
		game.closeErr = nil
		if err := control.CloseGame(ctx); err != nil {
			t.Fatal(err)
		}
		snap, err := backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
		if err != nil || !snap.Summary.ActiveRunning || game.closed != 0 {
			t.Fatalf("提前结算: %+v %v", snap.Summary, err)
		}
		now = now.Add(time.Minute)
		close(game.release)
		if err := s.Wait(ctx); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil || game.closed != 1 {
			t.Fatalf("清理次数 %d: %v", game.closed, err)
		}
		snap, err = backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
		if err != nil || snap.Summary.ActiveRunning || len(snap.Sessions) != i || snap.Summary.TotalDuration != time.Duration(i)*time.Minute {
			t.Fatalf("计时重复或丢失: %+v %v", snap.Summary, err)
		}
	}
}

func TestPlayTimeBackendTracksCleanCrashAndInterruptedSessions(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	loc := time.FixedZone("CST", 8*3600)

	var clockMu sync.Mutex
	cur := time.Date(2026, 12, 16, 18, 0, 0, 0, loc)
	now := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return cur
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		cur = cur.Add(d)
		clockMu.Unlock()
	}

	backend, err := newPlayTimeBackend(ctx, db, now, loc, time.Minute)
	if err != nil {
		t.Fatalf("newPlayTimeBackend: %v", err)
	}
	hbTicks := make(chan time.Time)
	backend.newTicker = func(time.Duration) (<-chan time.Time, func()) {
		return hbTicks, func() {}
	}
	sendHeartbeat := func(wantLastSeen time.Time) {
		t.Helper()
		select {
		case hbTicks <- wantLastSeen:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out sending heartbeat tick")
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			sessions, err := backend.store.ListSessions(ctx)
			if err == nil && len(sessions) > 0 && sessions[0].LastSeenAt.Equal(wantLastSeen) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for heartbeat persistence at %v", wantLastSeen)
	}

	// 1) Clean exit session with heartbeat and verified identity.
	fake1 := &trackedSessionFake{
		identity: process.Identity{PID: 5100, CreationTime: 880001},
		version:  "0.4.1",
		release:  make(chan struct{}),
		code:     0,
	}
	sess1 := nativeSession{session: backend.trackSession(ctx, fake1)}
	// Drain initial start notification.
	select {
	case <-backend.Changes():
	case <-time.After(time.Second):
		t.Fatal("expected start change notification")
	}

	advance(40 * time.Minute)
	sendHeartbeat(now())

	snap, err := backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
	if err != nil {
		t.Fatalf("load running snapshot: %v", err)
	}
	if !snap.Summary.ActiveRunning || snap.Summary.LaunchCount != 1 {
		t.Fatalf("expected active running session, got %+v", snap.Summary)
	}

	advance(20 * time.Minute)
	close(fake1.release)
	if err := sess1.Wait(ctx); err != nil {
		t.Fatalf("clean exit wait: %v", err)
	}
	_ = sess1.Close()

	// 2) Crashing session with non-zero exit code.
	advance(30 * time.Minute)
	fake2 := &trackedSessionFake{
		identity: process.Identity{PID: 5101, CreationTime: 880002},
		version:  "0.4.1",
		release:  make(chan struct{}),
		code:     7,
	}
	sess2 := nativeSession{session: backend.trackSession(ctx, fake2)}
	advance(10 * time.Minute)
	close(fake2.release)
	var exitErr *launcher.GameExitError
	if err := sess2.Wait(ctx); !errors.As(err, &exitErr) || exitErr.Code != 7 {
		t.Fatalf("crash wait err = %v, want GameExitError(7)", err)
	}
	_ = sess2.Close()

	// 3) Unobserved exit must NOT fabricate time after last confirmed heartbeat.
	advance(10 * time.Minute)
	fake3 := &trackedSessionFake{
		identity: process.Identity{PID: 5102, CreationTime: 880003},
		version:  "0.4.1",
		release:  make(chan struct{}),
		err:      broker.ErrUnobserved,
	}
	sess3 := nativeSession{session: backend.trackSession(ctx, fake3)}
	advance(5 * time.Minute)
	sendHeartbeat(now()) // heartbeat confirms +5m
	// Now jump 3 hours and fail with ErrUnobserved: must NOT add the unobserved 3 hours!
	advance(3 * time.Hour)
	close(fake3.release)
	if err := sess3.Wait(ctx); !errors.Is(err, broker.ErrUnobserved) {
		t.Fatalf("unobserved wait err = %v", err)
	}
	_ = sess3.Close()

	snap, err = backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
	if err != nil {
		t.Fatalf("load final snapshot: %v", err)
	}
	if snap.Summary.LaunchCount != 3 || snap.Summary.ActiveRunning {
		t.Fatalf("final summary: %+v", snap.Summary)
	}
	// Total must be 60m + 10m + 5m = 75m (not +3h!).
	wantTotal := 75 * time.Minute
	if snap.Summary.TotalDuration != wantTotal {
		t.Fatalf("TotalDuration = %v, want %v", snap.Summary.TotalDuration, wantTotal)
	}
	if snap.Sessions[0].Status != launcher.PlayTimeInterrupted || snap.Sessions[0].Duration != 5*time.Minute {
		t.Fatalf("unobserved session = %+v, want interrupted 5m", snap.Sessions[0])
	}
	if snap.Sessions[1].Status != launcher.PlayTimeCrashed || snap.Sessions[1].ExitCode == nil || *snap.Sessions[1].ExitCode != 7 {
		t.Fatalf("crashed session = %+v", snap.Sessions[1])
	}
	if snap.Sessions[2].Status != launcher.PlayTimeCompleted || snap.Sessions[2].Duration != 60*time.Minute {
		t.Fatalf("completed session = %+v", snap.Sessions[2])
	}

	// Delete one session and export remaining to JSON and CSV.
	if err := backend.Delete(ctx, snap.Sessions[0].ID); err != nil {
		t.Fatalf("delete session: %v", err)
	}
	outDir := t.TempDir()
	jsonPath := filepath.Join(outDir, "playtime.json")
	csvPath := filepath.Join(outDir, "playtime.csv")
	if err := backend.Export(ctx, jsonPath, state.PlayTimeExportJSON); err != nil {
		t.Fatalf("export JSON: %v", err)
	}
	if err := backend.Export(ctx, csvPath, state.PlayTimeExportCSV); err != nil {
		t.Fatalf("export CSV: %v", err)
	}
	for _, p := range []string{jsonPath, csvPath} {
		info, err := os.Stat(p)
		if err != nil || info.Size() == 0 {
			t.Fatalf("exported file %s invalid: err=%v", p, err)
		}
	}
}

func TestPlayTimeBackendCloseFlushesActiveSessionBeforeDBClose(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	loc := time.FixedZone("CST", 8*3600)

	var clockMu sync.Mutex
	cur := time.Date(2026, 12, 16, 20, 0, 0, 0, loc)
	now := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return cur
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		cur = cur.Add(d)
		clockMu.Unlock()
	}

	// Long heartbeat so no heartbeat fires before launcher closes.
	backend, err := newPlayTimeBackend(ctx, db, now, loc, time.Hour)
	if err != nil {
		t.Fatalf("newPlayTimeBackend: %v", err)
	}
	fake := &trackedSessionFake{
		identity: process.Identity{PID: 7777, CreationTime: 990001},
		version:  "0.4.2",
		release:  make(chan struct{}),
	}
	sess := nativeSession{session: backend.trackSession(ctx, fake)}
	advance(12*time.Minute + 30*time.Second)

	// Simulate launcher shutdown: backend.Close() runs synchronously before db.Close().
	backend.Close()

	snap, err := backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
	if err != nil {
		t.Fatalf("load after Close: %v", err)
	}
	if snap.Summary.ActiveRunning || len(snap.Sessions) != 1 {
		t.Fatalf("unexpected snapshot after Close: %+v", snap.Summary)
	}
	if snap.Sessions[0].Status != launcher.PlayTimeInterrupted || snap.Sessions[0].Duration != 12*time.Minute+30*time.Second {
		t.Fatalf("Close did not flush exact elapsed time before DB close: %+v", snap.Sessions[0])
	}
	close(fake.release)
	_ = sess.Close()
}

func TestPlayTimeBackendSoftDeleteUndoKeepsAggregatesAndExportsConsistent(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	loc := time.FixedZone("CST", 8*3600)
	t0 := time.Date(2026, 12, 16, 12, 0, 0, 0, loc)
	now := t0
	backend, err := newPlayTimeBackend(ctx, db, func() time.Time { return now }, loc, time.Hour)
	if err != nil {
		t.Fatalf("newPlayTimeBackend: %v", err)
	}

	start1 := t0.Add(-4 * time.Hour)
	id1, err := backend.store.BeginSession(ctx, 8101, 910001, start1, "0.5.0")
	if err != nil {
		t.Fatalf("begin first session: %v", err)
	}
	if err := backend.store.FinishSession(ctx, id1, start1.Add(75*time.Minute), nil, playtime.StatusCompleted); err != nil {
		t.Fatalf("finish first session: %v", err)
	}
	start2 := t0.Add(-2 * time.Hour)
	id2, err := backend.store.BeginSession(ctx, 8102, 910002, start2, "0.5.0")
	if err != nil {
		t.Fatalf("begin second session: %v", err)
	}
	if err := backend.store.FinishSession(ctx, id2, start2.Add(30*time.Minute), nil, playtime.StatusCompleted); err != nil {
		t.Fatalf("finish second session: %v", err)
	}

	if err := backend.SoftDelete(ctx, id2); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	snap, err := backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
	if err != nil {
		t.Fatalf("load after soft delete: %v", err)
	}
	if snap.Summary.LaunchCount != 1 || snap.Summary.TotalDuration != 75*time.Minute {
		t.Fatalf("aggregate includes soft-deleted session: %+v", snap.Summary)
	}
	if len(snap.Sessions) != 1 || snap.Sessions[0].ID != id1 {
		t.Fatalf("sessions include soft-deleted row: %+v", snap.Sessions)
	}

	outDir := t.TempDir()
	jsonPath := filepath.Join(outDir, "playtime.json")
	csvPath := filepath.Join(outDir, "playtime.csv")
	if err := backend.Export(ctx, jsonPath, state.PlayTimeExportJSON); err != nil {
		t.Fatalf("export JSON after soft delete: %v", err)
	}
	if err := backend.Export(ctx, csvPath, state.PlayTimeExportCSV); err != nil {
		t.Fatalf("export CSV after soft delete: %v", err)
	}
	jsonIDs, jsonCount, jsonTotal := readPlayTimeJSONExport(t, jsonPath)
	if jsonCount != 1 || jsonTotal != 75*60 || len(jsonIDs) != 1 || jsonIDs[0] != id1 {
		t.Fatalf("JSON export includes soft-deleted session: count=%d total=%d ids=%v", jsonCount, jsonTotal, jsonIDs)
	}
	csvIDs := readPlayTimeCSVExport(t, csvPath)
	if len(csvIDs) != 1 || csvIDs[0] != id1 {
		t.Fatalf("CSV export includes soft-deleted session: ids=%v", csvIDs)
	}

	now = t0.Add(5 * time.Second)
	if err := backend.UndoDelete(ctx, id2); err != nil {
		t.Fatalf("undo within window: %v", err)
	}
	snap, err = backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
	if err != nil {
		t.Fatalf("load after undo: %v", err)
	}
	if snap.Summary.LaunchCount != 2 || snap.Summary.TotalDuration != 105*time.Minute {
		t.Fatalf("aggregate after undo = %+v, want 2 sessions and 105m", snap.Summary)
	}
	if err := backend.Export(ctx, jsonPath, state.PlayTimeExportJSON); err != nil {
		t.Fatalf("export JSON after undo: %v", err)
	}
	jsonIDs, jsonCount, jsonTotal = readPlayTimeJSONExport(t, jsonPath)
	if jsonCount != 2 || jsonTotal != 105*60 || len(jsonIDs) != 2 {
		t.Fatalf("JSON export after undo: count=%d total=%d ids=%v", jsonCount, jsonTotal, jsonIDs)
	}

	if err := backend.SoftDelete(ctx, id2); err != nil {
		t.Fatalf("soft delete again: %v", err)
	}
	now = t0.Add(15 * time.Second)
	if err := backend.UndoDelete(ctx, id2); err == nil || !strings.Contains(err.Error(), "撤销") {
		t.Fatalf("expired undo error = %v, want user-facing undo expiry message", err)
	}
	snap, err = backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
	if err != nil || snap.Summary.LaunchCount != 1 {
		t.Fatalf("expired undo changed snapshot: summary=%+v err=%v", snap.Summary, err)
	}
}

func TestPlayTimeBackendSoftDeleteUndoWindowSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	loc := time.FixedZone("CST", 8*3600)
	t0 := time.Date(2026, 12, 16, 14, 0, 0, 0, loc)
	now := t0
	clock := func() time.Time { return now }

	db := dbtest.OpenAt(t, dir)
	backend, err := newPlayTimeBackend(ctx, db, clock, loc, time.Hour)
	if err != nil {
		t.Fatalf("new backend: %v", err)
	}
	id, err := backend.store.BeginSession(ctx, 8201, 920001, t0.Add(-30*time.Minute), "0.5.0")
	if err != nil {
		t.Fatalf("begin session: %v", err)
	}
	if err := backend.store.FinishSession(ctx, id, t0.Add(30*time.Minute), nil, playtime.StatusCompleted); err != nil {
		t.Fatalf("finish session: %v", err)
	}
	if err := backend.SoftDelete(ctx, id); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	now = t0.Add(5 * time.Second)
	db = dbtest.OpenAt(t, dir)
	backend, err = newPlayTimeBackend(ctx, db, clock, loc, time.Hour)
	if err != nil {
		t.Fatalf("reopen backend: %v", err)
	}
	snap, err := backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
	if err != nil || snap.Summary.LaunchCount != 0 {
		t.Fatalf("soft delete not consistent after restart: summary=%+v err=%v", snap.Summary, err)
	}
	if snap.UndoID != id || !snap.UndoUntil.After(now) {
		t.Fatal("重启后丢失撤销入口")
	}
	if err := backend.UndoDelete(ctx, id); err != nil {
		t.Fatalf("undo after restart: %v", err)
	}
	snap, err = backend.Load(ctx, launcher.PlayTimeQuery{Year: 2026, Month: 12})
	if err != nil || snap.Summary.LaunchCount != 1 {
		t.Fatalf("undo after restart not visible: summary=%+v err=%v", snap.Summary, err)
	}
}

func readPlayTimeJSONExport(t *testing.T, path string) ([]int64, int, int64) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read JSON export: %v", err)
	}
	var doc struct {
		Summary struct {
			TotalSeconds int64 `json:"total_seconds"`
			LaunchCount  int   `json:"launch_count"`
		} `json:"summary"`
		Sessions []struct {
			ID int64 `json:"id"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode JSON export: %v", err)
	}
	ids := make([]int64, 0, len(doc.Sessions))
	for _, session := range doc.Sessions {
		ids = append(ids, session.ID)
	}
	return ids, doc.Summary.LaunchCount, doc.Summary.TotalSeconds
}

func readPlayTimeCSVExport(t *testing.T, path string) []int64 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read CSV export: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatalf("decode CSV export: %v", err)
	}
	ids := make([]int64, 0, max(len(rows)-1, 0))
	for _, row := range rows[1:] {
		var id int64
		if _, err := fmt.Sscan(row[0], &id); err != nil {
			t.Fatalf("parse CSV session id %q: %v", row[0], err)
		}
		ids = append(ids, id)
	}
	return ids
}
