// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/nerv-base/Oddward/internal/gamedl"
	"github.com/nerv-base/Oddward/internal/gameinstall"
	"github.com/nerv-base/Oddward/internal/gameres"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func (p *downloadPlan) engineRoot() string {
	if p.workRoot != "" {
		return p.workRoot
	}
	return downloadWork(p.root)
}

func (p *downloadPlan) transferTask() gamedl.Task {
	if p.resumeTask != nil {
		return *p.resumeTask
	}
	kind := gamedl.TaskUpdateFiles
	if p.kind == state.DownloadInstall {
		kind = gamedl.TaskInstallFiles
	}
	if p.kind == state.DownloadPreload {
		kind = gamedl.TaskPreloadFiles
	}
	task := gamedl.Task{ID: p.id, InstallKey: p.key, Purpose: "game-resources", Branch: p.delivery.Branch, TargetVersion: p.delivery.Config.ResVersion, ListHash: p.delivery.Config.ListHash, Kind: kind, State: gamedl.StatePlanning}
	task.CacheRoot = p.externalCache
	blocks := make(map[gameres.Object][]gameres.Block)
	for _, f := range p.delivery.Manifest.Files {
		blocks[gameres.Object{MD5: f.MD5, Size: f.Size}] = f.Blocks
	}
	for _, tag := range p.syncedTags {
		for _, f := range tag.Files {
			blocks[gameres.Object{MD5: f.MD5, Size: f.Size}] = f.Blocks
		}
	}
	seen := make(map[gameres.Object]bool)
	add := func(id gameres.Object, source gameres.Source, parts []gameres.Block) {
		if seen[id] {
			return
		}
		seen[id] = true
		task.Transfers = append(task.Transfers, gamedl.Transfer{Object: id, Source: source, Blocks: parts})
	}
	for _, t := range p.plan.Targets {
		id := gameres.Object{MD5: t.MD5, Size: t.Size}
		task.Targets = append(task.Targets, gamedl.InstallTarget{Path: t.Path, Object: id, Action: t.Action, State: gamedl.TargetPending})
		switch t.Action {
		case gameres.ActionFull:
			add(id, t.Full, blocks[id])
		case gameres.ActionInstallCached:
			// A retained blob has already been verified. Its CAS identity gives no
			// permission to skip the next verification inside the engine.
			add(id, gameres.Source{Kind: gameres.SourceCAS, Object: id, Size: id.Size}, blocks[id])
		case gameres.ActionPatch:
			var steps []gamedl.PatchStep
			for _, s := range t.Route.Steps {
				source := gameres.Source{Kind: gameres.SourcePatchBlob, Object: s.Blob, Size: s.Blob.Size}
				add(s.Blob, source, nil)
				steps = append(steps, gamedl.PatchStep{Blob: s.Blob, Old: s.Old, New: s.New, Source: source})
			}
			task.Rebuilds = append(task.Rebuilds, gamedl.Rebuild{Target: id, Steps: steps, State: gamedl.RebuildPending})
		}
	}
	return task
}

