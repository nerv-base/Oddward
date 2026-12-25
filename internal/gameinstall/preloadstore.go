// SPDX-License-Identifier: GPL-3.0-or-later
package gameinstall

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/gameres"
)

type PreloadStore struct {
	db                  *database.DB
	StateRoot, WorkRoot string
	// EngineCache retains a dedicated downloader's cache in place beneath the
	// per-version subtree. The default remains the standalone blobs layout.
	EngineCache bool
}

// requireDB reports a store that was built without a database. The preload state
// machine owns durable records, so there is nothing it can honestly do without one.
func (s PreloadStore) requireDB() error {
	if s.db == nil {
		return errors.New("preload store needs an open database")
	}
	return nil
}

// Transition persists an allowed state edge. The caller owns all side effects:
// only transition applying→completed after its installation transaction commits.
func (s PreloadStore) Transition(ctx context.Context, r PreloadRecord, next PreloadState, now time.Time) (PreloadRecord, error) {
	if e := ctx.Err(); e != nil {
		return r, e
	}
	if e := preloadValidateRecord(r); e != nil {
		return r, e
	}
	if now.IsZero() || now.Before(r.UpdatedAt) {
		return r, ErrPreloadRecord
	}
	allowed := false
	switch r.State {
	case PreloadUnavailable:
		allowed = next == PreloadAvailable
	case PreloadAvailable:
		allowed = next == PreloadPlanning || next == PreloadUnavailable
	case PreloadPlanning:
		allowed = next == PreloadDownloading || next == PreloadFailed || next == PreloadStale
	case PreloadDownloading:
		allowed = next == PreloadPaused || next == PreloadVerifying || next == PreloadFailed || next == PreloadStale
	case PreloadPaused:
		allowed = next == PreloadDownloading || next == PreloadPlanning || next == PreloadReconcile || next == PreloadWaitingRelease || next == PreloadStale
	case PreloadVerifying:
		allowed = next == PreloadStaged || next == PreloadDownloading || next == PreloadPaused || next == PreloadFailed
	case PreloadStaged:
		allowed = next == PreloadWaitingRelease
	case PreloadWaitingRelease:
		allowed = next == PreloadReconcile || next == PreloadStale
	case PreloadReconcile:
		allowed = next == PreloadApplicable || next == PreloadPlanning || next == PreloadWaitingRelease || next == PreloadStale
	case PreloadApplicable:
		allowed = next == PreloadApplying || next == PreloadReconcile || next == PreloadStale
	case PreloadApplying:
		allowed = next == PreloadCompleted || next == PreloadStale || next == PreloadRecoveryRequired
	case PreloadStale:
		allowed = next == PreloadAvailable || next == PreloadUnavailable || next == PreloadPlanning
	case PreloadFailed:
		allowed = next == PreloadPlanning || next == PreloadStale
	case PreloadRecoveryRequired:
		allowed = next == PreloadStale || next == PreloadCompleted
	}
	if !allowed {
		return r, fmt.Errorf("%w: transition %s to %s", ErrPreloadBlocked, r.State, next)
	}
	if next == PreloadStaged {
		for _, f := range r.Files {
			if f.State != PreloadFileStaged {
				return r, ErrPreloadBlocked
			}
		}
	}
	r.State = next
	r.UpdatedAt = now
	if e := s.Save(ctx, r); e != nil {
		return r, e
	}
	return r, nil
}

var ErrPreloadRecord = errors.New("invalid preload record")

