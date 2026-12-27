// SPDX-License-Identifier: GPL-3.0-or-later
package gamedl

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/nerv-base/Oddward/internal/gameres"
)

const ioBufferSize = 1 << 20

var buffers = sync.Pool{New: func() any { b := make([]byte, ioBufferSize); return &b }}

type Engine struct {
	options      Options
	root         *os.Root
	store        *Store
	lease        *Lease
	ownsLease    bool
	mu           sync.RWMutex
	closed       bool
	closing      bool
	active       *RunCache
	stop         context.CancelFunc
	drained      chan struct{}
	connections  chan struct{}
	limiter      rateLimiter
	admission    concurrencyLimits
	hostMu       sync.Mutex
	degraded     map[string]time.Time
	hostFailures map[string]int
	stampMu      sync.Mutex
	stamps       map[string]BlobStamp
	stampsDirty  bool
}

func New(o Options) (*Engine, error) {
	if o.Client == nil || o.Resolve == nil {
		return nil, failure(ErrPathUnsafe, "client and trusted resolver required", "", nil)
	}
	if o.DB == nil {
		return nil, failure(ErrPathUnsafe, "database required", "", nil)
	}
	p := &o.Parameters
	if p.ChunkSize == 0 {
		p.ChunkSize = 8 << 20
	}
	if p.ConnectionsPerFile == 0 {
		p.ConnectionsPerFile = 4
	}
	if p.FilesInFlight == 0 {
		p.FilesInFlight = 4
	}
	if p.ChunkSize < 1<<20 || p.ChunkSize > 64<<20 || p.ConnectionsPerFile < 1 || p.ConnectionsPerFile > 16 || p.FilesInFlight < 1 || p.FilesInFlight > 8 || p.RateLimitKiB < 0 || p.RateLimitKiB > 1048576 {
		return nil, failure(ErrPathUnsafe, "download parameters", "", nil)
	}
	if o.UserAgent == "" {
		o.UserAgent = "Oddward/dev"
	}
	lease := o.Lease
	owned := lease == nil
	var err error
	if owned {
		lease, err = Acquire(o.WorkRoot)
		if err != nil {
			return nil, err
		}
	}
	root, err := lease.borrow(o.WorkRoot)
	if err != nil {
		if owned {
			lease.Close()
		}
		return nil, err
	}
	cleanup := func() {
		root.Close()
		lease.release()
		if owned {
			lease.Close()
		}
	}
	for _, dir := range []string{"cache/blobs", "cache/tmp"} {
		if err = mkdirSafe(root, dir); err != nil {
			cleanup()
			return nil, err
		}
	}
	store, err := NewStore(o.DB, o.StateRoot)
	if err != nil {
		cleanup()
		return nil, err
	}
	client := *o.Client
	o.Client = &client
	// 复用全局连接池约束借用上限。临时降低文件准入时，已准入文件仍可完成传输。
	capacity := min(32, p.FilesInFlight*p.ConnectionsPerFile)
	eng := &Engine{options: o, root: root, store: store, lease: lease, ownsLease: owned, connections: make(chan struct{}, capacity), admission: concurrencyLimits{files: p.FilesInFlight, connections: p.ConnectionsPerFile}, degraded: map[string]time.Time{}, hostFailures: map[string]int{}, stamps: map[string]BlobStamp{}}
	eng.limiter.init(p.RateLimitKiB * 1024)
	eng.loadStamps()
	return eng, nil
}
func (e *Engine) Retire(ctx context.Context, id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.lease.writer.TryLock() {
		return failure(ErrLocked, "active writer", "lock", nil)
	}
	defer e.lease.writer.Unlock()
	if e.closed {
		return failure(ErrLocked, "closed engine", "", nil)
	}
	if !validID(id) {
		return failure(ErrPathUnsafe, "retire task", id, nil)
	}
	if err := ctx.Err(); err != nil {
		return classify("retire task", id, err)
	}
	return e.store.delete(ctx, id)
}