func (b *GameDownloadBackend) runDownload(ctx context.Context, req launcher.DownloadRequest, event state.Event, report func(state.Event)) (result state.Event, resultErr error) {
	event.Kind = state.DownloadFailed
	p := b.getPlan(req.Root)
	if p == nil || p.kind != req.Kind {
		return event, errDownloadPlanMissing
	}
	// 暂停和取消会先中止在途工作，下一条控制指令仍要用此计划续传或退役任务。
	defer func() {
		// 预下载可能在成果已发布、引用转移前中断，需要原计划重试登记。
		retryPreload := p.kind == state.DownloadPreload && !invalidPlan(resultErr)
		if resultErr != nil && ctx.Err() == nil && !retryPreload {
			b.forgetPlan(req.Root, p)
		}
	}()
	if err := b.guard(ctx, false); err != nil {
		return event, err
	}
	if p.resumeTask != nil {
		next, err := b.revalidateResumedDownload(ctx, p)
		if err != nil {
			return event, err
		}
		p = next
	}
	if _, err := downloadDirectory(p.root, p.kind == state.DownloadInstall); err != nil {
		return event, err
	}
	if p.kind == state.DownloadInstall {
		if err := checkFreshDownloadTree(p.root); err != nil {
			return event, err
		}
		if err := os.Mkdir(p.root, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return event, err
		}
	}
	lease, err := acquireDownloadWork(p.root)
	if err != nil {
		return event, err
	}
	defer lease.Close()
	p.verifiedPatchToken = 0
	if p.kind == state.DownloadPreload {
		if err := b.preparePreloadWork(p); err != nil {
			return event, err
		}
	}
	if p.externalCache != "" {
		if err := b.prepareExternalDownload(p); err != nil {
			return event, err
		}
	}
	if len(b.roots) == 0 && p.kind != state.DownloadPreload {
		p.alternateFirst = preferAlternateMirror(b.StateRoot, time.Now())
	}
	e, err := b.openPlanEngine(ctx, p, lease)
	if err != nil {
		return event, err
	}
	defer e.Close()
	if err = b.checkPlanBase(ctx, p); err != nil {
		return event, err
	}
	if p.preload != nil {
		if err := resumePrepared(ctx, p, e); err != nil {
			return event, err
		}
	}
	task := p.transferTask()
	remaining, err := e.Remaining(ctx, task.Transfers)
	if err != nil {
		return event, err
	}
	required, err := patchAddBytes(p.margin, remaining)
	if err != nil {
		return event, err
	}
	if err = b.checkDownloadSpace(p, required); err != nil {
		if paused, ok := downloadResourcePause(event, err); ok {
			return paused, nil
		}
		return event, err
	}
	prefs, err := b.preferences(ctx)
	if err != nil {
		return event, err
	}
	p.networkLimited = prefs.RateLimitKiB > 0
	processes, err := b.observe(ctx)
	if err != nil {
		return event, errDownloadProcessCheck
	}
	if processes.official {
		return event, errDownloadOfficial
	}
	start, progress := state.DownloadStarted, state.DownloadProgress
	var updateLimits func(bool) error
	if p.kind == state.DownloadPreload {
		start, progress = state.PreloadStarted, state.PreloadProgress
		updateLimits = func(game bool) error {
			if game {
				b.prebuild.Lock()
				b.prebuild.cancelLocked()
				b.prebuild.Unlock()
			}
			rate, pause := b.preloadGameRate(int64(prefs.RateLimitKiB), game)
			if err := e.SetRateLimitKiB(rate); err != nil {
				return err
			}
			e.SetNetworkPaused(pause)
			return nil
		}
		if err := updateLimits(processes.game); err != nil {
			return event, err
		}
	}
	report(state.Event{Kind: start})
	report(state.Event{Kind: state.DownloadProcessesObserved, Focused: processes.game})
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	go b.watchDownloadProcesses(runCtx, stop, done, report, updateLimits)
	defer func() { stop(); <-done }()
	var networkSample PerfSample
	var timings gamedl.TransferTimings
	fallback := false
	p.failedRoutes = nil
	defer b.flushRebuildSample(runCtx, p)
	if err = b.transferWithPatches(runCtx, p, e, task, remaining, report, func(pr gamedl.Progress) {
		if pr.Stage == "staged" {
			timings = pr.Timings
			networkSample.NetworkDuration = pr.NetworkActiveDuration
			if pr.Timings.Failures == 0 {
				networkSample = PerfSample{NetworkBytes: pr.NetworkBytes, NetworkDuration: pr.NetworkActiveDuration}
			}
			return
		}
		if pr.Stage != "downloading" && pr.Stage != "restarting" {
			return
		}
		rate := int64(0)
		if pr.BytesPerSecond > 0 && pr.BytesPerSecond < math.MaxInt64 {
			rate = int64(pr.BytesPerSecond)
		}
		eta := int32(0)
		if pr.ETAKnown && pr.ETA > 0 {
			eta = int32(min(pr.ETA/time.Second, math.MaxInt32))
		}
		// 续传沿用累计进度，已验缓存另列，实收速率与 ETA 始终来自网络采样。
		reused := p.plan.ReusedBytes + max(p.plan.CachedBytes, pr.CachedBytes)
		report(state.Event{Kind: progress, Stage: state.StageNetwork, Downloaded: pr.Downloaded + pr.CachedBytes, Total: pr.Total + pr.CachedBytes, Rate: rate, ETASecs: eta, Reused: reused})
	}); err != nil {
		if runCtx.Err() != nil {
			return event, err
		}
		if paused, ok := downloadResourcePause(event, err); ok {
			return paused, nil
		}
		fallback, err = b.patchDownloadFallback(runCtx, p, e, report, err)
		if err != nil {
			if paused, ok := downloadResourcePause(event, err); ok {
				return paused, nil
			}
			return event, err
		}
	}
	if p.kind != state.DownloadPreload && !p.networkLimited && !fallback && networkSample.NetworkDuration >= 5*time.Second {
		if networkSample.NetworkBytes > 0 {
			_ = b.recordDownloadPerf(runCtx, p.root, networkSample)
		}
		if len(b.roots) == 0 {
			recordMirrors(runCtx, b.StateRoot, p.alternateFirst, timings, networkSample, time.Now())
		}
	}
	if p.supersedes != "" {
		if err = e.Retire(runCtx, p.supersedes); err != nil && !errors.Is(err, os.ErrNotExist) {
			return event, err
		}
	}
	if p.kind == state.DownloadPreload {
		// 开服补丁在网络退出后处理失败链，此时原预下载输入可能已损坏。
		// 先取得完整回退产物，再让暂存记录转移引用。
		if p.supplemental && len(p.failedRoutes) > 0 {
			if err = b.guard(runCtx, true); err != nil {
				return event, err
			}
			if _, err = b.applyDownloadPatches(runCtx, p, e, report); err != nil {
				if paused, ok := downloadResourcePause(event, err); ok {
					return paused, nil
				}
				return event, err
			}
		}
		if err = b.preloadStaged(runCtx, p, e); err != nil {
			return event, err
		}
		b.forgetPlan(p.root, p)
		event.Kind = state.PreloadStaged
		return event, nil
	}
	if p.hasPatch() {
		if err = b.guard(runCtx, true); err != nil {
			return event, err
		}
		report(state.Event{Kind: state.ApplyStarted, FilesTotal: uint16(len(task.Rebuilds))})
		appliedWithFallback, err := b.applyDownloadPatches(runCtx, p, e, report)
		if err != nil {
			if paused, ok := downloadResourcePause(event, err); ok {
				return paused, nil
			}
			return event, err
		}
		// Each patch target was verified by OpenBlob, Publish or the full
		// download fallback. Its next verification may reuse that result.
		p.verifiedPatchToken = req.Effect.Token
		event.Kind, event.Enabled, event.FilesDone = state.ApplyFinished, fallback || appliedWithFallback, uint16(len(task.Rebuilds))
		return event, nil
	}
	return b.verifyWithEngine(runCtx, p, e, false, event, report)
}

