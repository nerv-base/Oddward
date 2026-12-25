// SPDX-License-Identifier: GPL-3.0-or-later
package gamedl

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/gameres"
)

type GCOptions struct {
	WorkRoot, StateRoot string
	// DB supplies task references; StateRoot only names the legacy mirrors.
	DB    *database.DB
	Lease *Lease
	// Protected includes transaction and Applicable preload references that have
	// not yet been persisted as download tasks. Objects are protected in all roots.
	Protected []gameres.Object
	// Zero disables that eviction criterion; both zero performs a usage scan.
	MaxBlobBytes     int64
	MaxAge           time.Duration
	Now              time.Time
	RecoveryRequired bool
}
type GCResult struct {
	BlobBytes, ProtectedBytes, ReclaimableBytes, DeletedBytes int64
	Deleted                                                   []string
	ScanOnly                                                  bool
}
type gcBlob struct {
	path      string
	object    gameres.Object
	size      int64
	modified  time.Time
	protected bool
}

// Collect only removes unreferenced immutable cache blobs. The caller must hold
// the installation lease and include any references not yet saved as tasks.
// It never removes partial data, rebuilds, staged files, or transaction backups.
func Collect(ctx context.Context, o GCOptions) (GCResult, error) {
	var result GCResult
	if o.Lease == nil {
		return result, failure(ErrLocked, "GC caller lease", "lock", nil)
	}
	if o.Lease.writer.TryLock() {
		defer o.Lease.writer.Unlock()
	} else {
		result.ScanOnly = true
	}
	if o.RecoveryRequired {
		return result, failure(ErrRecoveryRequired, "GC recovery guard", "", nil)
	}
	if o.MaxBlobBytes < 0 || o.MaxAge < 0 {
		return result, failure(ErrPathUnsafe, "GC policy", "", nil)
	}
	root, err := o.Lease.borrow(o.WorkRoot)
	if err != nil {
		return result, err
	}
	defer func() { root.Close(); o.Lease.release() }()
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	store, err := NewStore(o.DB, o.StateRoot)
	if err != nil {
		return result, err
	}
	defer store.Close()
	tasks, err := store.List(ctx)
	if err != nil {
		return result, failure(ErrRecoveryRequired, "GC task references", "tasks", err)
	}
	marked := map[gameres.Object]bool{}
	for _, obj := range o.Protected {
		if !validObject(obj) {
			return result, failure(ErrPathUnsafe, "GC protected identity", "", nil)
		}
		marked[obj] = true
	}
	for _, task := range tasks {
		if task.State == StateRunning || task.State == StateVerifying {
			result.ScanOnly = true
		}
		markTaskObjects(marked, task)
	}
	var blobs []gcBlob
	scan := func(path string) error {
		return gcEach(root, path, func(entry os.DirEntry) error {
			if err := ctx.Err(); err != nil {
				return classify("GC scan", path, err)
			}
			full := path + "/" + entry.Name()
			if err := checkPath(root, full); err != nil {
				return err
			}
			if entry.IsDir() {
				return failure(ErrPathUnsafe, "GC blob directory", full, nil)
			}
			md5, sizeText, ok := strings.Cut(entry.Name(), ".")
			size, err := strconv.ParseInt(sizeText, 10, 64)
			obj := gameres.Object{MD5: md5, Size: size}
			if !ok || err != nil || !validObject(obj) || obj.String() != entry.Name() {
				return failure(ErrRecoveryRequired, "GC blob identity", full, nil)
			}
			info, err := entry.Info()
			if err != nil {
				return classify("GC stat", full, err)
			}
			if !info.Mode().IsRegular() {
				return failure(ErrPathUnsafe, "GC regular blob", full, nil)
			}
			if len(blobs) >= 131072 {
				return failure(ErrRecoveryRequired, "GC blob limit", path, nil)
			}
			blobs = append(blobs, gcBlob{path: full, object: obj, size: info.Size(), modified: info.ModTime(), protected: marked[obj]})
			return nil
		})
	}
	if err = scan("cache/blobs"); err != nil {
		return result, err
	}
	err = gcEach(root, "preload", func(branch os.DirEntry) error {
		branchPath := "preload/" + branch.Name()
		if err := checkPath(root, branchPath); err != nil {
			return err
		}
		if !branch.IsDir() {
			return nil
		}
		return gcEach(root, branchPath, func(version os.DirEntry) error {
			versionPath := branchPath + "/" + version.Name()
			if err := checkPath(root, versionPath); err != nil {
				return err
			}
			if !version.IsDir() {
				return nil
			}
			for _, suffix := range []string{"/blobs", "/cache/blobs"} {
				if err := scan(versionPath + suffix); err != nil {
					return err
				}
			}
			return nil
		})
	})
	if err != nil {
		return result, err
	}
	for _, blob := range blobs {
		result.BlobBytes += blob.size
		if blob.protected {
			result.ProtectedBytes += blob.size
		} else {
			result.ReclaimableBytes += blob.size
		}
	}
	// Complete all reference/path validation before the first destructive action.
	slices.SortFunc(blobs, func(a, b gcBlob) int {
		if order := a.modified.Compare(b.modified); order != 0 {
			return order
		}
		return strings.Compare(a.path, b.path)
	})
	for _, blob := range blobs {
		if blob.protected || result.ScanOnly {
			continue
		}
		expired := o.MaxAge > 0 && !blob.modified.After(o.Now.Add(-o.MaxAge))
		overCap := o.MaxBlobBytes > 0 && result.BlobBytes-result.DeletedBytes > o.MaxBlobBytes
		if !expired && !overCap {
			continue
		}
		if err = ctx.Err(); err != nil {
			return result, classify("GC delete", blob.path, err)
		}
		if err = removeSafe(root, blob.path); err != nil {
			return result, err
		}
		result.DeletedBytes += blob.size
		result.Deleted = append(result.Deleted, blob.path)
	}
	return result, nil
}
func gcEach(root *os.Root, path string, visit func(os.DirEntry) error) error {
	if err := checkPath(root, path); err != nil {
		return err
	}
	dir, err := root.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return classify("GC directory", path, err)
	}
	defer dir.Close()
	for {
		entries, err := dir.ReadDir(256)
		for _, entry := range entries {
			if err := visit(entry); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return classify("GC read directory", path, err)
		}
	}
}

