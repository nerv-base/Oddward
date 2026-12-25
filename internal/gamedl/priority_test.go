// SPDX-License-Identifier: GPL-3.0-or-later
package gamedl

import (
	"slices"
	"testing"

	"github.com/nerv-base/Oddward/internal/gameres"
)

func TestDependencyPriorityRetainsLongest(t *testing.T) {
	task := Task{}
	for _, n := range []int64{99, 80, 70, 50, 5, 2, 1} {
		task.Transfers = append(task.Transfers, Transfer{Object: gameres.Object{Size: n}})
	}
	for _, n := range []int64{80, 90, 100} {
		obj := gameres.Object{Size: n}
		task.Rebuilds = append(task.Rebuilds, Rebuild{Target: obj, Steps: []PatchStep{{Blob: task.Transfers[5].Object, New: obj}}})
	}
	for _, i := range []int{3, 4} {
		obj := gameres.Object{Size: int64(i * 40)}
		task.Rebuilds = append(task.Rebuilds, Rebuild{Target: obj, Steps: []PatchStep{{Blob: task.Transfers[i].Object, New: obj}}})
	}
	order := []int{0, 1, 2, 3, 4, 5, 6}
	orderPatchTransfers(task, order)
	if !slices.Equal(order, []int{0, 5, 4, 3, 1, 2, 6}) {
		t.Fatal(order)
	}
}

func TestLargePatchBitmapRoundTrip(t *testing.T) {
	for _, limit := range []int64{4 << 30, 8 << 30, 16 << 30} {
		for _, delta := range []int64{-1, 0, 1} {
			obj := gameres.Object{MD5: "01020304050607080910111213141516", Size: limit + delta}
			b := newBitmap(obj, 8<<20)
			for i := range b.count {
				b.set(i)
			}
			recovered := newBitmap(obj, b.chunkSize)
			if !recovered.restore(b.marshal()) || recovered.downloaded() != obj.Size {
				t.Fatalf("大偏移位图丢失 %d", obj.Size)
			}
		}
	}
}

func TestPriorityAvoidsLeavingLongestRebuildForLast(t *testing.T) {
	// 两个网络名额中，较小补丁单位收益略高，但不能把最长的重建推迟到最后。
	var task Task
	for i, size := range []int64{170, 140, 50, 40} {
		blob := gameres.Object{Size: size}
		target := gameres.Object{Size: []int64{200, 280, 125, 99}[i]}
		task.Transfers = append(task.Transfers, Transfer{Object: blob})
		task.Rebuilds = append(task.Rebuilds, Rebuild{Target: target, Steps: []PatchStep{{Blob: blob, New: target}}})
	}
	order := []int{3, 2, 1, 0}
	orderPatchTransfers(task, order)
	if order[0] != 0 || order[1] != 1 {
		t.Fatalf("最长重建未进入第一批 %v", order)
	}
}

func TestPriorityReservesLargestRemainingAndCompletesResumedChain(t *testing.T) {
	task := Task{}
	for _, size := range []int64{200, 150, 40, 30, 20} {
		task.Transfers = append(task.Transfers, Transfer{Object: gameres.Object{Size: size}})
	}
	task.Transfers[0].BytesDone = 199
	for i := range task.Transfers {
		target := gameres.Object{Size: int64(500 + i)}
		task.Rebuilds = append(task.Rebuilds, Rebuild{Target: target, Steps: []PatchStep{{Blob: task.Transfers[i].Object, New: target}}})
	}
	order := []int{0, 1, 2, 3, 4}
	orderPatchTransfers(task, order)
	if order[0] != 1 || order[1] != 0 {
		t.Fatalf("断点未抵扣，最长剩余传输和仅缺一个字节的链顺序为 %v", order)
	}
}