func preloadMD5OK(s string) bool {
	if len(s) != 32 || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func preloadObjectOK(o gameres.Object) bool {
	return preloadMD5OK(o.MD5) && o.Size > 0 && o.Size <= 1<<40
}
func preloadStateOK(s PreloadState) bool {
	switch s {
	case PreloadUnavailable, PreloadAvailable, PreloadPlanning, PreloadDownloading, PreloadPaused, PreloadVerifying, PreloadStaged, PreloadWaitingRelease, PreloadReconcile, PreloadApplicable, PreloadApplying, PreloadCompleted, PreloadStale, PreloadRecoveryRequired, PreloadFailed:
		return true
	}
	return false
}
func preloadValidateRecord(r PreloadRecord) error {
	if len(r.TaskID) > 128 || len(r.ApplyTxnID) > 128 || strings.ContainsAny(r.TaskID+r.ApplyTxnID, "/\\\\\x00\r\n") || len(r.ObservedFormalVersions) > 64 {
		return ErrPreloadRecord
	}
	observed := map[string]bool{}
	for _, v := range r.ObservedFormalVersions {
		if _, ok := preloadCompareVersion(v, "0"); !ok || observed[v] {
			return ErrPreloadRecord
		}
		observed[v] = true
	}
	if r.Schema != 1 || !preloadStateOK(r.State) || !preloadBranchOK(r.Branch) || !preloadMD5OK(r.ListHash) || r.SavedAt.IsZero() || r.UpdatedAt.Before(r.SavedAt) || len(r.Targets) == 0 || len(r.Targets) > 65536 || len(r.Files) > 131072 {
		return ErrPreloadRecord
	}
	if _, ok := preloadCompareVersion(r.Version, "0"); !ok {
		return ErrPreloadRecord
	}
	if r.Route != PreloadRouteFull && r.Route != PreloadRoutePatch && r.Route != PreloadRouteMixed {
		return ErrPreloadRecord
	}
	seen := map[string]bool{}
	for _, t := range r.Targets {
		p, e := gameres.NormalizePath(t.Path)
		if e != nil || p != t.Path || seen[strings.ToLower(p)] || !preloadObjectOK(t.Object) {
			return ErrPreloadRecord
		}
		seen[strings.ToLower(p)] = true
		if t.Action < gameres.ActionReuseInstalled || t.Action > gameres.ActionFull {
			return ErrPreloadRecord
		}
	}
	files := map[string]bool{}
	for _, f := range r.Files {
		if !preloadObjectOK(f.Object) || f.VerificationFailures < 0 || f.VerificationFailures > 3 || f.State != PreloadFileDownloading && f.State != PreloadFileStaged {
			return ErrPreloadRecord
		}
		if f.Kind == PreloadBlobFull {
			p, e := gameres.NormalizePath(f.Path)
			if e != nil || p != f.Path {
				return ErrPreloadRecord
			}
		} else if f.Kind != PreloadBlobPatch || f.Path != "" {
			return ErrPreloadRecord
		}
		key := string(f.Kind) + "/" + strings.ToLower(f.Path) + "/" + f.Object.String()
		if files[key] {
			return ErrPreloadRecord
		}
		files[key] = true
	}
	for _, o := range r.Patches {
		if !preloadObjectOK(o) {
			return ErrPreloadRecord
		}
	}
	return nil
}

// preloadDirectory refuses links/reparse points in every existing component.
// Roots are caller-owned state/work roots and must never be installation roots.
func preloadDirectory(root, branch, version string, create bool) (string, error) {
	if root == "" || !preloadBranchOK(branch) {
		return "", ErrPreloadRecord
	}
	if _, ok := preloadCompareVersion(version, "0"); !ok {
		return "", ErrPreloadRecord
	}
	abs, e := filepath.Abs(root)
	if e != nil {
		return "", e
	}
	dir := abs
	for n, part := range []string{"", "preload", branch, version} {
		if n > 0 {
			dir = filepath.Join(dir, part)
		}
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) && create {
			err = os.MkdirAll(dir, 0700)
			if err == nil {
				info, err = os.Lstat(dir)
			}
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", ErrPreloadRecord
		}
	}
	return dir, nil
}
func preloadNoLinks(dir string) error {
	return filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return ErrPreloadRecord
		}
		return nil
	})
}

// preloadAtomicJSON writes the advisory plan.json through a synced temporary
// file, because a partly written snapshot must never be read as a whole one. The
// record itself is a database row, so this file is never an authority.
func preloadAtomicJSON(ctx context.Context, dir, name string, data []byte) error {
	if len(data) > preloadMaxBytes {
		return ErrPreloadRecord
	}
	f, e := os.CreateTemp(dir, ".preload-*.tmp")
	if e != nil {
		return e
	}
	tempName := f.Name()
	defer os.Remove(tempName)
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	return os.Rename(tempName, filepath.Join(dir, name))
}
func (s PreloadStore) BlobPath(r PreloadRecord, o gameres.Object) (string, error) {
	if !preloadObjectOK(o) {
		return "", ErrPreloadRecord
	}
	dir, e := preloadDirectory(s.WorkRoot, r.Branch, r.Version, true)
	if e != nil {
		return "", e
	}
	blobDir := dir
	parts := []string{"blobs"}
	if s.EngineCache {
		parts = []string{"cache", "blobs"}
	}
	for _, part := range parts {
		blobDir = filepath.Join(blobDir, part)
		if e = os.Mkdir(blobDir, 0700); e != nil && !os.IsExist(e) {
			return "", e
		}
		info, err := os.Lstat(blobDir)
		if err != nil || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return "", ErrPreloadRecord
		}
	}
	return filepath.Join(blobDir, o.String()), nil
}
func (s PreloadStore) Recover(ctx context.Context, r PreloadRecord, now time.Time) (PreloadRecord, error) {
	return s.RecoverWith(ctx, r, now, nil)
}

