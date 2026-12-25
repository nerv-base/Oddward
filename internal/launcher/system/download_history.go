// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/nerv-base/Oddward/internal/gamedl"
)

const historyFile = "windows-v2.json"
const historyLimit = 96 << 10

// 与旧版严格读取的 profile.json 分开，两个档案共享写锁，合计最多 128 KiB。
type patchObservation struct {
	Workers           int
	Overlap           bool
	Rate, Network     int64
	CPU, Private, RSS uint64
	WriteNS, At       int64
	Bytes             int64                `json:",omitempty"`
	Growth            uint64               `json:",omitempty"`
	Sustained         bool                 `json:",omitempty"`
	Mirror            *gamedl.MirrorTiming `json:",omitempty"`
	PendingNS         int64                `json:",omitempty"`
	ReadBytes         int64                `json:",omitempty"`
	SyncNS            int64                `json:",omitempty"`
}

type patchHistory []patchObservation

type historyEntry struct {
	Key     string
	Samples patchHistory
}

type deviceHistory struct {
	Version int
	Entries []historyEntry
}

func patchHistoryKey(p *downloadPlan) string {
	src, err := downloadPerfVolumeKey(p.root)
	if err != nil {
		return ""
	}
	dest, err := downloadPerfVolumeKey(p.engineRoot())
	if err != nil {
		return ""
	}
	// 记录拓扑关系，不记录物理盘编号。CPU 配额、内存档位或算法改变时重新学习。
	topology := "same"
	if src != dest {
		topology = patchVolumeRelation(p.root, p.engineRoot())
	}
	ram := samplePatchPressure().total >> 30
	hash := sha256.Sum256([]byte("lanes2:" + src + dest + topology + strconv.Itoa(runtime.GOMAXPROCS(0)) + ":" + strconv.FormatUint(ram, 10)))
	return hex.EncodeToString(hash[:])
}

func (b *GameDownloadBackend) rebuildRates(root string, background bool) [4]int64 {
	var rates [4]int64
	key := patchHistoryKey(&downloadPlan{root: root, workRoot: root})
	if b.StateRoot == "" || key == "" {
		return rates
	}
	h := readPatchHistory(b.StateRoot, key)
	s := samplePatchPressure()
	cpu, now := runtime.GOMAXPROCS(0), time.Now()
	limit := min(4, max(1, cpu/2))
	if background {
		limit = min(limit, 2)
	}
	if s.battery || s.total == 0 {
		limit = 1
	}
	for n := 1; n <= limit; n++ {
		if !h.permits(n, false, now, patchMemoryBudget(s), cpu) {
			break
		}
		rate := h.estimate(n, false, now)
		if rate == 0 {
			rate = h.estimate(n, true, now)
		}
		if rate == 0 || n > 1 && rate*100 < rates[n-2]*112 {
			break
		}
		rates[n-1] = rate
	}
	return rates
}

// 校验与重建的每字节成本不同，各自学习，不借用另一种工作的并发曲线。
func verifyHistoryKey(p *downloadPlan) string {
	return operationHistoryKey("verify", p)
}

func operationHistoryKey(operation string, p *downloadPlan) string {
	volumes := patchHistoryKey(p)
	if volumes == "" {
		return ""
	}
	hash := sha256.Sum256([]byte(operation + ":" + volumes))
	return hex.EncodeToString(hash[:])
}

func loadHistory(root *os.Root) (deviceHistory, error) {
	empty := deviceHistory{Version: 2}
	data, err := readPerfData(root, historyFile, historyLimit)
	if err != nil || data == nil {
		return empty, err
	}
	var h deviceHistory
	if json.Unmarshal(data, &h) != nil || h.Version != 2 || len(h.Entries) > 8 {
		return empty, ErrPerfProfile
	}
	// 只接受本版本的规范编码，同时排除重名、未知字段与空值替代。
	canonical, err := json.Marshal(h)
	if err != nil || !bytes.Equal(canonical, data) {
		return empty, ErrPerfProfile
	}
	seen := map[string]bool{}
	for _, v := range h.Entries {
		if !validPerfKey(v.Key) || seen[v.Key] || len(v.Samples) > 48 {
			return empty, ErrPerfProfile
		}
		seen[v.Key] = true
		for _, s := range v.Samples {
			if !s.valid() {
				return empty, ErrPerfProfile
			}
		}
	}
	return h, nil
}

