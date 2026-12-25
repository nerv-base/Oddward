// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"errors"
	"time"
)

var errPatchMemory = errors.New("重建可用内存不足")

// 采样不可用时沿用单槽保守策略；已知余量不足时连单槽也暂缓。
func (s patchPressure) criticalMemory() bool {
	return s.total != 0 && min(s.available, s.commit) < 64<<20
}

type patchStorage uint8

const (
	patchConservative patchStorage = iota
	patchSolidState
	patchNVMe
)

type patchPressure struct {
	rss, private, faults, processCPU uint64
	heap, allocated, cycles          uint64
	networkBytes, remaining          int64
	writeP95                         time.Duration
	battery                          bool
	failures                         uint64
	total, available, commit         uint64
	idle, cpu                        uint64
}

type patchControl struct {
	slots, network, ceiling int
	active                  int
	cores                   int
	workLeft                int64
	limited, changed        bool
	rolling                 bool
	deferredFull            bool
	space                   *patchReservation
	background              bool
	last                    time.Time
	bytes, rate             int64
	prior                   patchPressure
	cooldown, flat          int
	slowdowns               [5]uint8
	netRate                 int64
	history                 patchHistory
	observations            []patchObservation
	measured                time.Time
	measuredBytes           int64
	measuredPressure        patchPressure
	windows                 [2][5]patchWindow
	continuous              time.Duration
}

type patchWindow struct {
	elapsed                   time.Duration
	bytes, network            int64
	cpu, private, growth, rss uint64
	write                     time.Duration
}

// 按实际在途数切分工作区间，空队列不计时。进出槽位与两秒采样共用同一游标。
func (c *patchControl) measure(now time.Time, n int64, s patchPressure, workers int, valid bool) {
	if c.measured.IsZero() {
		c.measured, c.measuredBytes, c.measuredPressure = c.last, c.bytes, c.prior
	}
	if now.Before(c.measured) {
		return
	}
	dt, delta, prev := now.Sub(c.measured), n-c.measuredBytes, c.measuredPressure
	c.measured, c.measuredBytes, c.measuredPressure = now, n, s
	if !valid || workers == 0 || dt <= 0 || dt > 10*time.Second || delta < 0 || c.limited || s.battery || s.total == 0 || s.failures != prev.failures || c.cooldown > 0 || len(c.observations) >= 64 {
		return
	}
	network := max(0, s.networkBytes-prev.networkBytes)
	group := 0
	if network > 0 {
		group = 1
	}
	w := &c.windows[group][workers]
	w.elapsed += dt
	w.bytes += delta
	w.network += network
	w.cpu += s.processCPU - min(s.processCPU, prev.processCPU)
	w.private = max(w.private, s.private)
	w.growth = max(w.growth, s.private-min(s.private, prev.private))
	w.rss = max(w.rss, s.rss)
	w.write = max(w.write, s.writeP95)
	if w.elapsed < 2*time.Second || w.bytes < 64<<20 {
		return
	}
	c.recordWindow(w, workers, group == 1, now, 0)
	*w = patchWindow{}
}

func (c *patchControl) recordWindow(w *patchWindow, workers int, overlap bool, now time.Time, pending int64) {
	rate := int64(float64(w.bytes) / w.elapsed.Seconds())
	if validPerfRate(rate) && rate > 0 {
		c.observations = append(c.observations, patchObservation{
			Workers: workers, Overlap: overlap, Rate: rate, Network: int64(float64(w.network) / w.elapsed.Seconds()), PendingNS: pending,
			CPU: w.cpu, Private: w.private, RSS: w.rss, WriteNS: int64(w.write), At: now.Unix(),
			Bytes: w.bytes, Growth: w.growth, Sustained: c.continuous >= 30*time.Second,
		})
	}
}

func (c *patchControl) checkpoint(ctx context.Context, root, key string) {
	for i := range c.windows {
		for workers := 1; workers <= 4; workers++ {
			w := &c.windows[i][workers]
			if w.bytes >= 1<<20 && w.elapsed >= 50*time.Millisecond && w.elapsed <= 10*time.Minute {
				c.recordWindow(w, workers, i == 1, time.Now(), int64(w.elapsed))
			}
		}
	}
	_ = savePatchHistory(ctx, root, key, c.observations)
}

func (c *patchControl) init(background bool) {
	c.slots, c.network, c.ceiling = 1, 4, 4
	c.background = background
	if background {
		c.ceiling = 2
	}
}
func (c *patchControl) due(now time.Time) bool { return now.Sub(c.last) >= 2*time.Second }

