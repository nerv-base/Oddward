// SPDX-License-Identifier: GPL-3.0-or-later

package gameres

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
)

// 可执行文件留到正式核对后处理，规划和执行共用同一资格判断。
func (t Target) CanPrebuild() bool {
	ext := strings.ToLower(filepath.Ext(t.Path))
	return t.Action == ActionPatch && t.Route != nil && ext != ".exe" && ext != ".dll"
}

// PrebuildPeak 模拟先收齐补丁，再串行重建，最后下载剩余完整文件。
// 仅计入本次新增的独占补丁可释放量。实际删除失败或新增引用必须重新检查可用空间。
func (p Plan) PrebuildPeak(local Local, avail AvailabilitySnapshot) int64 {
	refs := map[Object]int{}
	var early, late []Target
	for _, t := range p.Targets {
		refs[Object{MD5: t.MD5, Size: t.Size}]++
		if t.Action != ActionPatch || t.Route == nil {
			continue
		}
		for _, step := range t.Route.Steps {
			refs[step.Blob]++
			refs[step.Old]++
		}
		if t.CanPrebuild() {
			early = append(early, t)
		} else {
			late = append(late, t)
		}
	}
	slices.SortStableFunc(early, func(a, b Target) int { return cmp.Compare(b.Route.PatchBytes, a.Route.PatchBytes) })
	used, peak := p.PatchBytes, p.DownloadBytes
	for _, t := range early {
		peak = max(peak, used+patchWorkingBytes(*t.Route))
		used += t.Size
		for _, step := range t.Route.Steps {
			if refs[step.Blob] == 1 && !isCached(local, step.Blob) {
				used -= step.Blob.Size - avail.partial(step.Blob)
			}
		}
	}
	used += p.DownloadBytes - p.PatchBytes
	for _, t := range late {
		peak = max(peak, used+patchWorkingBytes(*t.Route))
		used += t.Size
	}
	seen := map[Object]bool{}
	for _, t := range p.Targets {
		if t.Action == ActionReuseInstalled || t.Action == ActionPatch {
			continue
		}
		id := Object{MD5: t.MD5, Size: t.Size}
		if seen[id] {
			used += t.Size
		}
		seen[id] = true
	}
	return max(peak, used)
}

func (a AvailabilitySnapshot) partial(id Object) int64 {
	n := a.PartialBytes[id]
	if n < 0 || n > id.Size {
		return 0
	}
	return n
}

type schedulePair struct{ lean, fastest candidate }

type scheduleCost struct {
	seconds         float64
	network, writes int64
}

// 网络按链的依赖顺序估算就绪时间，独立全量传输可与重建重叠。
// 有同设备历史时逐档模拟独立链，单链始终受单槽速率约束。重复目标最后才复制。
func estimateSchedule(selected []candidate, local Local, a AvailabilitySnapshot, b BudgetInput) scheduleCost {
	var cost scheduleCost
	var commit float64
	var lanes [4][4]float64
	var full int64
	inputs, outputs := map[Object]bool{}, map[Object]bool{}
	for _, c := range selected {
		t := c.target
		if t.Action == ActionReuseInstalled {
			continue
		}
		id := Object{MD5: t.MD5, Size: t.Size}
		if outputs[id] {
			cost.writes += id.Size
			commit += estimateSeconds(0, 2*id.Size, 0, b)
			continue
		}
		outputs[id] = true
		switch t.Action {
		case ActionFull:
			full += c.cost.network
		case ActionPatch:
			for _, s := range t.Route.Steps {
				if !inputs[s.Blob] && !isCached(local, s.Blob) {
					inputs[s.Blob] = true
					cost.network += s.Blob.Size - a.partial(s.Blob)
				}
			}
			ready := estimateSeconds(cost.network, 0, 0, b)
			io := estimateSeconds(0, c.cost.reads+c.allBlobs+c.cost.rebuild, 0, b)
			hash := estimateSeconds(0, 0, c.cost.rebuild, b)
			if t.CacheSource {
				ready += estimateSeconds(0, 0, t.Route.Source.Size, b)
			}
			for i, rate := range b.RebuildRates {
				if i > 0 && (rate <= 0 || b.RebuildRates[0] <= 0) {
					continue
				}
				seconds := max(io, hash)
				if rate > 0 {
					perWorker := min(float64(rate)/float64(i+1), float64(b.RebuildRates[0]))
					seconds = float64(c.cost.rebuild) / perWorker
				}
				lane := 0
				for j := 1; j <= i; j++ {
					if lanes[i][j] < lanes[i][lane] {
						lane = j
					}
				}
				lanes[i][lane] = max(ready, lanes[i][lane]) + seconds
			}
			cost.writes += c.cost.rebuild
		}
	}
	cost.network += full
	cost.writes += cost.network
	transfer := max(estimateSeconds(cost.network, 0, 0, b), estimateSeconds(0, cost.network, 0, b), estimateSeconds(0, 0, cost.network, b))
	rebuild := lanes[0][0]
	for i := 1; i < len(lanes); i++ {
		if finish := slices.Max(lanes[i][:]); finish > 0 {
			rebuild = min(rebuild, finish)
		}
	}
	cost.seconds = max(transfer, rebuild) + commit
	return cost
}

