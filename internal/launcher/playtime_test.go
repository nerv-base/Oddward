// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type fakePlayTimeBackend struct {
	mu           sync.Mutex
	snapshot     PlayTimeSnapshot
	loadQueries  []PlayTimeQuery
	deletedIDs   []int64
	exportedPath string
	exportedFmt  state.PlayTimeExportFormat
	changes      chan struct{}
}

func (f *fakePlayTimeBackend) Load(_ context.Context, q PlayTimeQuery) (PlayTimeSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loadQueries = append(f.loadQueries, q)
	snap := f.snapshot
	if q.Year > 0 {
		snap.HeatmapYear = q.Year
		snap.CalendarYear = q.Year
	}
	if q.Month >= 1 && q.Month <= 12 {
		snap.CalendarMonth = q.Month
	}
	return snap, nil
}

func (f *fakePlayTimeBackend) UndoDelete(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snapshot.Sessions = append(f.snapshot.Sessions, PlayTimeSession{ID: id})
	f.snapshot.Summary.LaunchCount = len(f.snapshot.Sessions)
	return nil
}

func (f *fakePlayTimeBackend) SoftDelete(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedIDs = append(f.deletedIDs, id)
	var kept []PlayTimeSession
	for _, s := range f.snapshot.Sessions {
		if s.ID != id {
			kept = append(kept, s)
		}
	}
	f.snapshot.Sessions = kept
	f.snapshot.Summary.LaunchCount = len(kept)
	if f.changes != nil {
		select {
		case f.changes <- struct{}{}:
		default:
		}
	}
	return nil
}

func (f *fakePlayTimeBackend) Export(_ context.Context, path string, format state.PlayTimeExportFormat) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.exportedPath = path
	f.exportedFmt = format
	return nil
}

func (f *fakePlayTimeBackend) Changes() <-chan struct{} { return f.changes }

