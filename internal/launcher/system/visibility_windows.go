// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"image"
	"iter"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nerv-base/Oddward/internal/overlaywin"
)

var (
	visibilityUser32  = windows.NewLazySystemDLL("user32.dll")
	previousWindow    = visibilityUser32.NewProc("GetWindow")
	layeredAttributes = visibilityUser32.NewProc("GetLayeredWindowAttributes")
)

// WindowOccluded 在窗口线程查询桌面。失焦、并排和部分遮挡均保留播放。
func WindowOccluded(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	if !overlaywin.Visible(hwnd) || overlaywin.Minimized(hwnd) || overlaywin.IsCloaked(hwnd) {
		return true
	}
	target := frameBounds(hwnd)
	if target.Empty() {
		return false
	}
	return coveredBy(target, func(yield func(windowSurface) bool) {
		// Z 序遍历期间窗口可能被销毁或重排，限制步数并在全遮挡时提前退出。
		const gwHwndPrev = 3
		w := hwnd
		for range 512 {
			w, _, _ = previousWindow.Call(w, gwHwndPrev)
			if w == 0 || w == hwnd {
				return
			}
			surface := windowSurface{hidden: !overlaywin.Visible(w)}
			if surface.hidden {
				continue
			}
			surface.iconic = overlaywin.Minimized(w)
			surface.cloaked = overlaywin.IsCloaked(w)
			surface.bounds = frameBounds(w)
			if !surface.bounds.Overlaps(target) {
				continue
			}
			owner := overlaywin.Owner(w)
			surface.owned = owner == hwnd || owner != 0 && overlaywin.ProcessOfWindow(w) == windows.GetCurrentProcessId()
			surface.transparent = transparentWindow(w)
			if !yield(surface) {
				return
			}
		}
	})
}

func frameBounds(hwnd uintptr) image.Rectangle {
	// DWM 的可见边界去掉了不可见的缩放边框。
	var r windows.Rect
	if windows.DwmGetWindowAttribute(windows.HWND(hwnd), windows.DWMWA_EXTENDED_FRAME_BOUNDS, unsafe.Pointer(&r), uint32(unsafe.Sizeof(r))) == nil {
		return image.Rectangle{Min: image.Pt(int(r.Left), int(r.Top)), Max: image.Pt(int(r.Right), int(r.Bottom))}
	}
	fallback, err := overlaywin.RectOf(hwnd)
	if err != nil || fallback.Empty() {
		return image.Rectangle{}
	}
	return image.Rect(int(fallback.X), int(fallback.Y), int(fallback.X+fallback.W), int(fallback.Y+fallback.H))
}

func transparentWindow(hwnd uintptr) bool {
	ex, err := overlaywin.ExStyle(hwnd)
	if err != nil || ex&overlaywin.WSExTransparent != 0 {
		return true
	}
	if ex&overlaywin.WSExLayered == 0 {
		return false
	}
	var alpha byte
	var flags uint32
	ok, _, _ := layeredAttributes.Call(hwnd, 0, uintptr(unsafe.Pointer(&alpha)), uintptr(unsafe.Pointer(&flags)))
	// 逐像素透明、色键、属性不可读的窗口都不能证明底层完全不可见。
	const lwaAlpha = 2
	return ok == 0 || flags != lwaAlpha || alpha != 255
}

type windowSurface struct {
	bounds                                      image.Rectangle
	hidden, iconic, cloaked, owned, transparent bool
}

// 限制每轮传给下一扇窗口的分片数，避免交错的窄窗在 UI 线程上生成过大的网格。
const maxUncoveredRects = 256

// 保留尚未被覆盖的矩形，每次减去交集后至多留下上、下、左、右四块。
func coveredBy(target image.Rectangle, above iter.Seq[windowSurface]) bool {
	remaining := []image.Rectangle{target}
	var next []image.Rectangle
	for w := range above {
		if w.hidden || w.iconic || w.cloaked || w.owned || w.transparent || w.bounds.Empty() {
			continue
		}
		next = next[:0]
		for _, r := range remaining {
			cut := r.Intersect(w.bounds)
			if cut.Empty() {
				next = append(next, r)
				continue
			}
			if r.Min.Y < cut.Min.Y {
				next = append(next, image.Rect(r.Min.X, r.Min.Y, r.Max.X, cut.Min.Y))
			}
			if cut.Max.Y < r.Max.Y {
				next = append(next, image.Rect(r.Min.X, cut.Max.Y, r.Max.X, r.Max.Y))
			}
			if r.Min.X < cut.Min.X {
				next = append(next, image.Rect(r.Min.X, cut.Min.Y, cut.Min.X, cut.Max.Y))
			}
			if cut.Max.X < r.Max.X {
				next = append(next, image.Rect(cut.Max.X, cut.Min.Y, r.Max.X, cut.Max.Y))
			}
		}
		if len(next) == 0 {
			return true
		}
		if len(next) > maxUncoveredRects {
			// 超出预算时按可见处理，避免误停仍有部分露出的背景。
			return false
		}
		remaining, next = next, remaining
	}
	return false
}