// 先比较全局最省流量和逐文件最快的组合，再做有限的单点替换。
// 只在初始方案可行时优化；预算紧张时仍由原串行峰值算法寻找可行解。
func improveSchedule(choices []actionChoice, selected []candidate, local Local, avail AvailabilitySnapshot, b BudgetInput, background bool, space, peak int64) int64 {
	var varying []int
	for i, c := range choices {
		if c.alternatives != nil {
			varying = append(varying, i)
		}
	}
	if len(varying) == 0 || len(selected) < 2 {
		return peak
	}
	best := estimateSchedule(selected, local, avail, b)
	fastest := best.seconds
	trial := slices.Clone(selected)
	blobs := map[Object]bool{}
	consider := func() {
		need := peakAllocation(trial, local, blobs, avail)
		if need > space {
			return
		}
		cost := estimateSchedule(trial, local, avail, b)
		fastest = min(fastest, cost.seconds)
		cheaper := cost.network < best.network || cost.network == best.network && cost.writes < best.writes
		better := best.seconds > fastest*1.05 || cost.seconds <= fastest*1.05 && cheaper
		if background {
			better = cheaper || cost.network == best.network && cost.seconds < best.seconds
		}
		if better {
			copy(selected, trial)
			peak, best = need, cost
		}
	}
	for _, lean := range []bool{true, false} {
		for _, i := range varying {
			trial[i] = choices[i].alternatives.fastest
			if lean {
				trial[i] = choices[i].alternatives.lean
			}
		}
		consider()
	}
	copy(trial, selected)
	// 限制大清单的扫描量，避免每个文件都重新模拟全图。
	for _, i := range varying[:min(len(varying), 12, 65536/len(selected))] {
		for _, opt := range []candidate{choices[i].alternatives.lean, choices[i].alternatives.fastest, choices[i].compact} {
			trial[i] = opt
			consider()
		}
		trial[i] = selected[i]
	}
	return peak
}

// PipelineWorking 返回 1 至 4 个槽位各自需要的额外空间及其中最终留存量。预留每个最终文件，
// 同对象的多路径提交额外占一份；中间产物只须保留同时活跃的最大几条链。
// 未完成的网络输入和安全余量由调用方按实际卷另外计入。
func (p Plan) PipelineWorking() ([4]int64, int64) {
	var extra [4]int64
	var retained int64
	seen := map[Object]bool{}
	for _, t := range p.Targets {
		if t.Action == ActionReuseInstalled {
			continue
		}
		id := Object{MD5: t.MD5, Size: t.Size}
		if seen[id] {
			retained += t.Size
			continue
		}
		seen[id] = true
		if t.Action != ActionPatch || t.Route == nil {
			continue
		}
		retained += t.Size
		over := patchWorkingBytes(*t.Route) - t.Size
		for i := range extra {
			if over > extra[i] {
				over, extra[i] = extra[i], over
			}
		}
	}
	peak := retained
	for i, n := range extra {
		peak += n
		extra[i] = peak
	}
	return extra, retained
}