func samplePlayTimeSnapshot(now time.Time, active bool) PlayTimeSnapshot {
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	recent7 := make([]PlayTimeDay, 7)
	durs7 := []time.Duration{
		45 * time.Minute, 0, 110 * time.Minute, 65 * time.Minute,
		2*time.Hour + 15*time.Minute, 3*time.Hour + 10*time.Minute, 95 * time.Minute,
	}
	for i := 0; i < 7; i++ {
		d := today.AddDate(0, 0, -(6 - i))
		lvl := uint8(0)
		switch {
		case durs7[i] >= 3*time.Hour:
			lvl = 4
		case durs7[i] >= 2*time.Hour:
			lvl = 3
		case durs7[i] >= time.Hour:
			lvl = 2
		case durs7[i] > 0:
			lvl = 1
		}
		recent7[i] = PlayTimeDay{
			Date: d.Format("2006-01-02"), Year: d.Year(), Month: d.Month(), Day: d.Day(),
			Weekday: d.Weekday(), Duration: durs7[i], Sessions: 1, Level: lvl,
		}
		if durs7[i] == 0 {
			recent7[i].Sessions = 0
		}
	}
	recent30 := make([]PlayTimeDay, 30)
	for i := 0; i < 30; i++ {
		d := today.AddDate(0, 0, -(29 - i))
		dur := time.Duration((i*37)%180) * time.Minute
		if i%4 == 0 {
			dur = 0
		}
		if i >= 23 {
			dur = durs7[i-23]
		}
		lvl := uint8(0)
		if dur > 0 {
			lvl = uint8(min(int(dur/(45*time.Minute))+1, 4))
		}
		recent30[i] = PlayTimeDay{
			Date: d.Format("2006-01-02"), Year: d.Year(), Month: d.Month(), Day: d.Day(),
			Weekday: d.Weekday(), Duration: dur, Sessions: 1, Level: lvl,
		}
	}

	byDate := make(map[string]PlayTimeDay, len(recent30))
	for _, d := range recent30 {
		byDate[d.Date] = d
	}

	firstJan := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, loc)
	nextJan := time.Date(now.Year()+1, time.January, 1, 0, 0, 0, 0, loc)
	var yearHeatmap []PlayTimeDay
	for cur := firstJan; cur.Before(nextJan); cur = cur.AddDate(0, 0, 1) {
		key := cur.Format("2006-01-02")
		if d, ok := byDate[key]; ok {
			yearHeatmap = append(yearHeatmap, d)
			continue
		}
		dayOfYear := cur.YearDay()
		var dur time.Duration
		var lvl uint8
		if !cur.After(today) && (dayOfYear%3 != 0) {
			dur = time.Duration(((dayOfYear*29)%210)+15) * time.Minute
			lvl = uint8(min(int(dur/(55*time.Minute))+1, 4))
		}
		yearHeatmap = append(yearHeatmap, PlayTimeDay{
			Date: key, Year: cur.Year(), Month: cur.Month(), Day: cur.Day(),
			Weekday: cur.Weekday(), Duration: dur, Sessions: 1, Level: lvl,
		})
	}

	firstMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	nextMonth := firstMonth.AddDate(0, 1, 0)
	var monthDays []PlayTimeDay
	for cur := firstMonth; cur.Before(nextMonth); cur = cur.AddDate(0, 0, 1) {
		key := cur.Format("2006-01-02")
		if d, ok := byDate[key]; ok {
			monthDays = append(monthDays, d)
			continue
		}
		monthDays = append(monthDays, PlayTimeDay{
			Date: key, Year: cur.Year(), Month: cur.Month(), Day: cur.Day(),
			Weekday: cur.Weekday(),
		})
	}

	code0 := uint32(0)
	codeErr := uint32(5)
	sessions := []PlayTimeSession{
		{
			ID: 103, StartedAt: now.Add(-2 * time.Hour), EndedAt: now.Add(-25 * time.Minute),
			Duration: 95 * time.Minute, Status: PlayTimeCompleted, ExitCode: &code0, GameVersion: "0.4.1",
		},
		{
			ID: 102, StartedAt: now.Add(-26 * time.Hour), EndedAt: now.Add(-22*time.Hour - 50*time.Minute),
			Duration: 3*time.Hour + 10*time.Minute, Status: PlayTimeCrashed, ExitCode: &codeErr, GameVersion: "0.4.1",
		},
		{
			ID: 101, StartedAt: now.Add(-50 * time.Hour), EndedAt: now.Add(-48*time.Hour - 15*time.Minute),
			Duration: 1*time.Hour + 45*time.Minute, Status: PlayTimeInterrupted, GameVersion: "0.4.0",
		},
	}
	sum := PlayTimeSummary{
		TotalDuration:  42*time.Hour + 30*time.Minute,
		TodayDuration:  95 * time.Minute,
		WeekDuration:   6*time.Hour + 20*time.Minute,
		MonthDuration:  18*time.Hour + 45*time.Minute,
		LaunchCount:    28,
		LongestSession: 4*time.Hour + 52*time.Minute,
		AverageSession: 1*time.Hour + 31*time.Minute,
		LastPlayedAt:   now.Add(-25 * time.Minute),
	}
	if active {
		started := now.Add(-22 * time.Minute)
		sum.ActiveRunning = true
		sum.ActiveStartedAt = started
		sessions = append([]PlayTimeSession{{
			ID: 104, StartedAt: started, Duration: 22 * time.Minute, Status: PlayTimeRunning, GameVersion: "0.4.1",
		}}, sessions...)
	}
	return PlayTimeSnapshot{
		FetchedAt:     now,
		Summary:       sum,
		Recent7:       recent7,
		Recent30:      recent30,
		HeatmapYear:   now.Year(),
		YearHeatmap:   yearHeatmap,
		CalendarYear:  now.Year(),
		CalendarMonth: int(now.Month()),
		MonthDays:     monthDays,
		Years:         []int{now.Year() - 1, now.Year()},
		Sessions:      sessions,
	}
}