func (e *Engine) Store() *Store { return e.store }
func (e *Engine) Close() error {
	e.mu.Lock()
	e.closing = true
	if e.active != nil {
		e.stop()
		done := e.drained
		e.mu.Unlock()
		<-done
		e.mu.Lock()
	}
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.flushStampsBestEffort()
	e.closed = true
	err := errors.Join(e.store.Close(), e.root.Close())
	e.lease.release()
	if e.ownsLease {
		err = errors.Join(err, e.lease.Close())
	}
	return err
}
func sameTask(a, b Task) bool {
	if a.ListHash != b.ListHash || a.Kind != b.Kind || a.InstallKey != b.InstallKey || a.CacheRoot != b.CacheRoot || a.Branch != b.Branch || a.TargetVersion != b.TargetVersion || len(a.Transfers) != len(b.Transfers) {
		return false
	}
	if len(a.Targets) != len(b.Targets) || len(a.Rebuilds) != len(b.Rebuilds) {
		return false
	}
	for i, t := range a.Targets {
		other := b.Targets[i]
		if t.Object != other.Object || t.Path != other.Path || t.Action != other.Action {
			return false
		}
	}
	for i, r := range a.Rebuilds {
		if r.Target != b.Rebuilds[i].Target || !slices.Equal(r.Steps, b.Rebuilds[i].Steps) {
			return false
		}
	}
	for i, tr := range a.Transfers {
		other := b.Transfers[i]
		if tr.Object != other.Object || tr.Source != other.Source || tr.PatchBlocksTrusted != other.PatchBlocksTrusted || !slices.Equal(tr.Blocks, other.Blocks) || (tr.ChunkSize != 0 && other.ChunkSize != 0 && tr.ChunkSize != other.ChunkSize) {
			return false
		}
	}
	return true
}

// Run downloads only cache blobs. A successful write task becomes Staged;
// installing or applying those blobs belongs to the caller. Cancellation is a
// durable pause, and reports contain only persisted chunk bytes.
func (e *Engine) Run(ctx context.Context, task Task, report func(Progress)) error {
	return e.RunWithReady(ctx, task, report, nil)
}

// RunWithReady 保持安装租约直到下载和消费者全部退出。引擎锁只负责准入和关闭，
// 避免网络等待、进度回调和重建发布互相阻塞。
func (e *Engine) RunWithReady(ctx context.Context, task Task, report func(Progress), consume func(context.Context, *RunCache, <-chan Ready) error) error {
	return e.runWithReady(ctx, task, report, consume, false)
}

// RunPatchesFirst 在同一任务与写租约内延后全量传输。补丁全部就绪后关闭通道，
// 等待消费者完成重建、回收和实际空间检查，再放行全量传输。
func (e *Engine) RunPatchesFirst(ctx context.Context, task Task, report func(Progress), consume func(context.Context, *RunCache, <-chan Ready) error) error {
	return e.runWithReady(ctx, task, report, consume, true)
}