func markTaskObjects(marked map[gameres.Object]bool, task Task) {
	for _, tr := range task.Transfers {
		marked[tr.Object] = true
		marked[tr.Source.Object] = true
	}
	for _, target := range task.Targets {
		marked[target.Object] = true
	}
	for _, rebuild := range task.Rebuilds {
		marked[rebuild.Target] = true
		for _, step := range rebuild.Steps {
			marked[step.Blob] = true
			marked[step.Old] = true
			marked[step.New] = true
		}
	}
}

// RetireInputs 只回收调用方已转移引用的特定输入。运行中的下载或恢复任务一律保留。
func (e *Engine) RetireInputs(ctx context.Context, inputs, outputs []gameres.Object, protected map[gameres.Object]bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.closing || !e.lease.writer.TryLock() {
		return failure(ErrLocked, "retire inputs", "lock", nil)
	}
	defer e.lease.writer.Unlock()
	return e.retireInputs(ctx, inputs, outputs, protected, nil)
}

// RetireInputs 只供本轮预下载使用。任务仍保留原始描述，已持久化的链可释放独占补丁。
func (c *RunCache) RetireInputs(ctx context.Context, inputs, outputs []gameres.Object, protected map[gameres.Object]bool) error {
	e := c.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active != c || e.closing {
		return failure(ErrLocked, "inactive prebuild", c.id, nil)
	}
	return e.retireInputs(ctx, inputs, outputs, protected, c)
}

func (e *Engine) retireInputs(ctx context.Context, inputs, outputs []gameres.Object, protected map[gameres.Object]bool, scope *RunCache) error {
	if len(outputs) == 0 {
		return failure(ErrRecoveryRequired, "missing outputs", "", nil)
	}
	marked := make(map[gameres.Object]bool)
	tasks, err := e.store.List(ctx)
	if err != nil {
		return err
	}
	for _, task := range tasks {
		if scope != nil && task.ID == scope.id && task.Kind == TaskPreloadFiles {
			released := map[gameres.Object]bool{}
			for _, r := range task.Rebuilds {
				if r.State == RebuildVerified && scope.published[r.Target] {
					for _, s := range r.Steps {
						released[s.Blob] = true
					}
				} else {
					for _, s := range r.Steps {
						marked[s.Blob] = true
						marked[s.Old] = true
					}
				}
			}
			for _, tr := range task.Transfers {
				if tr.State != TransferVerified || tr.Source.Kind != gameres.SourcePatchBlob || !released[tr.Object] {
					marked[tr.Object] = true
				}
			}
			for _, t := range task.Targets {
				marked[t.Object] = true
			}
			for _, id := range inputs {
				if !released[id] {
					marked[id] = true
				}
			}
			continue
		}
		if task.State == StateRunning || task.State == StateVerifying {
			return failure(ErrLocked, "active task", task.ID, nil)
		}
		markTaskObjects(marked, task)
	}
	for _, out := range outputs {
		if _, _, err := e.verifyBlobFastUnlocked(ctx, out, nil); err != nil {
			return err
		}
		marked[out] = true
	}
	defer e.flushStampsLocked()
	for _, obj := range inputs {
		if marked[obj] || protected[obj] {
			continue
		}
		if !validObject(obj) {
			return failure(ErrPathUnsafe, "invalid input", "", nil)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := openSafe(e.root, blobPath(obj), os.O_RDONLY)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = handleInfoForBlob(f, obj)
		f.Close()
		if err != nil {
			return err
		}
		if err := removeSafe(e.root, blobPath(obj)); err != nil {
			return err
		}
		e.deleteStamp(obj)
	}
	return nil
}

// 只在安装写租约内清理崩溃遗留的私有链。拒绝跟随链接，不递归删除未知内容。
func (e *Engine) discardInterruptedChains(ctx context.Context) error {
	private := func(name string) bool {
		id, ok := strings.CutPrefix(name, ".gamepatch-")
		if !ok {
			return false
		}
		id, ok = strings.CutSuffix(id, ".partial")
		return ok && validMD5(id)
	}
	return gcEach(e.root, "cache/tmp", func(entry os.DirEntry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.IsDir() || !private(entry.Name()) {
			return nil
		}
		dir := "cache/tmp/" + entry.Name()
		var files []string
		unknown := false
		err := gcEach(e.root, dir, func(file os.DirEntry) error {
			name := file.Name()
			if file.IsDir() || !private(name) && name != "step-000.new" && name != "step-001.new" && name != "step-002.new" && name != "step-003.new" {
				unknown = true
				return nil
			}
			path := dir + "/" + name
			info, err := file.Info()
			if err != nil {
				return err
			}
			f, err := openSafe(e.root, path, os.O_RDONLY)
			if err != nil {
				return err
			}
			_, err = handleInfoForBlob(f, gameres.Object{Size: info.Size()})
			f.Close()
			if err != nil {
				return err
			}
			files = append(files, path)
			return ctx.Err()
		})
		if err != nil || unknown {
			return err
		}
		for _, path := range files {
			if err = removeSafe(e.root, path); err != nil {
				return err
			}
		}
		return removeSafe(e.root, dir)
	})
}
