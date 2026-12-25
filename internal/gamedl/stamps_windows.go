// SPDX-License-Identifier: GPL-3.0-or-later
//go:build windows

package gamedl

import (
	"cmp"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"unsafe"

	"github.com/nerv-base/Oddward/internal/gameres"
	"golang.org/x/sys/windows"
)

var blobVerifyTestHook func(gameres.Object) error

const (
	blobStampSchema   = 1
	blobStampFile     = "cache/stamps.json"
	blobStampMaxBytes = 16 << 20
	blobSampleBytes   = 4096
)

// BlobStamp binds a cryptographically verified cache blob to its NTFS handle
// identity and head/tail content sample. A matching stamp avoids rehashing
// multi-GB immutable blobs across restarts and pipeline stages while any size,
// timestamp, file-ID, link-count, or sample change falls back to full MD5.
type BlobStamp struct {
	MD5          string `json:"md5"`
	Size         int64  `json:"size"`
	VolumeSerial uint32 `json:"volumeSerial"`
	IndexHigh    uint32 `json:"indexHigh"`
	IndexLow     uint32 `json:"indexLow"`
	MtimeUnix    int64  `json:"mtimeUnix"`
	ChangeTime   int64  `json:"changeTime,omitempty"`
	SampleMD5    string `json:"sampleMD5"`
}

type blobStampDoc struct {
	Schema  int                  `json:"schema"`
	Entries map[string]BlobStamp `json:"entries"`
}

func (s BlobStamp) validFor(obj gameres.Object) bool {
	return s.ChangeTime != 0 && validObject(obj) && s.MD5 == obj.MD5 && s.Size == obj.Size && validMD5(s.SampleMD5) &&
		(s.VolumeSerial != 0 || s.IndexHigh != 0 || s.IndexLow != 0)
}

func readAtFull(f *os.File, buf []byte, off int64) error {
	for len(buf) > 0 {
		n, err := f.ReadAt(buf, off)
		buf = buf[n:]
		off += int64(n)
		if err != nil {
			if errors.Is(err, io.EOF) && len(buf) == 0 {
				return nil
			}
			return err
		}
		if n == 0 {
			return io.ErrUnexpectedEOF
		}
	}
	return nil
}

func handleInfoForBlob(f *os.File, obj gameres.Object) (windows.ByHandleFileInformation, error) {
	h := windows.Handle(f.Fd())
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return info, err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		return info, failure(ErrPathUnsafe, "blob attributes", obj.String(), nil)
	}
	if ft, err := windows.GetFileType(h); err != nil || ft != windows.FILE_TYPE_DISK {
		return info, failure(ErrPathUnsafe, "blob file type", obj.String(), err)
	}
	if info.NumberOfLinks != 1 {
		return info, failure(ErrPathUnsafe, "hardlinked blob", obj.String(), nil)
	}
	size := int64(info.FileSizeHigh)<<32 | int64(info.FileSizeLow)
	if size != obj.Size {
		return info, failure(ErrChecksum, "blob size", obj.String(), nil)
	}
	return info, nil
}