func (e *Engine) runWithReady(ctx context.Context, task Task, report func(Progress), consume func(context.Context, *RunCache, <-chan Ready) error, patchesFirst bool) error {
	e.mu.Lock()
	if e.closing || e.closed || !e.lease.writer.TryLock() {
		e.mu.Unlock()
		return failure(ErrLocked, "active writer or closed engine", "lock", nil)
	}
	ctx, cancel := context.WithCancel(ctx)
	scope := &RunCache{engine: e, id: task.ID, published: make(map[gameres.Object]bool)}
	e.active, e.stop, e.drained = scope, cancel, make(chan struct{})
	e.mu.Unlock()
	defer func() {
		cancel()
		e.mu.Lock()
		defer e.mu.Unlock()
		e.flushStampsLocked()
		e.lease.writer.Unlock()
		e.active, e.stop = nil, nil
		close(e.drained)
	}()
	if err := validateTask(task); err != nil {
		return err
	}
	if len(task.Rebuilds) > 0 {
		if err := e.discardInterruptedChains(ctx); err != nil {
			return err
		}
	}
	if consume == nil {
		return e.run(ctx, task, report, nil, nil)
	}
	scope.outputs = make(map[gameres.Object]bool, len(task.Rebuilds))
	for _, r := range task.Rebuilds {
		scope.outputs[r.Target] = true
	}
	for _, tr := range task.Transfers {
		delete(scope.outputs, tr.Object)
	}
	ready := make(chan Ready, 32)
	finished := make(chan error, 1)
	go func() {
		err := consume(ctx, scope, ready)
		if err != nil {
			cancel()
		}
		// 消费者可因游戏启动提前结束，排空后续通知，网络仍按原策略运行。
		for range ready {
		}
		finished <- err
	}()
	drain := sync.OnceValue(func() error {
		close(ready)
		return <-finished
	})
	var afterPatches func() error
	if patchesFirst {
		afterPatches = drain
	}
	err := e.run(ctx, task, report, ready, afterPatches)
	if err != nil {
		cancel()
	}
	consumerErr := drain()
	// 网络先完成时，重建可能晚于最后一次整任务保存，再同步一次兼容镜像。
	if err == nil && len(scope.published) > 0 {
		snapshot, loadErr := e.store.Load(context.Background(), task.ID)
		if loadErr != nil {
			return loadErr
		}
		if saveErr := e.saveRun(snapshot); saveErr != nil {
			return saveErr
		}
	}
	if consumerErr != nil && !errors.Is(consumerErr, context.Canceled) {
		return consumerErr
	}
	if err != nil {
		return err
	}
	return consumerErr
}

