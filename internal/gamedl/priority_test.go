// SPDX-License-Identifier: GPL-3.0-or-later
package gamedl

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/nerv-base/Oddward/internal/gameres"
)

func TestLargePatchReturnsConnectionsOnRangeExit(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			engine := &Engine{options: Options{Parameters: Parameters{FilesInFlight: 4, ConnectionsPerFile: 4}}}
			limits := &engine.admission
			patch := gameres.Object{Size: 256 << 20}
			limits.setPriority(patch)
			if err := engine.SetConcurrencyLimits(2, 2); err != nil {
				t.Fatal(err)
			}
			if limits.requestLimitLocked(patch) != 2 {
				t.Fatal("调度器收紧后大补丁仍在借用连接")
			}
			if err := engine.SetConcurrencyLimits(4, 4); err != nil {
				t.Fatal(err)
			}
			other := &fileTransfer{activeRequests: 3}
			done := make(chan error, 1)
			go func() { done <- limits.acquire(t.Context(), other) }()
			synctest.Wait()
			if len(done) != 0 {
				t.Fatal("优先补丁结束前其他文件已借回连接")
			}

			// 使用已完成的位图或取消的请求，直接覆盖范围工作协程退出和唤醒路径。
			bm := newBitmap(patch, 8<<20)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if cancelled {
				cancel()
			} else {
				for i := range bm.count {
					bm.set(i)
				}
			}
			f := &fileTransfer{engine: engine, transfer: Transfer{Object: patch}, bm: bm}
			if err := f.ranges(ctx); !errors.Is(err, ctx.Err()) {
				t.Fatalf("范围请求退出错误: %v", err)
			}
			synctest.Wait()
			if len(done) != 1 || <-done != nil || other.activeRequests != 4 {
				t.Fatal("补丁退出后未唤醒等待第四路连接的文件")
			}
			limits.release(other)
		})
	}
}

func TestLargePatchPriorityUsesRemainingBytes(t *testing.T) {
	task := Task{}
	for i, size := range []int64{600, 500, 300, 256} {
		tr := Transfer{Object: gameres.Object{Size: size << 20}}
		if i > 0 {
			tr.Source.Kind = gameres.SourcePatchBlob
		}
		task.Transfers = append(task.Transfers, tr)
	}
	task.Transfers[1].BytesDone = 450 << 20
	pending := []int{0, 1, 2, 3}
	if got := prioritizeLargePatch(task, pending); got != task.Transfers[2].Object || !slices.Equal(pending, []int{2, 0, 1, 3}) {
		t.Fatalf("优先补丁或其余顺序错误: %v %v", got, pending)
	}
	if got := prioritizeLargePatch(task, pending[1:3]); got.Size != 0 {
		t.Fatalf("断点不足阈值仍借用连接: %v", got)
	}
}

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
