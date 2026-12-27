// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"bytes"
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/database/dbtest"
	"github.com/nerv-base/Oddward/internal/gamedl"
	"github.com/nerv-base/Oddward/internal/gamepatch"
	"github.com/nerv-base/Oddward/internal/gameres"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"golang.org/x/sys/windows"
)

func adapterObject(data []byte) gameres.Object {
	return gameres.Object{MD5: fmt.Sprintf("%x", md5.Sum(data)), Size: int64(len(data))}
}
func adapterCAS(id gameres.Object) gameres.Source {
	return gameres.Source{Kind: gameres.SourceCAS, Object: id, Size: id.Size}
}

type patchAdapterHarness struct {
	b        *GameDownloadBackend
	p        *downloadPlan
	e        *gamedl.Engine
	mu       sync.Mutex
	data     map[string][]byte
	requests []string
	block    func(*http.Request)
}

func newPatchAdapterHarness(t *testing.T) *patchAdapterHarness {
	t.Helper()
	h := &patchAdapterHarness{data: map[string][]byte{}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.requests = append(h.requests, r.URL.Path)
		data, ok := h.data[strings.TrimPrefix(r.URL.Path, "/")]
		block := h.block
		h.mu.Unlock()
		if block != nil {
			block(r)
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "fixture", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(server.Close)
	h.p = &downloadPlan{root: t.TempDir(), workRoot: t.TempDir(), id: strings.Repeat("a", 32), key: "synthetic-install", kind: state.DownloadUpdate, margin: 32}
	h.p.delivery.Branch = "fixture"
	h.p.delivery.Config.ResVersion = "next"
	h.p.delivery.Config.ListHash = strings.Repeat("b", 32)
	db := dbtest.Open(t)
	h.b = &GameDownloadBackend{DB: db, free: func(string) (int64, error) { return math.MaxInt64, nil }}
	// 依赖屏障只测试任务顺序，避免并行 race 测试的内存峰值触发真实暂停。
	h.b.patchSample = func() patchPressure {
		return patchPressure{total: 16 << 30, available: 3 << 30, commit: 4 << 30}
	}
	var err error
	h.e, err = gamedl.New(gamedl.Options{DB: db, WorkRoot: h.p.engineRoot(), StateRoot: t.TempDir(), Client: server.Client(), Resolve: func(_ context.Context, s gameres.Source) ([]string, error) {
		return []string{server.URL + "/" + s.Object.MD5}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.e.Close() })
	return h
}
func (h *patchAdapterHarness) seed(t *testing.T, data []byte) gameres.Object {
	t.Helper()
	id := adapterObject(data)
	part := "cache/tmp/seed-" + id.MD5
	if err := os.WriteFile(filepath.Join(h.p.engineRoot(), filepath.FromSlash(part)), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.e.Publish(context.Background(), id, part); err != nil {
		t.Fatal(err)
	}
	return id
}
func (h *patchAdapterHarness) serve(data []byte) gameres.Object {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := adapterObject(data)
	h.data[id.MD5] = data
	return id
}
func (h *patchAdapterHarness) requestCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.requests)
}
func (h *patchAdapterHarness) assertBlob(t *testing.T, data []byte) {
	t.Helper()
	f, err := h.e.OpenBlob(context.Background(), adapterObject(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	actual, err := io.ReadAll(f)
	if err != nil || !bytes.Equal(actual, data) {
		t.Fatalf("blob mismatch: %v", err)
	}
}
func adapterTarget(path string, old, blob, new gameres.Object) gameres.Target {
	return gameres.Target{Path: path, MD5: new.MD5, Size: new.Size, Action: gameres.ActionPatch, Route: &gameres.Route{Source: old, Target: new, Steps: []gameres.PatchEntry{{Old: old, Blob: blob, New: new}}}, Fallback: &gameres.Fallback{Action: gameres.ActionFull, Full: adapterCAS(new)}}
}

func TestPatchDownloadFallbackScopesAndDeduplicates(t *testing.T) {
	h := newPatchAdapterHarness(t)
	old := adapterObject([]byte("old"))
	good := h.seed(t, []byte("verified patch blob"))
	missing := adapterObject([]byte("missing patch blob"))
	kept := adapterObject([]byte("must rebuild this locally"))
	fullData := []byte("shared full fallback")
	full := h.serve(fullData)
	h.p.plan.Targets = []gameres.Target{adapterTarget("Client/good", old, good, kept), adapterTarget("Client/bad-one", old, missing, full), adapterTarget("Client/bad-two", old, missing, full), {Path: "Client/full", MD5: full.MD5, Size: full.Size, Action: gameres.ActionFull, Full: adapterCAS(full)}}
	fallback, err := h.b.patchDownloadFallback(context.Background(), h.p, h.e, nil, &gamedl.TaskError{Kind: gamedl.ErrHTTP})
	if err != nil || !fallback {
		t.Fatalf("fallback=%v err=%v", fallback, err)
	}
	h.assertBlob(t, fullData)
	if n := h.requestCount(); n != 1 {
		t.Fatalf("expected one deduplicated Full request, got %d", n)
	}
	if _, err := h.e.OpenBlob(context.Background(), kept); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("valid patch target was downloaded: %v", err)
	}
	tasks, err := h.e.Store().List(context.Background())
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks=%v err=%v", tasks, err)
	}
	if task := tasks[0]; task.Purpose != "game-resource-child" || !strings.HasPrefix(task.ID, h.p.id+"-") || len(task.ID) != 57 || len(task.Transfers) != 1 {
		t.Fatalf("invalid child task: %+v", task)
	}
}

func TestPatchDownloadFallbackPreservesValidRoutesAndUsesCurrentBudget(t *testing.T) {
	h := newPatchAdapterHarness(t)
	old := adapterObject([]byte("old"))
	patch := h.seed(t, []byte("good cached patch"))
	newID := adapterObject([]byte("local output"))
	h.p.plan.Targets = []gameres.Target{adapterTarget("Client/good", old, patch, newID)}
	h.p.need = 100000
	h.b.free = func(string) (int64, error) { return h.p.margin + newID.Size, nil }
	fallback, err := h.b.patchDownloadFallback(context.Background(), h.p, h.e, nil, &gamedl.TaskError{Kind: gamedl.ErrNetwork})
	if err != nil || fallback || h.requestCount() != 0 {
		t.Fatalf("fallback=%v err=%v requests=%d", fallback, err, h.requestCount())
	}
}

func TestDownloadDeferredCASAfterPakFailure(t *testing.T) {
	h := newPatchAdapterHarness(t)
	data := []byte("entry")
	id := h.serve(data)
	source := gameres.Source{Kind: gameres.SourcePakRange, Object: adapterObject([]byte("missing container")), Size: id.Size}
	choice := patchTransferChoice{transfer: gamedl.Transfer{Object: id, Source: source}}
	if err := h.b.runPatchDownload(t.Context(), h.p, h.e, choice); err != nil {
		t.Fatal(err)
	}
	h.assertBlob(t, data)
}

func TestPatchDownloadFallbackOrdinaryPakUsesCAS(t *testing.T) {
	h := newPatchAdapterHarness(t)
	data := []byte("full CAS alternate")
	id := h.serve(data)
	h.p.plan.Targets = []gameres.Target{{Path: "Client/full", MD5: id.MD5, Size: id.Size, Action: gameres.ActionFull, Full: gameres.Source{Kind: gameres.SourcePakRange, Object: adapterObject([]byte("gone pak")), Size: id.Size}, Fallback: &gameres.Fallback{Action: gameres.ActionFull, Full: adapterCAS(id)}}}
	fallback, err := h.b.patchDownloadFallback(context.Background(), h.p, h.e, nil, &gamedl.TaskError{Kind: gamedl.ErrHTTP})
	if err != nil || fallback {
		t.Fatalf("patch fallback=%v err=%v", fallback, err)
	}
	h.assertBlob(t, data)
}

func TestPatchDownloadFallbackFatalErrorDoesNotStartNetwork(t *testing.T) {
	for _, fatal := range []error{windows.ERROR_DISK_FULL, os.ErrPermission, &gamedl.TaskError{Kind: gamedl.ErrDiskFull}, &gamedl.TaskError{Kind: gamedl.ErrPermission}, &gamedl.TaskError{Kind: gamedl.ErrPathUnsafe}} {
		t.Run(fmt.Sprint(fatal), func(t *testing.T) {
			h := newPatchAdapterHarness(t)
			old := adapterObject([]byte("old"))
			id := h.serve([]byte("new"))
			h.p.plan.Targets = []gameres.Target{adapterTarget("Client/one", old, adapterObject([]byte("missing")), id)}
			fallback, err := h.b.patchDownloadFallback(context.Background(), h.p, h.e, nil, fatal)
			if !errors.Is(err, fatal) || fallback || h.requestCount() != 0 {
				t.Fatalf("fallback=%v err=%v requests=%d", fallback, err, h.requestCount())
			}
		})
	}
}

// This original fixture emits only literal HDIFF13 output. No private data or reference code is used.
func adapterPacked(n uint64, tagBits uint) []byte {
	var tail []byte
	for n >= uint64(1)<<(7-tagBits) {
		tail = append(tail, byte(n&127))
		n >>= 7
	}
	first := byte(n)
	if len(tail) > 0 {
		first |= 1 << (7 - tagBits)
	}
	out := []byte{first}
	for i := len(tail) - 1; i >= 0; i-- {
		b := tail[i]
		if i > 0 {
			b |= 128
		}
		out = append(out, b)
	}
	return out
}
func adapterLiteral(old, new []byte) []byte {
	out := []byte("HDIFF13&\x00")
	for _, n := range []int{len(new), len(old), 0} {
		out = append(out, adapterPacked(uint64(n), 0)...)
	}
	var rle []byte
	if len(new) > 0 {
		rle = adapterPacked(uint64(len(new)-1), 2)
	}
	for _, n := range []int{0, len(rle), 0, len(new)} {
		out = append(out, adapterPacked(uint64(n), 0)...)
		out = append(out, 0)
	}
	out = append(out, rle...)
	return append(out, new...)
}
func adapterAppendBytePatch(oldSize int, suffix byte) []byte {
	out := []byte("HDIFF13&\x00")
	for _, n := range []int{oldSize + 1, oldSize, 1} {
		out = append(out, adapterPacked(uint64(n), 0)...)
	}
	cover := append([]byte{0, 0}, adapterPacked(uint64(oldSize), 0)...)
	control := adapterPacked(uint64(oldSize), 2)
	for _, n := range []int{len(cover), len(control), 0, 1} {
		out = append(out, adapterPacked(uint64(n), 0)...)
		out = append(out, 0)
	}
	out = append(out, cover...)
	out = append(out, control...)
	return append(out, suffix)
}

func (h *patchAdapterHarness) patchTarget(t *testing.T, path string, old, new []byte) gameres.Target {
	t.Helper()
	blob := h.seed(t, adapterLiteral(old, new))
	target := adapterTarget(path, adapterObject(old), blob, adapterObject(new))
	name := filepath.Join(h.p.root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, old, 0600); err != nil {
		t.Fatal(err)
	}
	return target
}
func TestApplyDownloadPatchesProgressAndReuse(t *testing.T) {
	h := newPatchAdapterHarness(t)
	old, mid, newData := []byte("old"), []byte("intermediate"), bytes.Repeat([]byte("N"), 2<<20)
	first := h.patchTarget(t, "Client/first", old, mid)
	secondBlob := h.seed(t, adapterLiteral(mid, newData))
	first.MD5, first.Size = adapterObject(newData).MD5, int64(len(newData))
	first.Route.Target = adapterObject(newData)
	first.Route.Steps = append(first.Route.Steps, gameres.PatchEntry{Old: adapterObject(mid), Blob: secondBlob, New: adapterObject(newData)})
	first.Fallback.Full = adapterCAS(adapterObject(newData))
	duplicate := first
	duplicate.Path = "Client/second"
	h.p.plan.Targets = []gameres.Target{first, duplicate}
	var events []state.Event
	started := time.Now()
	fallback, err := h.b.applyDownloadPatches(context.Background(), h.p, h.e, func(e state.Event) { events = append(events, e) })
	elapsed := time.Since(started)
	if err != nil || fallback {
		t.Fatalf("fallback=%v err=%v", fallback, err)
	}
	h.assertBlob(t, newData)
	var written int64
	var done uint16
	if limit := 6 + int(elapsed/(125*time.Millisecond)); len(events) > limit {
		t.Fatalf("rebuild reported %d progress events in %s, upper bound %d", len(events), elapsed, limit)
	}
	for _, event := range events {
		if event.Kind != state.ApplyProgress {
			continue
		}
		if event.Stage != state.StageApply || event.Downloaded < written || event.FilesDone < done || event.Rate < 0 || event.ETASecs < 0 || event.Downloaded > event.Total {
			t.Fatalf("untruthful progress %+v", event)
		}
		written, done = event.Downloaded, event.FilesDone
	}
	if written != int64(len(mid)+len(newData)) || done != 2 {
		t.Fatalf("written=%d done=%d events=%+v", written, done, events)
	}
	w := &h.p.rebuildSample
	if w.readBytes < secondBlob.Size || w.writtenBytes != written {
		t.Fatalf("未独立记录实际 I/O：读 %d 写 %d 写入与同步延迟 %v/%v", w.readBytes, w.writtenBytes, w.writeP95, w.syncP95)
	}
	entries, err := os.ReadDir(filepath.Join(h.p.engineRoot(), "cache", "tmp"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("rebuild leftovers: %v %v", entries, err)
	}
	actual, err := os.ReadFile(filepath.Join(h.p.root, "Client", "first"))
	if err != nil || !bytes.Equal(actual, old) {
		t.Fatal("source changed")
	}
}
func TestApplyDownloadPatchesFallbackReasons(t *testing.T) {
	for _, sourceMismatch := range []bool{false, true} {
		t.Run(fmt.Sprint(sourceMismatch), func(t *testing.T) {
			h := newPatchAdapterHarness(t)
			old, newData := []byte("old"), []byte("old!")
			blob := h.seed(t, adapterAppendBytePatch(len(old), '!'))
			target := adapterTarget("Client/target", adapterObject(old), blob, adapterObject(newData))
			targetPath := filepath.Join(h.p.root, "Client", "target")
			if err := os.MkdirAll(filepath.Dir(targetPath), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(targetPath, old, 0600); err != nil {
				t.Fatal(err)
			}
			h.serve(newData)
			if sourceMismatch {
				if err := os.WriteFile(targetPath, []byte("bad"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				target.Route.Steps[0].Blob = h.seed(t, []byte("unsupported patch"))
			}
			h.p.plan.Targets = []gameres.Target{target}
			var notices []state.Event
			fallback, err := h.b.applyDownloadPatches(context.Background(), h.p, h.e, func(e state.Event) {
				if e.Kind == state.DownloadFallbackNotice {
					notices = append(notices, e)
				}
			})
			if err != nil || !fallback || len(notices) != 1 {
				t.Fatalf("fallback=%v err=%v notices=%+v", fallback, err, notices)
			}
			if (notices[0].Body == "patch-source-mismatch") != sourceMismatch {
				t.Fatalf("wrong notice: %+v", notices[0])
			}
			h.assertBlob(t, newData)
		})
	}
}
func TestApplyDownloadPatchesRefusesInsufficientRebuildSpace(t *testing.T) {
	h := newPatchAdapterHarness(t)
	target := h.patchTarget(t, "Client/target", []byte("old"), []byte("new target"))
	h.p.plan.Targets = []gameres.Target{target}
	h.b.free = func(string) (int64, error) { return h.p.margin + target.Size - 1, nil }
	fallback, err := h.b.applyDownloadPatches(context.Background(), h.p, h.e, nil)
	if !errors.Is(err, gameres.ErrInsufficientSpace) || fallback || h.requestCount() != 0 {
		t.Fatalf("fallback=%v err=%v requests=%d", fallback, err, h.requestCount())
	}
}
func TestApplyOneDownloadPatchPublicationFailureCleansDirectory(t *testing.T) {
	h := newPatchAdapterHarness(t)
	target := h.patchTarget(t, "Client/target", []byte("old"), []byte("new"))
	target.MD5 = adapterObject([]byte("wrong target")).MD5
	if err := h.b.applyOneDownloadPatch(context.Background(), h.p, h.e, target, nil); err == nil {
		t.Fatal("accepted output mismatch")
	}
	entries, err := os.ReadDir(filepath.Join(h.p.engineRoot(), "cache", "tmp"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("rebuild leftovers: %v %v", entries, err)
	}
}
func TestPatchDownloadFallbackSharedFullObjectAvoidsDuplicateRebuildBudget(t *testing.T) {
	h := newPatchAdapterHarness(t)
	data := []byte("one shared output")
	id := h.serve(data)
	patch := h.seed(t, []byte("verified patch blob"))
	h.p.plan.Targets = []gameres.Target{adapterTarget("Client/patch", adapterObject([]byte("old")), patch, id), {Path: "Client/full", MD5: id.MD5, Size: id.Size, Action: gameres.ActionFull, Full: adapterCAS(id)}}
	// 只下载一个对象，提交前还需一份独立副本。
	need := h.p.margin + 2*id.Size
	h.b.free = func(string) (int64, error) { return need - 1, nil }
	if _, err := h.b.patchDownloadFallback(t.Context(), h.p, h.e, nil, &gamedl.TaskError{Kind: gamedl.ErrNetwork}); !errors.Is(err, gameres.ErrInsufficientSpace) || h.requestCount() != 0 {
		t.Fatalf("err=%v requests=%d", err, h.requestCount())
	}
	h.b.free = func(string) (int64, error) { return need, nil }
	fallback, err := h.b.patchDownloadFallback(context.Background(), h.p, h.e, nil, &gamedl.TaskError{Kind: gamedl.ErrNetwork})
	if err != nil || fallback {
		t.Fatalf("fallback=%v err=%v", fallback, err)
	}
	h.assertBlob(t, data)
}

func TestPatchDownloadFallbackCountsIntermediatePairAndOnlyRemainingBytes(t *testing.T) {
	h := newPatchAdapterHarness(t)
	old, mid, final := adapterObject([]byte("old")), adapterObject(bytes.Repeat([]byte("M"), 100)), adapterObject(bytes.Repeat([]byte("F"), 20))
	first, second := h.seed(t, []byte("cached first patch")), h.seed(t, []byte("cached second patch"))
	good := adapterTarget("Client/good", old, first, mid)
	good.MD5, good.Size = final.MD5, final.Size
	good.Route.Target = final
	good.Route.Steps = append(good.Route.Steps, gameres.PatchEntry{Old: mid, Blob: second, New: final})
	fullData := []byte("fallback")
	full := h.serve(fullData)
	h.p.plan.Targets = []gameres.Target{good, adapterTarget("Client/missing", old, adapterObject([]byte("absent patch")), full)}
	need := h.p.margin + full.Size + mid.Size + final.Size
	h.b.free = func(string) (int64, error) { return need - 1, nil }
	if _, err := h.b.patchDownloadFallback(context.Background(), h.p, h.e, nil, &gamedl.TaskError{Kind: gamedl.ErrHTTP}); !errors.Is(err, gameres.ErrInsufficientSpace) || h.requestCount() != 0 {
		t.Fatalf("err=%v requests=%d", err, h.requestCount())
	}
	h.p.need = math.MaxInt64
	h.b.free = func(string) (int64, error) { return need, nil }
	if fallback, err := h.b.patchDownloadFallback(context.Background(), h.p, h.e, nil, &gamedl.TaskError{Kind: gamedl.ErrHTTP}); err != nil || !fallback {
		t.Fatalf("fallback=%v err=%v", fallback, err)
	}
	h.assertBlob(t, fullData)
}

func TestApplyDownloadPatchesStreamingCancellationPreservesSource(t *testing.T) {
	h := newPatchAdapterHarness(t)
	old, newData := []byte("immutable old"), bytes.Repeat([]byte("N"), 3<<20)
	h.p.plan.Targets = []gameres.Target{h.patchTarget(t, "Client/target", old, newData)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fallback, err := h.b.applyDownloadPatches(ctx, h.p, h.e, func(e state.Event) {
		if e.Kind == state.ApplyProgress && e.Downloaded > 0 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || fallback || h.requestCount() != 0 {
		t.Fatalf("fallback=%v err=%v requests=%d", fallback, err, h.requestCount())
	}
	actual, err := os.ReadFile(filepath.Join(h.p.root, "Client", "target"))
	if err != nil || !bytes.Equal(actual, old) {
		t.Fatal("source changed")
	}
	entries, err := os.ReadDir(filepath.Join(h.p.engineRoot(), "cache", "tmp"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("rebuild leftovers: %v %v", entries, err)
	}
	if _, err = h.e.OpenBlob(context.Background(), adapterObject(newData)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled output published: %v", err)
	}
}

func TestApplyDownloadPatchesFullPakFailureUsesAlternateCAS(t *testing.T) {
	h := newPatchAdapterHarness(t)
	old, newData := []byte("old"), []byte("new output")
	target := h.patchTarget(t, "Client/target", old, newData)
	target.Route.Steps[0].Blob = h.seed(t, []byte("unsupported patch"))
	final := h.serve(newData)
	pak := adapterObject(bytes.Repeat([]byte("P"), len(newData)+5))
	target.Fallback.Full = gameres.Source{Kind: gameres.SourcePakRange, Object: pak, Offset: 2, Size: final.Size}
	target.Fallback.Alternate = adapterCAS(final)
	h.p.plan.Targets = []gameres.Target{target}
	fallback, err := h.b.applyDownloadPatches(context.Background(), h.p, h.e, nil)
	if err != nil || !fallback || h.requestCount() != 2 {
		t.Fatalf("fallback=%v err=%v requests=%d", fallback, err, h.requestCount())
	}
	h.assertBlob(t, newData)
	tasks, err := h.e.Store().List(context.Background())
	if err != nil || len(tasks) != 2 || tasks[0].ID == tasks[1].ID {
		t.Fatalf("child source identities conflated: %+v %v", tasks, err)
	}
	if err = retirePatchDownloads(context.Background(), h.p, h.e); err != nil {
		t.Fatal(err)
	}
	tasks, err = h.e.Store().List(context.Background())
	if err != nil || len(tasks) != 0 {
		t.Fatalf("child tasks retained: %+v %v", tasks, err)
	}
}

func TestPatchDownloadChildDescriptorSurvivesRetry(t *testing.T) {
	h := newPatchAdapterHarness(t)
	data := []byte("retry same object")
	id := h.serve(data)
	choice := patchTransferChoice{transfer: gamedl.Transfer{Object: id, Source: adapterCAS(id)}}
	for range 2 {
		if err := h.b.runPatchDownload(context.Background(), h.p, h.e, choice); err != nil {
			t.Fatal(err)
		}
	}
	tasks, err := h.e.Store().List(context.Background())
	if err != nil || len(tasks) != 1 || h.requestCount() != 1 {
		t.Fatalf("tasks=%+v requests=%d err=%v", tasks, h.requestCount(), err)
	}
}

func TestRetirePatchDownloadsBeforeMetadataReload(t *testing.T) {
	h := newPatchAdapterHarness(t)
	task := h.p.transferTask()
	task.ID += "-owned"
	task.Purpose = patchChildPurpose
	if err := h.e.Store().Save(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	h.p.delivery.Branch = ""
	h.p.delivery.Config.ResVersion = ""
	h.p.delivery.Config.ListHash = ""
	if err := retirePatchDownloads(context.Background(), h.p, h.e); err != nil {
		t.Fatal(err)
	}
	tasks, err := h.e.Store().List(context.Background())
	if err != nil || len(tasks) != 0 {
		t.Fatalf("owned children require metadata reload: %+v %v", tasks, err)
	}
}

func TestRetirePatchDownloadsUsesParentAndPurpose(t *testing.T) {
	h := newPatchAdapterHarness(t)
	ctx := context.Background()
	base := h.p.transferTask()
	base.Transfers = nil
	base.Targets = nil
	base.Rebuilds = nil
	var keep []string
	for _, entry := range []struct {
		id, purpose, key string
		remove           bool
	}{{h.p.id + "-own", "game-resource-child", h.p.key, true}, {h.p.id + "-other-purpose", "game-resources", h.p.key, false}, {"other-parent", "game-resource-child", h.p.key, false}, {h.p.id + "-other-key", "game-resource-child", "other-install", false}} {
		task := base
		task.ID, task.Purpose, task.InstallKey = entry.id, entry.purpose, entry.key
		if err := h.e.Store().Save(ctx, task); err != nil {
			t.Fatal(err)
		}
		if !entry.remove {
			keep = append(keep, task.ID)
		}
	}
	if err := retirePatchDownloads(ctx, h.p, h.e); err != nil {
		t.Fatal(err)
	}
	tasks, err := h.e.Store().List(ctx)
	if err != nil || len(tasks) != len(keep) {
		t.Fatalf("tasks=%+v err=%v", tasks, err)
	}
	for _, id := range keep {
		if _, err := h.e.Store().Load(ctx, id); err != nil {
			t.Fatalf("unrelated task removed: %s: %v", id, err)
		}
	}
}

func TestPatchPipelineBeforeLastResponse(t *testing.T) {
	for _, cached := range []bool{false, true} {
		t.Run(fmt.Sprint(cached), func(t *testing.T) {
			h := newPatchAdapterHarness(t)
			old, newData := []byte("old"), []byte("patched A")
			a := h.patchTarget(t, "Client/A", old, newData)
			if !cached {
				patch := adapterAppendBytePatch(len(old), '!')
				newData = []byte("old!")
				a = adapterTarget(a.Path, adapterObject(old), h.serve(patch), adapterObject(newData))
			}
			b := h.serve([]byte("delayed B"))
			h.p.plan.Targets = []gameres.Target{a, {Path: "Client/B", MD5: b.MD5, Size: b.Size, Action: gameres.ActionFull, Full: adapterCAS(b)}}
			h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
			release, blocked := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			h.block = func(r *http.Request) {
				if r.URL.Path == "/"+b.MD5 {
					once.Do(func() { close(blocked) })
					select {
					case <-release:
					case <-r.Context().Done():
					}
				}
			}
			started := make(chan struct{}, 1)
			report := func(ev state.Event) {
				if ev.Kind == state.ApplyProgress && ev.FilesDone == 1 {
					select {
					case started <- struct{}{}:
					default:
					}
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				err := h.b.transferWithPatches(ctx, h.p, h.e, h.p.transferTask(), 100, report, nil)
				if err == nil {
					_, err = h.b.applyDownloadPatches(ctx, h.p, h.e, nil)
				}
				done <- err
			}()
			select {
			case <-blocked:
			case err := <-done:
				t.Fatalf("提前结束 %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			select {
			case <-started:
				stored, err := h.e.Store().Load(ctx, h.p.id)
				if err != nil || len(stored.Rebuilds) != 1 || stored.Rebuilds[0].State != gamedl.RebuildVerified || stored.Rebuilds[0].Output == "" {
					t.Errorf("发布后未持久化产物 %v %v", stored.Rebuilds, err)
				}
			case <-time.After(2 * time.Second):
				t.Error("B 阻塞期间 A 未开始重建")
			}
			unblock()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			h.assertBlob(t, newData)
		})
	}
}

func TestPatchPipelineNeedsWholeChainAndCancels(t *testing.T) {
	h := newPatchAdapterHarness(t)
	old, mid, end := []byte("old"), []byte("mid"), []byte("end")
	a := h.patchTarget(t, "Client/a", old, mid)
	last := h.serve(adapterLiteral(mid, end))
	a.Route.Steps = append(a.Route.Steps, gameres.PatchEntry{Old: adapterObject(mid), Blob: last, New: adapterObject(end)})
	a.Route.Target = adapterObject(end)
	a.MD5, a.Size = a.Route.Target.MD5, a.Route.Target.Size
	h.p.plan.Targets = []gameres.Target{a}
	h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	blocked := make(chan struct{})
	var once sync.Once
	h.block = func(r *http.Request) {
		once.Do(func() { close(blocked) })
		<-r.Context().Done()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- h.b.transferWithPatches(ctx, h.p, h.e, h.p.transferTask(), last.Size, func(ev state.Event) {
			if ev.Kind == state.ApplyProgress {
				t.Error("缺少末步时开始重建")
			}
		}, nil)
	}()
	select {
	case <-blocked:
		cancel()
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("取消未生效")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("取消时死锁")
	}
	h.assertBlob(t, adapterLiteral(old, mid))
	if _, err := h.e.OpenBlob(t.Context(), adapterObject(end)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestPipelinePreloadLaunchStopsAdmission(t *testing.T) {
	b := &GameDownloadBackend{}
	b.SetPrebuild(true)
	child, finish := b.beginPrebuild(t.Context())
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	go func() { <-child.Done(); finish() }()
	resume, err := b.suspendPrebuild(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if active, _ := b.beginPrebuild(ctx); active != nil {
		t.Fatal("启动期间仍允许重建")
	}
	resume()
	child, finish = b.beginPrebuild(ctx)
	b.SetPrebuild(false)
	if child.Err() == nil {
		t.Fatal("关停未取消在途任务")
	}
	finish()
}

func TestRunCloseCancelsBlockedTransfer(t *testing.T) {
	h := newPatchAdapterHarness(t)
	id := h.serve([]byte("response waiting"))
	h.p.plan.Targets = []gameres.Target{{Path: "Client/blocked", Size: id.Size, MD5: id.MD5, Action: gameres.ActionFull, Full: adapterCAS(id)}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	entered := make(chan struct{})
	var once sync.Once
	h.block = func(r *http.Request) { once.Do(func() { close(entered) }); <-r.Context().Done() }
	done := make(chan error, 1)
	go func() { done <- h.e.Run(ctx, h.p.transferTask(), nil) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := h.e.Close(); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("关闭等待了外部超时")
	}
	if err := <-done; err == nil {
		t.Fatal("关闭期间任务成功")
	}
}

func TestPrebuildContinuesAfterGameExitDuringTransfer(t *testing.T) {
	h := newPatchAdapterHarness(t)
	h.p.kind = state.DownloadPreload
	h.b.SetPrebuild(true)
	data := []byte("prepared")
	a := h.patchTarget(t, "Client/ready.pak", []byte("old"), data)
	b := h.serve([]byte("still downloading"))
	h.p.plan.Targets = []gameres.Target{a, {Path: "Client/b", MD5: b.MD5, Size: b.Size, Action: gameres.ActionFull, Full: adapterCAS(b)}}
	stop := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(stop) })
	defer unblock()
	h.block = func(r *http.Request) {
		select {
		case <-stop:
		case <-r.Context().Done():
		}
	}
	var first sync.Once
	h.b.processes = func(context.Context) (downloadProcesses, error) {
		game := false
		first.Do(func() { game = true })
		return downloadProcesses{game: game}, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	err := h.b.transferWithPatches(ctx, h.p, h.e, h.p.transferTask(), b.Size, func(ev state.Event) {
		if ev.Kind == state.ApplyProgress && ev.FilesDone == 1 {
			unblock()
		}
	}, nil)
	if err != nil {
		t.Fatalf("游戏退出后未恢复 %v", err)
	}
	h.assertBlob(t, data)
}

func TestPatchRecoveryOnlyRemovesPrivateOutputs(t *testing.T) {
	h := newPatchAdapterHarness(t)
	temp := filepath.Join(h.p.engineRoot(), "cache", "tmp")
	work := filepath.Join(temp, ".gamepatch-"+strings.Repeat("a", 32)+".partial")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(temp, ".gamepatch-unknown.partial")
	for _, path := range []string{other, filepath.Join(work, "step-000.new"), filepath.Join(work, ".gamepatch-"+strings.Repeat("b", 32)+".partial")} {
		if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.e.Recover(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Errorf("已中断的私有输出仍占用空间 %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("误删无关文件")
	}
}

func TestPipelineRejectsReplacedRebuildGeneration(t *testing.T) {
	h := newPatchAdapterHarness(t)
	a := h.patchTarget(t, "Client/a", []byte("old"), []byte("new"))
	h.p.plan.Targets = []gameres.Target{a}
	if err := h.e.Run(t.Context(), h.p.transferTask(), nil); err != nil {
		t.Fatal(err)
	}
	changed := h.p.transferTask()
	changed.Rebuilds[0].Steps[0].Old = adapterObject([]byte("different source"))
	var rejected *gamedl.TaskError
	if err := h.e.Run(t.Context(), changed, nil); !errors.As(err, &rejected) || rejected.Kind != gamedl.ErrStaleTask {
		t.Fatalf("旧任务接受不同的源身份 %v", err)
	}
}

func TestPipelineSharedPatchAndDuplicateOutput(t *testing.T) {
	h := newPatchAdapterHarness(t)
	h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	data := []byte("old!")
	one := h.patchTarget(t, "Client/a", []byte("old"), data)
	patch := h.serve(adapterAppendBytePatch(3, '!'))
	one = adapterTarget(one.Path, adapterObject([]byte("old")), patch, adapterObject(data))
	other := h.patchTarget(t, "Client/b", []byte("two"), []byte("two!"))
	other = adapterTarget(other.Path, adapterObject([]byte("two")), patch, adapterObject([]byte("two!")))
	dup := one
	dup.Path = "Client/alias"
	h.p.plan.Targets = []gameres.Target{one, other, dup}
	maxDone := uint16(0)
	err := h.b.transferWithPatches(t.Context(), h.p, h.e, h.p.transferTask(), patch.Size, func(ev state.Event) { maxDone = max(maxDone, ev.FilesDone) }, nil)
	if err != nil || h.requestCount() != 1 || maxDone != 2 {
		t.Fatalf("未去重 %v 请求=%d 产物=%d", err, h.requestCount(), maxDone)
	}
	h.assertBlob(t, data)
	h.assertBlob(t, []byte("two!"))
}

func TestPipelineRetryRepairsInterruptedPublication(t *testing.T) {
	h := newPatchAdapterHarness(t)
	ctx := t.Context()
	old, output := []byte("baseline"), []byte("verified output")
	target := h.patchTarget(t, "Client/test.pak", old, output)
	h.p.plan.Targets = []gameres.Target{target}
	h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	run := func() error {
		return h.b.transferWithPatches(ctx, h.p, h.e, h.p.transferTask(), 0, nil, nil)
	}
	// 模拟文件已经发布、成果事务写入失败。重试必须依据磁盘身份修复记录。
	if _, err := h.b.DB.Exec(ctx, `CREATE TRIGGER interrupt_publish BEFORE UPDATE OF output ON download_rebuilds BEGIN SELECT RAISE(ABORT, 'publication interrupted'); END`); err != nil {
		t.Fatal(err)
	}
	if err := run(); err == nil || !strings.Contains(err.Error(), "publication interrupted") {
		t.Fatalf("未命中事务中断点 %v", err)
	}
	h.assertBlob(t, output)
	h.assertBlob(t, adapterLiteral(old, output))
	if _, err := h.b.DB.Exec(ctx, "DROP TRIGGER interrupt_publish"); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	task, err := h.e.Store().Load(ctx, h.p.id)
	if err != nil || len(task.Rebuilds) != 1 || task.Rebuilds[0].State != gamedl.RebuildVerified || task.Rebuilds[0].Output == "" {
		t.Fatalf("重试后成果状态未修复 %v %v", task.Rebuilds, err)
	}
	if got, err := os.ReadFile(filepath.Join(h.p.root, target.Path)); err != nil || !bytes.Equal(got, old) || h.requestCount() != 0 {
		t.Fatal("重试改动了旧文件或发起了重复下载", err)
	}
}

func TestPipelinePrefersLargestReadyChain(t *testing.T) {
	h := newPatchAdapterHarness(t)
	h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	for _, name := range []string{"a", "longer"} {
		target := h.patchTarget(t, "Client/"+name, []byte("old"), []byte(name))
		h.p.plan.Targets = append(h.p.plan.Targets, target)
	}
	task := h.p.transferTask()
	waiting, jobs := patchJobs(h.p, task, false)
	var first int64
	err := h.e.RunWithReady(t.Context(), task, nil, func(ctx context.Context, cache *gamedl.RunCache, events <-chan gamedl.Ready) error {
		for range events {
		}
		// 按小文件在前的顺序重放这一批已经验证的依赖。
		ready := make(chan gamedl.Ready, len(jobs))
		for _, job := range jobs {
			ready <- gamedl.Ready{TaskID: task.ID, ListHash: task.ListHash, Object: job.target.Route.Steps[0].Blob}
		}
		close(ready)
		var control patchControl
		control.init(true)
		return h.b.rebuildReady(ctx, h.p, h.e, cache, ready, waiting, jobs, false, control, nil, func(e state.Event) {
			if e.Kind == state.ApplyProgress && e.FilesDone == 1 && first == 0 {
				first = e.Downloaded
			}
		})
	})
	if err != nil || first != jobs[1].id.Size {
		t.Fatalf("就绪队列未优先处理大目标，首个完成 %d 字节，错误 %v", first, err)
	}
}

func TestPipelineUsesProvenConcurrencyOnReadyBacklog(t *testing.T) {
	h := newPatchAdapterHarness(t)
	h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	for _, name := range []string{"a", "b"} {
		target := h.patchTarget(t, "Client/"+name, []byte("base"), []byte("new"+name))
		h.p.plan.Targets = append(h.p.plan.Targets, target)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	// 两个独立目标都已就绪，首次准入无需等待两秒定时器。
	h.b.free = func(string) (int64, error) {
		entered <- struct{}{}
		select {
		case <-release:
			return math.MaxInt64, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	var control patchControl
	control.init(false)
	control.ceiling = 2
	for range 3 {
		for n := 1; n <= 2; n++ {
			control.history = append(control.history, patchObservation{At: time.Now().Unix(), Workers: n, Rate: int64(n) * 128 << 20})
		}
	}
	task := h.p.transferTask()
	waiting, jobs := patchJobs(h.p, task, false)
	done := make(chan error, 1)
	go func() {
		done <- h.e.RunWithReady(ctx, task, nil, func(run context.Context, cache *gamedl.RunCache, events <-chan gamedl.Ready) error {
			return h.b.rebuildReady(run, h.p, h.e, cache, events, waiting, jobs, false, control, func() patchPressure {
				return patchPressure{total: 32 << 30, available: 8 << 30, commit: 8 << 30}
			}, nil)
		})
	}()
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	for range 2 {
		select {
		case <-entered:
		case <-deadline.C:
			unblock()
			t.Fatalf("可信历史未在短任务中生效，运行结果 %v", <-done)
		case err := <-done:
			t.Fatal("提前结束", err)
		}
	}
	unblock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRetirementRequiresIntactOutputAndReleasesOnlyUnownedInputs(t *testing.T) {
	h := newPatchAdapterHarness(t)
	ctx := t.Context()
	input := []byte("retire after verification")
	id := h.seed(t, input)
	output := h.seed(t, []byte("complete output"))
	protected := map[gameres.Object]bool{id: true}
	retire := func() error {
		return h.e.RetireInputs(ctx, []gameres.Object{id}, []gameres.Object{output}, protected)
	}
	if err := retire(); err != nil {
		t.Fatal(err)
	}
	h.assertBlob(t, input)
	delete(protected, id)
	path, err := h.e.BlobPath(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.p.engineRoot(), path), []byte("tampered output"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := retire(); err == nil {
		t.Fatal("产物损坏后仍然回收")
	}
	h.assertBlob(t, input)
}

func TestRetireInputsRetriesAfterReaderReleasesFile(t *testing.T) {
	h := newPatchAdapterHarness(t)
	ctx := t.Context()
	input, output := []byte("owned input"), []byte("replacement")
	id, out := h.seed(t, input), h.seed(t, output)
	retire := func() error {
		return h.e.RetireInputs(ctx, []gameres.Object{id}, []gameres.Object{out}, nil)
	}
	// 以没有删除共享权限的 Windows 句柄模拟其他读者拒绝回收。
	rel, err := h.e.BlobPath(id)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.p.engineRoot(), rel)
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := windows.CreateFile(ptr, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	first := retire()
	if err := windows.CloseHandle(reader); err != nil {
		t.Fatal(err)
	}
	if first == nil {
		t.Fatal("读者持有文件时发生删除")
	}
	h.assertBlob(t, input)
	h.assertBlob(t, output)
	if err := retire(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("释放读者后未回收 %v", err)
	}
	h.assertBlob(t, output)
}

func TestBackgroundSecondWorkerDrainsBeforeLaunch(t *testing.T) {
	b := &GameDownloadBackend{}
	b.SetPrebuild(true)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	a, endA := b.beginPrebuild(ctx)
	second, endB := b.beginPrebuild(ctx)
	if second == nil {
		endA()
		t.Fatal("空闲接电时无法接纳第二个后台任务")
	}
	if third, _ := b.beginPrebuild(ctx); third != nil {
		t.Fatal("后台超过两个任务")
	}
	done := make(chan error, 1)
	go func() {
		resume, err := b.suspendPrebuild(ctx)
		if err == nil {
			resume()
		}
		done <- err
	}()
	<-a.Done()
	<-second.Done()
	endA()
	b.prebuild.Lock()
	waiting := b.prebuild.done != nil && b.prebuild.launching
	b.prebuild.Unlock()
	endB()
	if err := <-done; err != nil || !waiting {
		t.Fatal("游戏启动未等待最后一个源文件句柄释放", err)
	}
}

func TestBackgroundOnlyGrowsWhileIdle(t *testing.T) {
	var c patchControl
	c.init(true)
	c.last = time.Unix(100, 0)
	s := patchPressure{total: 16 << 30, available: 4 << 30, commit: 4 << 30, cpu: 100, idle: 50}
	c.prior = s
	for i := range 3 {
		s.cpu += 100
		if i == 1 {
			s.idle += 90
		} else {
			s.idle += 30
		}
		c.update(c.last.Add(2*time.Second), c.bytes+128<<20, 5, s)
		if (i == 1) != (c.slots == 2) {
			t.Fatalf("后台准入与空闲率不符 %d %d", i, c.slots)
		}
	}
}

func TestSyncLatencyDoesNotInvalidateSteadyWrites(t *testing.T) {
	var w activeWork
	now := time.Unix(100, 0)
	w.start(now)
	w.finishChain(now.Add(3*time.Second), 256<<20, &gamepatch.IOStats{WrittenBytes: 128 << 20, WriteP95: time.Millisecond, SyncP95: 70 * time.Millisecond})
	if w.lastDelay != time.Millisecond || w.writeP95 != time.Millisecond || w.syncP95 != 70*time.Millisecond {
		t.Fatalf("单次同步混入连续写入延迟 %v", w.lastDelay)
	}
}

func TestPipelinePreservesCallerLimits(t *testing.T) {
	h := newPatchAdapterHarness(t)
	h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	h.p.plan.Targets = []gameres.Target{h.patchTarget(t, "Client/target", []byte("old"), []byte("new"))}
	if err := h.e.SetConcurrencyLimits(1, 2); err != nil {
		t.Fatal(err)
	}
	if err := h.b.transferWithPatches(t.Context(), h.p, h.e, h.p.transferTask(), 0, nil, nil); err != nil {
		t.Fatal(err)
	}
	if files, requests := h.e.ConcurrencyLimits(); files != 1 || requests != 2 {
		t.Fatalf("调度器覆盖调用方的下载限制 %d/%d", files, requests)
	}
}

func TestPipelineCriticalMemoryPausesBeforeWritingAndResumes(t *testing.T) {
	h := newPatchAdapterHarness(t)
	h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	want := []byte("new")
	h.p.plan.Targets = []gameres.Target{h.patchTarget(t, "Client/target", []byte("old"), want)}
	task := h.p.transferTask()
	run := func(pressure patchPressure) error {
		h.b.patchSample = func() patchPressure { return pressure }
		return h.b.transferWithPatches(t.Context(), h.p, h.e, task, 0, nil, nil)
	}
	err := run(patchPressure{total: 16 << 30, available: 1 << 30, commit: 32 << 20})
	ev, ok := downloadResourcePause(state.Event{}, err)
	if !ok || ev.Kind != state.DownloadPaused || ev.Body != "memory-low" || h.p.rebuildSample.peak != 0 {
		t.Fatalf("提交余量告急时仍准入或未安全暂停: %v %v %q", err, ev.Kind, ev.Body)
	}
	if err := run(patchPressure{total: 16 << 30, available: 3 << 30, commit: 4 << 30}); err != nil {
		t.Fatal(err)
	}
	h.assertBlob(t, want)
	if h.requestCount() != 0 {
		t.Fatal("内存压力解除后重复下载补丁")
	}
}

func TestPipelineRechecksVolumeBeforeAdmittingAnyOutput(t *testing.T) {
	h := newPatchAdapterHarness(t)
	h.b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	for _, name := range []string{"one", "two"} {
		target := h.patchTarget(t, "Client/"+name, []byte("old"), []byte(name))
		h.p.plan.Targets = append(h.p.plan.Targets, target)
	}
	// 初审空间足够，第一条链准入前外部写入占用了第二份产物的余量。
	var first sync.Once
	h.b.free = func(string) (int64, error) {
		free := h.p.margin + 3
		first.Do(func() { free += 3 })
		return free, nil
	}
	err := h.b.transferWithPatches(t.Context(), h.p, h.e, h.p.transferTask(), 0, nil, nil)
	if !errors.Is(err, gameres.ErrInsufficientSpace) {
		t.Fatalf("仅按单个任务放行，未保护剩余产物的空间 %v", err)
	}
	if h.p.rebuildSample.peak != 0 {
		t.Fatal("失去可完成的执行顺序后仍开始写入")
	}
}

func TestPrivateWriteFailuresPauseOnlyOnSpaceExhaustion(t *testing.T) {
	for _, tc := range []struct {
		cause error
		pause bool
	}{
		{windows.ERROR_DISK_FULL, true}, {windows.ERROR_HANDLE_DISK_FULL, true}, {windows.ERROR_ACCESS_DENIED, false},
	} {
		err := &os.PathError{Op: "write", Path: "private-output", Err: tc.cause}
		event, ok := downloadResourcePause(state.Event{}, err)
		if !patchFailureFatal(err) || ok != tc.pause || ok && (event.Kind != state.DownloadPaused || event.Body != "disk-full") {
			t.Errorf("私有写入错误错误地回退或没有暂停 %v", err)
		}
	}
}