func (e *Engine) run(ctx context.Context, task Task, report func(Progress), ready chan<- Ready, afterPatches func() error) error {
	notify := func(ctx context.Context, tr Transfer) error {
		if ready == nil {
			return nil
		}
		select {
		case ready <- Ready{TaskID: task.ID, ListHash: task.ListHash, Object: tr.Object}:
			return nil
		case <-ctx.Done():
			return classify("ready", task.ID, ctx.Err())
		}
	}
	existing, err := e.store.Load(ctx, task.ID)
	switch {
	case err == nil:
		if !sameTask(task, existing) {
			return failure(ErrStaleTask, "task identity", task.ID, nil)
		}
		if existing.State == StateStale {
			return failure(ErrStaleTask, "stale task", task.ID, nil)
		}
		task = existing
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	if task.CreatedAt.IsZero() {
		task.CreatedAt = time.Now().UTC()
	}
	task.State = StateRunning
	task.Err = ""
	for i := range task.Transfers {
		tr := &task.Transfers[i]
		if tr.ChunkSize == 0 {
			tr.ChunkSize = min(e.options.Parameters.ChunkSize, tr.Object.Size)
			if tr.Object.Size == 0 {
				tr.ChunkSize = e.options.Parameters.ChunkSize
			}
		}
		if tr.State == 0 {
			tr.State = TransferPending
		}
	}
	if err = e.store.Save(ctx, task); err != nil {
		return err
	}
	progress := newProgress(task.ID, report)
	var stateMu sync.Mutex
	saveTransfer := func(i int, tr Transfer) error {
		stateMu.Lock()
		defer stateMu.Unlock()
		task.Transfers[i] = tr
		return e.store.UpdateTransfer(context.Background(), task.ID, i, tr.BytesDone, tr.State)
	}
	pending := make([]int, 0, len(task.Transfers))
	// Fast-path: check NTFS handle + sample stamps first, then verify any
	// unstamped blobs on disk in parallel (largest-first) before downloading.
	type transferCheck struct {
		err  error
		done bool
	}
	checks := make([]transferCheck, len(task.Transfers))
	var toHash []int
	for i, tr := range task.Transfers {
		if err := ctx.Err(); err != nil {
			return e.finishTask(&task, classify("check cache", tr.Object.String(), err))
		}
		f, openErr := openSafe(e.root, blobPath(tr.Object), os.O_RDONLY)
		if openErr != nil {
			if !errors.Is(openErr, os.ErrNotExist) {
				var te *TaskError
				if !errors.As(openErr, &te) || te.Kind != ErrChecksum {
					return e.finishTask(&task, openErr)
				}
			}
			checks[i].err = openErr
			continue
		}
		live, serr := computeBlobStamp(f, tr.Object)
		_ = f.Close()
		if serr != nil {
			var te *TaskError
			if !errors.As(serr, &te) || te.Kind != ErrChecksum {
				return e.finishTask(&task, serr)
			}
			checks[i].err = serr
			continue
		}
		if recorded, ok := e.lookupStamp(tr.Object); ok && recorded == live {
			checks[i].done = true
			continue
		}
		toHash = append(toHash, i)
	}
	if len(toHash) > 0 {
		if len(toHash) > 2 {
			slices.SortStableFunc(toHash, func(a, b int) int {
				return cmp.Compare(task.Transfers[b].Object.Size, task.Transfers[a].Object.Size)
			})
		}
		workers := blobVerifyWorkerCount(len(toHash))
		hctx, hcancel := context.WithCancel(ctx)
		defer hcancel()
		jobs := make(chan int)
		var hwg sync.WaitGroup
		var firstFatal error
		var fatalOnce sync.Once
		for range workers {
			hwg.Add(1)
			go func() {
				defer hwg.Done()
				for idx := range jobs {
					if hctx.Err() != nil {
						return
					}
					_, _, herr := e.verifyBlobFastUnlocked(hctx, task.Transfers[idx].Object, nil)
					if herr == nil {
						checks[idx].done = true
					} else {
						checks[idx].err = herr
						var te *TaskError
						if !errors.Is(herr, os.ErrNotExist) && (!errors.As(herr, &te) || te.Kind != ErrChecksum) {
							fatalOnce.Do(func() {
								firstFatal = herr
								hcancel()
							})
							return
						}
					}
				}
			}()
		}
	sendChecks:
		for _, idx := range toHash {
			select {
			case <-hctx.Done():
				break sendChecks
			case jobs <- idx:
			}
		}
		close(jobs)
		hwg.Wait()
		if err := ctx.Err(); err != nil {
			return e.finishTask(&task, classify("check cache", task.ID, err))
		}
		if firstFatal != nil {
			return e.finishTask(&task, firstFatal)
		}
	}
	resetVerified := false
	for i, tr := range task.Transfers {
		if checks[i].done {
			tr.State = TransferVerified
			tr.BytesDone = tr.Object.Size
			task.Transfers[i] = tr
			progress.addCache(tr.Object.Size)
			continue
		}
		openErr := checks[i].err
		if !errors.Is(openErr, os.ErrNotExist) {
			var te *TaskError
			if !errors.As(openErr, &te) || te.Kind != ErrChecksum {
				return e.finishTask(&task, openErr)
			}
			e.deleteStamp(tr.Object)
			if err = removeSafe(e.root, blobPath(tr.Object)); err != nil {
				return e.finishTask(&task, err)
			}
		}
		if task.Kind == TaskVerifyOnly {
			return e.finishTask(&task, failure(ErrChecksum, "verify missing blob", tr.Object.String(), openErr))
		}
		if tr.State == TransferVerified {
			resetVerified = true
			task.Transfers[i].State = TransferPending
			task.Transfers[i].BytesDone = 0
		}
		pending = append(pending, i)
		progress.total += tr.Object.Size
	}
	// 首次回报和缓存就绪之前先核对所有断点。校验失败重置时，
	// 已下载量会回退，协调器随之重新预留需要补传的空间。
	for _, i := range pending {
		n, err := e.partialBytes(task.Transfers[i])
		if err != nil {
			return e.finishTask(&task, err)
		}
		task.Transfers[i].BytesDone = n
		progress.downloaded += n
	}
	if ready != nil && len(task.Rebuilds) > 0 && len(pending) > 1 {
		orderPatchTransfers(task, pending)
	} else if len(pending) > 1 {
		slices.SortStableFunc(pending, func(a, b int) int {
			return cmp.Compare(task.Transfers[b].Object.Size, task.Transfers[a].Object.Size)
		})
	}
	progress.emit("downloading")
	// 缓存与续传按磁盘事实一次性重建状态，持久化以后才重放就绪通知。
	if ready != nil || resetVerified {
		if err := e.store.Save(ctx, task); err != nil {
			return e.finishTask(&task, err)
		}
		for i, tr := range task.Transfers {
			if checks[i].done {
				if err := notify(ctx, tr); err != nil {
					return e.finishTask(&task, err)
				}
			}
		}
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	runTransfers := func(pending []int) error {
		params := e.options.Parameters
		if e.options.PrioritizeLargePatch && task.Kind == TaskUpdateFiles && params.FilesInFlight == 4 && params.ConnectionsPerFile == 4 {
			e.admission.setPriority(prioritizeLargePatch(task, pending))
			defer e.admission.setPriority(gameres.Object{})
		}
		indices := make(chan int, len(pending))
		for _, i := range pending {
			indices <- i
		}
		close(indices)
		var workers sync.WaitGroup
		var firstErr error
		var errOnce sync.Once
		for n := 0; n < min(e.options.Parameters.FilesInFlight, len(pending)); n++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				for i := range indices {
					if runCtx.Err() != nil {
						return
					}
					if err := e.admission.acquire(runCtx, nil); err != nil {
						errOnce.Do(func() { firstErr = classify("file admission", task.ID, err); cancel() })
						return
					}
					tr := task.Transfers[i]
					tr.State = TransferDownloading
					if err := saveTransfer(i, tr); err != nil {
						e.admission.release(nil)
						errOnce.Do(func() { firstErr = err; cancel() })
						return
					}
					updated, err := e.download(runCtx, tr, progress, func(current Transfer) error { return saveTransfer(i, current) }, func(done int64) error {
						return e.store.UpdateTransferProgress(context.Background(), task.ID, i, done)
					})
					e.admission.release(nil)
					if err == nil {
						updated.State = TransferVerified
						updated.BytesDone = updated.Object.Size
					} else {
						updated.State = TransferFailed
					}
					saveErr := saveTransfer(i, updated)
					if err == nil {
						err = saveErr
					}
					if err == nil {
						err = notify(runCtx, updated)
					}
					if err != nil {
						errOnce.Do(func() { firstErr = err; cancel() })
						return
					}
				}
			}()
		}
		workers.Wait()
		return firstErr
	}
	var firstErr error
	if afterPatches != nil {
		var patches, full []int
		for _, i := range pending {
			if task.Transfers[i].Source.Kind == gameres.SourcePatchBlob {
				patches = append(patches, i)
			} else {
				full = append(full, i)
			}
		}
		firstErr = runTransfers(patches)
		if firstErr == nil {
			firstErr = afterPatches()
			ready = nil
		}
		pending = full
	}
	if firstErr == nil {
		firstErr = runTransfers(pending)
	}
	task.Counters = progress.counters()
	if firstErr == nil && ctx.Err() != nil {
		firstErr = classify("download", task.ID, ctx.Err())
	}
	if firstErr != nil {
		return e.finishTask(&task, firstErr)
	}
	task.State = StateStaged
	if task.Kind == TaskVerifyOnly {
		task.State = StateDone
	}
	if err = e.saveRun(task); err != nil {
		return err
	}
	progress.emit("staged")
	return nil
}
func (e *Engine) saveRun(task Task) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, r := range task.Rebuilds {
		if e.active.published[r.Target] {
			task.Rebuilds[i].State = RebuildVerified
			task.Rebuilds[i].Output = blobPath(r.Target)
		}
	}
	return e.store.Save(context.Background(), task)
}