func (b *GameDownloadBackend) openPlanEngine(ctx context.Context, p *downloadPlan, lease *gamedl.Lease) (*gamedl.Engine, error) {
	if p.engineRoot() != downloadWork(p.root) {
		lease = nil
	}
	return b.newDownloadEngine(ctx, p, lease)
}

func downloadResourcePause(event state.Event, err error) (state.Event, bool) {
	reason := "disk-full"
	if errors.Is(err, errPatchMemory) {
		reason = "memory-low"
	} else if !patchDiskFull(err) {
		return event, false
	}
	// 仅从传输或私有重建已退出的调用点返回。正式提交使用独立事务恢复。
	event.Stage = state.StageApply
	event.Kind, event.Enabled, event.Body = state.DownloadPaused, true, reason
	return event, true
}

// SetGamePreloadPolicy 由启动器设置更新，运行中的任务在下一轮进程检查时应用。
func (b *GameDownloadBackend) SetGamePreloadPolicy(limitKiB int64, pause bool) {
	if limitKiB < 0 || limitKiB > 1048576 {
		limitKiB = 0
	}
	p := &b.preloadPolicy
	p.Lock()
	p.limit, p.pause = limitKiB, pause
	p.Unlock()
}

func (b *GameDownloadBackend) preloadGameRate(configured int64, game bool) (int64, bool) {
	if !game {
		return configured, false
	}
	p := &b.preloadPolicy
	p.RLock()
	limit, pause := p.limit, p.pause
	p.RUnlock()
	if limit == 0 {
		return configured, pause
	}
	if configured > 0 {
		limit = min(limit, configured)
	}
	return limit, pause
}

func (b *GameDownloadBackend) watchDownloadProcesses(ctx context.Context, stop context.CancelFunc, done chan<- struct{}, report func(state.Event), updateLimits func(bool) error) {
	defer close(done)
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			p, err := b.observe(ctx)
			if err != nil || p.official {
				if ctx.Err() == nil {
					report(state.Event{Kind: state.DownloadProcessesObserved, Enabled: true, Focused: p.game})
				}
				stop()
				return
			}
			if updateLimits != nil {
				if err := updateLimits(p.game); err != nil {
					stop()
					return
				}
			}
			report(state.Event{Kind: state.DownloadProcessesObserved, Focused: p.game})
		}
	}
}

