// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"encoding/binary"
	"runtime/metrics"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	processMemory = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	powerState    = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")
	kernelStats   = windows.NewLazySystemDLL("kernel32.dll")
	memoryStatus  = kernelStats.NewProc("GlobalMemoryStatusEx")
	systemTimes   = kernelStats.NewProc("GetSystemTimes")
)

func samplePatchPressure() patchPressure {
	var m struct {
		length, load                                                      uint32
		physical, available, page, commit, virtual, freeVirtual, extended uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	var idle, kernel, user uint64
	ok, _, _ := memoryStatus.Call(uintptr(unsafe.Pointer(&m)))
	if ok == 0 {
		return patchPressure{}
	}
	ok, _, _ = systemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return patchPressure{}
	}
	s := patchPressure{total: m.physical, available: m.available, commit: m.commit, idle: idle, cpu: kernel + user}
	var power struct {
		ac, flag, percent, saver byte
		life, full               uint32
	}
	ok, _, _ = powerState.Call(uintptr(unsafe.Pointer(&power)))
	s.battery = ok == 0 || power.ac != 1 || power.saver != 0
	var pm struct {
		size, faults                                                                    uint32
		peakRSS, rss, peakPaged, paged, peakNonPaged, nonPaged, page, peakPage, private uintptr
	}
	pm.size = uint32(unsafe.Sizeof(pm))
	if ok, _, _ := processMemory.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&pm)), uintptr(pm.size)); ok != 0 {
		s.rss, s.private, s.faults = uint64(pm.rss), uint64(pm.private), uint64(pm.faults)
	}
	var create, exit, k, u windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &create, &exit, &k, &u) == nil {
		ticks := func(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
		s.processCPU = ticks(k) + ticks(u)
	}
	counters := [...]metrics.Sample{
		{Name: "/gc/heap/live:bytes"},
		{Name: "/gc/heap/allocs:bytes"},
		{Name: "/gc/cycles/total:gc-cycles"},
	}
	metrics.Read(counters[:])
	s.heap, s.allocated, s.cycles = counters[0].Value.Uint64(), counters[1].Value.Uint64(), counters[2].Value.Uint64()
	return s
}

// 仅查询工作卷的寻道开销和总线类型，无法确认 NVMe 时保留普通固态盘的准入上限。
func patchStorageClass(root string) patchStorage {
	guid, err := downloadVolumeGUID(root)
	if err != nil {
		return patchConservative
	}
	name, err := windows.UTF16PtrFromString(strings.TrimSuffix(guid, `\`))
	if err != nil {
		return patchConservative
	}
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return patchConservative
	}
	defer windows.CloseHandle(h)
	const ioctlStorageQueryProperty = 0x2d1400
	const storageDeviceSeekPenaltyProperty = 7
	query := [12]byte{storageDeviceSeekPenaltyProperty}
	var result struct {
		Version, Size     uint32
		IncursSeekPenalty byte
	}
	var n uint32
	size := uint32(unsafe.Sizeof(result))
	err = windows.DeviceIoControl(h, ioctlStorageQueryProperty, &query[0], uint32(len(query)), (*byte)(unsafe.Pointer(&result)), size, &n, nil)
	if err != nil || n < size || result.Size < size || result.Version < size || result.IncursSeekPenalty != 0 {
		return patchConservative
	}
	// STORAGE_DEVICE_DESCRIPTOR 的 BusType 位于偏移 28，只解析固定头。
	const storageDeviceProperty, busTypeNVMe = 0, 17
	query[0] = storageDeviceProperty
	var descriptor [512]byte
	err = windows.DeviceIoControl(h, ioctlStorageQueryProperty, &query[0], uint32(len(query)), &descriptor[0], uint32(len(descriptor)), &n, nil)
	if err == nil && n >= 32 && binary.LittleEndian.Uint32(descriptor[:4]) >= 32 && binary.LittleEndian.Uint32(descriptor[4:8]) >= 32 && binary.LittleEndian.Uint32(descriptor[28:32]) == busTypeNVMe {
		return patchNVMe
	}
	return patchSolidState
}

// 仅将单物理盘卷用于判断共享关系。跨区卷、无权限和未知驱动一律保守处理。
func patchVolumeRelation(source, work string) string {
	physical := func(root string) (uint32, bool) {
		guid, err := downloadVolumeGUID(root)
		if err != nil {
			return 0, false
		}
		name, err := windows.UTF16PtrFromString(strings.TrimSuffix(guid, "\\"))
		if err != nil {
			return 0, false
		}
		h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			return 0, false
		}
		defer windows.CloseHandle(h)
		const ioctlVolumeGetVolumeDiskExtents = 0x560000
		var extents struct {
			Count          uint32
			_              uint32
			Disk           uint32
			_              uint32
			Offset, Length int64
		}
		var n uint32
		size := uint32(unsafe.Sizeof(extents))
		err = windows.DeviceIoControl(h, ioctlVolumeGetVolumeDiskExtents, nil, 0, (*byte)(unsafe.Pointer(&extents)), size, &n, nil)
		return extents.Disk, err == nil && n >= size && extents.Count == 1
	}
	a, okA := physical(source)
	b, okB := physical(work)
	if !okA || !okB {
		return "unknown"
	}
	if a == b {
		return "shared"
	}
	return "independent"
}