func TestHomePlayTimePillPopoverAndMutualExclusion(t *testing.T) {
	// Without PlayTime loaded, Home stays untouched.
	s := NewShell(normalFixture(state.ManagedReady))
	tt := ui.NewTester(s.View, 1280, 720)
	if _, ok := tt.AccessByRole(ui.RoleButton, "查看游戏时长"); ok {
		t.Fatal("home must not show playtime pill before playtime state is loaded")
	}
	s.Dispose()

	// With both PlayTime and Stamina available, both pills fit without overlapping.
	m := normalFixture(state.ManagedReady)
	m.CheckIn.Linked = true
	m.CheckIn.Loaded = true
	m.CheckIn.Role = state.CheckInRole{
		RoleID: "218020980063", Name: "测试角色", Level: 50, WorldLevel: 6,
		Stamina: 200, StaminaMax: 320, DayValue: 80, WeekRemain: 2,
		FetchedAt: time.Now(),
	}
	s = NewShell(m)
	defer s.Dispose()
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
	s.now = now
	s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(now, false))

	tt = ui.NewTester(s.View, 1280, 720)
	ptPill, ok := tt.AccessByRole(ui.RoleButton, "查看游戏时长")
	if !ok {
		t.Fatal("playtime pill missing on home")
	}
	stPill, ok := tt.AccessByRole(ui.RoleButton, "查看体力与活跃度")
	if !ok {
		t.Fatal("stamina pill missing on home")
	}
	if ptPill.Bounds.X+ptPill.Bounds.W > stPill.Bounds.X+1 {
		t.Fatalf("playtime pill collides with stamina pill: playtime=%+v stamina=%+v", ptPill.Bounds, stPill.Bounds)
	}
	if !tt.HasText("42.5 小时") {
		t.Fatal("playtime pill did not display compact total duration")
	}

	// Open playtime popover and verify upward bloom entrance animation.
	if err := tt.Click("查看游戏时长"); err != nil {
		t.Fatalf("click playtime pill: %v", err)
	}
	startCard, ok := tt.Find("游戏时长概览")
	if !ok {
		t.Fatal("playtime popover did not open")
	}
	tt.Advance(260 * time.Millisecond)
	card, ok := tt.Find("游戏时长概览")
	if !ok {
		t.Fatal("playtime popover missing after settling")
	}
	if startCard.Y <= card.Y {
		t.Fatalf("playtime popover has no upward enter transition: start=%v settled=%v", startCard, card)
	}
	// 体力按钮的文字宽度随系统字体变化，时长浮层应与自己的按钮右对齐。
	if !near(card.X+card.W, ptPill.Bounds.X+ptPill.Bounds.W, 1) || card.Y+card.H > ptPill.Bounds.Y {
		t.Fatalf("playtime popover must sit above its button, aligned at the right: card=%+v button=%+v", card, ptPill.Bounds)
	}
	if card.X < homeLeft+newsWidth || card.X+card.W > 1280-dockRight+1 || card.Y < 0 || card.Y+card.H > 720-homeBottom-homeDockHeight {
		t.Fatalf("playtime popover leaves command-deck bounds: %+v", card)
	}
	for _, want := range []string{"游戏时长", "42 小时 30 分钟", "近 7 天趋势", "详细统计", "仅统计通过 Oddward 启动的会话"} {
		if !tt.HasText(want) {
			t.Fatalf("playtime popover missing %q", want)
		}
	}

	// Opening stamina closes playtime popover cleanly.
	if err := tt.Click("查看体力与活跃度"); err != nil {
		t.Fatalf("click stamina pill: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	if tt.HasText("游戏时长概览") {
		t.Fatal("opening stamina popover did not close playtime popover")
	}
}

func TestHomePlayTimePopoverGeometry(t *testing.T) {
	m := normalFixture(state.ManagedReady)
	s := NewShell(m)
	defer s.Dispose()
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
	s.now = now
	s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(now, false))

	tt := ui.NewTester(s.View, 1280, 720)
	if err := tt.Click("查看游戏时长"); err != nil {
		t.Fatalf("click playtime pill: %v", err)
	}
	tt.Advance(260 * time.Millisecond)

	popover, ok := tt.Find("游戏时长概览")
	if !ok {
		t.Fatal("playtime popover missing")
	}
	noteLabel := Localize("仅统计通过 Oddward 启动的会话")
	note, ok := tt.Find(noteLabel)
	if !ok {
		t.Fatal("playtime popover footnote missing")
	}
	const tol float32 = 0.5
	if note.X < popover.X-tol || note.Y < popover.Y-tol || note.X+note.W > popover.X+popover.W+tol || note.Y+note.H > popover.Y+popover.H+tol {
		t.Fatalf("playtime footnote leaves popover: note=%+v popover=%+v", note, popover)
	}
	chart, ok := tt.Find(Localize("近 7 天"))
	if !ok {
		t.Fatal("playtime mini chart missing")
	}
	if note.Y < chart.Y+chart.H-tol {
		t.Fatalf("playtime footnote overlaps mini chart: note=%+v chart=%+v", note, chart)
	}
	weekdayLabels := map[string]bool{}
	for _, d := range []string{"一", "二", "三", "四", "五", "六", "日", "今"} {
		weekdayLabels[Localize(d)] = true
	}
	seen := 0
	for _, a := range tt.AccessAll() {
		if a.Role != ui.RoleText || !weekdayLabels[a.Name] {
			continue
		}
		if a.Bounds.X < popover.X || a.Bounds.X+a.Bounds.W > popover.X+popover.W ||
			a.Bounds.Y < popover.Y || a.Bounds.Y+a.Bounds.H > popover.Y+popover.H {
			continue
		}
		seen++
		if a.Bounds.Y+a.Bounds.H > note.Y+tol {
			t.Fatalf("playtime footnote overlaps weekday label %q: label=%+v note=%+v", a.Name, a.Bounds, note)
		}
	}
	if seen == 0 {
		t.Fatal("playtime popover shows no weekday labels")
	}
}