func (b *GameDownloadBackend) checkPlanBase(ctx context.Context, p *downloadPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store, err := b.installStore()
	if err != nil {
		return err
	}
	// A cleanup made after planning must not be undone by a resumed job.
	if len(p.syncedTags) > 0 {
		policy := gameinstall.ResourcePolicy(p.root)
		for _, t := range p.plan.Targets {
			if t.Tag == "" {
				continue
			}
			rule, ok := policy.RuleFor(t.Tag)
			if !ok || rule.Excludes(t.Path) {
				return gameinstall.ErrStaleState
			}
		}
	}
	status, err := store.TransactionStatus(ctx, p.root, downloadWork(p.root))
	if err != nil {
		return err
	}
	if status.LaunchBlocked {
		return gameinstall.ErrRecoveryRequired
	}
	r, err := store.ReadInstall(p.root)
	if p.base.Root == "" && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if r.Branch != p.base.Branch || !maps.Equal(r.TagVersions, p.base.TagVersions) || !maps.Equal(r.TargetTags, p.base.TargetTags) || !slices.Equal(r.Targets, p.base.Targets) || r.Version != p.base.Version || r.ListHash != p.base.ListHash || r.ManifestDigest != p.base.ManifestDigest || r.TxnID != p.base.TxnID || r.RootFileID != p.base.RootFileID {
		return gameinstall.ErrStaleState
	}
	return nil
}

func (b *GameDownloadBackend) checkDownloadSpace(p *downloadPlan, want int64) error {
	if p.externalCache != "" {
		return b.checkExternalDownloadSpace(p, want)
	}
	free, err := b.space(p.root)
	if err != nil {
		return err
	}
	if free < want {
		return fmt.Errorf("%w: need %d bytes, have %d bytes", gameres.ErrInsufficientSpace, want, free)
	}
	return nil
}

func (p *downloadPlan) hasPatch() bool {
	return p.plan.PatchBytes > 0 || len(p.transferTask().Rebuilds) > 0
}

func (b *GameDownloadBackend) verifyPlan(ctx context.Context, req launcher.DownloadRequest, event state.Event, report func(state.Event)) (result state.Event, resultErr error) {
	event.Kind = state.DownloadFailed
	p := b.getPlan(req.Root)
	if p == nil {
		return event, errDownloadPlanMissing
	}
	// 暂停和取消会先中止在途工作，下一条控制指令仍要用此计划续传或退役任务。
	defer func() {
		if resultErr != nil && ctx.Err() == nil {
			b.forgetPlan(req.Root, p)
		}
	}()
	lease, err := acquireDownloadWork(p.root)
	if err != nil {
		return event, err
	}
	defer lease.Close()
	patchesVerified := req.Kind == p.kind && req.Effect.Token != 0 && p.verifiedPatchToken == req.Effect.Token
	p.verifiedPatchToken = 0
	engine, err := b.openPlanEngine(ctx, p, lease)
	if err != nil {
		return event, err
	}
	defer engine.Close()
	return b.verifyWithEngine(ctx, p, engine, patchesVerified, event, report)
}

