// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"image"
	"slices"
	"testing"
)

func TestWindowCoverage(t *testing.T) {
	target := image.Rect(-100, 10, 100, 110)
	left := windowSurface{bounds: image.Rect(-200, 0, 0, 120)}
	right := windowSurface{bounds: image.Rect(0, 10, 100, 110)}
	for _, tc := range []struct {
		name    string
		above   []windowSurface
		covered bool
	}{
		{"单窗", []windowSurface{{bounds: target}}, true},
		{"拼接", []windowSurface{left, right}, true},
		{"中间露出一列", []windowSurface{left, left, {bounds: image.Rect(1, 10, 100, 110)}}, false},
		{"右下角露出", []windowSurface{left, {bounds: image.Rect(-10, 0, 130, 109)}}, false},
		{"并排", []windowSurface{{bounds: image.Rect(100, 10, 300, 110)}}, false},
		{"空矩形", []windowSurface{{}}, false},
		{"隐藏", []windowSurface{left, {bounds: target, hidden: true}}, false},
		{"最小化", []windowSurface{{bounds: target, iconic: true}}, false},
		{"虚拟桌面", []windowSurface{{bounds: target, cloaked: true}}, false},
		{"自身弹窗", []windowSurface{{bounds: target, owned: true}}, false},
		{"透明", []windowSurface{{bounds: target, transparent: true}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if coveredBy(target, slices.Values(tc.above)) != tc.covered {
				t.Errorf("期望遮挡=%t", tc.covered)
			}
		})
	}
}

func TestWindowCoverageFragmentLimit(t *testing.T) {
	// 先用交错的横竖细条留下 16×16 个孔，再用一根竖条将分片数推过上限。
	target := image.Rect(0, 0, 64, 64)
	var stripes []windowSurface
	for i := 1; i <= 15; i++ {
		at := i * 2
		stripes = append(stripes,
			windowSurface{bounds: image.Rect(at, 0, at+1, 64)},
			windowSurface{bounds: image.Rect(0, at, 64, at+1)},
		)
	}
	if coveredBy(target, slices.Values(stripes)) {
		t.Fatal("仍有孔洞时误判为全遮挡")
	}
	full := windowSurface{bounds: target}
	if !coveredBy(target, slices.Values(append(stripes, full))) {
		t.Fatal("256 块以内应能识别最后一扇窗口的全覆盖")
	}
	for i := 16; i <= 30; i++ {
		stripes = append(stripes, windowSurface{bounds: image.Rect(i*2, 0, i*2+1, 64)})
	}
	visited := 0
	covered := coveredBy(target, func(yield func(windowSurface) bool) {
		for _, w := range append(stripes, full) {
			visited++
			if !yield(w) {
				return
			}
		}
	})
	if covered || visited != 31 {
		t.Fatalf("超限应立即按可见处理，遮挡=%t，枚举了 %d 扇窗口", covered, visited)
	}
}