func TestPlayTimeDialogChartsCalendarDeleteAndExport(t *testing.T) {
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
	snap := samplePlayTimeSnapshot(now, true)
	fake := &fakePlayTimeBackend{snapshot: snap, changes: make(chan struct{}, 1)}

	m := normalFixture(state.ManagedReady)
	s := NewShell(m)
	defer s.Dispose()
	s.now = now
	s.PlayTimeBackend = fake
	s.PickPlayTimeExport = func(_ context.Context, suggested string, _ state.PlayTimeExportFormat) (string, error) {
		return `C:\temp\` + suggested, nil
	}
	s.SetPlayTimeSnapshot(snap)

	tt := ui.NewTester(s.View, 1280, 720)
	// Open popover -> click "详细统计" and verify modal entrance animation.
	if err := tt.Click("查看游戏时长"); err != nil {
		t.Fatalf("open popover: %v", err)
	}
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click("详细统计"); err != nil {
		t.Fatalf("open detail dialog: %v", err)
	}
	startDlg, ok := tt.AccessByRole(ui.RoleDialog, "游戏时长统计")
	if !ok {
		t.Fatal("playtime statistics dialog did not mount")
	}
	tt.Advance(340 * time.Millisecond)

	if s.Model.Overlay != state.OverlayPlayTime {
		t.Fatalf("overlay = %v, want OverlayPlayTime", s.Model.Overlay)
	}
	dlg, ok := tt.AccessByRole(ui.RoleDialog, "游戏时长统计")
	if !ok {
		t.Fatal("playtime statistics dialog missing")
	}
	if startDlg.Bounds.Y <= dlg.Bounds.Y {
		t.Fatalf("playtime dialog has no upward bloom entrance: start=%+v settled=%+v", startDlg.Bounds, dlg.Bounds)
	}
	if math.Abs(float64(dlg.Bounds.X+dlg.Bounds.W/2-640)) > 2 || math.Abs(float64(dlg.Bounds.Y+dlg.Bounds.H/2-360)) > 2 {
		t.Fatalf("playtime dialog not centered in 1280x720: %+v", dlg.Bounds)
	}

	// Verify yearly heatmap weekday labels and month labels align with matrix rows/columns.
	if _, ok := tt.AccessByRole(ui.RoleGroup, "年度唱盘"); !ok {
		t.Fatal("缺少年度唱盘")
	}
	matrix, ok := tt.AccessByRole(ui.RoleGroup, "年度活跃热力图")
	if !ok {
		t.Fatal("yearly heatmap matrix missing")
	}
	slotH := matrix.Bounds.H / 7
	for _, check := range []struct {
		lbl string
		row float32
	}{
		{"一", 0}, {"三", 2}, {"五", 4}, {"日", 6},
	} {
		r, ok := tt.Find(check.lbl)
		if !ok {
			t.Fatalf("heatmap weekday label %q missing", check.lbl)
		}
		gotCY := r.Y + r.H/2
		wantCY := matrix.Bounds.Y + (check.row+0.5)*slotH
		if math.Abs(float64(gotCY-wantCY)) > 2.5 {
			t.Fatalf("weekday %q misaligned vertically: center=%.1f want=%.1f (matrix=%+v)", check.lbl, gotCY, wantCY, matrix.Bounds)
		}
	}
	jan, ok := tt.Find("1月")
	if !ok || math.Abs(float64(jan.X-matrix.Bounds.X)) > 2.5 {
		t.Fatalf("1月 label must align with matrix left edge: jan=%+v matrix=%+v", jan, matrix.Bounds)
	}
	dec, ok := tt.Find("12月")
	if !ok {
		t.Fatal("12月 label missing")
	}
	// 2026 starts Thu (lead=3), Dec 1 is day index 334 -> col = (3+334)/7 = 48 out of 53 cols.
	wantDecX := matrix.Bounds.X + (48.0/53.0)*matrix.Bounds.W
	if math.Abs(float64(dec.X-wantDecX)) > 3.5 {
		t.Fatalf("12月 label misaligned: x=%.1f want=%.1f (matrix=%+v)", dec.X, wantDecX, matrix.Bounds)
	}

	// Overview tab assertions: KPIs, 7d/30d bar chart, yearly heatmap & monthly calendar toggle.
	for _, want := range []string{"累计游玩", "今日游玩", "本周 / 本月", "单次最长", "每日趋势", "游玩活跃度", "年度热力图", "月度日历"} {
		if !tt.HasText(want) {
			t.Fatalf("overview tab missing %q", want)
		}
	}
	if err := tt.Click("近 30 天"); err != nil || s.Model.PlayTime.ChartRange != state.PlayTimeRange30Days {
		t.Fatalf("switch to 30d trend: err=%v range=%v", err, s.Model.PlayTime.ChartRange)
	}
	tt.Advance(240 * time.Millisecond)
	if err := tt.Click("月度日历"); err != nil || s.Model.PlayTime.CalendarMode != state.PlayTimeCalMonth {
		t.Fatalf("switch to month calendar: err=%v mode=%v", err, s.Model.PlayTime.CalendarMode)
	}
	tt.Advance(240 * time.Millisecond)
	if !tt.HasText("周一") || !tt.HasText("周日") {
		t.Fatal("monthly calendar missing weekday headers")
	}
	// Last day of Dec 2026 must fit completely inside the dialog without clipping.
	day31, ok := tt.AccessByRole(ui.RoleButton, "日历 2026-12-31，0 分钟")
	if !ok {
		t.Fatal("monthly calendar day 31 cell missing")
	}
	if day31.Bounds.Y+day31.Bounds.H > dlg.Bounds.Y+dlg.Bounds.H-34 {
		t.Fatalf("monthly calendar bottom row clips near dialog footer: day31=%+v dlg=%+v", day31.Bounds, dlg.Bounds)
	}
	// Partial first/last calendar rows must align column-for-column with full rows (all Tuesdays: Dec 1, 8, 15, 22, 29).
	day8, ok := tt.AccessByRole(ui.RoleButton, "日历 2026-12-08，57 分钟")
	if !ok {
		t.Fatal("monthly calendar day 8 cell missing")
	}
	day1, ok := tt.AccessByRole(ui.RoleButton, "日历 2026-12-01，2 小时 38 分钟")
	if !ok {
		t.Fatal("monthly calendar day 1 cell missing")
	}
	day29, ok := tt.AccessByRole(ui.RoleButton, "日历 2026-12-29，0 分钟")
	if !ok {
		t.Fatal("monthly calendar day 29 cell missing")
	}
	if math.Abs(float64(day1.Bounds.X-day8.Bounds.X)) > 1.0 || math.Abs(float64(day1.Bounds.W-day8.Bounds.W)) > 1.0 {
		t.Fatalf("calendar row 1 misaligned with row 2: day1=%+v day8=%+v", day1.Bounds, day8.Bounds)
	}
	if math.Abs(float64(day29.Bounds.X-day8.Bounds.X)) > 1.0 || math.Abs(float64(day29.Bounds.W-day8.Bounds.W)) > 1.0 {
		t.Fatalf("calendar last row misaligned with row 2: day29=%+v day8=%+v", day29.Bounds, day8.Bounds)
	}

	// Export CSV triggers picker + backend Export.
	if err := tt.Click("导出 CSV"); err != nil {
		t.Fatalf("click export CSV: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.pump()
		tt.Advance(20 * time.Millisecond)
		if !s.Model.PlayTime.Busy && s.Model.PlayTime.Notice != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	fake.mu.Lock()
	gotPath, gotFmt := fake.exportedPath, fake.exportedFmt
	fake.mu.Unlock()
	if gotPath == "" || gotFmt != state.PlayTimeExportCSV {
		t.Fatalf("export backend call = (%q, %v), want CSV path", gotPath, gotFmt)
	}

	// Switch to Records tab and delete one finished session via confirmation.
	if err := tt.Click("游玩记录 (4)"); err != nil {
		t.Fatalf("switch to records tab: %v", err)
	}
	if !tt.HasText("正常结束") || !tt.HasText("异常退出 (5)") || !tt.HasText("记录中断") {
		t.Fatal("records tab missing session status labels")
	}
	s.Dispatch(state.Event{Kind: state.PlayTimeRequestDelete, PlayTime: state.PlayTimePayload{SessionID: 103}})
	tt.Advance(50 * time.Millisecond)
	if _, ok := tt.AccessByRole(ui.RoleAlertDialog, "确认删除游玩记录"); !ok {
		t.Fatal("delete confirmation alert dialog missing")
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("confirm delete click: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.pump()
		tt.Advance(20 * time.Millisecond)
		fake.mu.Lock()
		n := len(fake.deletedIDs)
		fake.mu.Unlock()
		if n == 1 && !s.Model.PlayTime.Busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	fake.mu.Lock()
	delIDs := append([]int64(nil), fake.deletedIDs...)
	fake.mu.Unlock()
	if len(delIDs) != 1 || delIDs[0] != 103 {
		t.Fatalf("deletedIDs = %v, want [103]", delIDs)
	}
	// Verify delete did NOT strand Busy even when backend.Changes() fires concurrently.
	if s.Model.PlayTime.Busy {
		t.Fatal("PlayTime.Busy remained stuck true after delete completed")
	}

	// Verify closing a load error banner dismisses it cleanly.
	s.Model.PlayTime.Error = "模拟读取失败"
	s.Model.PlayTime.Notice = ""
	s.markDirty(dirtyOverlay)
	tt.Advance(40 * time.Millisecond)
	if !tt.HasText("模拟读取失败") {
		t.Fatal("load error banner did not render")
	}
	if err := tt.Click("关闭提示"); err != nil {
		t.Fatalf("click close notice button: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	if s.Model.PlayTime.Error != "" || tt.HasText("模拟读取失败") {
		t.Fatalf("closing error banner did not clear PlayTime.Error: %q", s.Model.PlayTime.Error)
	}
}

func TestPlayTimeLiveDaysAdvanceAllChartsWhileRunning(t *testing.T) {
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
	snap := samplePlayTimeSnapshot(now, true)
	s := NewShell(normalFixture(state.ManagedRunning))
	defer s.Dispose()
	s.now = now
	s.SetPlayTimeSnapshot(snap)

	// Advance 25 minutes while game stays running without reloading from DB.
	s.now = now.Add(25 * time.Minute)
	wantToday := 95*time.Minute + 25*time.Minute

	sum, live := s.playTimeLiveSummary()
	if sum.TodayDuration != wantToday || live != 47*time.Minute {
		t.Fatalf("live summary = (today=%v live=%v), want (%v, 47m)", sum.TodayDuration, live, wantToday)
	}
	for name, series := range map[string][]PlayTimeDay{
		"Recent7":     s.playTimeLiveDays(s.playtime.snapshot.Recent7),
		"Recent30":    s.playTimeLiveDays(s.playtime.snapshot.Recent30),
		"YearHeatmap": s.playTimeLiveDays(s.playtime.snapshot.YearHeatmap),
		"MonthDays":   s.playTimeLiveDays(s.playtime.snapshot.MonthDays),
	} {
		var found bool
		for _, d := range series {
			if d.Date == "2026-12-16" {
				found = true
				if d.Duration != wantToday {
					t.Fatalf("%s today duration = %v, want %v", name, d.Duration, wantToday)
				}
			}
		}
		if !found {
			t.Fatalf("%s missing today bucket 2026-12-16", name)
		}
	}
}