func computeBlobStamp(f *os.File, obj gameres.Object) (BlobStamp, error) {
	before, err := handleInfoForBlob(f, obj)
	if err != nil {
		return BlobStamp{}, err
	}
	h := md5.New()
	if obj.Size > 0 {
		var buf [blobSampleBytes]byte
		headLen := min(int64(blobSampleBytes), obj.Size)
		if err := readAtFull(f, buf[:headLen], 0); err != nil {
			return BlobStamp{}, classify("blob sample", obj.String(), err)
		}
		h.Write(buf[:headLen])
		if obj.Size > blobSampleBytes {
			tailStart := max(int64(blobSampleBytes), obj.Size-blobSampleBytes)
			tailLen := obj.Size - tailStart
			if err := readAtFull(f, buf[:tailLen], tailStart); err != nil {
				return BlobStamp{}, classify("blob sample", obj.String(), err)
			}
			h.Write(buf[:tailLen])
		}
	}
	after, err := handleInfoForBlob(f, obj)
	if err != nil {
		return BlobStamp{}, err
	}
	if before.VolumeSerialNumber != after.VolumeSerialNumber ||
		before.FileIndexHigh != after.FileIndexHigh ||
		before.FileIndexLow != after.FileIndexLow ||
		before.FileSizeHigh != after.FileSizeHigh ||
		before.FileSizeLow != after.FileSizeLow ||
		before.LastWriteTime != after.LastWriteTime {
		return BlobStamp{}, failure(ErrChecksum, "blob changed during stamp", obj.String(), nil)
	}
	// 恢复 mtime 不会还原 NTFS 的 ChangeTime。旧指纹缺少这一字段时重新验算。
	var basic struct {
		created, accessed, written, changed int64
		attrs, padding                      uint32
	}
	_ = windows.GetFileInformationByHandleEx(windows.Handle(f.Fd()), windows.FileBasicInfo,
		(*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic)))
	return BlobStamp{
		ChangeTime:   basic.changed,
		MD5:          obj.MD5,
		Size:         obj.Size,
		VolumeSerial: before.VolumeSerialNumber,
		IndexHigh:    before.FileIndexHigh,
		IndexLow:     before.FileIndexLow,
		MtimeUnix:    before.LastWriteTime.Nanoseconds(),
		SampleMD5:    hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func (e *Engine) loadStamps() {
	e.stampMu.Lock()
	defer e.stampMu.Unlock()
	if e.stamps == nil {
		e.stamps = map[string]BlobStamp{}
	}
	data, err := readBounded(e.root, blobStampFile, blobStampMaxBytes)
	if err != nil {
		return
	}
	var doc blobStampDoc
	if err := json.Unmarshal(data, &doc); err != nil || doc.Schema != blobStampSchema || len(doc.Entries) > 131072 {
		return
	}
	for key, st := range doc.Entries {
		if validMD5(st.MD5) && st.Size >= 0 && validMD5(st.SampleMD5) && (st.VolumeSerial != 0 || st.IndexHigh != 0 || st.IndexLow != 0) {
			e.stamps[key] = st
		}
	}
}

func (e *Engine) lookupStamp(obj gameres.Object) (BlobStamp, bool) {
	e.stampMu.Lock()
	st, ok := e.stamps[obj.String()]
	e.stampMu.Unlock()
	if !ok || !st.validFor(obj) {
		return BlobStamp{}, false
	}
	return st, true
}

func (e *Engine) recordStamp(obj gameres.Object, st BlobStamp) {
	if !st.validFor(obj) {
		return
	}
	key := obj.String()
	e.stampMu.Lock()
	if e.stamps == nil {
		e.stamps = map[string]BlobStamp{}
	}
	if prev, ok := e.stamps[key]; !ok || prev != st {
		e.stamps[key] = st
		e.stampsDirty = true
	}
	e.stampMu.Unlock()
}

func (e *Engine) deleteStamp(obj gameres.Object) {
	key := obj.String()
	e.stampMu.Lock()
	if _, ok := e.stamps[key]; ok {
		delete(e.stamps, key)
		e.stampsDirty = true
	}
	e.stampMu.Unlock()
}

// flushStampsLocked persists newly recorded stamps when the caller already holds
// e.lease.writer (or no other writer holds it). Stamp persistence is advisory:
// failures never fail an otherwise valid download or verification.
func (e *Engine) flushStampsLocked() {
	e.stampMu.Lock()
	if !e.stampsDirty {
		e.stampMu.Unlock()
		return
	}
	snapshot := make(map[string]BlobStamp, len(e.stamps))
	for k, v := range e.stamps {
		snapshot[k] = v
	}
	e.stampsDirty = false
	e.stampMu.Unlock()

	data, err := json.Marshal(blobStampDoc{Schema: blobStampSchema, Entries: snapshot})
	if err != nil || len(data) > blobStampMaxBytes {
		return
	}
	if err := atomicWrite(e.root, blobStampFile, data); err != nil {
		e.stampMu.Lock()
		e.stampsDirty = true
		e.stampMu.Unlock()
	}
}

func (e *Engine) flushStampsBestEffort() {
	if e.lease == nil || !e.lease.writer.TryLock() {
		return
	}
	defer e.lease.writer.Unlock()
	e.flushStampsLocked()
}

func (e *Engine) stampPublishedBlob(obj gameres.Object) {
	f, err := openSafe(e.root, blobPath(obj), os.O_RDONLY)
	if err != nil {
		return
	}
	st, err := computeBlobStamp(f, obj)
	_ = f.Close()
	if err == nil {
		e.recordStamp(obj, st)
	}
}

// CheckBlobStamp returns the live stamp when obj exists on disk and matches
// its persisted verified NTFS handle+sample stamp, without reading the full
// file. Any miss (absent, unstamped, size/mtime/fileID/sample mismatch)
// returns false so the caller can fall back to full verification.
func (e *Engine) CheckBlobStamp(obj gameres.Object) (BlobStamp, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.closed || !validObject(obj) {
		return BlobStamp{}, false
	}
	recorded, ok := e.lookupStamp(obj)
	if !ok {
		return BlobStamp{}, false
	}
	f, err := openSafe(e.root, blobPath(obj), os.O_RDONLY)
	if err != nil {
		return BlobStamp{}, false
	}
	live, err := computeBlobStamp(f, obj)
	_ = f.Close()
	if err != nil || live != recorded {
		return BlobStamp{}, false
	}
	return live, true
}

// VerifyBlobFast checks a cached blob against its persisted NTFS handle stamp
// and 8 KiB head/tail sample before falling back to full MD5 verification.
// When hit is true, the blob matched its persisted stamp without rehashing.
// When hit is false and err is nil, a full MD5 pass ran (reporting via onRead)
// and recorded a fresh stamp for subsequent checks.
func (e *Engine) VerifyBlobFast(ctx context.Context, obj gameres.Object, onRead func(int64)) (BlobStamp, bool, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.closed {
		return BlobStamp{}, false, failure(ErrLocked, "closed engine", "", nil)
	}
	return e.verifyBlobFastUnlocked(ctx, obj, onRead)
}

func (e *Engine) verifyBlobFastUnlocked(ctx context.Context, obj gameres.Object, onRead func(int64)) (BlobStamp, bool, error) {
	if !validObject(obj) {
		return BlobStamp{}, false, failure(ErrPathUnsafe, "blob identity", "", nil)
	}
	if err := ctx.Err(); err != nil {
		return BlobStamp{}, false, classify("blob verify", obj.String(), err)
	}
	f, err := openSafe(e.root, blobPath(obj), os.O_RDONLY)
	if err != nil {
		return BlobStamp{}, false, err
	}
	defer f.Close()
	live, err := computeBlobStamp(f, obj)
	if err != nil {
		return BlobStamp{}, false, err
	}
	if recorded, ok := e.lookupStamp(obj); ok && recorded == live {
		return live, true, nil
	}
	if blobVerifyTestHook != nil {
		if herr := blobVerifyTestHook(obj); herr != nil {
			return BlobStamp{}, false, herr
		}
	}
	if err := verifyProgress(ctx, f, obj, onRead); err != nil {
		var te *TaskError
		if errors.As(err, &te) && te.Kind == ErrChecksum {
			e.deleteStamp(obj)
		}
		return BlobStamp{}, false, err
	}
	after, err := computeBlobStamp(f, obj)
	if err != nil {
		return BlobStamp{}, false, err
	}
	if after != live {
		return BlobStamp{}, false, failure(ErrChecksum, "blob changed during verify", obj.String(), nil)
	}
	e.recordStamp(obj, after)
	return after, false, nil
}

// VerifyBlobsFast checks a set of candidate blobs using stamp fast-paths first,
// then runs bounded parallel full-MD5 fallback (largest-first) only for blobs
// that exist on disk without a matching stamp.
func (e *Engine) VerifyBlobsFast(ctx context.Context, objects []gameres.Object) (map[gameres.Object]BlobStamp, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.closed {
		return nil, failure(ErrLocked, "closed engine", "", nil)
	}
	result := make(map[gameres.Object]BlobStamp, len(objects))
	seen := make(map[gameres.Object]bool, len(objects))
	var toHash []gameres.Object
	for _, obj := range objects {
		if err := ctx.Err(); err != nil {
			return nil, classify("verify blobs", "", err)
		}
		if seen[obj] || !validObject(obj) {
			continue
		}
		seen[obj] = true
		f, err := openSafe(e.root, blobPath(obj), os.O_RDONLY)
		if err != nil {
			continue
		}
		live, serr := computeBlobStamp(f, obj)
		_ = f.Close()
		if serr != nil {
			continue
		}
		if recorded, ok := e.lookupStamp(obj); ok && recorded == live {
			result[obj] = live
			continue
		}
		toHash = append(toHash, obj)
	}
	if len(toHash) == 0 {
		return result, nil
	}
	if len(toHash) > 2 {
		slices.SortStableFunc(toHash, func(a, b gameres.Object) int {
			return cmp.Compare(b.Size, a.Size)
		})
	}
	workers := blobVerifyWorkerCount(len(toHash))
	jobs := make(chan gameres.Object)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for obj := range jobs {
				if ctx.Err() != nil {
					return
				}
				if st, _, err := e.verifyBlobFastUnlocked(ctx, obj, nil); err == nil {
					mu.Lock()
					result[obj] = st
					mu.Unlock()
				}
			}
		}()
	}
