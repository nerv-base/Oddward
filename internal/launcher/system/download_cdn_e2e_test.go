//go:build windows && e2e

// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/database/dbtest"
	"github.com/nerv-base/Oddward/internal/gamedl"
	"github.com/nerv-base/Oddward/internal/gameinstall"
	"github.com/nerv-base/Oddward/internal/gamepatch"
	"github.com/nerv-base/Oddward/internal/gameres"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// 仅在明确启用时从官方下载完整历史基线。下载与回放分开，避免重复拉取大文件。
func TestOfficialBaseline(t *testing.T) {
	if os.Getenv("ODDWARD_CDN_BASELINE") != "1" {
		t.Skip("手动启用完整基线下载")
	}
	ctx := t.Context()
	parent, err := filepath.Abs("../../../artifacts/probe55")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(parent, "base-")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("基线目录=%s", filepath.Base(dir))
	m := (&GameDownloadBackend{}).metadata()
	old, err := m.delivery(ctx, "PC_150", "1.5.14")
	if err != nil {
		t.Fatal(err)
	}
	old, _, err = downloadPreloadEvidence(old, m.roots, true)
	if err != nil {
		t.Fatal(err)
	}
	free, err := downloadFree(dir)
	if err != nil {
		t.Fatal(err)
	}
	budget := gameres.BudgetInput{VolumeFreeBytes: free, CacheFreeBytes: free, ReserveBytes: 2 << 30}
	plan, err := gameres.BuildPlanWithPolicy(&old.Manifest, nil, nil, gameres.Capabilities{}, gameres.AvailabilitySnapshot{}, budget, gameinstall.ResourcePolicy(dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("完整基线 %d 文件 %d 字节", len(plan.Targets), plan.DownloadBytes)
	p := downloadPlan{id: "baseline", key: "isolated", kind: state.DownloadInstall, delivery: old, plan: plan, syncedTags: old.Manifest.Tags}
	e, err := gamedl.New(gamedl.Options{DB: dbtest.Open(t), WorkRoot: dir, StateRoot: dir, Client: m.client, Resolve: m.resolve(old.Branch)})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	var last atomic.Int64
	err = e.Run(ctx, p.transferTask(), func(pr gamedl.Progress) {
		at := last.Load()
		if pr.Downloaded-at >= 1<<30 && last.CompareAndSwap(at, pr.Downloaded) || pr.Stage == "staged" {
			t.Logf("已下载 %d/%d，实收 %d", pr.Downloaded, pr.Total, pr.NetworkBytes)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestOfficialDeltaReplay(t *testing.T) {
	if os.Getenv("ODDWARD_CDN_REPLAY") != "1" {
		t.Skip("手动启用官方资源回放")
	}
	b := &GameDownloadBackend{}
	for _, pair := range [][4]string{{"PC_150", "1.5.3", "PC_150", "1.5.4"}, {"PC_150", "1.5.14", "PC_160_FHD", "1.6.3"}, {"PC_160_FHD", "1.6.3", "PC_160_FHD", "1.6.5"}} {
		t.Run(pair[1]+"-"+pair[3], func(t *testing.T) {
			ctx := t.Context()
			old, err := b.metadata().delivery(ctx, pair[0], pair[1])
			if err != nil {
				t.Fatal(err)
			}
			next, err := b.metadata().delivery(ctx, pair[2], pair[3])
			if err != nil {
				t.Fatal(err)
			}
			if next.Graph == nil {
				t.Fatal("没有差分图")
			}
			sources := map[string]gameres.Object{}
			for _, f := range old.Manifest.Files {
				sources[f.Path] = gameres.Object{MD5: f.MD5, Size: f.Size}
			}
			t.Logf("files=%d edges=%d hash=%s", len(sources), len(next.Graph.Edges), next.Manifest.CheckHash)
			count := 0
			for _, f := range next.Manifest.Files {
				from, ok := sources[f.Path]
				if !ok || from.MD5 == f.MD5 {
					continue
				}
				for _, edge := range next.Graph.Edges {
					if edge.Section != "" || edge.Old != from || edge.New.MD5 != f.MD5 || edge.New.Size != f.Size {
						continue
					}
					if edge.Version == next.Manifest.CheckHash && (from.Size+edge.Blob.Size > 600<<20 || count >= 2) {
						continue
					}
					if edge.Version != next.Manifest.CheckHash && edge.Blob.Size >= edge.New.Size {
						continue
					}
					count++
					t.Run(fmt.Sprint(edge.New.Size), func(t *testing.T) {
						t.Logf("old=%d patch=%d target=%d v=%s", from.Size, edge.Blob.Size, f.Size, edge.Version)
						work, err := filepath.Abs("../../../artifacts/probe55")
						if err != nil {
							t.Fatal(err)
						}
						if err = os.MkdirAll(work, 0700); err != nil {
							t.Fatal(err)
						}
						dir, err := os.MkdirTemp(work, "replay-")
						if err != nil {
							t.Fatal(err)
						}
						defer os.RemoveAll(dir)
						db := dbtest.Open(t)
						fetch := func(d gameDelivery, id gameres.Object, kind gameres.SourceKind) string {
							t.Helper()
							eng, err := gamedl.New(gamedl.Options{DB: db, WorkRoot: dir, StateRoot: dir, Client: b.metadata().client, Resolve: b.metadata().resolve(d.Branch)})
							if err != nil {
								t.Fatal(err)
							}
							defer eng.Close()
							tr := gamedl.Transfer{Object: id, Source: gameres.Source{Kind: kind, Object: id, Size: id.Size}}
							task := gamedl.Task{ID: id.MD5, InstallKey: "replay", Branch: d.Branch, TargetVersion: d.Config.ResVersion, ListHash: d.Config.ListHash, Kind: gamedl.TaskUpdateFiles, State: gamedl.StatePlanning, Transfers: []gamedl.Transfer{tr}}
							start := time.Now()
							err = eng.Run(t.Context(), task, nil)
							if err != nil {
								t.Fatal(err)
							}
							path, err := eng.BlobPath(id)
							if err != nil {
								t.Fatal(err)
							}
							t.Logf("verified=%d elapsed=%v", id.Size, time.Since(start))
							return filepath.Join(dir, path)
						}
						src := fetch(old, from, gameres.SourceCAS)
						patch := fetch(next, edge.Blob, gameres.SourcePatchBlob)
						start := time.Now()
						_, _, err = gamepatch.ApplyChainMeasured(t.Context(), []gamepatch.Step{{OldPath: src, PatchPath: patch, Old: from, New: edge.New, Patch: edge.Blob, OldVerified: true, PatchVerified: true}}, dir, nil)
						if err != nil {
							t.Fatal(err)
						}
						t.Logf("output verified=%d elapsed=%v", edge.New.Size, time.Since(start))
					})
				}
			}
		})
	}
}

// 只从官方清单模拟完整基线和已验缓存，不读取用户安装。结果只用于比较选路。
func TestOfficialDeltaPlans(t *testing.T) {
	if os.Getenv("ODDWARD_CDN_REPLAY") != "1" {
		t.Skip("手动启用官方资源回放")
	}
	b := NewGameDownloadBackend(dbtest.Open(t), t.TempDir(), nil, nil, "replay")
	b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	ctx := t.Context()
	snapshot := func(branch, version string) gameinstall.PreloadManifest {
		d, err := b.metadata().delivery(ctx, branch, version)
		if err != nil {
			t.Fatal(err)
		}
		_, s, err := downloadPreloadEvidence(d, b.metadata().roots, true)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	old := snapshot("PC_150", "1.5.14")
	root := t.TempDir()
	local := downloadLocal{installed: map[string]gameres.Object{}}
	policy := gameinstall.ResourcePolicy(root)
	budget := gameres.BudgetInput{VolumeFreeBytes: 1 << 40, CacheFreeBytes: 1 << 40, NetBytesPerSecond: 12500000}
	base, err := gameres.BuildPlanWithPolicy(old.Manifest, nil, nil, gameres.Capabilities{}, gameres.AvailabilitySnapshot{}, budget, policy)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range base.Targets {
		obj := gameres.Object{MD5: f.MD5, Size: f.Size}
		local.installed[strings.ToUpper(f.Path)] = obj
	}
	// 历史公告按公开版本关系构造；两个版本的清单、旧版路径和迁移资格走生产入口。
	ad := gameres.Config{PreReleaseStatus: "start", PreReleaseBranch: "PC_160_FHD", PreReleaseVersion: "1.6.3"}
	installed := gameinstall.InstallRecord{Branch: old.Branch, Version: old.Config.ResVersion, ListHash: old.Config.ListHash}
	input, _, _, err := b.preloadFromAdvertisement(ctx, root, installed, local, ad)
	if err != nil || len(input.Capabilities.MigrationBase) == 0 {
		t.Fatalf("生产入口无法核验历史清单 %v", err)
	}
	input.Budget = budget
	pre, now, caps := input.Snapshot, input.Now, input.Capabilities
	planned, err := gameinstall.StartPreload(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("模型 预下载=%d 差分=%d 输出=%d", planned.Plan.DownloadBytes, planned.Plan.PatchBytes, planned.Plan.RebuildBytes)
	input.Capabilities.Prebuild = true
	input.Budget.VolumeFreeBytes, input.Budget.CacheFreeBytes = 80_000_000_000, 80_000_000_000
	input.Budget.ReserveBytes = max(2<<30, pre.Config.ResSize/50)
	rolling, err := gameinstall.StartPreload(ctx, input)
	if err != nil || rolling.Plan.DownloadBytes != planned.Plan.DownloadBytes || rolling.Plan.PeakAllocBytes >= planned.Plan.PeakAllocBytes {
		t.Fatalf("低空间规划丢失差分 %d %d %v", rolling.Plan.DownloadBytes, rolling.Plan.PeakAllocBytes, err)
	}
	t.Logf("模型 留存峰值=%d 延后全量峰值=%d", planned.Plan.PeakAllocBytes, rolling.Plan.PeakAllocBytes)
	// 统计开启预重建后实际可提前准备的部分，执行文件仍在开服时处理。
	deferred := map[gameres.Object]bool{}
	for _, target := range planned.Record.Targets {
		switch strings.ToLower(filepath.Ext(target.Path)) {
		case ".exe", ".dll":
			deferred[target.Object] = true
		}
	}
	record := planned.Record
	record.State = gameinstall.PreloadWaitingRelease
	record.PromotePrepared(func(id gameres.Object) bool { return !deferred[id] })
	verified := map[gameres.Object]bool{}
	for i, f := range record.Files {
		verified[f.Object] = true
		record.Files[i].State = gameinstall.PreloadFileStaged
	}
	caps.Background = false
	for _, release := range [][2]string{{pre.Branch, "1.6.3"}, {pre.Branch, "1.6.5"}, {pre.Branch, "1.6.6"}, {pre.Branch, "1.6.7"}, {pre.Branch, "1.6.8"}, {pre.Branch, "1.6.9"}, {"PC_160_HD", "1.6.6"}} {
		t.Run(release[0]+"-"+release[1], func(t *testing.T) {
			formal := pre
			if release[1] != pre.Config.ResVersion {
				formal = snapshot(release[0], release[1])
			}
			if formal.Branch != pre.Branch {
				caps.MigrationBase = nil
			}
			res, err := gameinstall.Reconcile(ctx, gameinstall.ReconcileInput{Record: record, PreRelease: pre, Formal: formal, CurrentBranch: old.Branch, CurrentVersion: old.Config.ResVersion, BaselineVerified: true, Local: local, Capabilities: caps, Budget: budget, ResourcePolicy: policy, Now: now, VerifiedBlobs: verified, LockAvailable: true})
			if err != nil {
				t.Fatal(err)
			}
			fromCache := 0
			for _, target := range res.Plan.Plan.Targets {
				if target.CacheSource {
					fromCache++
				}
			}
			if release[1] == "1.6.5" && fromCache == 0 || formal.Branch != pre.Branch && fromCache != 0 || release[1] == pre.Config.ResVersion && (!res.CanApply || res.Plan.Plan.DownloadBytes != 0) {
				t.Fatalf("错误复用 %s %s", res.State, res.Reason)
			}
			t.Logf("模型 状态=%s 补下载=%d 缓存源=%d", res.State, res.Plan.Plan.DownloadBytes, fromCache)
		})
	}
}

// 先一次性校验来自官方 CDN 的差分样本，再以本机 TLS 服务重放。
// 每轮复制到独立安装树，使用合成路径和版本头，直到事务提交后复核全部文件。
func TestOfficialPipelinePairs(t *testing.T) {
	if os.Getenv("ODDWARD_CDN_PAIRS") != "1" {
		t.Skip("手动启用官方样本对照")
	}
	parent, err := filepath.Abs("../../../artifacts/probe55")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(parent, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(parent, "pairs-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	ctx := t.Context()
	const branch = "PC_160_FHD"
	m := (&GameDownloadBackend{}).metadata()
	old, err := m.delivery(ctx, branch, "1.6.3")
	if err != nil {
		t.Fatal(err)
	}
	next, err := m.delivery(ctx, branch, "1.6.5")
	if err != nil {
		t.Fatal(err)
	}
	if next.Graph == nil {
		t.Fatal("缺少官方差分图")
	}
	files := map[string]gameres.Object{}
	for _, f := range old.Manifest.Files {
		files[f.Path] = gameres.Object{MD5: f.MD5, Size: f.Size}
	}
	var edges []gameres.PatchEntry
	for _, f := range next.Manifest.Files {
		for _, edge := range next.Graph.Edges {
			if edge.Old == files[f.Path] && edge.New.MD5 == f.MD5 && edge.New.Size == f.Size && edge.Section == "" && edge.Version == next.Config.CheckHash && edge.Old.Size+edge.Blob.Size <= 600<<20 {
				edges = append(edges, edge)
				break
			}
		}
	}
	for _, edge := range edges {
		t.Logf("候选 old=%d patch=%d output=%d", edge.Old.Size, edge.Blob.Size, edge.New.Size)
	}
	matrix := os.Getenv("ODDWARD_CDN_MATRIX") == "1"
	count := 2
	if matrix {
		count = 4
	}
	if len(edges) < count {
		t.Fatal("官方样本不足")
	}
	edges = edges[:count]
	engine, err := gamedl.New(gamedl.Options{DB: dbtest.Open(t), WorkRoot: root, StateRoot: root, Client: m.client, Resolve: m.resolve(branch)})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	task := gamedl.Task{ID: "fixture", Kind: gamedl.TaskUpdateFiles, ListHash: next.Config.ListHash, Branch: branch, TargetVersion: next.Config.ResVersion, InstallKey: "pairs"}
	var expected int64
	for _, edge := range edges {
		for _, obj := range []gameres.Object{edge.Old, edge.Blob} {
			task.Transfers = append(task.Transfers, gamedl.Transfer{Object: obj, Source: adapterCAS(obj)})
		}
		expected += edge.Blob.Size
	}
	if err = engine.Run(ctx, task, nil); err != nil {
		t.Fatal(err)
	}
	blobs := map[string]string{}
	for _, tr := range task.Transfers {
		path, err := engine.BlobPath(tr.Object)
		if err != nil {
			t.Fatal(err)
		}
		blobs[tr.Object.String()] = filepath.Join(root, path)
	}
	if os.Getenv("ODDWARD_CDN_PRELOAD_PAIRS") == "1" {
		runPreloadComparisons(t, root, edges[0], edges[1], blobs)
		return
	}
	if volume := os.Getenv("ODDWARD_CDN_INSTALL_VOLUME"); volume != "" {
		runOfficialInstallPairs(t, root, volume, old, edges[1].Old, blobs[edges[1].Old.String()])
		return
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/config.xml") {
			_, _ = w.Write(next.ConfigResponse.Data)
			return
		}
		name := blobs[filepath.Base(r.URL.Path)]
		if name == "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, name)
	}))
	defer server.Close()
	if matrix {
		learning := os.Getenv("ODDWARD_CDN_LEARNING") == "1"
		if learning {
			// 每轮只有性能档案延续，安装、任务库和对象缓存均重新建立。
			for round := range 30 {
				t.Run(fmt.Sprintf("calibration-%d", round), func(t *testing.T) {
					runOfficialPair(t, root, server, old, next, edges, blobs, 1000, -3, true, expected)
				})
				if t.Failed() {
					t.FailNow()
				}
				key := patchHistoryKey(&downloadPlan{root: root, workRoot: root})
				h := readPatchHistory(filepath.Join(root, "learned"), key)
				now := time.Now()
				t.Logf("学习窗口=%d 各档产出速率=%d/%d/%d/%d", len(h), h.estimate(1, false, now), h.estimate(2, false, now), h.estimate(3, false, now), h.estimate(4, false, now))
				if h.estimate(4, false, now) > 0 && len(h) >= 6 {
					break
				}
			}
		}
		// 每轮轮换先后顺序，避免固定某一档总是从上轮预热中受益。
		for _, warm := range []bool{false, true} {
			modes := []int{-1, -2, 1, 2, 3, 4, 0}
			if os.Getenv("ODDWARD_CDN_FINALISTS") == "1" {
				modes = []int{2, 3, 4, 0}
			}
			if learning {
				modes = append(modes, -3)
				if warm {
					modes = append(modes, -4)
				}
			}
			for round := range 5 {
				for i := range modes {
					index := (i + round) % len(modes)
					if round%2 != 0 {
						index = len(modes) - 1 - index
					}
					mode := modes[index]
					t.Run(fmt.Sprintf("warm%t-round%d-mode%d", warm, round, mode), func(t *testing.T) {
						runOfficialPair(t, root, server, old, next, edges, blobs, 1000, mode, warm, expected)
					})
					if t.Failed() {
						t.FailNow()
					}
				}
			}
		}
		return
	}
	for _, mbps := range []int{1000, 100, 50} {
		t.Run(fmt.Sprint(mbps), func(t *testing.T) {
			var differences []float64
			for round := range 5 {
				var runs [2]time.Duration
				for i := range 2 {
					index := (round + i) % 2
					t.Run(fmt.Sprintf("%d-%d", round, index), func(t *testing.T) {
						runs[index] = runOfficialPair(t, root, server, old, next, edges, blobs, mbps, index-1, false, expected)
					})
				}
				if runs[0] == 0 || runs[1] == 0 {
					t.FailNow()
				}
				differences = append(differences, 100*(1-float64(runs[1])/float64(runs[0])))
			}
			slices.Sort(differences)
			t.Logf("Mbps=%d 节时百分比=%v 中位数=%.2f", mbps, differences, differences[2])
		})
	}
}

// 用真实的两条官方差分边组成最小预下载。A 在开放时不变，B 从预下载版本继续更新。
// 公告和清单仅用于本地回放，完整官方版本另由 TestOfficialPrebuildAndRelease 验证。
func runPreloadComparisons(t *testing.T, parent string, a, b gameres.PatchEntry, objects map[string]string) {
	t.Helper()
	full, _, err := gamepatch.ApplyChainMeasured(t.Context(), []gamepatch.Step{{
		OldPath: objects[b.Old.String()], PatchPath: objects[b.Blob.String()],
		Old: b.Old, Patch: b.Blob, New: b.New,
	}}, parent, nil)
	if err != nil {
		t.Fatal(err)
	}
	objects[b.New.String()] = full
	for round := range 5 {
		for j := range 4 {
			mode := (j + round) % 4
			if round%2 == 1 {
				mode = 3 - mode
			}
			early, reuse := mode&1 != 0, mode&2 != 0
			t.Run(fmt.Sprintf("preload-%d-early%t-reuse%t", round, early, reuse), func(t *testing.T) {
				replayPreloadPair(t, parent, a, b, objects, early, reuse)
			})
			if t.Failed() {
				t.FailNow()
			}
		}
	}
}

func replayPreloadPair(t *testing.T, parent string, a, b gameres.PatchEntry, objects map[string]string, early, reuse bool) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	dir, err := os.MkdirTemp(parent, "preload-")
	check(err)
	defer os.RemoveAll(dir)
	root := filepath.Join(dir, "fixture")
	entry := func(name string, id gameres.Object) string {
		return fmt.Sprintf(`<Res filename="HT/Content/Paks/%s.pak" md5="%s" filesize="%d"/>`, name, id.MD5, id.Size)
	}
	manifest := func(version, entries string) []byte {
		return []byte(fmt.Sprintf(`<ResList version="%s" tag="baseTag">%s</ResList>`, version, entries))
	}
	base := manifest("1.0.0", entry("a", a.Old))
	pre := manifest("1.1.0", entry("a", a.New)+entry("b", b.Old))
	post := manifest("1.1.1", entry("a", a.New)+entry("b", b.New))
	diff := func(edge gameres.PatchEntry) string {
		return fmt.Sprintf(`<Patch oldfile="%s" newfile="%s" patch="%s" v="current"/>`, edge.Old, edge.New, edge.Blob)
	}
	files := map[string][]byte{}
	head := func(version string, list []byte, edges string) []byte {
		graph := []byte("<PatchList>" + edges + "</PatchList>")
		config := []byte(fmt.Sprintf(`<config><ResVersion>%s</ResVersion><Hash>current</Hash><Extra><listHash>%x</listHash><diffHash>%x</diffHash></Extra></config>`, version, md5.Sum(list), md5.Sum(graph)))
		prefix := "/clientRes/PC_150/Version/Windows/version/" + version + "/"
		files[prefix+"config.xml"] = config
		files[prefix+"ResList.bin.zip"] = preloadSyntheticArchiveWithDiff(t, list, graph)
		return config
	}
	head("1.1.0", pre, diff(a))
	edges := diff(a)
	if reuse {
		edges += diff(b)
	}
	formal := head("1.1.1", post, edges)
	var released atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/clientRes/PC_150/Version/Windows/config.xml" {
			if released.Load() {
				_, _ = w.Write(formal)
			} else {
				fmt.Fprintf(w, `<config><ResVersion>1.0.0</ResVersion><PreReleaseStatus>start</PreReleaseStatus><PreReleaseBranch>PC_150</PreReleaseBranch><PreReleaseVersion>1.1.0</PreReleaseVersion><Extra><listHash>%x</listHash></Extra></config>`, md5.Sum(base))
			}
			return
		}
		if data, ok := files[r.URL.Path]; ok {
			_, _ = w.Write(data)
			return
		}
		if path := objects[filepath.Base(r.URL.Path)]; path != "" {
			http.ServeFile(w, r, path)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	wire := &historicalUpdateTransport{base: srv.Client().Transport, byID: map[string]int64{}}
	count := func() int64 {
		_, byID := wire.evidence()
		var total int64
		for name, n := range byID {
			if objects[name] != "" {
				total += n
			}
		}
		return total
	}
	backend := NewGameDownloadBackend(dbtest.Open(t), filepath.Join(dir, "state"), nil, &http.Client{Transport: wire}, "pairs")
	backend.roots = []string{srv.URL + "/clientRes"}
	backend.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	backend.SetPrebuild(early)
	preloadSystemPut(t, root, downloadContent+"HT/Binaries/Win64/HTGame.exe", replayProgramHeader())
	preloadSystemPut(t, root, downloadContent+"PatcherConfig/Patch_Windows.json", []byte(`{"appId":"1289","branchName":"PC_150"}`))
	const sdk = "NTELauncher/UserData/Patcher/PatcherSDK/"
	preloadSystemPut(t, root, sdk+"ResList.xml", base)
	preloadSystemPut(t, root, sdk+"config.xml", []byte(fmt.Sprintf(`<config><ResVersion>1.0.0</ResVersion><Extra><listHash>%x</listHash></Extra></config>`, md5.Sum(base))))
	paks := filepath.Join(root, downloadContent, "HT/Content/Paks")
	check(os.MkdirAll(paks, 0700))
	copyReplayFile(t, objects[a.Old.String()], filepath.Join(paks, "a.pak"))
	store, err := backend.installStore()
	check(err)
	_, err = store.AdoptQuick(ctx, root, nil)
	check(err)
	if early {
		// 只够按顺序先重建、回收补丁再下载 B。
		backend.free = func(string) (int64, error) {
			return (2 << 30) + a.New.Size + max(a.Blob.Size, b.Old.Size) + (1 << 20), nil
		}
	}
	run := func(kind state.EffectKind, want state.EventKind) state.Event {
		t.Helper()
		got := backend.HandleDownload(ctx, launcher.DownloadRequest{Root: root, Kind: state.DownloadPreload, Effect: state.Effect{Kind: kind, Enabled: kind == state.EffectPreloadCheck}}, nil)
		if got.Kind != want {
			t.Fatalf("阶段 %v 得到 %v，预期 %v，%s", kind, got.Kind, want, got.Body)
		}
		return got
	}
	finish := observePairResources(t, dir, "")
	defer finish()
	start := time.Now()
	run(state.EffectDownloadPlan, state.DownloadPlanned)
	p := backend.getPlan(root)
	if p == nil || p.patchTargets() != 1 {
		t.Fatal("未选中预下载差分")
	}
	run(state.EffectPreloadRun, state.PreloadStaged)
	preTime := time.Since(start)
	first := count()
	if first != a.Blob.Size+b.Old.Size {
		t.Fatal("预下载流量不符", first)
	}
	_, err = os.Stat(filepath.Join(p.workRoot, "cache", "blobs", a.Blob.String()))
	if early && !os.IsNotExist(err) || !early && err != nil {
		t.Fatal("补丁回收状态错误", err)
	}
	backend.free = nil
	released.Store(true)
	wire.reset()
	open := time.Now()
	run(state.EffectPreloadCheck, state.DownloadPlanned)
	run(state.EffectPreloadRun, state.PreloadStaged)
	run(state.EffectPreloadCheck, state.PreloadAvailableToApply)
	run(state.EffectPreloadApply, state.PreloadApplied)
	wait := time.Since(open)
	finish()
	second := count()
	want := b.New.Size
	if reuse {
		want = b.Blob.Size
	}
	if second != want {
		t.Fatalf("补下载量 %d，预期 %d", second, want)
	}
	for name, obj := range map[string]gameres.Object{"a": a.New, "b": b.New} {
		f, err := os.Open(filepath.Join(paks, name+".pak"))
		check(err)
		h := md5.New()
		n, err := io.Copy(h, f)
		check(f.Close())
		check(err)
		if n != obj.Size || fmt.Sprintf("%x", h.Sum(nil)) != obj.MD5 {
			t.Fatal("提交后文件错误", name)
		}
	}
	t.Logf("early=%t reuse=%t pre=%d formal=%d prepare=%d wait=%d", early, reuse, first, second, preTime.Microseconds(), wait.Microseconds())
}

func replayProgramHeader() []byte {
	pe := make([]byte, 90)
	copy(pe, "MZ")
	binary.LittleEndian.PutUint32(pe[60:], 64)
	copy(pe[64:], "PE")
	binary.LittleEndian.PutUint16(pe[68:], 0x8664)
	binary.LittleEndian.PutUint16(pe[84:], 2)
	binary.LittleEndian.PutUint16(pe[86:], 2)
	binary.LittleEndian.PutUint16(pe[88:], 0x20b)
	return pe
}

// 首装以同一份官方资源和最小可识别的程序头执行同卷、跨卷对照。
// 仅使用第二个卷上新建的临时目录，事务必须保留外置缓存的独立副本。
func runOfficialInstallPairs(t *testing.T, parent, volume string, delivery gameDelivery, id gameres.Object, blob string) {
	t.Helper()
	pe := replayProgramHeader()
	image := adapterObject(pe)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Base(r.URL.Path) {
		case image.String():
			http.ServeContent(w, r, "app", time.Time{}, bytes.NewReader(pe))
		case id.String():
			http.ServeFile(w, r, blob)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	delivery.Manifest = gameres.ResList{Tag: "baseTag", Version: delivery.Config.ResVersion, Files: []gameres.File{
		{Path: "HT/Content/Paks/replay.pak", MD5: id.MD5, Size: id.Size},
		{Path: "HT/Binaries/Win64/HTGame.exe", MD5: image.MD5, Size: image.Size},
	}}
	delivery.Config.ResSize = id.Size + image.Size
	delivery.Graph, delivery.XML = nil, gameres.ManifestXML{}
	for _, mbps := range []int{1000, 100, 50} {
		for round := range 5 {
			for i := range 2 {
				external := (round+i)%2 != 0
				t.Run(fmt.Sprintf("install-%d-%d-external%t", mbps, round, external), func(t *testing.T) {
					check := func(err error) {
						t.Helper()
						if err != nil {
							t.Fatal(err)
						}
					}
					dir, err := os.MkdirTemp(parent, "install-")
					check(err)
					defer os.RemoveAll(dir)
					root := filepath.Join(dir, "fixture")
					cache := ""
					if external {
						cache, err = os.MkdirTemp(volume, "Oddward-validation-cache-")
						check(err)
						defer os.RemoveAll(cache)
					}
					ctx := t.Context()
					b := NewGameDownloadBackend(dbtest.Open(t), filepath.Join(dir, "state"), nil, server.Client(), "pairs")
					b.roots = []string{server.URL}
					b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
					finish := observePairResources(t, dir, cache)
					defer finish()
					start := time.Now()
					p, err := b.buildDownloadPlan(ctx, root, state.DownloadInstall, delivery, gameinstall.InstallRecord{}, cache)
					check(err)
					b.putPlan(root, p)
					check(os.Mkdir(root, 0700))
					lease, err := acquireDownloadWork(root)
					check(err)
					defer lease.Close()
					if external {
						check(b.prepareExternalDownload(p))
					}
					engine, err := b.openPlanEngine(ctx, p, lease)
					check(err)
					defer engine.Close()
					check(engine.SetRateLimitKiB(int64(mbps) * 1000000 / 8192))
					var stats gamedl.Progress
					check(engine.Run(ctx, p.transferTask(), func(pr gamedl.Progress) {
						if pr.Stage == "staged" {
							stats = pr
						}
					}))
					if stats.NetworkBytes != delivery.Config.ResSize || stats.NetworkActiveDuration <= 0 {
						t.Fatal("首装实收不符")
					}
					check(engine.Close())
					check(lease.Close())
					commit := time.Now()
					ev, err := b.commitDownload(ctx, launcher.DownloadRequest{Root: root, Kind: state.DownloadInstall}, state.Event{}, func(state.Event) {})
					check(err)
					if ev.Kind != state.DownloadCommitted {
						t.Fatal(ev.Kind)
					}
					end := time.Now()
					finish()
					for _, target := range p.plan.Targets {
						path := filepath.Join(root, target.Path)
						f, err := os.Open(path)
						check(err)
						h := md5.New()
						n, err := io.Copy(h, f)
						check(f.Close())
						check(err)
						if n != target.Size || fmt.Sprintf("%x", h.Sum(nil)) != target.MD5 {
							t.Fatal("首装目标不符")
						}
						if external {
							src, err := os.Stat(filepath.Join(p.engineRoot(), "cache", "blobs", (gameres.Object{MD5: target.MD5, Size: target.Size}).String()))
							check(err)
							dst, err := os.Stat(path)
							check(err)
							if os.SameFile(src, dst) || src.Size() != n {
								t.Fatal("缺少独立副本")
							}
						}
					}
					t.Logf("install=%d external=%t total=%d commit=%d actual=%d net=%d", mbps, external, end.Sub(start).Microseconds(), end.Sub(commit).Microseconds(), stats.NetworkBytes, stats.NetworkActiveDuration.Microseconds())
				})
				if t.Failed() {
					t.FailNow()
				}
			}
		}
	}
}

func runOfficialPair(t *testing.T, parent string, server *httptest.Server, old, next gameDelivery, edges []gameres.PatchEntry, blobs map[string]string, mbps, mode int, warm bool, expected int64) time.Duration {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir, err := os.MkdirTemp(parent, "run-")
	check(err)
	defer os.RemoveAll(dir)
	ctx := t.Context()
	root := filepath.Join(dir, "fixture")
	stateRoot := filepath.Join(dir, "state")
	if mode == -3 {
		stateRoot = filepath.Join(parent, "learned")
	}
	b := NewGameDownloadBackend(dbtest.Open(t), stateRoot, nil, server.Client(), "pairs")
	b.roots = []string{server.URL}
	b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	pe := replayProgramHeader()
	preloadSystemPut(t, root, downloadContent+"HT/Binaries/Win64/HTGame.exe", pe)
	preloadSystemPut(t, root, downloadContent+"PatcherConfig/Patch_Windows.json", []byte(`{"appId":"1289","branchName":"`+old.Branch+`"}`))
	manifest := fmt.Sprintf(`<ResList version="%s" tag="baseTag">`, old.Config.ResVersion)
	next.Manifest.Files = nil
	next.Manifest.Packages = nil
	next.Manifest.Tags = nil
	next.Graph = &gameres.PatchGraph{Edges: edges}
	next.Config.ResSize = 0
	for i, edge := range edges {
		path := fmt.Sprintf("HT/Content/Paks/replay%d.pak", i)
		manifest += fmt.Sprintf(`<Res filename="%s" md5="%s" filesize="%d"/>`, path, edge.Old.MD5, edge.Old.Size)
		dst := filepath.Join(root, downloadContent, path)
		check(os.MkdirAll(filepath.Dir(dst), 0700))
		copyReplayFile(t, blobs[edge.Old.String()], dst)
		next.Manifest.Files = append(next.Manifest.Files, gameres.File{Path: path, Size: edge.New.Size, MD5: edge.New.MD5})
		next.Config.ResSize += edge.New.Size
	}
	manifest += "</ResList>"
	const sdk = "NTELauncher/UserData/Patcher/PatcherSDK/"
	preloadSystemPut(t, root, sdk+"ResList.xml", []byte(manifest))
	preloadSystemPut(t, root, sdk+"config.xml", []byte(fmt.Sprintf(`<config><ResVersion>%s</ResVersion><Extra><listHash>%x</listHash></Extra></config>`, old.Config.ResVersion, md5.Sum([]byte(manifest)))))
	store, err := b.installStore()
	check(err)
	_, err = store.AdoptQuick(ctx, root, nil)
	check(err)
	base, err := store.ReadInstall(root)
	check(err)
	if warm {
		// 初始已验缓存由独立复制生成，每一轮都重新校验，禁止共享硬链接。
		for _, edge := range edges {
			path := filepath.Join(downloadWork(root), "cache", "blobs", edge.Blob.String())
			check(os.MkdirAll(filepath.Dir(path), 0700))
			copyReplayFile(t, blobs[edge.Blob.String()], path)
		}
	}
	finish := observePairResources(t, root, "")
	defer finish()
	before := samplePatchPressure()
	start := time.Now()
	p, err := b.buildDownloadPlan(ctx, root, state.DownloadUpdate, next, base, "")
	check(err)
	if warm {
		expected = 0
	}
	if p.patchTargets() != len(edges) || p.plan.DownloadBytes != expected {
		t.Fatalf("非对照路线 %d", p.plan.PatchBytes)
	}
	b.putPlan(root, p)
	lease, err := acquireDownloadWork(root)
	check(err)
	defer lease.Close()
	engine, err := b.openPlanEngine(ctx, p, lease)
	check(err)
	defer engine.Close()
	if !warm {
		check(engine.SetRateLimitKiB(int64(mbps) * 1000000 / 8192))
		p.networkLimited = true
	}
	var network time.Time
	var received int64
	var stats gamedl.Progress
	var overlap time.Duration
	progress := func(pr gamedl.Progress) {
		if pr.Stage == "staged" {
			network = time.Now()
			received = pr.NetworkBytes
			stats = pr
			w := &p.rebuildSample
			w.mu.Lock()
			overlap = w.duration
			if w.workers > 0 {
				overlap += max(0, network.Sub(w.since))
			}
			w.mu.Unlock()
		}
	}
	task := p.transferTask()
	// -1 下载再串行，-2 下载再四槽，-3 延续学习，-4 固定单槽且学习，0 首次使用，正数固定流水线。
	switch mode {
	case -1:
		check(engine.Run(ctx, task, progress))
	case 0, -3:
		check(b.transferWithPatches(ctx, p, engine, task, expected, nil, progress))
	default:
		waiting, jobs := patchJobs(p, task, false)
		p.failedRoutes = map[gameres.Object]error{}
		check(engine.RunWithReady(ctx, task, progress, func(run context.Context, cache *gamedl.RunCache, events <-chan gamedl.Ready) error {
			limit := mode
			var sample func() patchPressure
			if mode == -4 {
				limit = 1
				sample = samplePatchPressure
			}
			if mode == -2 {
				limit = 4
				buffer := make(chan gamedl.Ready, len(task.Transfers))
				for event := range events {
					buffer <- event
				}
				close(buffer)
				events = buffer
			}
			c := patchControl{slots: limit, ceiling: limit, network: 4}
			return b.rebuildReady(run, p, engine, cache, events, waiting, jobs, false, c, sample, nil)
		}))
	}
	fallback, err := b.applyDownloadPatches(ctx, p, engine, nil)
	check(err)
	if fallback || received != expected {
		t.Fatalf("发生回退或网络量不一致 %d", received)
	}
	verifyStart := time.Now()
	verified, err := b.verifyWithEngine(ctx, p, engine, true, state.Event{}, func(state.Event) {})
	check(err)
	if verified.Kind != state.DownloadVerified {
		t.Fatal(verified.Kind)
	}
	check(engine.Close())
	check(lease.Close())
	commit := time.Now()
	result, err := b.commitDownload(ctx, launcher.DownloadRequest{Root: root, Kind: state.DownloadUpdate}, state.Event{}, func(state.Event) {})
	check(err)
	if result.Kind != state.DownloadCommitted {
		t.Fatal(result.Kind)
	}
	end := time.Now()
	after := samplePatchPressure()
	finish()
	for _, target := range p.plan.Targets {
		f, err := os.Open(filepath.Join(root, target.Path))
		check(err)
		h := md5.New()
		size, err := io.Copy(h, f)
		check(f.Close())
		check(err)
		if size != target.Size || fmt.Sprintf("%x", h.Sum(nil)) != target.MD5 {
			t.Fatal("提交后复核失败")
		}
	}
	w := &p.rebuildSample
	if w.first.IsZero() || w.peak == 0 || w.workers != 0 || w.invalid {
		t.Fatal("缺少有效重建样本")
	}
	t.Logf("重建实读=%d 实写=%d 写入P95峰值=%v 同步峰值=%v", w.readBytes, w.writtenBytes, w.writeP95, w.syncP95)
	t.Logf("warm=%t mode=%d actual=%d total=%d tail=%d commit=%d verify_close=%d first=%d active=%d overlap=%d peak=%d net=%d writeP95=%d cpu=%d", warm, mode, received, end.Sub(start).Microseconds(), end.Sub(network).Microseconds(), end.Sub(commit).Microseconds(), commit.Sub(verifyStart).Microseconds(), w.first.Sub(start).Microseconds(), w.duration.Microseconds(), overlap.Microseconds(), w.peak, stats.NetworkActiveDuration.Microseconds(), stats.Timings.WriteP95.Microseconds(), (after.processCPU-before.processCPU)/10)
	return end.Sub(start)
}

// 计数包含本机回放服务器与客户端，卷空间采样也会受其他进程影响。
func observePairResources(t *testing.T, install, cache string) func() {
	t.Helper()
	var b GameDownloadBackend
	roots := []string{install}
	if cache != "" {
		roots = append(roots, cache)
	}
	var initial [2]int64
	for i, root := range roots {
		free, err := b.space(root)
		if err != nil {
			t.Fatal(err)
		}
		initial[i] = free
	}
	stop, done := make(chan struct{}), make(chan struct{})
	before := samplePatchPressure()
	ioBefore := pairIO(t)
	var peak [2]int64
	rss := before.rss
	go func() {
		defer close(done)
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		for {
			rss = max(rss, samplePatchPressure().rss)
			for i, root := range roots {
				if free, err := b.space(root); err == nil {
					peak[i] = max(peak[i], initial[i]-free)
				}
			}
			select {
			case <-stop:
				return
			case <-tick.C:
			}
		}
	}()
	return sync.OnceFunc(func() {
		close(stop)
		<-done
		after := samplePatchPressure()
		ioAfter := pairIO(t)
		t.Logf("进程读写=%d/%d CPU微秒=%d RSS峰值=%d 安装卷与独立暂存卷可用空间最大降幅=%d/%d", ioAfter[3]-ioBefore[3], ioAfter[4]-ioBefore[4], (after.processCPU-before.processCPU)/10, rss, peak[0], peak[1])
	})
}

func pairIO(t *testing.T) [6]uint64 {
	t.Helper()
	var io [6]uint64
	ok, _, err := kernelStats.NewProc("GetProcessIoCounters").Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&io[0])))
	if ok == 0 {
		t.Fatal(err)
	}
	return io
}

// 仅重放已过期的公告和分支跳转。各版本配置、清单和所有资源仍来自官方节点。
type releaseReplay struct {
	released atomic.Bool
	formal   []byte
	base     http.RoundTripper
}

func (x *releaseReplay) RoundTrip(r *http.Request) (*http.Response, error) {
	var data []byte
	switch r.URL.Path {
	case "/clientRes/PC_150/Version/Windows/config.xml":
		extra := `<PreReleaseStatus>start</PreReleaseStatus><PreReleaseBranch>PC_160_FHD</PreReleaseBranch><PreReleaseVersion>1.6.3</PreReleaseVersion>`
		if x.released.Load() {
			redirect := base64.StdEncoding.EncodeToString([]byte(`{"appId":"1289","branchName":"PC_160_FHD","updateBranchName":"publish_Updata"}`))
			extra = "<ResConfig>" + redirect + "</ResConfig>"
		}
		data = []byte(`<config><ResVersion>1.5.14</ResVersion>` + extra + `<Extra><listHash>` + strings.Repeat("a", 32) + `</listHash></Extra></config>`)
	case "/clientRes/PC_160_FHD/Version/Windows/config.xml":
		data = x.formal
	default:
		return x.base.RoundTrip(r)
	}
	return &http.Response{StatusCode: 200, Request: r, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data))}, nil
}

// 使用 TestOfficialBaseline 准备的只读官方对象，每次建立独立可写副本。
func TestOfficialPrebuildAndRelease(t *testing.T) {
	name := os.Getenv("ODDWARD_CDN_RELEASE_BASE")
	if name == "" {
		t.Skip("手动启用完整开服回放")
	}
	if !regexp.MustCompile(`^base-[0-9]+$`).MatchString(name) {
		t.Fatal("只允许使用隔离基线目录名")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	parent, err := filepath.Abs("../../../artifacts/probe55")
	check(err)
	src, err := downloadDirectory(filepath.Join(parent, name, "cache", "blobs"), false)
	check(err)
	dir := os.Getenv("ODDWARD_CDN_RESUME_RELEASE")
	resume := dir != ""
	if resume {
		if !regexp.MustCompile("^release-[0-9]+$").MatchString(dir) {
			t.Fatal("只允许恢复隔离回放目录")
		}
		dir, err = downloadDirectory(filepath.Join(parent, dir), false)
	} else {
		dir, err = os.MkdirTemp(parent, "release-")
	}
	check(err)
	t.Logf("开服回放目录=%s", filepath.Base(dir))
	defer func() {
		if !t.Failed() {
			check(os.RemoveAll(dir))
		}
	}()
	root := filepath.Join(dir, "fixture")
	cache := filepath.Join(downloadWork(root), "cache", "blobs")
	check(os.MkdirAll(cache, 0700))
	x := &releaseReplay{base: http.DefaultTransport}
	wire := &historicalUpdateTransport{base: x, byID: map[string]int64{}}
	db, err := database.Open(ctx, database.Options{Path: filepath.Join(dir, "replay.db")})
	check(err)
	defer func() { check(db.Close()) }()
	b := NewGameDownloadBackend(db, filepath.Join(dir, "state"), nil, &http.Client{Transport: wire}, "replay")
	b.SetPrebuild(true)
	b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	formal, err := b.metadata().delivery(ctx, "PC_160_FHD", "1.6.5")
	check(err)
	x.formal = formal.ConfigResponse.Data
	x.released.Store(true)
	resolved, err := b.metadata().formalDelivery(ctx, "PC_150")
	check(err)
	if resolved.Branch != formal.Branch || resolved.Config.ListHash != formal.Config.ListHash {
		t.Fatal("回放分支迁移不匹配")
	}
	x.released.Store(false)
	old, err := b.metadata().delivery(ctx, "PC_150", "1.5.14")
	check(err)
	old, _, err = downloadPreloadEvidence(old, b.metadata().roots, true)
	check(err)
	free, err := b.space(root)
	check(err)
	budget := gameres.BudgetInput{VolumeFreeBytes: free, CacheFreeBytes: free, ReserveBytes: 2 << 30}
	policy := gameinstall.ResourcePolicy(root)
	plan, err := gameres.BuildPlanWithPolicy(&old.Manifest, nil, nil, gameres.Capabilities{}, gameres.AvailabilitySnapshot{}, budget, policy)
	check(err)
	key, err := gameinstall.InstallKey(root)
	check(err)
	noop := func(state.Event) {}
	var ev state.Event
	if !resume {
		initial := &downloadPlan{root: root, key: key, id: "replay-install", kind: state.DownloadInstall, delivery: old, plan: plan, syncedTags: policy.FilterTags(old.Manifest.Tags), margin: budget.ReserveBytes}
		t.Logf("复制并核验独立基线，目标数=%d", len(plan.Targets))
		for _, tr := range initial.transferTask().Transfers {
			in, err := os.Open(filepath.Join(src, tr.Object.String()))
			check(err)
			out, err := os.OpenFile(filepath.Join(cache, tr.Object.String()), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			check(err)
			size, err := io.Copy(out, in)
			check(in.Close())
			check(out.Close())
			check(err)
			if size != tr.Object.Size {
				t.Fatal("基线长度不符")
			}
		}
		b.putPlan(root, initial)
		ev, err = b.commitDownload(ctx, launcher.DownloadRequest{Root: root, Kind: state.DownloadInstall}, state.Event{}, noop)
		check(err)
		if ev.Kind != state.DownloadCommitted {
			t.Fatal(ev.Kind)
		}
	}
	store, err := b.installStore()
	check(err)
	base, err := store.ReadInstall(root)
	check(err)
	check(historicalUpdateTargetSet(base, plan.Targets))
	request := launcher.DownloadRequest{Root: root, Kind: state.DownloadPreload}
	// 不填满机器磁盘，在真实空闲值上留出额外保留区，复现约 80 GB 可用的卷。
	baselineFree, err := downloadFree(root)
	check(err)
	reserved := max(0, baselineFree-80_000_000_000)
	b.free = func(path string) (int64, error) {
		free, err := downloadFree(path)
		return max(0, free-reserved), err
	}
	wire.reset()
	start := time.Now()
	ev, err = b.planPreload(ctx, request, state.Event{}, noop)
	check(err)
	if ev.Kind != state.DownloadPlanned || ev.Enabled {
		t.Fatal("预下载不可用", ev.Kind, ev.Needed, ev.Free)
	}
	p := b.getPlan(root)
	if !resume && (p.patchTargets() == 0 || p.plan.DownloadBytes+p.plan.RebuildBytes+p.margin <= p.free) {
		t.Fatal("未选择历史差分")
	}
	t.Logf("预下载目标数=%d 补丁目标数=%d 预计网络=%d 补丁=%d 准入=%d", len(p.plan.Targets), p.patchTargets(), ev.Total, p.plan.PatchBytes, ev.Needed)
	var last, peak atomic.Int64
	initialFree, err := b.space(root)
	check(err)
	progress := func(e state.Event) {
		if e.Kind != state.PreloadProgress && e.Kind != state.ApplyProgress {
			return
		}
		if free, err := b.space(root); err == nil {
			if delta := initialFree - free; delta > peak.Load() {
				peak.Store(delta)
			}
		}
		if e.Kind == state.PreloadProgress {
			at := last.Load()
			if e.Downloaded-at >= 1<<30 && last.CompareAndSwap(at, e.Downloaded) {
				t.Logf("预下载=%d/%d", e.Downloaded, e.Total)
			}
		}
	}
	ev, err = b.runDownload(ctx, request, state.Event{}, progress)
	check(err)
	if ev.Kind != state.PreloadStaged {
		t.Fatal("预下载失败", ev.Kind, ev.Body)
	}
	b.free = nil
	got, err := store.ReadInstall(root)
	check(err)
	check(historicalUpdateTargetSet(got, plan.Targets))
	if got.Version != base.Version || got.Branch != base.Branch {
		t.Fatal("提前修改了安装版本")
	}
	prepared := 0
	for _, target := range p.preload.Targets {
		if target.Action == gameres.ActionInstallCached {
			prepared++
		}
	}
	if prepared == 0 {
		t.Fatal("预重建未生效")
	}
	preNet, _ := wire.evidence()
	t.Logf("预下载实收含元数据=%d 已准备=%d 耗时=%v 空间最大降幅=%d", preNet, prepared, time.Since(start), peak.Load())
	wire.reset()
	x.released.Store(true)
	release := time.Now()
	request.Effect.Enabled = true
	ev, err = b.preloadReconcile(ctx, request, state.Event{}, noop)
	check(err)
	if ev.Kind != state.DownloadPlanned {
		t.Fatal("正式核对失败", ev.Kind, ev.Body)
	}
	p = b.getPlan(root)
	cached := 0
	for _, target := range p.plan.Targets {
		if target.CacheSource {
			cached++
		}
	}
	t.Logf("正式补下载=%d 缓存差分源=%d", ev.Total, cached)
	if cached == 0 {
		t.Fatal("没有使用缓存源")
	}
	ev, err = b.runDownload(ctx, request, state.Event{}, noop)
	check(err)
	if ev.Kind != state.PreloadStaged {
		t.Fatal("正式补下载失败", ev.Kind, ev.Body)
	}
	ev, err = b.preloadReconcile(ctx, request, state.Event{}, noop)
	check(err)
	if ev.Kind != state.PreloadAvailableToApply {
		t.Fatal("正式补下载后无法提交", ev.Kind, ev.Body, ev.Total)
	}
	commit := time.Now()
	ev, err = b.commitDownload(ctx, request, state.Event{}, noop)
	check(err)
	if ev.Kind != state.PreloadApplied {
		t.Fatal("正式提交失败", ev.Kind)
	}
	postNet, _ := wire.evidence()
	t.Logf("开服实收含元数据=%d 等待=%v 提交=%v 两阶段实收=%d", postNet, time.Since(release), time.Since(commit), preNet+postNet)
	formal, _, err = downloadPreloadEvidence(formal, b.metadata().roots, true)
	check(err)
	want, err := gameres.BuildPlanWithPolicy(&formal.Manifest, nil, nil, gameres.Capabilities{}, gameres.AvailabilitySnapshot{}, budget, policy)
	check(err)
	got, err = store.ReadInstall(root)
	check(err)
	check(historicalUpdateTargetSet(got, want.Targets))
	if got.Version != formal.Config.ResVersion || got.Branch != formal.Branch {
		t.Fatal("正式安装身份不符")
	}
	for _, target := range want.Targets {
		f, err := os.Open(filepath.Join(root, target.Path))
		check(err)
		digest := md5.New()
		size, err := io.Copy(digest, f)
		check(f.Close())
		check(err)
		if size != target.Size || fmt.Sprintf("%x", digest.Sum(nil)) != target.MD5 {
			t.Fatal("正式资源复核失败", target.Path)
		}
	}
	t.Logf("逐文件验证通过=%d", len(want.Targets))
}

// 用非缓冲写入创建冷读组的独立副本，避免清理机器的全局系统缓存。
func copyReplayFile(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if os.Getenv("ODDWARD_CDN_COLD") != "1" {
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(out, in)
		if closeErr := out.Close(); err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
		return
	}
	name, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.CREATE_NEW, windows.FILE_FLAG_NO_BUFFERING|windows.FILE_FLAG_WRITE_THROUGH, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := os.NewFile(uintptr(h), dst)
	defer out.Close()
	const align = 4096
	raw := make([]byte, 4<<20+align)
	start := int(-uintptr(unsafe.Pointer(&raw[0])) & (align - 1))
	buffer := raw[start : start+4<<20]
	var size int64
	for {
		n, err := io.ReadFull(in, buffer)
		if err == io.EOF {
			break
		}
		if err != nil && err != io.ErrUnexpectedEOF {
			t.Fatal(err)
		}
		size += int64(n)
		padded := (n + align - 1) &^ (align - 1)
		clear(buffer[n:padded])
		if _, err = out.Write(buffer[:padded]); err != nil {
			t.Fatal(err)
		}
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(dst, size); err != nil {
		t.Fatal(err)
	}
}
