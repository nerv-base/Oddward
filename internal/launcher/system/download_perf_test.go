// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/gamedl"
)

func TestPerfProfileStrictBoundedState(t *testing.T) {
	ctx := context.Background()
	for name, data := range map[string][]byte{
		"unknown":    []byte(`{"version":1,"url":"secret"}`),
		"wrong-case": []byte(`{"Version":1}`),
		"duplicate":  []byte(`{"version":1,"version":1}`),
		"null-rate":  []byte(`{"version":1,"netBytesPerSecond":null}`),
		"negative":   []byte(`{"version":1,"netBytesPerSecond":-1}`),
		"huge-rate":  []byte(`{"version":1,"netBytesPerSecond":1099511627777}`),
		"version":    []byte(`{"version":2}`),
		"trailing":   []byte(`{"version":1} {}`),
		"oversize":   bytes.Repeat([]byte(" "), 32769),
		"raw-key":    []byte(`{"version":1,"volumes":[{"key":"C:\\private"}]}`),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			profileDir := filepath.Join(dir, "download-perf")
			if err := os.Mkdir(profileDir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(profileDir, "profile.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			p, err := LoadPerfProfile(ctx, dir)
			if !errors.Is(err, ErrPerfProfile) || strings.Contains(err.Error(), dir) {
				t.Fatalf("expected sanitized rejection, got %v", err)
			}
			if p.Rates("") != (PerfRates{900000, 367 << 20, 939 << 20}) {
				t.Fatal("corrupt data escaped into rates")
			}
			if err = RecordPerfSample(ctx, dir, strings.Repeat("a", 64), PerfSample{NetworkBytes: 36_000_000, NetworkDuration: 20 * time.Second}); !errors.Is(err, ErrPerfProfile) {
				t.Fatalf("overwrote invalid state: %v", err)
			}
		})
	}
}

