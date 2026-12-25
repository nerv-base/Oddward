// SPDX-License-Identifier: GPL-3.0-or-later
package gamedl

import (
	"cmp"
	"math"
	"slices"

	"github.com/nerv-base/Oddward/internal/gameres"
)

// 首位按抵扣断点后的待传体积保留。其余按解锁工作量与单位字节收益的
// 几何平均数排序，避免高压缩率的小任务把最长重建推到下载尾段。
func orderPatchTransfers(task Task, pending []int) {
	if len(pending) < 2 {
		return
	}
	missing := make(map[gameres.Object]int64, len(pending))
	for _, i := range pending {
		tr := task.Transfers[i]
		missing[tr.Object] = tr.Object.Size - min(tr.Object.Size, max(0, tr.BytesDone))
	}
	slices.SortStableFunc(pending, func(i, j int) int {
		return cmp.Compare(missing[task.Transfers[j].Object], missing[task.Transfers[i].Object])
	})
	score := map[gameres.Object]float64{}
	seen := map[gameres.Object]bool{}
	for _, r := range task.Rebuilds {
		if seen[r.Target] {
			continue
		}
		seen[r.Target] = true
		var work, need int64
		deps := map[gameres.Object]bool{}
		for _, step := range r.Steps {
			work += step.New.Size
			if n, ok := missing[step.Blob]; !deps[step.Blob] && ok {
				need += n
				deps[step.Blob] = true
			}
		}
		benefit := float64(work) / math.Sqrt(float64(max(need, 1)))
		for obj := range deps {
			score[obj] += benefit
		}
	}
	if len(score) == 0 {
		return
	}
	order := slices.Clone(pending[1:])
	slices.SortStableFunc(order, func(i, j int) int {
		return cmp.Compare(score[task.Transfers[j].Object], score[task.Transfers[i].Object])
	})
	// 每四个名额保留一个给剩余最长任务。
	large := slices.Clone(pending[1:])
	scheduled := make([]bool, len(task.Transfers))
	for i := 1; i < len(pending); i++ {
		list := order
		if i%4 == 0 {
			list = large
		}
		for scheduled[list[0]] {
			list = list[1:]
		}
		pending[i] = list[0]
		if i%4 == 0 {
			large = list[1:]
		} else {
			order = list[1:]
		}
		scheduled[pending[i]] = true
	}
}