// RecoverWith reconciles a persisted preload record against on-disk blobs.
// When verifyBlobs is provided, it supplies the verified object set (for
// example via gamedl's stamp-accelerated cache check); otherwise RecoverWith
// hashes candidate files in bounded parallel. Interrupted planning/download
// records keep every verified blob and recover to PreloadPaused (or
// PreloadWaitingRelease when every file is already complete on disk).
func (s PreloadStore) RecoverWith(ctx context.Context, r PreloadRecord, now time.Time, verifyBlobs func(context.Context, []gameres.Object) (map[gameres.Object]bool, error)) (PreloadRecord, error) {
	if e := ctx.Err(); e != nil {
		return r, e
	}
	if e := preloadValidateRecord(r); e != nil {
		return r, e
	}
	if r.State == PreloadApplying {
		return r, nil
	}
	interrupted := false
	switch r.State {
	case PreloadStaged, PreloadWaitingRelease, PreloadReconcile, PreloadApplicable:
	case PreloadPlanning, PreloadDownloading, PreloadPaused, PreloadVerifying:
		interrupted = true
	default:
		return r, nil
	}
	// Copy slices before changing state: callers may retain their input snapshot.
	r.Files = append([]PreloadFile(nil), r.Files...)
	objects := make([]gameres.Object, 0, len(r.Files))
	seen := make(map[gameres.Object]bool, len(r.Files))
	for _, f := range r.Files {
		if !interrupted && f.State != PreloadFileStaged {
			continue
		}
		if !seen[f.Object] {
			seen[f.Object] = true
			objects = append(objects, f.Object)
		}
	}
	// 进程可能在发布后、转移引用前退出，此时仅从磁盘重新核验的产物恢复。
	for _, t := range r.Targets {
		if t.Action == gameres.ActionPatch && !seen[t.Object] {
			seen[t.Object] = true
			objects = append(objects, t.Object)
		}
	}
	var verified map[gameres.Object]bool
	if len(objects) > 0 {
		if verifyBlobs != nil {
			var err error
			verified, err = verifyBlobs(ctx, objects)
			if err != nil {
				return r, err
			}
		} else {
			verified = make(map[gameres.Object]bool, len(objects))
			okFlags := make([]bool, len(objects))
			if err := txnRunParallel(ctx, len(objects), func(pctx context.Context, idx int) error {
				obj := objects[idx]
				path, perr := s.BlobPath(r, obj)
				if perr != nil {
					return nil
				}
				valid, verr := preloadVerifyBlob(pctx, path, obj)
				if errors.Is(verr, context.Canceled) || errors.Is(verr, context.DeadlineExceeded) {
					return verr
				}
				okFlags[idx] = valid
				return nil
			}); err != nil {
				return r, err
			}
			for i, obj := range objects {
				if okFlags[i] {
					verified[obj] = true
				}
			}
		}
	}
	r.PromotePrepared(func(id gameres.Object) bool { return verified[id] })
	allStaged := true
	for n, f := range r.Files {
		if interrupted {
			if verified[f.Object] {
				r.Files[n].State = PreloadFileStaged
				continue
			}
			allStaged = false
			if f.State == PreloadFileStaged {
				r.Files[n].State = PreloadFileDownloading
				r.Files[n].VerificationFailures++
				if r.Files[n].VerificationFailures > 2 {
					r.State = PreloadFailed
				}
			}
			continue
		}
		if f.State != PreloadFileStaged {
			if r.State != PreloadFailed {
				r.State = PreloadDownloading
			}
			continue
		}
		if !verified[f.Object] {
			r.Files[n].State = PreloadFileDownloading
			r.Files[n].VerificationFailures++
			if r.Files[n].VerificationFailures > 2 {
				r.State = PreloadFailed
			} else if r.State != PreloadFailed {
				r.State = PreloadDownloading
			}
		}
	}
	if interrupted && r.State != PreloadFailed {
		if allStaged {
			r.State = PreloadWaitingRelease
		} else {
			r.State = PreloadPaused
		}
	}
	r.UpdatedAt = now
	if e := s.Save(ctx, r); e != nil {
		return r, e
	}
	return r, nil
}
func preloadVerifyBlob(ctx context.Context, path string, o gameres.Object) (bool, error) {
	info, e := os.Lstat(path)
	if e != nil {
		return false, e
	}
	if !info.Mode().IsRegular() || info.Size() != o.Size {
		return false, nil
	}
	f, e := os.Open(path)
	if e != nil {
		return false, e
	}
	defer f.Close()
	h := md5.New()
	ptr := txnBufPool.Get().(*[]byte)
	buf := *ptr
	defer txnBufPool.Put(ptr)
	var total int64
	for {
		if e = ctx.Err(); e != nil {
			return false, e
		}
		n, readErr := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			total += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return false, readErr
		}
	}
	after, e := f.Stat()
	if e != nil {
		return false, e
	}
	return total == o.Size && after.Size() == info.Size() && after.ModTime() == info.ModTime() && fmt.Sprintf("%x", h.Sum(nil)) == o.MD5, nil
}