func (b *GameDownloadBackend) verifyWithEngine(ctx context.Context, p *downloadPlan, e *gamedl.Engine, patchesVerified bool, event state.Event, report func(state.Event)) (state.Event, error) {
	kind := state.DownloadProgress
	if p.kind == state.DownloadPreload {
		kind = state.PreloadProgress
	}
	var total, checked, hashed int64
	needsHash := func(t gameres.Target) bool {
		return t.Action != gameres.ActionReuseInstalled && !(patchesVerified && t.Action == gameres.ActionPatch)
	}
	var toVerify []gameres.Object
	var filesDone uint16
	for _, t := range p.plan.Targets {
		if needsHash(t) {
			total += t.Size
			toVerify = append(toVerify, gameres.Object{MD5: t.MD5, Size: t.Size})
		} else {
			filesDone++
		}
	}
	meter := newThroughputMeter()
	var progMu sync.Mutex
	lastReport := time.Now()
	progressLocked := func() {
		rate, eta := meter.Snapshot(checked, total)
		report(state.Event{Kind: kind, Stage: state.StageVerify, Downloaded: checked, Total: total, Rate: rate, ETASecs: eta, FilesDone: filesDone, FilesTotal: uint16(len(p.plan.Targets)), Reused: p.plan.ReusedBytes})
	}
	progressLocked()
	var hashDuration time.Duration
	if len(toVerify) > 0 {
		meter.Start()
		key := verifyHistoryKey(p)
		var history patchHistory
		if b.StateRoot != "" && key != "" {
			history = readPatchHistory(b.StateRoot, key)
		}
		pressure := samplePatchPressure()
		cpus := runtime.GOMAXPROCS(0)
		workers := verifyBlobWorkers(len(toVerify), cpus, pressure, history, time.Now())
		var hashWork activeWork
		var learning patchControl
		var active, next int
		lastSample := time.Now()
		measure := func(now time.Time) {
			if now.Sub(lastSample) >= time.Second {
				pressure, lastSample = samplePatchPressure(), now
				workers = min(workers, verifyBlobWorkers(len(toVerify), cpus, pressure, history, now))
			}
			learning.measure(now, hashed, pressure, active, patchMemoryBudget(pressure) >= 64<<20)
		}
		wctx, cancel := context.WithCancel(ctx)
		defer cancel()
		errs := make([]error, len(toVerify))
		var wg sync.WaitGroup
		for slot := range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					progMu.Lock()
					if wctx.Err() != nil || slot >= workers || next == len(toVerify) {
						progMu.Unlock()
						return
					}
					idx := next
					next++
					progMu.Unlock()
					obj := toVerify[idx]
					start := time.Now()
					started := false
					_, hit, err := e.VerifyBlobFast(wctx, obj, func(n int64) {
						progMu.Lock()
						if !started {
							started = true
							hashWork.start(start)
							measure(time.Now())
							active++
						}
						checked += n
						hashed += n
						meter.Record(n)
						now := time.Now()
						if now.Sub(lastSample) >= time.Second {
							measure(now)
						}
						if now.Sub(lastReport) >= 125*time.Millisecond {
							lastReport = now
							progressLocked()
						}
						progMu.Unlock()
					})
					if err != nil {
						errs[idx] = err
						cancel()
						return
					}
					progMu.Lock()
					if started {
						hashWork.finish(time.Now(), obj.Size)
						measure(time.Now())
						active--
					}
					if hit {
						checked += obj.Size
					}
					filesDone++
					lastReport = time.Now()
					progressLocked()
					progMu.Unlock()
				}
			}()
		}
		wg.Wait()
		hashDuration = hashWork.duration
		for _, err := range errs {
			if err != nil {
				return event, err
			}
		}
		if err := ctx.Err(); err != nil {
			return event, err
		}
		if b.StateRoot != "" && key != "" {
			learning.checkpoint(ctx, b.StateRoot, key)
		}
	}
	if hashDuration >= 2*time.Second {
		_ = b.recordDownloadPerf(ctx, p.root, PerfSample{HashReadBytes: hashed, HashDuration: hashDuration})
	}
	if p.kind == state.DownloadInstall {
		if err := b.stageRuntimeComponents(ctx, p.root, report); err != nil {
			return event, err
		}
	}
	event.Kind = state.DownloadVerified
	return event, nil
}

func (b *GameDownloadBackend) cancelPlan(ctx context.Context, root string) error {
	p := b.getPlan(root)
	if p == nil {
		return nil
	}
	if _, err := os.Lstat(downloadWork(root)); errors.Is(err, os.ErrNotExist) {
		b.forgetPlan(root, p)
		return nil
	}
	lease, err := gamedl.Acquire(downloadWork(root))
	if err != nil {
		return err
	}
	defer lease.Close()
	engine, err := b.openPlanEngine(ctx, p, lease)
	if err != nil {
		return err
	}
	defer engine.Close()
	if err = retirePatchDownloads(ctx, p, engine); err != nil {
		return err
	}
	if err = engine.Retire(ctx, p.id); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_ = engine.Close()
	b.forgetPlan(root, p)
	b.collectDownloadCache(ctx, p, lease)
	return nil
}

// 首次校验从两个槽位开始。只有同卷历史表明并发读写能稳定获益时才扩大。
func verifyBlobWorkers(n, cpus int, s patchPressure, history patchHistory, now time.Time) int {
	budget := patchMemoryBudget(s)
	if n <= 1 || cpus < 2 || s.battery || s.total == 0 || !history.permits(2, false, now, budget, cpus) || history.avoid(1, 2, false, now) {
		return 1
	}
	workers := 2
	for workers < min(4, n, cpus/2) {
		if !history.permits(workers+1, false, now, budget, cpus) {
			break
		}
		base, next := history.estimate(workers, false, now), history.estimate(workers+1, false, now)
		if base <= 0 {
			break
		}
		if next == 0 {
			// 高档探测需要更多独立样本，避免刚学习到第三档就连续扩容。
			if workers == 2 || len(history) >= 12 {
				return workers + 1
			}
			break
		}
		if next*100 < base*112 {
			break
		}
		workers++
	}
	return workers
}
