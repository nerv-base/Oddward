// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nerv-base/Oddward/internal/gamedl"
	"github.com/nerv-base/Oddward/internal/gameres"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type prebuildState struct {
	sync.Mutex
	enabled, launching bool
	cancels            [2]context.CancelFunc
	done               chan struct{}
}

func (s *prebuildState) cancelLocked() {
	for _, stop := range s.cancels {
		if stop != nil {
			stop()
		}
	}
}

// SetPrebuild 仅控制用户发起的预下载，不创建常驻工作线程。
func (b *GameDownloadBackend) SetPrebuild(enabled bool) {
	s := &b.prebuild
	s.Lock()
	defer s.Unlock()
	s.enabled = enabled
	if !enabled {
		s.cancelLocked()
	}
}

// 启动期间关闭准入，已有解码退出并释放源文件后再启动。
func (b *GameDownloadBackend) suspendPrebuild(ctx context.Context) (func(), error) {
	s := &b.prebuild
	s.Lock()
	if s.launching {
		s.Unlock()
		return nil, errDownloadGame
	}
	s.launching = true
	done := s.done
	s.cancelLocked()
	s.Unlock()
	resume := func() { s.Lock(); s.launching = false; s.Unlock() }
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			resume()
			return nil, ctx.Err()
		}
	}
	return resume, nil
}

func (b *GameDownloadBackend) beginPrebuild(ctx context.Context) (context.Context, func()) {
	s := &b.prebuild
	s.Lock()
	defer s.Unlock()
	if !s.enabled || s.launching {
		return nil, nil
	}
	for i, stop := range s.cancels {
		if stop != nil {
			continue
		}
		ctx, s.cancels[i] = context.WithCancel(ctx)
		if s.done == nil {
			s.done = make(chan struct{})
		}
		return ctx, func() {
			s.Lock()
			defer s.Unlock()
			s.cancels[i]()
			s.cancels[i] = nil
			if s.cancels[0] == nil && s.cancels[1] == nil {
				close(s.done)
				s.done = nil
			}
		}
	}
	return nil, nil
}

type rebuildJob struct {
	target   gameres.Target
	id       gameres.Object
	missing  int
	work     int64
	archive  bool
	extra    int64
	finished bool
	written  atomic.Int64
	err      error
}

// 差分产物与安装位于同卷，协调器独占尚未落盘的留存量。首装另由双卷检查负责。
type patchReservation struct {
	retained  int64
	byExtra   []*rebuildJob
	remaining *atomic.Int64
}

func (r *patchReservation) complete(j *rebuildJob) {
	if r == nil {
		return
	}
	j.finished = true
	r.retained -= j.id.Size
	for len(r.byExtra) > 0 && r.byExtra[0].finished {
		r.byExtra = r.byExtra[1:]
	}
}

func (r *patchReservation) required(margin int64, active []*rebuildJob, next *rebuildJob) (int64, error) {
	// 未启动的任务至少要有一条串行可行路径，已启动的链必须能同时完成。
	retained, extra := r.retained, next.extra
	for _, j := range active {
		extra += j.extra
		if len(j.target.Route.Steps) == 1 {
			retained -= min(j.id.Size, j.written.Load())
		}
	}
	if len(r.byExtra) > 0 {
		extra = max(extra, r.byExtra[0].extra)
	}
	return patchAddBytes(margin, r.remaining.Load(), retained, extra)
}

// 运行前快照只包含任务声明的唯一依赖。相同产物只占一个槽位，
// 与下载同名的产物交给下载端，避免两个发布者争用同一文件。
func patchJobs(p *downloadPlan, task gamedl.Task, background bool) (map[gameres.Object][]*rebuildJob, []*rebuildJob) {
	transfers := make(map[gameres.Object]bool, len(task.Transfers))
	for _, tr := range task.Transfers {
		transfers[tr.Object] = true
	}
	waiting := map[gameres.Object][]*rebuildJob{}
	var jobs []*rebuildJob
	for _, t := range p.plan.Targets {
		if t.Action != gameres.ActionPatch || t.Route == nil {
			continue
		}
		if background && !t.CanPrebuild() {
			continue
		}
		id := gameres.Object{MD5: t.MD5, Size: t.Size}
		if transfers[id] {
			continue
		}
		transfers[id] = true
		job := &rebuildJob{target: t, id: id}
		if background {
			ext := strings.ToLower(filepath.Ext(t.Path))
			job.archive = ext == ".pak" || ext == ".ucas"
		}
		seen := map[gameres.Object]bool{}
		for _, step := range t.Route.Steps {
			job.work += step.New.Size
			if !seen[step.Blob] {
				seen[step.Blob] = true
				waiting[step.Blob] = append(waiting[step.Blob], job)
				job.missing++
			}
		}
		jobs = append(jobs, job)
	}
	return waiting, jobs
}