func (e *Engine) finishTask(task *Task, err error) error {
	task.State = StateFailed
	var te *TaskError
	if errors.As(err, &te) {
		switch te.Kind {
		case ErrCancelled, ErrDiskFull, ErrPermission:
			task.State = StatePaused
		case ErrStaleTask:
			task.State = StateStale
		}
	}
	task.Err = fmt.Sprintf("download failed (%d)", task.State)
	if saveErr := e.saveRun(*task); saveErr != nil {
		return errors.Join(err, saveErr)
	}
	return err
}

// Recover never starts network work. It checks disk evidence with a new engine,
// invalidates malformed bitmaps, and marks interrupted work Paused.
func (e *Engine) Recover(ctx context.Context, currentListHash string) ([]Task, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.lease.writer.TryLock() {
		return nil, failure(ErrLocked, "active writer", "lock", nil)
	}
	defer e.lease.writer.Unlock()
	if e.closed {
		return nil, failure(ErrLocked, "closed engine", "", nil)
	}
	if currentListHash != "" && !validMD5(currentListHash) {
		return nil, failure(ErrStaleTask, "current manifest", "", nil)
	}
	defer e.flushStampsLocked()
	if err := e.discardInterruptedChains(ctx); err != nil {
		return nil, err
	}
	tasks, err := e.store.List(ctx)
	if err != nil {
		return nil, err
	}
	var result []Task
	for _, task := range tasks {
		if currentListHash != "" && task.ListHash != currentListHash {
			task.State = StateStale
			if err = e.store.Save(ctx, task); err != nil {
				return nil, err
			}
			return nil, failure(ErrStaleTask, "recover manifest", task.ID, nil)
		}
		if task.State == StateDone || task.State == StateStaged || task.State == StateStale {
			continue
		}
		for i := range task.Transfers {
			tr := &task.Transfers[i]
			if _, _, openErr := e.verifyBlobFastUnlocked(ctx, tr.Object, nil); openErr == nil {
				tr.State = TransferVerified
				tr.BytesDone = tr.Object.Size
				continue
			} else if !errors.Is(openErr, os.ErrNotExist) {
				var te *TaskError
				if !errors.As(openErr, &te) || te.Kind != ErrChecksum {
					return nil, openErr
				}
			}
			if tr.ChunkSize == 0 {
				tr.ChunkSize = min(e.options.Parameters.ChunkSize, tr.Object.Size)
				if tr.Object.Size == 0 {
					tr.ChunkSize = e.options.Parameters.ChunkSize
				}
			}
			part := partPath(tr.Object)
			if err = mkdirSafe(e.root, objectDir(tr.Object)); err != nil {
				return nil, err
			}
			f, err := openSafe(e.root, part, os.O_CREATE|os.O_RDWR)
			if err != nil {
				return nil, err
			}
			bm, loadErr := loadBitmap(e.root, bitmapPath(tr.Object), f, tr.Object, tr.ChunkSize)
			f.Close()
			if loadErr != nil {
				return nil, loadErr
			}
			tr.BytesDone = bm.downloaded()
			tr.State = TransferPending
		}
		task.State = StatePaused
		if err = e.store.Save(ctx, task); err != nil {
			return nil, err
		}
		result = append(result, task)
	}
	return result, nil
}

