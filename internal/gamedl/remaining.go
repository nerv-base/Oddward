// SPDX-License-Identifier: GPL-3.0-or-later
package gamedl

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"sync"

	"github.com/nerv-base/Oddward/internal/gameres"
)

// Remaining conservatively counts bytes that are not in verified cache blobs or
// CRC-checked durable partial chunks. It uses persisted NTFS handle+sample
// stamps on the fast path and bounded parallel fallback only for unstamped
// blobs on disk. It does not repair state or use HTTP.
func (e *Engine) Remaining(ctx context.Context, transfers []Transfer) (int64, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.closed {
		return 0, failure(ErrLocked, "closed engine", "", nil)
	}
	type blobCheck struct {
		verified bool
		err      error
	}
	checks := make([]blobCheck, len(transfers))
	var toHash []int
	for i, tr := range transfers {
		if err := ctx.Err(); err != nil {
			return 0, classify("remaining", "", err)
		}
		if err := validateTransfer(tr); err != nil {
			return 0, err
		}
		f, err := openSafe(e.root, blobPath(tr.Object), os.O_RDONLY)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				var te *TaskError
				if !errors.As(err, &te) || te.Kind != ErrChecksum {
					return 0, err
				}
			}
			checks[i].err = err
			continue
		}
		live, serr := computeBlobStamp(f, tr.Object)
		_ = f.Close()
		if serr != nil {
			var te *TaskError
			if !errors.As(serr, &te) || te.Kind != ErrChecksum {
				return 0, serr
			}
			checks[i].err = serr
			continue
		}
		if recorded, ok := e.lookupStamp(tr.Object); ok && recorded == live {
			checks[i].verified = true
			continue
		}
		toHash = append(toHash, i)
	}
	if len(toHash) > 0 {
		if len(toHash) > 2 {
			slices.SortStableFunc(toHash, func(a, b int) int {
				return cmp.Compare(transfers[b].Object.Size, transfers[a].Object.Size)
			})
		}
		workers := blobVerifyWorkerCount(len(toHash))
		hctx, hcancel := context.WithCancel(ctx)
		defer hcancel()
		jobs := make(chan int)
		var wg sync.WaitGroup
		var firstFatal error
		var fatalOnce sync.Once
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					if hctx.Err() != nil {
						return
					}
					_, _, herr := e.verifyBlobFastUnlocked(hctx, transfers[idx].Object, nil)
					if herr == nil {
						checks[idx].verified = true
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
	send:
		for _, idx := range toHash {
			select {
			case <-hctx.Done():
				break send
			case jobs <- idx:
			}
		}
		close(jobs)
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return 0, classify("remaining", "", err)
		}
		if firstFatal != nil {
			return 0, firstFatal
		}
	}
	var remaining int64
	for i, tr := range transfers {
		if err := ctx.Err(); err != nil {
			return 0, classify("remaining", "", err)
		}
		if checks[i].verified {
			continue
		}
		err := checks[i].err
		var te *TaskError
		if !errors.Is(err, os.ErrNotExist) && (!errors.As(err, &te) || te.Kind != ErrChecksum) {
			return 0, err
		}
		remaining += tr.Object.Size
		done, err := e.partialBytes(tr)
		if err != nil {
			return 0, err
		}
		remaining -= done
	}
	return remaining, nil
}

func (e *Engine) partialBytes(tr Transfer) (int64, error) {
	var te *TaskError
	chunk := tr.ChunkSize
	if chunk == 0 {
		chunk = e.options.Parameters.ChunkSize
	}
	part, err := openSafe(e.root, partPath(tr.Object), os.O_RDONLY)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	info, err := part.Stat()
	part.Close()
	if err != nil {
		return 0, err
	}
	if info.Size() != tr.Object.Size {
		return 0, nil
	}
	data, err := readBounded(e.root, bitmapPath(tr.Object), 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		if errors.As(err, &te) && te.Kind == ErrRecoveryRequired {
			return 0, nil
		}
		return 0, err
	}
	bm := newBitmap(tr.Object, chunk)
	if bm.restore(data) {
		return bm.downloaded(), nil
	}

	return 0, nil
}

// PartialBytes 只对现有断点读取位图。部分字节用于估算，不构成可信输入。
func (e *Engine) PartialBytes(ctx context.Context, candidates map[gameres.Object]bool) map[gameres.Object]int64 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.closed || len(candidates) == 0 {
		return nil
	}
	dir, err := e.root.Open("cache/tmp")
	if err != nil {
		return nil
	}
	defer dir.Close()
	entries, err := dir.ReadDir(4096)
	if len(entries) == 0 || err != nil && !errors.Is(err, io.EOF) {
		return nil
	}
	exists := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			exists["cache/tmp/"+entry.Name()] = true
		}
	}
	out := map[gameres.Object]int64{}
	for id := range candidates {
		if ctx.Err() != nil {
			return nil
		}
		if !validObject(id) || !exists[objectDir(id)] {
			continue
		}
		if n, err := e.partialBytes(Transfer{Object: id}); err == nil && n > 0 {
			out[id] = n
		}
	}
	return out
}
