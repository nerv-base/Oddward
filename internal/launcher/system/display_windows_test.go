// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"slices"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestDisplayNotification(t *testing.T) {
	if _, ok := any(displayNotification).(func(uintptr, uintptr, uintptr) uintptr); !ok {
		t.Error("Windows 电源回调须使用三个原生字长的参数")
	}
	id := displaySerial.Add(1)
	var changes []bool
	displayListeners.Store(id, func(off bool) { changes = append(changes, off) })
	defer displayListeners.Delete(id)

	// 使用 Windows 分配的通知载荷，通过实际注册的回调入口同步传入。
	setting, err := windows.LocalAlloc(0, uint32(unsafe.Sizeof(displaySetting{})))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.LocalFree(windows.Handle(setting))
	data := *(**displaySetting)(unsafe.Pointer(&setting))
	notify := func(kind, payload uintptr) {
		t.Helper()
		if result, _, _ := syscall.SyscallN(displayCallback, id, kind, payload); result != 0 {
			t.Fatalf("电源回调返回 %d", result)
		}
	}
	const change = 0x8013
	*data = displaySetting{length: 4}
	notify(change, setting)
	data.guid = sessionDisplayStatus
	data.length = 0
	notify(change, setting)
	data.length = 4
	notify(change, 0)
	notify(0, setting)
	notify(change|1<<32, setting)
	data.state = 1
	notify(change, setting)
	data.state = 2
	notify(change, setting)
	displayListeners.Delete(id)
	notify(change, setting)
	if !slices.Equal(changes, []bool{true, false, false}) {
		t.Fatalf("应仅收到熄屏、亮屏、调暗通知，实际为 %v", changes)
	}
}