type speedSample struct {
	tick  int64
	bytes int64
}
type progressState struct {
	mu                                                  sync.Mutex
	emitMu                                              sync.Mutex
	id                                                  string
	report                                              func(Progress)
	total, downloaded, network, written, cached, reused int64
	samples                                             [50]speedSample
	start                                               time.Time
	lastEmit                                            time.Time
	networkRequests                                     int
	timings                                             TransferTimings
	mirrors                                             [8]MirrorTiming
	writes                                              [64]time.Duration
	writeIndex                                          uint64
	networkStarted                                      time.Time
	networkDuration                                     time.Duration
}

func newProgress(id string, report func(Progress)) *progressState {
	return &progressState{id: id, report: report, start: time.Now()}
}
func (p *progressState) beginNetwork() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.networkRequests == 0 {
		p.networkStarted = time.Now()
	}
	p.networkRequests++
}
func (p *progressState) endNetwork() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.networkRequests--
	if p.networkRequests == 0 {
		p.networkDuration += time.Since(p.networkStarted)
	}
}
func (p *progressState) addCache(n int64) { p.cached += n }
func (p *progressState) addIO(n int, write bool) {
	var snap Progress
	var send bool
	p.mu.Lock()
	if write {
		p.written += int64(n)
	} else {
		p.network += int64(n)
		now := time.Now()
		tick := int64(now.Sub(p.start) / (100 * time.Millisecond))
		sample := &p.samples[tick%int64(len(p.samples))]
		if sample.tick != tick {
			*sample = speedSample{tick: tick}
		}
		sample.bytes += int64(n)
		if n > 0 && p.report != nil && now.Sub(p.lastEmit) >= 250*time.Millisecond {
			snap = p.snapshotLocked("downloading", now)
			send = true
		}
	}
	p.mu.Unlock()
	if send {
		p.deliver(snap)
	}
}
func (p *progressState) addDownloaded(n int64) {
	p.mu.Lock()
	p.downloaded += n
	var snap Progress
	send := p.report != nil
	if send {
		snap = p.snapshotLocked("downloading", time.Now())
	}
	p.mu.Unlock()
	if send {
		p.deliver(snap)
	}
}
func (p *progressState) emit(stage string) {
	if p.report == nil {
		return
	}
	p.mu.Lock()
	snap := p.snapshotLocked(stage, time.Now())
	p.mu.Unlock()
	p.deliver(snap)
}
func (p *progressState) deliver(snap Progress) {
	p.emitMu.Lock()
	p.report(snap)
	p.emitMu.Unlock()
}
func (p *progressState) snapshotLocked(stage string, now time.Time) Progress {
	p.lastEmit = now
	var bytes int64
	tick := int64(now.Sub(p.start) / (100 * time.Millisecond))
	for _, s := range p.samples {
		if tick-s.tick >= 0 && tick-s.tick < int64(len(p.samples)) {
			bytes += s.bytes
		}
	}
	duration := min(now.Sub(p.start), 5*time.Second).Seconds()
	var speed float64
	if duration > 0 {
		speed = float64(bytes) / duration
	}
	snapshot := Progress{TaskID: p.id, Stage: stage, Downloaded: p.downloaded, Total: p.total, NetworkBytes: p.network, WrittenBytes: p.written, CachedBytes: p.cached, ReusedBytes: p.reused, BytesPerSecond: speed}
	snapshot.Timings = p.timings
	if stage == "staged" {
		mirrors := p.mirrors
		snapshot.Timings.Mirrors = &mirrors
	}
	if p.writeIndex > 0 {
		values := p.writes
		sample := values[:min(p.writeIndex, uint64(len(values)))]
		slices.Sort(sample)
		snapshot.Timings.WriteP95 = sample[(len(sample)*95-1)/100]
	}
	snapshot.NetworkActiveDuration = p.networkDuration
	if p.networkRequests > 0 {
		snapshot.NetworkActiveDuration += now.Sub(p.networkStarted)
	}
	if speed >= 16<<10 && p.total >= p.downloaded {
		snapshot.ETAKnown = true
		snapshot.ETA = time.Duration(float64(p.total-p.downloaded) / speed * float64(time.Second))
	}
	return snapshot
}
func (p *progressState) counters() Counters {
	p.mu.Lock()
	defer p.mu.Unlock()
	return Counters{NetworkBytes: p.network, WrittenBytes: p.written, CachedBytes: p.cached, ReusedBytes: p.reused}
}

func (p *progressState) recordWrite(d time.Duration) {
	p.mu.Lock()
	p.writes[p.writeIndex%uint64(len(p.writes))] = d
	p.writeIndex++
	p.mu.Unlock()
}

func (p *progressState) recordFailure() {
	p.mu.Lock()
	p.timings.Failures++
	p.mu.Unlock()
}
