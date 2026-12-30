// SPDX-License-Identifier: GPL-3.0-or-later

package launch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"github.com/nerv-base/Oddward/internal/process"
	"golang.org/x/sys/windows"
)

// 两个同名进程各自等待独立的退出信号，不接触用户的游戏或安装。
func syntheticCloseGame(t *testing.T, extraEnv ...string) *Game {
	t.Helper()
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	release := filepath.Join(dir, "release")
	env := append(os.Environ(), "ODDWARD_LAUNCH_HELPER=1", "SYNTHETIC_REPORT="+filepath.Join(dir, "report"), "SYNTHETIC_RELEASE="+release)
	env = append(env, extraEnv...)
	game, err := startProcess(t.Context(), LaunchPlan{Image: exe, Directory: dir, Environment: env}, Options{IncludeImage: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.WriteFile(release, nil, 0600)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = game.Wait(ctx)
		_ = game.Close()
	})
	return game
}

// 用屏幕外的无激活窗口接收真实 WM_CLOSE，避免影响桌面焦点。
func waitForWindowClose() int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user32 := windows.NewLazySystemDLL("user32.dll")
	class := windows.StringToUTF16Ptr("STATIC")
	offscreen := ^uintptr(16383)
	hwnd, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0x80000000, offscreen, offscreen, 64, 64, 0, 0, 0, 0)
	if hwnd == 0 {
		return 91
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	user32.NewProc("ShowWindow").Call(hwnd, 4)
	if os.WriteFile(os.Getenv("SYNTHETIC_WINDOW_READY"), nil, 0600) != nil {
		return 92
	}
	peek := user32.NewProc("PeekMessageW")
	var msg [8]uintptr
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if got, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), hwnd, 0x10, 0x10, 1); got != 0 {
			return 0
		}
		if _, err := os.Stat(os.Getenv("SYNTHETIC_RELEASE")); err == nil {
			return 93
		}
		time.Sleep(10 * time.Millisecond)
	}
	return 94
}

func TestCloseGamePostsToOwnedWindow(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "ready")
	game := syntheticCloseGame(t, "SYNTHETIC_WINDOW=1", "SYNTHETIC_WINDOW_READY="+ready)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("测试窗口未就绪")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := game.RequestGameClose(ctx, game.Identity(), false); err != nil {
		t.Fatal(err)
	}
	if code, err := game.Wait(ctx); err != nil || code != 0 {
		t.Fatalf("窗口未正常退出: %d %v", code, err)
	}
	if game.CanCloseGame() {
		t.Fatal("已退出的游戏仍允许关闭")
	}
	if err := game.RequestGameClose(ctx, game.Identity(), true); err != nil {
		t.Fatalf("已退出: %v", err)
	}
}

func TestCloseGameOnlyTerminatesVerifiedProcessAfterTimeout(t *testing.T) {
	game, other := syntheticCloseGame(t), syntheticCloseGame(t)
	ctx := t.Context()
	id := game.Identity()
	gateName := `Local\Oddward.Launch.Close.` + strconv.Itoa(int(id.PID))
	gate, err := acquireInstance(gateName)
	if err != nil {
		t.Fatal(err)
	}
	game.gate = gate
	reused := process.Identity{PID: id.PID, CreationTime: id.CreationTime + 1}
	for _, wrong := range []process.Identity{other.Identity(), reused, {}} {
		if err := game.RequestGameClose(ctx, wrong, false); !errors.Is(err, process.ErrIdentityMismatch) {
			t.Fatalf("身份不匹配: %v", err)
		}
	}
	if err := game.RequestGameClose(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	if err := game.RequestGameClose(ctx, id, true); err == nil {
		t.Fatal("未等待正常退出")
	}
	for _, g := range []*Game{game, other} {
		if status, err := windows.WaitForSingleObject(g.handle, 0); err != nil || status != uint32(windows.WAIT_TIMEOUT) {
			t.Fatal("提前结束进程")
		}
	}
	time.Sleep(GameCloseGrace)
	if err := game.RequestGameClose(ctx, reused, true); !errors.Is(err, process.ErrIdentityMismatch) {
		t.Fatalf("强制结束前未复核: %v", err)
	}
	if err := game.RequestGameClose(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if code, err := game.Wait(ctx); err != nil || code != 0 {
		t.Fatalf("手动结束: %d %v", code, err)
	}
	if err := game.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := acquireInstance(gateName)
	if err != nil {
		t.Fatalf("清理后无法重新获取启动锁: %v", err)
	}
	defer next.Close()
	if status, err := windows.WaitForSingleObject(other.handle, 0); err != nil || status != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("影响了其他同名进程")
	}
}
