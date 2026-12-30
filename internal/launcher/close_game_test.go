// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"errors"
	"image/color"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type closeableSession struct {
	managedFakeSession
	calls     atomic.Int32
	requested chan struct{}
	failure   error
}

func (s *closeableSession) CanCloseGame() bool { return true }
func (s *closeableSession) CloseGame(ctx context.Context) error {
	s.calls.Add(1)
	if s.failure == nil {
		close(s.requested)
	}
	return s.failure
}

func TestCloseGameFromHome(t *testing.T) {
	var starts atomic.Int32
	game := &closeableSession{managedFakeSession: newManagedFakeSession(), requested: make(chan struct{}), failure: errors.New("无法关闭游戏，权限不足。")}
	second := newManagedFakeSession()
	m := normalFixture(state.ManagedReady)
	m.Managed.RiskAccepted, m.ReducedMotion = true, true
	s, wake := managedTestShell(m)
	defer s.Dispose()
	s.ManagedBackend = managedFakeBackend{prepare: func(context.Context, string, func(ManagedTransfer)) (GamePlan, error) {
		if starts.Load() != 0 {
			return managedFakePlan{starts: &starts, session: second}, nil
		}
		return managedFakePlan{starts: &starts, session: game}, nil
	}}
	s.Dispatch(state.Event{Kind: state.Primary})
	managedUntil(t, s, wake, func() bool { return s.Model.Managed.Phase == state.ManagedRunning })
	tt := ui.NewTester(s.View, 1024, 631)
	primary, ok := tt.AccessByRole(ui.RoleButton, "关闭游戏")
	if !ok || primary.Bounds.W != homeDockPrimaryWidth || primary.Bounds.H != homeDockHeight {
		t.Fatalf("关闭按钮没有复用启动按钮的位置: %+v", primary.Bounds)
	}
	tone := s.tone()
	if got := tt.Image().RGBAAt(int(primary.Bounds.X+14), int(primary.Bounds.Y+primary.Bounds.H/2)); !sameColor(got, color.RGBA{tone.R, tone.G, tone.B, 255}, 8) {
		t.Fatalf("关闭按钮强调色: %v", got)
	}
	click := func(label string) {
		t.Helper()
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleButton, label); !ok {
			t.Fatalf("缺少按钮 %s: %v", label, tt.Texts())
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("关闭游戏")
	if panel, ok := tt.AccessByRole(ui.RoleDialog, "关闭游戏？"); !ok || panel.Bounds.W != closeGameDialogWidth {
		t.Fatalf("确认窗口: %+v", panel.Bounds)
	}
	if !tt.HasText("未保存的进度可能丢失。如果游戏在 5 秒内没有退出，启动器将强制结束本次游戏。") {
		t.Fatal(tt.Texts())
	}
	click("取消")
	if game.calls.Load() != 0 || s.Model.Overlay != state.NoOverlay {
		t.Fatal("取消后仍然关闭游戏")
	}
	click("关闭游戏")
	click("确认关闭")
	managedUntil(t, s, wake, func() bool { return s.Model.Managed.Error != "" })
	tt.Frame()
	if !tt.HasText(game.failure.Error()) || s.Model.Managed.Phase != state.ManagedRunning {
		t.Fatalf("关闭失败应继续观察: %v", tt.Texts())
	}
	game.failure = nil
	click("关闭游戏")
	click("确认关闭")
	s.Dispatch(state.Event{Kind: state.Primary})
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("关闭中…") || s.Model.Overlay != state.NoOverlay {
		t.Fatal(tt.Texts())
	}
	select {
	case <-game.requested:
	case <-time.After(2 * time.Second):
		t.Fatal("未发出关闭请求")
	}
	game.result <- nil
	managedUntil(t, s, wake, func() bool { return s.Model.Managed.Phase == state.ManagedExited })
	if p := state.Present(s.Model); p.Primary != "启动游戏" || !p.Enabled || starts.Load() != 1 || game.calls.Load() != 2 {
		t.Fatalf("退出后状态错误: %+v 开始 %d 关闭 %d", p, starts.Load(), game.calls.Load())
	}
	select {
	case <-game.closed:
	default:
		t.Fatal("恢复启动前没有完成清理")
	}
	click("启动游戏")
	managedUntil(t, s, wake, func() bool { return s.Model.Managed.Phase == state.ManagedRunning })
	if starts.Load() != 2 || s.gameSession != second {
		t.Fatal("未能启动新会话")
	}
	second.result <- nil
	managedUntil(t, s, wake, func() bool { return s.Model.Managed.Phase == state.ManagedExited })
}