func TestPerfProfileShortSamplesDoNotCreateStateAndInvalidSamplesReject(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	key := strings.Repeat("a", 64)
	if err := RecordPerfSample(ctx, dir, key, PerfSample{NetworkBytes: 1_000_000, NetworkDuration: 20*time.Second - time.Nanosecond}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "download-perf")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("short sample persisted: %v", err)
	}
	for _, sample := range []PerfSample{{NetworkBytes: -1}, {HashReadBytes: 10}, {RebuildIOBytes: 20, RebuildDuration: -time.Second}, {NetworkBytes: 1 << 60, NetworkDuration: 20 * time.Second}} {
		if err := RecordPerfSample(ctx, dir, key, sample); !errors.Is(err, ErrPerfProfile) {
			t.Fatalf("invalid sample accepted: %+v: %v", sample, err)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := RecordPerfSample(ctx, dir, key, PerfSample{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestPerfProfileBoundedVolumeHistoryAndConcurrentWriters(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	sample := PerfSample{HashReadBytes: 20 * (500 << 20), HashDuration: 20 * time.Second}
	for i := 0; i < 18; i++ {
		if err := RecordPerfSample(ctx, dir, fmt.Sprintf("%064x", i), sample); err != nil {
			t.Fatal(err)
		}
	}
	p, err := LoadPerfProfile(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Volumes) != 16 || p.Volumes[0].Key != fmt.Sprintf("%064x", 2) {
		t.Fatalf("unbounded or unfair volume history: %+v", p)
	}
	if got := p.Rates(fmt.Sprintf("%064x", 0)); got.HashBytesPerSecond != 367<<20 {
		t.Fatalf("evicted volume borrowed rate: %+v", got)
	}
	key := strings.Repeat("f", 64)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- RecordPerfSample(ctx, dir, key, PerfSample{NetworkBytes: 36_000_000, NetworkDuration: 20 * time.Second})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err = LoadPerfProfile(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Rates(key).NetBytesPerSecond; got != 1709897 {
		t.Fatalf("lost concurrent EMA update: %d", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "download-perf", "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(dir)) || bytes.Contains(data, []byte("http")) {
		t.Fatal("profile leaked path or URL")
	}
}

func TestPerfProfileBackendVolumeIdentityIsOpaqueAndStable(t *testing.T) {
	dir := t.TempDir()
	first, err := downloadPerfVolumeKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(dir, "child")
	if err = os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	second, err := downloadPerfVolumeKey(child)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || !validPerfKey(first) {
		t.Fatalf("volume key not stable: %q %q", first, second)
	}
	b := &GameDownloadBackend{StateRoot: t.TempDir()}
	if err = b.recordDownloadPerf(context.Background(), dir, PerfSample{NetworkBytes: 36_000_000, NetworkDuration: 20 * time.Second}); err != nil {
		t.Fatal(err)
	}
	rates, err := b.downloadPerfRates(context.Background(), child)
	if err != nil || rates.NetBytesPerSecond != 1125000 {
		t.Fatalf("backend rates=%+v err=%v", rates, err)
	}
}

func TestPerfProfileDefaultsAndPersistentTwentySecondEMA(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	key := strings.Repeat("a", 64)
	p, err := LoadPerfProfile(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := PerfRates{900000, 367 << 20, 939 << 20}
	if got := p.Rates(key); got != want {
		t.Fatalf("missing profile rates=%+v want=%+v", got, want)
	}
	sample := PerfSample{NetworkBytes: 36_000_000, NetworkDuration: 20 * time.Second, HashReadBytes: 20 * (500 << 20), HashDuration: 20 * time.Second, RebuildIOBytes: 20 * (1000 << 20), RebuildDuration: 20 * time.Second}
	if err = RecordPerfSample(ctx, dir, key, sample); err != nil {
		t.Fatal(err)
	}
	p, err = LoadPerfProfile(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	// EMA alpha=1/4, seeded with the documented default.
	want = PerfRates{1_125_000, 400.25 * (1 << 20), 954.25 * (1 << 20)}
	if got := p.Rates(key); got != want {
		t.Fatalf("persisted rates=%+v want=%+v", got, want)
	}
	if got := p.Rates(strings.Repeat("b", 64)); got != (PerfRates{1_125_000, 367 << 20, 939 << 20}) {
		t.Fatalf("other volume borrowed disk rate: %+v", got)
	}
}

func TestPerfAggregateShortWork(t *testing.T) {
	dir, key := t.TempDir(), strings.Repeat("f", 64)
	var w activeWork
	start := time.Unix(1, 0)
	for range 3 {
		w.start(start)
		w.start(start)
		start = start.Add(time.Second)
		w.finish(start, 32<<20)
		w.finish(start, 32<<20)
		start = start.Add(time.Second)
	}
	if w.duration != 3*time.Second || w.bytes != 192<<20 {
		t.Fatalf("活跃时间 %s，字节 %d", w.duration, w.bytes)
	}
	sample := PerfSample{RebuildIOBytes: w.bytes, RebuildDuration: w.duration, NetworkBytes: 16 << 20, NetworkDuration: 5 * time.Second, HashReadBytes: 64 << 20, HashDuration: 2 * time.Second}
	if err := RecordPerfSample(t.Context(), dir, key, sample); err != nil {
		t.Fatal(err)
	}
	p, err := LoadPerfProfile(t.Context(), dir)
	want := PerfRates{perfEMA(900000, (16<<20)/5), perfEMA(367<<20, 32<<20), perfEMA(939<<20, 64<<20)}
	if err != nil || p.Rates(key) != want {
		t.Fatalf("短任务未累计 %+v %v", p, err)
	}
}

func TestPatchPressureBackoff(t *testing.T) {
	var c patchControl
	c.init(false)
	c.last = time.Unix(1, 0)
	s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30}
	advance := func(mib int64) { c.update(c.last.Add(2*time.Second), c.bytes+mib<<20, 5, s) }
	advance(100)
	if c.slots != 2 {
		t.Fatal(c)
	}
	advance(80)
	if c.slots != 1 {
		t.Fatal(c)
	}
	advance(100)
	advance(130)
	if c.slots != 1 {
		t.Fatal("冷却期重复扩容")
	}
	s.available = 64 << 20
	advance(160)
	if c.network != 1 || c.slots != 1 {
		t.Fatal(c)
	}
}
func BenchmarkPatchControl(b *testing.B) {
	var c patchControl
	c.init(false)
	c.last = time.Unix(1, 0)
	s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30}
	b.ReportAllocs()
	for b.Loop() {
		c.update(c.last.Add(2*time.Second), c.bytes+64<<20, 4, s)
	}
}

func TestDeviceHistorySeparateBoundedAndAged(t *testing.T) {
	dir, key := t.TempDir(), strings.Repeat("b", 64)
	now := time.Unix(1000000, 0)
	v1 := PerfSample{NetworkDuration: 10 * time.Second, NetworkBytes: 20 << 20}
	if err := RecordPerfSample(t.Context(), dir, key, v1); err != nil {
		t.Fatal(err)
	}
	before, _ := LoadPerfProfile(t.Context(), dir)
	var samples patchHistory
	for range 28 {
		for _, workers := range []int{1, 2} {
			samples = append(samples, patchObservation{Workers: workers, Rate: 100, At: now.Unix(), Overlap: true})
		}
	}
	if err := savePatchHistory(t.Context(), dir, key, samples); err != nil {
		t.Fatal(err)
	}
	h := readPatchHistory(dir, key)
	if len(h) != 48 || !h.avoid(1, 2, true, now) || h.avoid(1, 2, false, now) || h.avoid(1, 2, true, now.Add(8*24*time.Hour)) {
		t.Fatal("历史窗口误判")
	}
	if after, err := LoadPerfProfile(t.Context(), dir); err != nil || before.Rates(key) != after.Rates(key) {
		t.Fatal("破坏旧档案")
	}
	for _, bad := range [][]byte{[]byte("{"), bytes.Repeat([]byte("x"), historyLimit+1), []byte(`{"Version":2,"Entries":[],"ignored":1}`)} {
		if err := os.WriteFile(filepath.Join(dir, "download-perf", historyFile), bad, 0600); err != nil {
			t.Fatal(err)
		}
		if readPatchHistory(dir, key) != nil {
			t.Fatal("接受损坏档案")
		}
	}
}

func TestDeviceHistoryRejectsInvalidCheckpointBeforeReplace(t *testing.T) {
	dir, key := t.TempDir(), strings.Repeat("b", 64)
	valid := patchObservation{Workers: 2, Rate: 32 << 20, At: time.Now().Unix()}
	if err := savePatchHistory(t.Context(), dir, key, patchHistory{valid}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []patchObservation{
		{Workers: 1, Rate: 1, At: valid.At, Network: perfProfileMaxRate + 1},
		{Workers: 1, Rate: 1, At: valid.At, Mirror: &gamedl.MirrorTiming{Requests: 1, Failures: 2, Busy: time.Second}},
		{Workers: 5, Rate: 1, At: valid.At},
	} {
		if err := savePatchHistory(t.Context(), dir, key, patchHistory{bad}); !errors.Is(err, ErrPerfProfile) {
			t.Fatalf("异常样本写入了正常档案，err=%v", err)
		}
		if h := readPatchHistory(dir, key); len(h) != 1 || h[0] != valid {
			t.Fatal("原档案损坏")
		}
	}
}

func TestPatchControlOnlyProbesWhenRebuildAffectsTail(t *testing.T) {
	var c patchControl
	c.init(false)
	c.last = time.Unix(1, 0)
	c.prior = patchPressure{total: 32 << 30, available: 8 << 30, commit: 8 << 30}
	s := c.prior
	s.networkBytes = 16 << 20
	c.update(c.last.Add(2*time.Second), 128<<20, 5, s)
	if c.slots != 1 {
		t.Fatal("未知积压不应放大并发")
	}
	c.workLeft = 100 << 20
	s.networkBytes += 16 << 20
	s.remaining = 1 << 30
	c.update(c.last.Add(2*time.Second), c.bytes+256<<20, 5, s)
	if c.slots != 1 {
		t.Fatal("网络主导时不应扩容")
	}
	s.remaining = 1 << 20
	s.networkBytes += 16 << 20
	c.update(c.last.Add(2*time.Second), c.bytes+320<<20, 5, s)
	if c.slots != 2 {
		t.Fatal("有积压且缩短尾段时应探测更高档")
	}

}

func TestPatchControlDistinguishesNetworkAndWritePressure(t *testing.T) {
	var c patchControl
	c.init(false)
	c.slots = 3
	c.last = time.Unix(1, 0)
	s := patchPressure{total: 32 << 30, available: 8 << 30, commit: 8 << 30, writeP95: time.Millisecond}
	for i, mib := range []int64{100, 70, 48} {
		s.networkBytes += mib << 20
		if i == 2 {
			s.writeP95 = 10 * time.Millisecond
		}
		c.update(c.last.Add(2*time.Second), c.bytes+128<<20, 0, s)
		if i < 2 && c.slots != 3 {
			t.Fatal("只因网络波动降低重建并发")
		}
	}
	if c.slots != 2 || c.cooldown != 2 {
		t.Fatal("联合拥塞没有回退")
	}
	for _, obs := range c.observations {
		if obs.WriteNS > 2*int64(time.Millisecond) {
			t.Fatal("拥塞样本污染正常档案")
		}
	}
}

func TestVerifyBudgetUsesOnlyStableAdjacentMeasurements(t *testing.T) {
	now := time.Unix(100, 0)
	s := patchPressure{total: 16 << 30, available: 8 << 30, commit: 4 << 30}
	var h patchHistory
	if verifyBlobWorkers(8, 16, s, h, now) != 2 {
		t.Fatal("无历史时应从两个槽位开始")
	}
	for range 3 {
		h = append(h, patchObservation{Workers: 2, Rate: 100, At: now.Unix()}, patchObservation{Workers: 3, Rate: 115, At: now.Unix()})
	}
	if verifyBlobWorkers(8, 16, s, h, now) != 3 {
		t.Fatal("未采用已验证的相邻档位")
	}
	s.commit = 128 << 20
	if verifyBlobWorkers(8, 16, s, h, now) != 1 {
		t.Fatal("提交余量不足仍扩容")
	}
}

func TestPatchControlRecoversAfterShortJobs(t *testing.T) {
	var c patchControl
	c.init(false)
	c.last = time.Unix(100, 0)
	s := patchPressure{total: 32 << 30, available: 8 << 30, commit: 8 << 30}
	for range 3 {
		c.update(c.last.Add(2*time.Second), c.bytes+128<<20, 0, s)
	}
	c.update(c.last.Add(2*time.Second), c.bytes+128<<20, 6, s)
	if c.slots != 2 {
		t.Fatal("队列从空转为积压后未尝试相邻档", c.slots)
	}
}

func TestPatchLongQueueRespectsSustainedSlowdown(t *testing.T) {
	now := time.Unix(500, 0)
	var c patchControl
	c.init(false)
	s := patchPressure{total: 16 << 30, available: 3 << 30, commit: 4 << 30}
	for range 3 {
		c.history = append(c.history,
			patchObservation{Workers: 1, At: now.Unix(), Rate: 100 << 20, Sustained: true},
			patchObservation{Workers: 2, At: now.Unix(), Rate: 80 << 20, Sustained: true})
	}
	for range 5 {
		c.history = append(c.history,
			patchObservation{Workers: 1, At: now.Unix(), Rate: 100 << 20},
			patchObservation{Workers: 2, At: now.Unix(), Rate: 160 << 20})
	}
	c.workLeft = 12 << 30
	if got := c.startSlots(now, s, 8, patchSolidState); got != 1 {
		t.Errorf("长任务仍沿用短时峰值选择 %d 槽", got)
	}
	c.workLeft = 128 << 20
	if got := c.startSlots(now, s, 8, patchSolidState); got != 2 {
		t.Errorf("持续写入降速影响了短任务 %d", got)
	}
}

func TestPatchInitialBudgetAndHistory(t *testing.T) {
	now := time.Now()
	var c patchControl
	c.init(false)
	s := patchPressure{total: 16 << 30, available: 3 << 30, commit: 3 << 30}
	if c.startSlots(now, s, 8, patchConservative) != 1 || c.startSlots(now, s, 8, patchSolidState) != 2 {
		t.Fatal("未知卷或快速卷起始档错误")
	}
	for range 3 {
		c.history = append(c.history, patchObservation{At: now.Unix(), Workers: 1, Rate: 100}, patchObservation{At: now.Unix(), Workers: 2, Rate: 104})
	}
	if c.startSlots(now, s, 8, patchSolidState) != 1 {
		t.Fatal("忽略历史退化")
	}
	c.history = nil
	s.battery = true
	if c.startSlots(now, s, 8, patchSolidState) != 1 {
		t.Fatal("电池供电仍扩容")
	}
	s.battery = false
	s.available = 128 << 20
	if c.startSlots(now, s, 8, patchSolidState) != 1 {
		t.Fatal("忽略内存压力")
	}
}

func TestPatchCachedBatchStartsBeforeFirstWindow(t *testing.T) {
	now := time.Unix(100, 0)
	var c patchControl
	c.init(false)
	c.workLeft = 512 << 20
	s := patchPressure{total: 16 << 30, available: 3 << 30, commit: 4 << 30}
	check := func(want int) {
		t.Helper()
		if got := c.startSlots(now, s, 12, patchNVMe); got != want {
			t.Fatalf("缓存短任务初始并发 %d，期望 %d", got, want)
		}
	}
	check(4)
	c.ceiling = 3
	check(3)
	c.ceiling = 4
	s.remaining = 1 << 20
	check(2)
	s.remaining = 0
	s.commit = 512 << 20
	check(2)
	s.commit = 4 << 30
	s.battery = true
	check(1)
	s.battery = false
	c.workLeft = 3 << 30
	check(2)
	c.workLeft = 512 << 20
	if c.startSlots(now, s, 12, patchConservative) != 1 || c.startSlots(now, s, 12, patchSolidState) != 2 || c.startSlots(now, s, 4, patchNVMe) != 2 {
		t.Fatal("未知磁盘或处理器不足时扩大了并发")
	}
	for range 3 {
		c.history = append(c.history, patchObservation{At: now.Unix(), Workers: 2, Rate: 100}, patchObservation{At: now.Unix(), Workers: 3, Rate: 81})
	}
	check(2)
	c.init(true)
	check(1)
}

func TestPatchRepeatedSlowdownStopsProbing(t *testing.T) {
	var c patchControl
	c.init(false)
	c.last = time.Unix(100, 0)
	s := patchPressure{total: 16 << 30, available: 3 << 30, commit: 4 << 30}
	probes := 0
	for range 18 {
		before := c.slots
		// 该负载双槽持续慢于单槽，两个不同时间窗口复现后应停止尝试。
		mib := int64(128)
		if before > 1 {
			mib = 84
		}
		c.update(c.last.Add(2*time.Second), c.bytes+mib<<20, 10, s)
		if c.slots > before {
			probes++
		}
	}
	if probes == 0 || probes > 2 || c.slots != 1 {
		t.Fatalf("降速后仍反复升档，探测 %d 次，最后 %d 槽", probes, c.slots)
	}
}

func TestLearningAccumulatesOnlyMatchingActiveWindows(t *testing.T) {
	var c patchControl
	c.init(false)
	c.last = time.Unix(100, 0)
	s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30}
	c.prior = s
	advance := func(workers int, mib int64) {
		c.active, c.slots = workers, workers
		c.update(c.last.Add(2*time.Second), c.bytes+mib<<20, 0, s)
	}
	advance(2, 32)
	advance(1, 20)
	c.limited = true
	advance(2, 32)
	c.limited = false
	if len(c.observations) != 0 {
		t.Fatal("混入另一档并发或限速窗口")
	}
	advance(2, 32)
	if len(c.observations) != 1 || c.observations[0].Rate != 16<<20 || c.observations[0].Workers != 2 {
		t.Fatalf("稳定小窗口没有按实际活跃并发累计 %+v", c.observations)
	}
}

func TestPressureLimitsAlreadyRaisedConcurrency(t *testing.T) {
	for _, battery := range []bool{true, false} {
		var c patchControl
		c.init(false)
		c.slots, c.active = 4, 4
		c.last = time.Unix(100, 0)
		s := patchPressure{total: 16 << 30, available: 512 << 20, commit: 4 << 30, battery: battery}
		c.update(c.last.Add(2*time.Second), 128<<20, 8, s)
		if c.slots > 2 || battery && c.slots > 1 {
			t.Fatalf("压力升高后仍准入 %d 个任务，电池=%v", c.slots, battery)
		}
	}
}

func TestLearningRejectsFailedOrTransitionWindows(t *testing.T) {
	var c patchControl
	c.init(false)
	c.slots, c.active = 2, 2
	c.last = time.Unix(100, 0)
	s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30}
	for i := range 3 {
		c.changed = true
		c.update(c.last.Add(2*time.Second), c.bytes+(128>>i)<<20, 4, s)
		c.slots = 2
		c.cooldown = 0
	}
	if c.slowdowns[2] != 0 || len(c.observations) != 0 {
		t.Fatal("调档过渡误记为稳定降速")
	}
}

func TestOfficialMirrorLearningRejectsStaleAndDegradedRanges(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	var mirrors [8]gamedl.MirrorTiming
	mirrors[0] = gamedl.MirrorTiming{Bytes: 32 << 20, Requests: 4, Ranges: 4, Busy: 8 * time.Second, Headers: time.Second}
	mirrors[1] = gamedl.MirrorTiming{Bytes: 32 << 20, Requests: 4, Ranges: 4, Busy: 4 * time.Second, Headers: time.Second}
	sample := PerfSample{NetworkDuration: 10 * time.Second, NetworkBytes: 64 << 20}
	for range 3 {
		if preferAlternateMirror(dir, now) {
			t.Fatal("样本不足仍然调整官方节点顺序")
		}
		recordMirrors(t.Context(), dir, false, gamedl.TransferTimings{Mirrors: &mirrors}, sample, now)
	}
	if !preferAlternateMirror(dir, now) || preferAlternateMirror(dir, now.Add(49*time.Hour)) {
		t.Fatal("稳定吞吐或短时效未生效")
	}
	mirrors[0], mirrors[1] = mirrors[1], mirrors[0]
	mirrors[0].Failures = 3
	mirrors[0].Ranges = 1
	for range 3 {
		recordMirrors(t.Context(), dir, true, gamedl.TransferTimings{Mirrors: &mirrors}, sample, now)
	}
	if preferAlternateMirror(dir, now) {
		t.Fatal("高失败率节点仍被优先选择")
	}
	data, err := os.ReadFile(filepath.Join(dir, "download-perf", historyFile))
	if err != nil || bytes.Contains(data, []byte("wmupd")) || bytes.Contains(data, []byte("https")) {
		t.Fatal("节点档案没有匿名化", err)
	}
}

func TestPatchWindowsSplitActiveConcurrencyAndIgnoreIdle(t *testing.T) {
	var c patchControl
	c.init(false)
	s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30}
	now := time.Unix(100, 0)
	c.measure(now, 0, s, 0, false)
	var written int64
	for range 4 {
		now = now.Add(500 * time.Millisecond)
		written += 16 << 20
		c.measure(now, written, s, 1, true)
		now = now.Add(500 * time.Millisecond)
		written += 32 << 20
		c.measure(now, written, s, 2, true)
		now = now.Add(time.Minute)
		c.measure(now, written, s, 0, false)
	}
	if len(c.observations) != 2 || c.observations[0].Rate != 32<<20 || c.observations[1].Rate != 64<<20 {
		t.Fatalf("并发切换与空闲污染了速率 %+v", c.observations)
	}
}

func TestPatchMemoryHistoryLimitsInitialWorkers(t *testing.T) {
	now := time.Now()
	var c patchControl
	c.init(false)
	c.workLeft = 512 << 20
	s := patchPressure{total: 8 << 30, available: 2 << 30, commit: 4 << 30}
	for range 3 {
		c.history = append(c.history, patchObservation{Workers: 3, Rate: 64 << 20, Growth: 88 << 20, At: now.Unix()})
	}
	if got := c.startSlots(now, s, 16, patchNVMe); got != 2 {
		t.Fatalf("忽略了同档实测内存增长，初始并发 %d", got)
	}
}

func TestVerifyAvoidsSlowerSecondWorker(t *testing.T) {
	now := time.Now()
	s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30}
	var h patchHistory
	for range 3 {
		h = append(h, patchObservation{Workers: 1, Rate: 170 << 20, At: now.Unix()}, patchObservation{Workers: 2, Rate: 120 << 20, At: now.Unix()})
	}
	if got := verifyBlobWorkers(16, 16, s, h, now); got != 1 {
		t.Fatalf("校验忽略稳定降速 %d", got)
	}
}

func TestLearningMergesShortTasksUnderProfileLock(t *testing.T) {
	dir, key := t.TempDir(), strings.Repeat("c", 64)
	now := time.Now().Unix()
	for i := range 4 {
		partial := patchObservation{Workers: 2, Bytes: 16 << 20, Rate: 32 << 20, At: now, PendingNS: int64(500 * time.Millisecond)}
		if err := savePatchHistory(t.Context(), dir, key, patchHistory{partial}); err != nil {
			t.Fatal(err)
		}
		h := readPatchHistory(dir, key)
		if i < 3 && len(h) > 0 {
			t.Fatal("不足两秒的片段被用于选路")
		}
		if i == 3 && (len(h) != 1 || h[0].Rate != 32<<20 || h[0].Bytes != 64<<20 || h[0].PendingNS != 0) {
			t.Fatalf("跨任务有效工作累计失败 %+v", h)
		}
	}
}

func TestPatchPressureRequiresStableProbe(t *testing.T) {
	for _, condition := range []string{"transition", "retry", "writes", "memory"} {
		t.Run(condition, func(t *testing.T) {
			var c patchControl
			c.init(false)
			c.last = time.Unix(1, 0)
			c.slots, c.active = 2, 2
			s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30, cpu: 100, idle: 80}
			c.prior = s
			switch condition {
			case "transition":
				c.changed = true
			case "retry":
				s.failures++
			case "writes":
				s.writeP95 = 40 * time.Millisecond
				c.prior.writeP95 = s.writeP95
			case "memory":
				s.available = 512 << 20
			}
			c.update(c.last.Add(2*time.Second), 128<<20, 4, s)
			if c.slots > 2 || len(c.observations) > 0 && condition != "memory" {
				t.Fatalf("过渡或受压窗口引起升档或错误学习，槽位=%d 样本=%d", c.slots, len(c.observations))
			}
		})
	}
}

func TestPatchPressureSevereJointCongestion(t *testing.T) {
	var c patchControl
	c.init(false)
	c.last = time.Unix(1, 0)
	c.slots, c.active = 4, 4
	s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30, writeP95: time.Millisecond}
	for i, mib := range []int64{128, 80, 30} {
		s.networkBytes += mib << 20
		if i == 2 {
			s.writeP95 = 64 * time.Millisecond
		}
		c.update(c.last.Add(2*time.Second), c.bytes+128<<20, 0, s)
	}
	if c.slots != 2 || c.cooldown < 2 {
		t.Fatalf("严重联合拥塞后仍准入 %d 个重建任务", c.slots)
	}
}
