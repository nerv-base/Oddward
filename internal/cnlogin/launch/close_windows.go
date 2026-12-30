// SPDX-License-Identifier: GPL-3.0-or-later
//go:build windows

package launch

import (
	"context"
	"errors"
	"time"

	"github.com/nerv-base/Oddward/internal/overlaywin"
	"github.com/nerv-base/Oddward/internal/process"
	"golang.org/x/sys/windows"
)

var postCloseMessage = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")

func matchesGame(h windows.Handle, id process.Identity) bool {
	if h == 0 || id.PID == 0 || id.CreationTime == 0 {
		return false
	}
	pid, err := windows.GetProcessId(h)
	if err != nil || pid != id.PID {
		return false
	}
	got, err := overlaywin.IdentityOf(h)
	return err == nil && got.CreationTime == id.CreationTime
}

func (g *Game) CanCloseGame() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !matchesGame(g.handle, g.identity) {
		return false
	}
	alive, err := overlaywin.ProcessAlive(g.handle)
	return err == nil && alive
}

// RequestGameClose 直接使用启动时保留的句柄核对身份。等待和清理由原来的 Wait、Close 完成。
func (g *Game) RequestGameClose(ctx context.Context, id process.Identity, force bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if id != g.identity || !matchesGame(g.handle, id) {
		return process.ErrIdentityMismatch
	}
	if alive, err := overlaywin.ProcessAlive(g.handle); err != nil || !alive {
		return err
	}
	if force {
		if g.forceAfter.IsZero() || time.Now().Before(g.forceAfter) {
			return ErrGameRunning
		}
		g.forceAfter = time.Time{}
		return g.terminateGame(ctx)
	}
	g.forceAfter = time.Time{}
	// 启动中或窗口失去响应时可能没有可见主窗口，仍给游戏完整的退出宽限期。
	if hwnd := overlaywin.FindMainWindow(id.PID); hwnd != 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if overlaywin.ProcessOfWindow(hwnd) != id.PID {
			return process.ErrIdentityMismatch
		}
		const wmClose = 0x0010
		if ok, _, err := postCloseMessage.Call(hwnd, wmClose, 0, 0); ok == 0 {
			return closeGameError(err)
		}
	}
	g.forceAfter = time.Now().Add(GameCloseGrace)
	return nil
}

func (g *Game) terminateGame(ctx context.Context) error {
	// 引导程序的后继进程只持有观察权限。超时后才申请终止权限，在同一句柄上复核并结束。
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, g.identity.PID)
	if err != nil {
		return closeGameError(err)
	}
	defer windows.CloseHandle(h)
	if !matchesGame(h, g.identity) {
		return process.ErrIdentityMismatch
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := windows.TerminateProcess(h, 0); err != nil {
		if alive, check := overlaywin.ProcessAlive(g.handle); check == nil && !alive {
			return nil
		}
		return closeGameError(err)
	}
	return nil
}

func closeGameError(err error) error {
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return ErrCloseDenied
	}
	return err
}