func (b *GameDownloadBackend) transferWithPatches(ctx context.Context, p *downloadPlan, e *gamedl.Engine, task gamedl.Task, remaining int64, report func(state.Event), progress func(gamedl.Progress)) error {
	if len(task.Rebuilds) == 0 || p.kind == state.DownloadInstall {
		return e.Run(ctx, task, progress)
	}
	background := p.kind == state.DownloadPreload && !p.supplemental
	if background {
		b.prebuild.Lock()
		enabled := b.prebuild.enabled
		b.prebuild.Unlock()
		if !enabled {
			return e.Run(ctx, task, progress)
		}
	}
	waiting, jobs := patchJobs(p, task, background)
	if len(jobs) == 0 {
		return e.Run(ctx, task, progress)
	}

	// 差分工作目录与安装同卷，由安装租约独占。先为整轮预留最坏的并行峰值，
	// 降到一槽仍不够才交回原有按清单顺序重建的路线。
	limits, retained := p.plan.PipelineWorking()
	slots := min(len(limits), len(jobs))
	if background {
		slots = min(slots, 2)
	}
	for ; slots > 0; slots-- {
		need, err := patchAddBytes(p.margin, remaining, limits[slots-1])
		if err != nil {
			return err
		}
		err = b.checkDownloadSpace(p, need)
		if err == nil {
			break
		}
		if !errors.Is(err, gameres.ErrInsufficientSpace) {
			return err
		}
	}
	rolling := slots == 0 && background && p.preload != nil
	if rolling {
		slots = 1
	}
	if slots == 0 {
		if !background {
			working, err := patchFutureWorking(ctx, p, e, nil)
			if err != nil {
				return err
			}
			need, err := patchAddBytes(p.margin, remaining, working)
			if err != nil {
				return err
			}
			if err = b.checkDownloadSpace(p, need); err != nil {
				return err
			}
		}
		return e.Run(ctx, task, progress)
	}
	p.failedRoutes = map[gameres.Object]error{}
	var network, outstanding atomic.Int64
	outstanding.Store(remaining)
	var writes atomic.Int64
	var failures atomic.Uint64
	pressure := b.patchSample
	if pressure == nil {
		pressure = samplePatchPressure
	}
	sample := func() patchPressure {
		s := pressure()
		s.networkBytes = network.Load()
		s.remaining = outstanding.Load()
		s.writeP95 = time.Duration(writes.Load())
		w := &p.rebuildSample
		w.mu.Lock()
		if time.Since(w.lastWrite) < 2*time.Second {
			s.writeP95 = max(s.writeP95, w.lastDelay)
		}
		w.mu.Unlock()
		s.failures = failures.Load()
		return s
	}
	observe := func(pr gamedl.Progress) {
		network.Store(pr.NetworkBytes)
		outstanding.Store(max(0, pr.Total-pr.Downloaded))
		writes.Store(int64(pr.Timings.WriteP95))
		failures.Store(pr.Timings.Failures)
		if progress != nil {
			progress(pr)
		}
	}
	var control patchControl
	control.init(background)
	control.cores = runtime.GOMAXPROCS(0)
	control.ceiling = min(control.ceiling, slots, max(1, control.cores/2))
	control.limited = p.networkLimited
	if !rolling {
		for _, j := range jobs {
			working, err := patchChainWorking(j.target.Route)
			if err != nil {
				return err
			}
			j.extra = working - j.id.Size
		}
		order := slices.Clone(jobs)
		slices.SortFunc(order, func(a, b *rebuildJob) int { return cmp.Compare(b.extra, a.extra) })
		control.space = &patchReservation{retained: retained, remaining: &outstanding, byExtra: order}
	}
	start := e.RunWithReady
	var full []gamedl.Transfer
	if rolling {
		control.rolling = true
		start = e.RunPatchesFirst
		for _, tr := range task.Transfers {
			if tr.Source.Kind != gameres.SourcePatchBlob {
				full = append(full, tr)
			}
		}
		control.deferredFull = len(full) > 0
	}
	return start(ctx, task, observe, func(run context.Context, cache *gamedl.RunCache, events <-chan gamedl.Ready) error {
		err := b.rebuildReady(run, p, e, cache, events, waiting, jobs, background, control, sample, report)
		if err != nil || !rolling {
			return err
		}
		// 回收可能被其他任务、游戏启动或文件占用打断，只认此刻的实际余量。
		remaining, err := e.Remaining(run, full)
		if err != nil {
			return err
		}
		need, err := patchAddBytes(p.margin, remaining)
		if err != nil {
			return err
		}
		return b.checkDownloadSpace(p, need)
	})
}

