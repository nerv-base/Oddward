// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/nerv-base/Oddward/internal/gamedl"
	"github.com/nerv-base/Oddward/internal/gameres"
)

// perfCopyPatch is an original uncompressed HDIFF13 fixture: copy the full old
// source and append a literal suffix. It contains no game or official patch data.
func perfCopyPatch(old, suffix []byte) []byte {
	covers := append([]byte{0, 0}, adapterPacked(uint64(len(old)), 0)...)
	controls := adapterPacked(uint64(len(old)+len(suffix)-1), 2)
	sections := [][]byte{covers, controls, nil, suffix}
	out := []byte("HDIFF13&\x00")
	for _, n := range []int{len(old) + len(suffix), len(old), 1} {
		out = append(out, adapterPacked(uint64(n), 0)...)
	}
	for _, section := range sections {
		out = append(out, adapterPacked(uint64(len(section)), 0)...)
		out = append(out, 0)
	}
	for _, section := range sections {
		out = append(out, section...)
	}
	return out
}

// This opt-in measurement exercises the actual planner, TLS download engine,
// MD5 verification, and adapter applier using small disposable synthetic data.
// It deliberately does not commit an installation or access external servers.
func TestPerfSyntheticDownloadBenchmarks(t *testing.T) {
	if os.Getenv("ODDWARD_SYNTHETIC_DOWNLOAD_BENCH") != "1" {
		t.Skip("opt-in synthetic measurement")
	}
	for _, name := range []string{"B1", "B2", "B3", "B3-pipeline"} {
		t.Run(name, func(t *testing.T) {
			h := newPatchAdapterHarness(t)
			ctx := context.Background()
			old := make([]byte, 1<<20)
			for i := range old {
				old[i] = byte((i*17 + i/251) % 251)
			}
			suffix := []byte("synthetic-next-version")
			targetData := append(append([]byte{}, old...), suffix...)
			oldID, targetID := adapterObject(old), h.serve(targetData)
			patchData := perfCopyPatch(old, suffix)
			patchID := h.serve(patchData)
			path := "Client/WindowsNoEditor/a.bin"
			if err := os.MkdirAll(filepath.Dir(filepath.Join(h.p.root, filepath.FromSlash(path))), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(h.p.root, filepath.FromSlash(path)), old, 0600); err != nil {
				t.Fatal(err)
			}
			manifest := &gameres.ResList{Tag: "baseTag", CheckHash: "next", Files: []gameres.File{{Path: path, MD5: targetID.MD5, Size: targetID.Size}}}
			graph := &gameres.PatchGraph{Edges: []gameres.PatchEntry{{Old: oldID, New: targetID, Blob: patchID, Version: "next"}}}
			local := downloadLocal{installed: map[string]gameres.Object{strings.ToUpper(path): oldID}, cached: map[gameres.Object]bool{}}
			wantNetwork := patchID.Size
			if name == "B2" {
				wantNetwork = targetID.Size
			}
			if strings.HasPrefix(name, "B3") {
				fullData := bytes.Repeat([]byte("second full fixture\n"), 55000)
				fullID := h.serve(fullData)
				manifest.Files = append(manifest.Files, gameres.File{Path: "Client/WindowsNoEditor/b.bin", MD5: fullID.MD5, Size: fullID.Size})
				wantNetwork += fullID.Size
			}
			rates := PerfProfile{}.Rates("")
			plan, err := gameres.BuildPlan(manifest, graph, local, gameres.Capabilities{PatchApply: name != "B2"}, gameres.AvailabilitySnapshot{}, gameres.BudgetInput{VolumeFreeBytes: math.MaxInt64, CacheFreeBytes: math.MaxInt64, ReserveBytes: 1, NetBytesPerSecond: rates.NetBytesPerSecond, IOBytesPerSecond: rates.IOBytesPerSecond, VerifyBytesPerSecond: rates.HashBytesPerSecond})
			if err != nil {
				t.Fatal(err)
			}
			h.p.plan = plan
			if name == "B2" && plan.Targets[0].Action != gameres.ActionFull || name != "B2" && plan.Targets[0].Action != gameres.ActionPatch {
				t.Fatalf("wrong primary route: %+v", plan)
			}
			if strings.HasPrefix(name, "B3") && (len(plan.Targets) != 2 || plan.Targets[1].Action != gameres.ActionFull || plan.Targets[1].Reason == "") {
				t.Fatalf("mixed route or fallback reason missing: %+v", plan)
			}
			task := h.p.transferTask()
			totalStart := time.Now()
			downloadStart := time.Now()
			var final gamedl.Progress
			observe := func(p gamedl.Progress) { final = p }
			if name == "B3-pipeline" {
				h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
				err = h.b.transferWithPatches(ctx, h.p, h.e, task, wantNetwork, nil, observe)
			} else {
				err = h.e.Run(ctx, task, observe)
			}
			if err != nil {
				t.Fatal(err)
			}
			downloadDuration := time.Since(downloadStart)
			if final.NetworkBytes != wantNetwork {
				t.Fatalf("network=%d want=%d (unused patch or duplicate download)", final.NetworkBytes, wantNetwork)
			}
			applyStart := time.Now()
			fallback, err := h.b.applyDownloadPatches(ctx, h.p, h.e, nil)
			applyDuration := time.Since(applyStart)
			if err != nil || fallback {
				t.Fatalf("apply fallback=%v err=%v", fallback, err)
			}
			verifyStart := time.Now()
			for _, target := range plan.Targets {
				f, err := h.e.OpenBlob(ctx, gameres.Object{MD5: target.MD5, Size: target.Size})
				if err != nil {
					t.Fatal(err)
				}
				if err = f.Close(); err != nil {
					t.Fatal(err)
				}
			}
			verifyDuration := time.Since(verifyStart)
			totalDuration := time.Since(totalStart)
			t.Logf("%s synthetic actual NetworkDownloadBytes=%d EngineWrittenBytes=%d PlanPeakAllocBytes=%d TransferAndOverlapWallTime=%s VerificationWallTime=%s ApplyWallTime=%s StagedTotalWallTime=%s FailureFallbacks=0 PatchBytes=%d FullBytes=%d Targets=%d", name, final.NetworkBytes, final.WrittenBytes, plan.PeakAllocBytes, downloadDuration, verifyDuration, applyDuration, totalDuration, plan.PatchBytes, plan.FullBytes, len(plan.Targets))
			for _, target := range plan.Targets {
				t.Logf("route=%d reason=%q", target.Action, target.Reason)
			}
			actual, err := os.ReadFile(filepath.Join(h.p.root, filepath.FromSlash(path)))
			if err != nil || !bytes.Equal(actual, old) {
				t.Fatal("installed old source changed")
			}
			if name == "B2" && h.requestCount() != 1 {
				t.Fatalf("Full fetched unused patch: requests=%d", h.requestCount())
			}
			if name == "B1" && h.requestCount() != 1 {
				t.Fatalf("Patch fetched Full: requests=%d", h.requestCount())
			}
			if strings.HasPrefix(name, "B3") && h.requestCount() != 2 {
				t.Fatalf("Mixed downloaded unused object: requests=%d", h.requestCount())
			}
		})
	}
}

