// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	powerProfile         = windows.NewLazySystemDLL("powrprof.dll")
	registerSetting      = powerProfile.NewProc("PowerSettingRegisterNotification")
	unregisterSetting    = powerProfile.NewProc("PowerSettingUnregisterNotification")
	sessionDisplayStatus = windows.GUID{Data1: 0x2b84c20e, Data2: 0xad23, Data3: 0x4ddf, Data4: [8]byte{0x93, 0xdb, 0x05, 0xff, 0xbd, 0x7e, 0xfc, 0xa5}}
	displayCallback      = windows.NewCallback(displayNotification)
	displaySerial        atomic.Uintptr
	displayListeners     sync.Map
)

// Windows 在系统线程发送电源通知。只传递数字标识，避免回调长期引用已关闭的窗口。
type displaySetting struct {
	guid   windows.GUID
	length uint32
	state  uint32
}

func displayNotification(id, kind, setting uintptr) uintptr {
	const powerSettingChange = 0x8013
	if uint32(kind) != powerSettingChange || setting == 0 {
		return 0
	}
	// POWERBROADCAST_SETTING 由 Windows 持有，地址只在本次回调期间有效。
	data := *(**displaySetting)(unsafe.Pointer(&setting))
	if data.guid != sessionDisplayStatus || data.length != 4 {
		return 0
	}
	if fn, ok := displayListeners.Load(id); ok {
		fn.(func(bool))(data.state == 0)
	}
	return 0
}

// WatchDisplayPower 订阅当前会话的屏幕开关。系统调暗时仍有画面。
func WatchDisplayPower(changed func(bool)) (func(), error) {
	const notifyCallback = 2
	id := displaySerial.Add(1)
	displayListeners.Store(id, changed)
	recipient := struct{ callback, context uintptr }{displayCallback, id}
	var handle windows.Handle
	status, _, _ := registerSetting.Call(uintptr(unsafe.Pointer(&sessionDisplayStatus)), notifyCallback, uintptr(unsafe.Pointer(&recipient)), uintptr(unsafe.Pointer(&handle)))
	if status != 0 {
		displayListeners.Delete(id)
		return nil, windows.Errno(status)
	}
	return func() {
		displayListeners.Delete(id)
		unregisterSetting.Call(uintptr(handle))
	}, nil
}

// SessionLocked 补查启动前已发生的锁屏，后续切换由 MyGo 会话通知驱动。
func SessionLocked() bool {
	const sessionInfoEx = 25
	const currentSession = 0xffffffff
	// WTSINFOEXW 的联合体包含 LARGE_INTEGER，Windows amd64 按 8 字节对齐。
	type sessionInfo struct {
		level            uint32
		_                uint32
		sessionID, state uint32
		flags            int32
	}
	var info *sessionInfo
	var n uint32
	query := windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")
	ok, _, _ := query.Call(0, currentSession, sessionInfoEx, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&n)))
	if ok == 0 || info == nil {
		return false
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(info)))
	return uintptr(n) >= unsafe.Sizeof(*info) && info.level == 1 && info.flags == 0
}