func (b *GameDownloadBackend) rebuildReady(ctx context.Context, p *downloadPlan, e *gamedl.Engine, cache *gamedl.RunCache, events <-chan gamedl.Ready, waiting map[gameres.Object][]*rebuildJob, jobs []*rebuildJob, background bool, control patchControl, sample func() patchPressure, report func(state.Event)) (result error) {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	completed := make(chan *rebuildJob, 4)
	var queue, active []*rebuildJob
	var total, written int64
	var done uint16
	for _, job := range jobs {
		total += job.work
	}
	meter := newThroughputMeter()
	var previous int64
	emit := func() {
		current := written
		for _, j := range active {
			current += j.written.Load()
		}
		meter.Record(max(0, current-previous))
		previous = current
		rate, eta := meter.Snapshot(current, total)
		patchReport(report, state.Event{Kind: state.ApplyProgress, Stage: state.StageApply, Downloaded: current, Total: total, FilesDone: done, FilesTotal: uint16(len(jobs)), Rate: rate, ETASecs: eta})
	}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var key string
	if sample != nil && b.StateRoot != "" {
		key = patchHistoryKey(p)
	}
	if key != "" {
		control.history = readPatchHistory(b.StateRoot, key)
		defer func() {
			if result == nil && ctx.Err() == nil && len(p.failedRoutes) == 0 {
				control.checkpoint(ctx, b.StateRoot, key)
			}
		}()
	}
	if sample != nil && control.ceiling > 1 {
		control.workLeft = total
		control.slots = control.startSlots(time.Now(), sample(), runtime.GOMAXPROCS(0), patchStorageClass(p.engineRoot()))
	}
	files, connections := e.ConcurrencyLimits()
	defer e.SetConcurrencyLimits(files, connections)
	// 在并发变化边界截断统计，不把排队、空闲和缓存命中计入重建吞吐。
	transition := func(valid bool) patchPressure {
		if sample == nil {
			return patchPressure{}
		}
		now, s := time.Now(), sample()
		current := written
		for _, j := range active {
			current += j.written.Load()
		}
		control.measure(now, current, s, len(active), valid && patchMemoryBudget(s) >= 64<<20 && s.writeP95 <= 5*time.Millisecond)
		if len(active) == 0 {
			control.last, control.bytes, control.prior = now, current, s
			control.continuous = 0
			control.rate = 0
		}
		return s
	}
	var retryAt, sampledAt time.Time
	for events != nil || len(queue) > 0 || len(active) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if events == nil && !retryAt.IsZero() && len(active) == 0 {
			// 游戏仍在运行时只暂存已验输入，不让预下载等待游戏退出。
			return nil
		}
		for (!control.rolling || events == nil) && retryAt.IsZero() && len(queue) > 0 && len(active) < control.slots {
			job := queue[0]
			queue = queue[1:]
			hit, err := cache.RestoreVerified(ctx, job.id)
			if err != nil {
				return err
			}
			if hit {
				control.space.complete(job)
				if background && p.preload != nil {
					if err := b.checkpointPrepared(ctx, p, cache, job.id); err != nil {
						return err
					}
				}
				total -= job.work
				done++
				emit()
				continue
			}
			if control.space != nil {
				need, err := control.space.required(p.margin, active, job)
				if err != nil {
					return err
				}
				if err = b.checkDownloadSpace(p, need); err != nil {
					if len(active) > 0 && errors.Is(err, gameres.ErrInsufficientSpace) {
						queue = append(queue, job)
						break
					}
					return err
				}
			}
			jobCtx := ctx
			var finish func()
			if background {
				jobCtx, finish = b.beginPrebuild(ctx)
				if jobCtx == nil {
					return nil
				}
			}
			if err := b.guard(jobCtx, true); err != nil || jobCtx.Err() != nil {
				interrupted := jobCtx.Err() != nil && ctx.Err() == nil
				if finish != nil {
					finish()
				}
				if background && (errors.Is(err, errDownloadGame) || interrupted) {
					queue = append(queue, job)
					retryAt = time.Now().Add(time.Second)
					emit()
					break
				}
				if err != nil {
					return err
				}
				return jobCtx.Err()
			}
			if transition(true).criticalMemory() {
				if finish != nil {
					finish()
				}
				return errPatchMemory
			}
			active = append(active, job)
			meter.Start()
			if len(active) > 1 {
				control.changed = true
			}
			if len(active) == 1 {
				emit()
				if sample == nil {
					control.last = time.Now()
				}
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				lastStep, last := -1, int64(0)
				job.err = b.rebuildTarget(jobCtx, p, e, job.target, func(step int, n, _ int64) {
					if step != lastStep {
						lastStep, last = step, 0
					}
					if n > last {
						job.written.Add(n - last)
						last = n
					}
				}, cache.PublishVerified)
				if finish != nil {
					if jobCtx.Err() != nil && job.err != nil && ctx.Err() == nil && errors.Is(job.err, context.Canceled) {
						job.err = errDownloadGame
					}
					finish()
				}
				completed <- job
			}()
		}
		if events == nil && len(active) == 0 && len(queue) == 0 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-events:
			if !ok {
				events = nil
				if control.rolling {
					slices.SortStableFunc(queue, func(a, b *rebuildJob) int {
						return cmp.Compare(b.target.Route.PatchBytes, a.target.Route.PatchBytes)
					})
				}
				// 滚动回收可能只结束了补丁批次，后续全量仍需显示网络进度。
				if !control.deferredFull && ctx.Err() == nil && (len(queue) > 0 || len(active) > 0) {
					patchReport(report, state.Event{Kind: state.ApplyStarted, FilesTotal: uint16(len(jobs))})
					emit()
				}
				continue
			}
			// 单消费者只合并此刻已缓冲的通知，不等待后续网络对象。
			pending := len(queue)
			for n := len(events); ; n-- {
				if ev.TaskID == p.id && ev.ListHash == p.delivery.Config.ListHash {
					for _, job := range waiting[ev.Object] {
						job.missing--
						if job.missing == 0 {
							queue = append(queue, job)
						}
					}
					delete(waiting, ev.Object)
				}
				if n == 0 {
					break
				}
				ev = <-events
			}
			if !control.rolling && len(queue) > pending {
				slices.SortStableFunc(queue, func(a, b *rebuildJob) int {
					if a.archive != b.archive {
						if a.archive {
							return -1
						}
						return 1
					}
					return cmp.Compare(b.work, a.work)
				})
			}
		case job := <-completed:
			transition(job.err == nil)
			idx := slices.Index(active, job)
			active = slices.Delete(active, idx, idx+1)
			control.changed = len(active) > 0
			if background && errors.Is(job.err, errDownloadGame) {
				job.written.Store(0)
				queue = append(queue, job)
				retryAt = time.Now().Add(time.Second)
				continue
			}
			written += job.written.Load()
			if job.err == nil {
				control.space.complete(job)
				if background && p.preload != nil {
					if err := b.checkpointPrepared(ctx, p, cache, job.id); err != nil {
						return err
					}
				}
				done++
			} else if patchFailureFatal(job.err) {
				return job.err
			} else {
				p.failedRoutes[job.id] = job.err
			}
			emit()
		case now := <-tick.C:
			if !retryAt.IsZero() && !now.Before(retryAt) {
				retryAt = time.Time{}
			}
			if len(active) > 0 {
				emit()
				if control.due(now) {
					if err := b.guard(ctx, true); err != nil {
						if background && errors.Is(err, errDownloadGame) {
							b.prebuild.Lock()
							b.prebuild.cancelLocked()
							b.prebuild.Unlock()
							continue
						}
						return err
					}
					if sample == nil {
						control.last = now
						continue
					}
					control.active = len(active)
					control.workLeft = total - previous
					sampledAt = now
					s := sample()
					if s.criticalMemory() {
						return errPatchMemory
					}
					control.update(now, previous, len(queue), s)
					if err := e.SetConcurrencyLimits(min(files, control.network), min(connections, control.network)); err != nil {
						return err
					}
				} else if sample != nil && now.Sub(sampledAt) >= time.Second && now.Sub(control.last) >= time.Second {
					// 决策间隔内只收紧准入。下一次完整窗口再评估是否恢复。
					sampledAt = now
					s := sample()
					if s.criticalMemory() {
						return errPatchMemory
					}
					if patchMemoryBudget(s) < 64<<20 {
						control.slots, control.network, control.cooldown = 1, 1, 2
						if err := e.SetConcurrencyLimits(1, 1); err != nil {
							return err
						}
					} else if s.battery || s.total == 0 {
						control.slots = 1
					}
				}
			}
		}
	}
	return nil
}