send:
	for _, obj := range toHash {
		select {
		case <-ctx.Done():
			break send
		case jobs <- obj:
		}
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, classify("verify blobs", "", err)
	}
	return result, nil
}

func blobVerifyWorkerCount(n int) int {
	if n <= 1 {
		return 1
	}
	w := runtime.NumCPU() / 2
	if w < 2 {
		w = 2
	}
	if w > 4 {
		w = 4
	}
	if n < w {
		return n
	}
	return w
}

func volumeSerialOfRoot(workRoot string) (uint32, error) {
	p, err := windows.UTF16PtrFromString(workRoot)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return 0, err
	}
	return info.VolumeSerialNumber, nil
}

// AdoptBlob transfers or copies one verified blob from src's cache into e's
// cache without hardlinks. When move is true and both caches live on the same
// NTFS volume, the blob is moved by atomic rename while preserving its verified
// stamp; otherwise it is stream-copied with full MD5 verification. Stamp
// mutations stay in memory until Close (or Run/Recover/Publish) flushes the
// ledger once per batch, avoiding O(N^2) serialization during bulk adoption.
func (e *Engine) AdoptBlob(ctx context.Context, src *Engine, obj gameres.Object, move bool) error {
	if src == nil || src == e {
		return failure(ErrPathUnsafe, "adopt source", obj.String(), nil)
	}
	if !validObject(obj) {
		return failure(ErrPathUnsafe, "adopt identity", "", nil)
	}
	if err := ctx.Err(); err != nil {
		return classify("adopt blob", obj.String(), err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.lease.writer.TryLock() {
		return failure(ErrLocked, "active writer", "lock", nil)
	}
	defer e.lease.writer.Unlock()
	if e.closed {
		return failure(ErrLocked, "closed engine", "", nil)
	}
	// If destination already holds a valid copy of obj, nothing to do.
	if _, _, err := e.verifyBlobFastUnlocked(ctx, obj, nil); err == nil {
		e.removePartialTempBestEffort(obj)
		return nil
	}
	stamp, _, err := src.VerifyBlobFast(ctx, obj, nil)
	if err != nil {
		return err
	}
	if move {
		moved, merr := e.adoptMoveSameVolume(src, obj, stamp)
		if merr != nil {
			return merr
		}
		if moved {
			e.removePartialTempBestEffort(obj)
			return nil
		}
	}
	if err := e.adoptCopyVerified(ctx, src, obj, stamp); err != nil {
		return err
	}
	e.removePartialTempBestEffort(obj)
	return nil
}

func (e *Engine) removePartialTempBestEffort(obj gameres.Object) {
	_ = removeSafe(e.root, partPath(obj))
	_ = removeSafe(e.root, bitmapPath(obj))
	_ = removeSafe(e.root, objectDir(obj))
}

func (e *Engine) adoptMoveSameVolume(src *Engine, obj gameres.Object, stamp BlobStamp) (bool, error) {
	dstVol, err := volumeSerialOfRoot(e.options.WorkRoot)
	if err != nil {
		return false, nil
	}
	srcVol, err := volumeSerialOfRoot(src.options.WorkRoot)
	if err != nil || srcVol != dstVol || srcVol != stamp.VolumeSerial {
		return false, nil
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if !src.lease.writer.TryLock() {
		return false, failure(ErrLocked, "active source writer", "lock", nil)
	}
	defer src.lease.writer.Unlock()
	if src.closed {
		return false, failure(ErrLocked, "closed source engine", "", nil)
	}
	rel := blobPath(obj)
	if err := checkPath(src.root, rel); err != nil {
		return false, err
	}
	if err := checkPath(e.root, rel); err != nil {
		return false, err
	}
	// Re-check live source stamp under source writer lock before rename.
	sf, err := openSafe(src.root, rel, os.O_RDONLY)
	if err != nil {
		return false, err
	}
	live, err := computeBlobStamp(sf, obj)
	_ = sf.Close()
	if err != nil || live != stamp {
		return false, failure(ErrChecksum, "adopt source changed", obj.String(), err)
	}
	// Remove any stale corrupt blob at destination before rename.
	_ = removeSafe(e.root, rel)
	srcAbs := filepath.Join(src.options.WorkRoot, filepath.FromSlash(rel))
	dstAbs := filepath.Join(e.options.WorkRoot, filepath.FromSlash(rel))
	if err := os.Rename(srcAbs, dstAbs); err != nil {
		return false, classify("adopt rename", rel, err)
	}
	df, err := openSafe(e.root, rel, os.O_RDONLY)
	if err != nil {
		return false, err
	}
	after, err := computeBlobStamp(df, obj)
	_ = df.Close()
	// 受控的同卷重命名会更新 ChangeTime，其余文件身份仍须完全一致。
	stamp.ChangeTime = after.ChangeTime
	if err != nil || after != stamp {
		return false, failure(ErrChecksum, "adopt verify after rename", obj.String(), err)
	}
	e.recordStamp(obj, after)
	src.deleteStamp(obj)
	return true, nil
}

func (e *Engine) adoptCopyVerified(ctx context.Context, src *Engine, obj gameres.Object, stamp BlobStamp) error {
	src.mu.RLock()
	if src.closed {
		src.mu.RUnlock()
		return failure(ErrLocked, "closed source engine", "", nil)
	}
	sf, err := openSafe(src.root, blobPath(obj), os.O_RDONLY)
	src.mu.RUnlock()
	if err != nil {
		return err
	}
	defer sf.Close()
	live, err := computeBlobStamp(sf, obj)
	if err != nil || live != stamp {
		return failure(ErrChecksum, "adopt copy source changed", obj.String(), err)
	}
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	tmpRel := "cache/tmp/adopt-" + hex.EncodeToString(nonce[:]) + ".tmp"
	df, err := openSafe(e.root, tmpRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return err
	}
	defer removeSafe(e.root, tmpRel)
	h := md5.New()
	ptr := buffers.Get().(*[]byte)
	buf := *ptr
	defer buffers.Put(ptr)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			_ = df.Close()
			return classify("adopt copy", obj.String(), err)
		}
		n, rerr := sf.Read(buf)
		if n > 0 {
			w, werr := df.Write(buf[:n])
			if werr != nil {
				_ = df.Close()
				return classify("adopt write", obj.String(), werr)
			}
			if w != n {
				_ = df.Close()
				return classify("adopt write", obj.String(), io.ErrShortWrite)
			}
			h.Write(buf[:n])
			written += int64(n)
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			_ = df.Close()
			return classify("adopt read", obj.String(), rerr)
		}
	}
	if err := df.Sync(); err != nil {
		_ = df.Close()
		return classify("adopt sync", obj.String(), err)
	}
	if err := df.Close(); err != nil {
		return classify("adopt close", obj.String(), err)
	}
	if written != obj.Size || hex.EncodeToString(h.Sum(nil)) != obj.MD5 {
		return failure(ErrChecksum, "adopt copy MD5", obj.String(), nil)
	}
	if err := e.publish(ctx, obj, tmpRel, false, true); err != nil {
		return err
	}
	return nil
}