// DiscardPreload requires a fresh reference scan while the caller holds the
// shared task/GC exclusion lock. References must exclude this discarded task.
// Unknown files are retained, and referenced blobs preserve metadata ownership.
func DiscardPreload(ctx context.Context, s PreloadStore, r PreloadRecord, rescan func(context.Context) (map[gameres.Object]bool, error)) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := preloadValidateRecord(r); e != nil {
		return e
	}
	if rescan == nil || r.State == PreloadApplying {
		return ErrPreloadBlocked
	}
	refs, e := rescan(ctx)
	if e != nil {
		return e
	}
	if refs == nil {
		return ErrPreloadBlocked
	}
	dir, e := preloadDirectory(s.WorkRoot, r.Branch, r.Version, false)
	if os.IsNotExist(e) {
		r.State = PreloadStale
		return s.Save(ctx, r)
	}
	if e != nil {
		return e
	}
	if e = preloadNoLinks(dir); e != nil {
		return e
	}
	retained := false
	for _, f := range r.Files {
		if e = ctx.Err(); e != nil {
			return e
		}
		if refs[f.Object] {
			retained = true
			continue
		}
		path := filepath.Join(dir, "blobs", f.Object.String())
		if s.EngineCache {
			path = filepath.Join(dir, "cache", "blobs", f.Object.String())
		}
		if e = os.Remove(path); e != nil && !os.IsNotExist(e) {
			return e
		}
		if s.EngineCache {
			partial := filepath.Join(dir, "cache", "tmp", "obj-"+f.Object.String())
			if e = os.RemoveAll(partial); e != nil {
				return e
			}
		}
	}
	// Partial identity belongs to the downloader's bitmap. Retain it whenever
	// another task references any blob until the caller can prove it unreferenced.
	if !retained && len(refs) == 0 {
		partial := filepath.Join(dir, "partial")
		if e = os.RemoveAll(partial); e != nil {
			return e
		}
	}
	r.State = PreloadStale
	return s.Save(ctx, r)
}

// PromotePrepared 将已核验产物转为可独立恢复的完整对象引用。
func (r *PreloadRecord) PromotePrepared(verified func(gameres.Object) bool) bool {
	r.Files = append([]PreloadFile(nil), r.Files...)
	// 已发布产物直接转成旧版也能识别的完整对象引用。共享输入在最后一个依赖消失后才退役。
	r.Targets = append([]PreloadTarget(nil), r.Targets...)
	keep := map[gameres.Object]bool{}
	prepared := map[string]gameres.Object{}
	for idx, t := range r.Targets {
		if t.Action != gameres.ActionPatch {
			continue
		}
		if verified(t.Object) {
			prepared[t.Path] = t.Object
			r.Targets[idx] = PreloadTarget{Path: t.Path, Object: t.Object, Action: gameres.ActionInstallCached}
			r.Files = append(r.Files, PreloadFile{Path: t.Path, Object: t.Object, Kind: PreloadBlobFull, State: PreloadFileStaged})
			continue
		}
		for _, step := range t.Steps {
			keep[step.Blob] = true
		}
	}
	if len(prepared) > 0 {
		r.Patches = nil
		files := r.Files[:0]
		for _, f := range r.Files {
			if obj, ok := prepared[f.Path]; ok && obj != f.Object {
				continue
			}
			if f.Kind == PreloadBlobPatch {
				if !keep[f.Object] {
					continue
				}
				r.Patches = append(r.Patches, f.Object)
			}
			files = append(files, f)
		}
		r.Files = files
		r.Route = PreloadRouteMixed
		if len(keep) == 0 {
			r.Route = PreloadRouteFull
		}
	}

	return len(prepared) > 0
}