// 包括系统调用及窗口更新。按生产两秒周期折算单核 CPU 消耗，另测计数热路径。
func TestPatchControlSamplingCost(t *testing.T) {
	if os.Getenv("ODDWARD_SYNTHETIC_DOWNLOAD_BENCH") != "1" {
		t.Skip("手动启用采样成本测量")
	}
	t.Logf("工作卷类型=%d", patchStorageClass(t.TempDir()))
	var c patchControl
	c.init(false)
	c.last = time.Now()
	c.prior = samplePatchPressure()
	// Windows 上 time.Now 的分辨率可能大于单次采样耗时，使用系统高精度计数器。
	var frequency int64
	if ok, _, err := kernelStats.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&frequency))); ok == 0 || frequency <= 0 {
		t.Fatal(err)
	}
	counter := kernelStats.NewProc("QueryPerformanceCounter")
	ticks := func() int64 {
		var value int64
		if ok, _, err := counter.Call(uintptr(unsafe.Pointer(&value))); ok == 0 {
			t.Fatal(err)
		}
		return value
	}
	const samples = 10000
	durations := make([]time.Duration, samples)
	start := samplePatchPressure()
	if start.total == 0 || start.rss == 0 {
		t.Fatal("未获取系统统计")
	}
	peak := start.rss
	for i := range durations {
		begin := ticks()
		s := samplePatchPressure()
		c.update(c.last.Add(2*time.Second), c.bytes+128<<20, 5, s)
		durations[i] = time.Duration((ticks() - begin) * int64(time.Second) / frequency)
		peak = max(peak, s.rss)
	}
	end := samplePatchPressure()
	slices.Sort(durations)
	t.Logf("采样与决策 P95=%v 进程 CPU/次=%.2f us 两秒周期单核=%.6f%% RSS 增量峰值=%d B", durations[95*samples/100], float64(end.processCPU-start.processCPU)/(10*samples), float64(end.processCPU-start.processCPU)/(200000*samples), peak-start.rss)
}

func BenchmarkPatchWorkCounters(b *testing.B) {
	var w activeWork
	b.ReportAllocs()
	for b.Loop() {
		w.start(time.Now())
		w.finish(time.Now(), 1<<20)
	}
}
