// SPDX-License-Identifier: GPL-3.0-or-later
package gamepatch

import (
	"context"
	"io"
	"os"
	"slices"
	"time"
)

// IOStats records concrete file bytes read and written during rebuild, including
// whole-file identity verification and buffered patch reads. It excludes metadata
// operations, filesystem allocation, and publication links.
type IOStats struct {
	ReadBytes, WrittenBytes int64
	SourceVerifiedBytes     int64 // Whole source reads for successfully verified chain inputs.
	WriteP95, SyncP95       time.Duration
	Writes, Syncs           int
	writes                  [64]time.Duration
}

// ApplyChainMeasured has the ApplyChain ownership contract and additionally
// returns actual I/O performed, including bytes transferred before any failure.
func ApplyChainMeasured(ctx context.Context, steps []Step, workdir string, report func(step int, written, total int64)) (output string, stats IOStats, result error) {
	output, result = applyChain(ctx, steps, workdir, report, &stats)
	// 只在链结束时排序最近的写入样本。每步同步一次，最多四步，其 P95 即最大值。
	if count := min(stats.Writes, len(stats.writes)); count > 0 {
		slices.Sort(stats.writes[:count])
		stats.WriteP95 = stats.writes[(count*95-1)/100]
	}
	return output, stats, result
}

type readableFile interface {
	io.ReaderAt
	Stat() (os.FileInfo, error)
}

type measuredFile struct {
	*os.File
	stats *IOStats
}

func (f measuredFile) ReadAt(p []byte, offset int64) (int, error) {
	n, err := f.File.ReadAt(p, offset)
	if f.stats != nil {
		f.stats.ReadBytes += int64(n)
	}
	return n, err
}
func (f measuredFile) Write(p []byte) (int, error) {
	if f.stats == nil {
		return f.File.Write(p)
	}
	start := time.Now()
	n, err := f.File.Write(p)
	f.stats.writes[f.stats.Writes%len(f.stats.writes)] = time.Since(start)
	f.stats.Writes++
	f.stats.WrittenBytes += int64(n)
	return n, err
}

func (f measuredFile) Sync() error {
	if f.stats == nil {
		return f.File.Sync()
	}
	start := time.Now()
	err := f.File.Sync()
	f.stats.SyncP95 = max(f.stats.SyncP95, time.Since(start))
	f.stats.Syncs++
	return err
}