// 只改变下一次准入。内存预算覆盖下载缓冲和解码缓冲，未知采样时保留单槽。
func (c *patchControl) update(now time.Time, n int64, queued int, s patchPressure) {
	if !c.due(now) || n < c.bytes {
		return
	}
	elapsed := now.Sub(c.last)
	delta := n - c.bytes
	rate := int64(float64(delta) / elapsed.Seconds())
	old, prev := c.rate, c.prior
	budget := patchMemoryBudget(s)
	if prev.private > 0 && s.private > prev.private && s.private-prev.private > budget/2 && s.faults > prev.faults+4096 {
		budget /= 2
	}
	if s.cycles > prev.cycles+1 && s.heap > prev.heap && s.allocated > prev.allocated+budget {
		budget /= 2
	}
	busy := prev.cpu > 0 && s.cpu > prev.cpu && s.idle >= prev.idle && (s.idle-prev.idle)*10 < s.cpu-prev.cpu
	idle := prev.cpu > 0 && s.cpu > prev.cpu && s.idle >= prev.idle && (s.idle-prev.idle)*2 >= s.cpu-prev.cpu
	netRate := int64(float64(s.networkBytes-prev.networkBytes) / elapsed.Seconds())
	diskSlow := s.writeP95 > 2*time.Millisecond && s.writeP95 > prev.writeP95+prev.writeP95/4 && prev.writeP95 > 0
	severe := s.writeP95 >= 32*time.Millisecond && netRate*2 < c.netRate
	congested := netRate > 0 && c.netRate > 0 && netRate*100 < c.netRate*85 && diskSlow
	c.netRate = netRate
	workers := c.active
	if workers == 0 {
		workers = c.slots
	}
	canProbe := !c.changed && !congested && !diskSlow && s.writeP95 <= 5*time.Millisecond &&
		budget >= 64<<20 && workers == c.slots && elapsed <= 10*time.Second && s.failures == prev.failures
	stable := canProbe && !c.limited
	c.continuous += elapsed
	c.measure(now, n, s, workers, stable && !busy)
	c.last, c.bytes, c.rate, c.prior = now, n, rate, s
	c.changed = false
	switch {
	case budget < 64<<20:
		c.slots, c.network, c.cooldown = 1, 1, 2
	case s.total == 0 || s.battery || c.background && !idle:
		c.slots = 1
	case budget < uint64(32+16*c.slots)<<20:
		c.slots, c.cooldown = int(budget>>20-32)/16, 2
	case congested && severe:
		c.slots, c.cooldown, c.flat = max(1, c.slots/2), 2, 0
	case busy || congested || stable && c.slots > 1 && old > 0 && rate*10 < old*9:
		// 只对没有外部压力、并发稳定且持续积压的降速计数。
		// 同一档两次出现负收益后，本任务不再重复探测该档。
		if stable && !busy && queued > 0 && c.slots > 1 && s.failures == prev.failures && c.cooldown == 0 {
			c.slowdowns[c.slots]++
			if c.slowdowns[c.slots] >= 2 {
				c.ceiling = min(c.ceiling, c.slots-1)
			}
		}
		c.slots = max(1, c.slots-1)
		c.cooldown, c.flat = 2, 0
	case c.cooldown > 0:
		c.cooldown--
	case c.network < 4:
		c.network++
	case !canProbe || queued == 0 || c.slots >= c.ceiling || !c.history.permits(c.slots+1, netRate > 0, now, budget, c.cores):
		return
	case netRate > 0 && (c.workLeft <= 0 || rate > 0 && float64(s.remaining)/float64(netRate) >= float64(c.workLeft)/float64(rate)):
		// 当前解码速度足以在网络完成前处理积压，额外并发不会缩短尾段。
		return
	case c.avoidExpansion(netRate > 0, now):
		c.ceiling = c.slots
	// 单槽期间的平稳吞吐不能说明第二槽没有收益；有积压时先试一次。
	case rate > 0 && (c.slots == 1 || old == 0 || rate*100 >= old*112):
		c.slots++
		c.flat = 0
	case rate*100 < old*105:
		c.flat++
		if c.flat >= 2 {
			c.ceiling = c.slots
		}
	}
}

// 长批次优先采用持续写入后的稳定速度，短批次不被较久以前的降速拖累。
func (c *patchControl) predictedRate(workers int, overlap bool, now time.Time) int64 {
	rate := c.history.estimate(workers, overlap, now)
	if c.continuous >= 30*time.Second || c.workLeft > 0 && c.workLeft >= rate*30 {
		if sustained := c.history.windowRate(workers, overlap, now, true); sustained > 0 {
			return sustained
		}
	}
	return rate
}

func (c *patchControl) avoidExpansion(overlap bool, now time.Time) bool {
	low := c.predictedRate(c.slots, overlap, now)
	high := c.predictedRate(c.slots+1, overlap, now)
	return high > 0 && low > 0 && high*100 <= low*105
}

func patchMemoryBudget(s patchPressure) uint64 {
	budget := uint64(96 << 20)
	switch {
	case s.total >= 64<<30:
		budget = 512 << 20
	case s.total >= 32<<30:
		budget = 384 << 20
	case s.total >= 16<<30:
		budget = 192 << 20
	}
	return min(budget, s.available/8, s.commit/8)
}

// 短任务可能在首个两秒窗口前就结束。仅对无寻道惩罚的卷或已测得收益的档位
// 提高初始准入，仍受并发上限、电源、内存和近期退化样本约束。
func (c *patchControl) startSlots(now time.Time, s patchPressure, cores int, storage patchStorage) int {
	if c.background || c.ceiling <= 1 || s.total == 0 || s.battery || cores < 4 || s.writeP95 > 5*time.Millisecond {
		return 1
	}
	budget := patchMemoryBudget(s)
	overlap := s.remaining > 0
	// 已缓存的短批次通常等不到两秒调档。只在已验证的 NVMe 场景
	// 放宽无历史时的上限，实际启动数仍由就绪依赖和空间预留决定。
	initial := 1
	if storage >= patchSolidState {
		initial = 2
	}
	if storage == patchNVMe && !overlap && c.workLeft >= 64<<20 && c.workLeft <= 1<<30 && cores >= 8 && s.failures == 0 {
		initial = 4
	}
	slots := 1
	var lastRate int64
	for next := 2; next <= min(c.ceiling, cores/2); next++ {
		if !c.history.permits(next, overlap, now, budget, cores) {
			break
		}
		prevRate := c.predictedRate(next-1, overlap, now)
		lastRate = max(lastRate, prevRate)
		rate := c.predictedRate(next, overlap, now)
		if next > initial && (prevRate == 0 || rate == 0) {
			break
		}
		if rate > 0 && rate*100 < lastRate*112 {
			break
		}
		slots = next
	}
	return slots
}