func (s patchObservation) valid() bool {
	if s.PendingNS < 0 || s.PendingNS > int64(10*time.Minute) || s.Bytes > 1<<60 || s.ReadBytes < 0 || s.ReadBytes > 1<<60 || s.SyncNS < 0 {
		return false
	}
	if m := s.Mirror; m != nil && (m.Bytes < 0 || m.Busy <= 0 || m.Headers < 0 || m.Requests == 0 || m.Failures > m.Requests || m.Timeouts > m.Requests || m.Ranges > m.Requests) {
		return false
	}
	if s.Workers < 1 || s.Workers > 4 || s.Rate <= 0 || !validPerfRate(s.Rate) || !validPerfRate(s.Network) || s.At <= 0 || s.WriteNS < 0 || s.Bytes < 0 {
		return false
	}
	return true
}

func readPatchHistory(stateRoot, key string) patchHistory {
	dir := filepath.Join(stateRoot, "download-perf")
	if _, err := downloadDirectory(dir, false); err != nil {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	h, err := loadHistory(root)
	if err != nil {
		return nil
	}
	for _, v := range h.Entries {
		if v.Key == key {
			return slices.DeleteFunc(v.Samples, func(s patchObservation) bool { return s.PendingNS != 0 })
		}
	}
	return nil
}

func savePatchHistory(ctx context.Context, stateRoot, key string, samples patchHistory) error {
	if len(samples) == 0 {
		return nil
	}
	if !validPerfKey(key) {
		return ErrPerfProfile
	}
	return withPerfLock(ctx, stateRoot, func(root *os.Root) error {
		h, err := loadHistory(root)
		if err != nil {
			return err
		}
		next := historyEntry{Key: key}
		for i, v := range h.Entries {
			if v.Key == key {
				next.Samples = v.Samples
				h.Entries = slices.Delete(h.Entries, i, i+1)
				break
			}
		}
		for _, s := range samples {
			if !s.valid() {
				return ErrPerfProfile
			}
			next.Samples = next.Samples.mergeWindow(s)
		}
		next.Samples = next.Samples[max(0, len(next.Samples)-48):]
		h.Entries = append(h.Entries, next)
		h.Entries = h.Entries[max(0, len(h.Entries)-8):]
		data, err := json.Marshal(h)
		for err == nil && len(data) > historyLimit && len(h.Entries) > 1 {
			h.Entries = h.Entries[1:]
			data, err = json.Marshal(h)
		}
		if err != nil || len(data) > historyLimit {
			return ErrPerfProfile
		}
		return replacePerfData(ctx, root, stateRoot, historyFile, data)
	})
}

// 在同一把跨进程锁内合并短任务，只保留每档最近一天的一个待定片段。
func (h patchHistory) mergeWindow(s patchObservation) patchHistory {
	if s.PendingNS == 0 {
		return append(h, s)
	}
	for i, prev := range h {
		if prev.PendingNS == 0 || prev.Workers != s.Workers || prev.Overlap != s.Overlap {
			continue
		}
		h = slices.Delete(h, i, i+1)
		if s.At < prev.At || s.At-prev.At > 86400 {
			break
		}
		total := s.PendingNS + prev.PendingNS
		s.Network = int64((float64(s.Network)*float64(s.PendingNS) + float64(prev.Network)*float64(prev.PendingNS)) / float64(total))
		s.PendingNS = total
		s.Bytes += prev.Bytes
		s.CPU += prev.CPU
		s.RSS = max(s.RSS, prev.RSS)
		s.Private = max(s.Private, prev.Private)
		s.Growth = max(s.Growth, prev.Growth)
		s.WriteNS = max(s.WriteNS, prev.WriteNS)
		s.Rate = int64(float64(s.Bytes) / time.Duration(total).Seconds())
		break
	}
	if !s.valid() {
		return h
	}
	if s.PendingNS >= int64(2*time.Second) && s.Bytes >= 64<<20 {
		s.PendingNS = 0
	}
	return append(h, s)
}

// 最近五个稳定窗口取中位数。重叠时网络环境变化快，缩短有效期。
func (h patchHistory) estimate(workers int, overlap bool, now time.Time) int64 {
	return h.windowRate(workers, overlap, now, false)
}

func (h patchHistory) windowRate(workers int, overlap bool, now time.Time, sustainedOnly bool) int64 {
	var rates [5]int64
	count := 0
	var smooth int64
	ttl := 30 * 24 * time.Hour
	if overlap {
		ttl = 7 * 24 * time.Hour
	}
	for i := len(h) - 1; i >= 0 && count < len(rates); i-- {
		sample := h[i]
		age := now.Sub(time.Unix(sample.At, 0))
		if sample.Workers == workers && sample.Overlap == overlap && age >= 0 && age <= ttl && (!sustainedOnly || sample.Sustained) {
			rates[count] = sample.Rate
			count++
		}
	}
	if count < 3 {
		return 0
	}
	smooth = rates[count-1]
	for i := count - 2; i >= 0; i-- {
		smooth = perfEMA(smooth, rates[i])
	}
	slices.Sort(rates[:count])
	median := rates[count/2]
	if rates[count-1]-rates[0] > median/2 {
		return 0
	}
	return (median*3 + smooth) / 4
}

// 只采纳近期相同工作档位的重复压力。以进程 CPU 时间（100 ns）和
// 产出字节推算用核数，增长量只会收紧预算，不会抵扣下载缓冲。
func (h patchHistory) permits(workers int, overlap bool, now time.Time, budget uint64, cores int) bool {
	if budget < uint64(32+16*workers)<<20 {
		return false
	}
	count, pressure := 0, 0
	for i := len(h) - 1; i >= 0 && count < 5; i-- {
		s := h[i]
		age := now.Sub(time.Unix(s.At, 0))
		if s.Workers != workers || s.Overlap != overlap || age < 0 || age > 7*24*time.Hour {
			continue
		}
		count++
		cpuHeavy := cores > 0 && s.Bytes > 0 && float64(s.CPU)*float64(s.Rate) > float64(s.Bytes)*float64(cores)*9e6
		if cpuHeavy || s.Growth > budget-(32<<20) {
			pressure++
		}
	}
	return pressure < 3
}

func (h patchHistory) avoid(current, next int, overlap bool, now time.Time) bool {
	low, high := h.estimate(current, overlap, now), h.estimate(next, overlap, now)
	return high > 0 && low > 0 && high*100 <= low*105
}

func mirrorKey(index int) string {
	hash := sha256.Sum256([]byte("network:" + officialDownloadRoots[index]))
	return hex.EncodeToString(hash[:])
}

// 节点吞吐按该节点各连接的总时间计量，合计有效速度使用整轮活跃时间并集。
func recordMirrors(ctx context.Context, root string, reversed bool, timings gamedl.TransferTimings, sample PerfSample, now time.Time) {
	if timings.Mirrors == nil || sample.NetworkDuration < 5*time.Second {
		return
	}
	for i, m := range timings.Mirrors[:len(officialDownloadRoots)] {
		if m.Busy <= 0 || m.Requests == 0 || m.Bytes < 16<<20 && m.Failures < 3 {
			continue
		}
		index := i
		if reversed {
			index = 1 - i
		}
		rate := int64(float64(m.Bytes) / m.Busy.Seconds())
		if !validPerfRate(rate) {
			continue
		}
		obs := patchObservation{Workers: 1, Rate: max(1, rate), Network: int64(float64(sample.NetworkBytes) / sample.NetworkDuration.Seconds()), At: now.Unix(), Mirror: &m}
		_ = savePatchHistory(ctx, root, mirrorKey(index), patchHistory{obs})
	}
}

// 只在两个官方节点间调整首次尝试的顺序，保留下载器的条件请求与重试规则。
func preferAlternateMirror(root string, now time.Time) bool {
	var rates [2]int64
	for i := range rates {
		h := readPatchHistory(root, mirrorKey(i))
		var recent [5]int64
		count := 0
		for j := len(h) - 1; j >= 0 && count < len(recent); j-- {
			s := h[j]
			age := now.Sub(time.Unix(s.At, 0))
			m := s.Mirror
			if m == nil || age < 0 || age > 48*time.Hour {
				continue
			}
			// 估算一次普通分块请求的代价，失败和顺序回退单独计为低置信度。
			if m.Ranges > 0 && m.Failures <= m.Requests/10 && m.Timeouts == 0 {
				latency := m.Headers.Seconds() / float64(m.Requests)
				recent[count] = int64(float64(8<<20) / (latency + float64(8<<20)/float64(s.Rate)))
			}
			count++
		}
		if count < 3 {
			return false
		}
		slices.Sort(recent[:count])
		rates[i] = recent[count/2]
	}
	return rates[1] > 0 && rates[1]*100 >= rates[0]*112
}
