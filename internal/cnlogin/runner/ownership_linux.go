// SPDX-License-Identifier: GPL-3.0-or-later
//go:build linux

package runner

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nerv-base/Oddward/internal/cnlogin/winepath"
)

// 只检查本次 Setpgid 创建的组长。stat 第 2 列的进程名允许空格和括号，
// 最后一个右括号之后第 3、5、22 列分别是状态、进程组和启动时刻。
func groupLeaderStart(pid int) uint64 {
	if pid <= 1 {
		return 0
	}
	name := strconv.Itoa(pid)
	data, err := os.ReadFile(filepath.Join("/proc", name, "stat"))
	if err != nil {
		return 0
	}
	line := string(data)
	end := strings.LastIndexByte(line, ')')
	if end < 0 || !strings.HasPrefix(line, name+" (") {
		return 0
	}
	fields := strings.Fields(line[end+1:])
	if len(fields) < 20 || fields[0] == "Z" || fields[0] == "X" || fields[2] != name {
		return 0
	}
	started, _ := strconv.ParseUint(fields[19], 10, 64)
	return started
}

// Proton 通常在 pfx 下创建前缀，也支持直接提供含 drive_c 的目录。
func prefixDir(compat string) os.FileInfo {
	dir, err := os.Stat(filepath.Join(compat, "pfx"))
	if os.IsNotExist(err) {
		dir, err = os.Stat(compat)
	}
	if err != nil || !dir.IsDir() {
		return nil
	}
	return dir
}

func prefixDrive(compat string) os.FileInfo {
	base, ok, err := winepath.DriveBase(compat, 'C')
	if err != nil || !ok {
		return nil
	}
	dir, err := os.Stat(base)
	if err != nil || !dir.IsDir() {
		return nil
	}
	return dir
}

// SessionGuard 在一次性握手成功后固定前缀和实际的 C 盘映射，兼容首次启动才创建的前缀。
// 组长脱离、PID 复用和目录替换均停用关闭能力。这里只核验，绝不向进程组发信号。
func (p *Process) SessionGuard() func() bool {
	prefix, drive := prefixDir(p.compatData), prefixDrive(p.compatData)
	return func() bool {
		select {
		case <-p.done:
			return false
		default:
		}
		if p.started == 0 || prefix == nil || drive == nil || groupLeaderStart(p.pid) != p.started {
			return false
		}
		dir, err := os.Stat(p.compatData)
		return err == nil && os.SameFile(dir, p.compatDir) &&
			os.SameFile(prefix, prefixDir(p.compatData)) && os.SameFile(drive, prefixDrive(p.compatData))
	}
}
