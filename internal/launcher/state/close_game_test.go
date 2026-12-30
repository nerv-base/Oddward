// SPDX-License-Identifier: GPL-3.0-or-later

package state

import "testing"

func TestCloseGameRequiresCurrentSessionAndConfirmation(t *testing.T) {
	for _, detected := range []bool{false, true} {
		m := normalFixture(ManagedStarting)
		m.Download.GameRunning = detected
		m.Managed.RiskAccepted = true
		m, _ = Reduce(m, Event{Kind: ManagedHostStarted, Token: m.Managed.Request, Enabled: true})
		if p := Present(m); !p.Enabled || p.Primary != "关闭游戏" {
			t.Fatalf("本次会话的操作被覆盖: %+v", p)
		}
		for _, e := range []Event{{Kind: TrayLaunch}, {Kind: Primary}, {Kind: ManagedRequestClose, Token: m.Managed.Request - 1}} {
			if next, fx := Reduce(m, e); next != m || len(fx) != 0 {
				t.Fatal("启动快捷操作或过期的关闭按钮改变了游戏状态")
			}
		}
		request := Event{Kind: ManagedRequestClose, Token: m.Managed.Request}
		prompt, fx := Reduce(m, request)
		if prompt.Overlay != ConfirmCloseGame || len(fx) != 0 {
			t.Fatalf("没有先确认: %v %+v", prompt.Overlay, fx)
		}
		if next, fx := Reduce(prompt, Event{Kind: Dismiss}); next != m || len(fx) != 0 {
			t.Fatal("取消不应影响会话")
		}
		if next, _ := Reduce(prompt, Event{Kind: ManagedHostExited, Token: m.Managed.Request}); next.Overlay != NoOverlay || next.Managed.Phase != ManagedExited {
			t.Fatal("游戏自行退出后确认框仍在")
		}
		confirm := Event{Kind: ManagedConfirmClose, Token: m.Managed.Request}
		if next, fx := Reduce(m, confirm); next != m || len(fx) != 0 {
			t.Fatal("取消后接受了迟到的确认")
		}
		if next, fx := Reduce(prompt, Event{Kind: ManagedConfirmClose, Token: confirm.Token - 1}); next != prompt || len(fx) != 0 {
			t.Fatal("接受了上一会话的确认")
		}
		closing, fx := Reduce(prompt, confirm)
		if len(fx) != 1 || fx[0].Kind != CloseManagedGame || fx[0].Token != confirm.Token || !closing.Managed.Closing || Present(closing).Enabled {
			t.Fatalf("确认关闭: %+v %+v", closing.Managed, fx)
		}
		for _, e := range []Event{request, confirm, {Kind: Primary}, {Kind: TrayLaunch}, {Kind: ManagedCloseFailed, Token: confirm.Token - 1}} {
			if next, fx := Reduce(closing, e); next != closing || len(fx) != 0 {
				t.Fatalf("重复或迟到的操作改变了关闭状态: %+v", e.Kind)
			}
		}
		unknown, _ := Reduce(closing, Event{Kind: ManagedHostUnobserved, Token: confirm.Token, Message: "失去观察"})
		if unknown.Managed.CanCloseGame || unknown.Managed.Closing || Present(unknown).Enabled || !ManagedActive(unknown.Managed.Phase) {
			t.Fatalf("断连应当保持启动锁: %+v", unknown.Managed)
		}
		exited, _ := Reduce(closing, Event{Kind: ManagedHostExited, Token: confirm.Token})
		if next, fx := Reduce(exited, Event{Kind: ManagedCloseFailed, Token: confirm.Token, Message: "过期"}); next != exited || len(fx) != 0 {
			t.Fatal("实际退出后被迟到的结果覆盖")
		}
	}
}

func TestExternalGameHasNoCloseAction(t *testing.T) {
	for _, phase := range []ManagedPhase{ManagedReady, ManagedRunning, ManagedUnobserved} {
		m := normalFixture(phase)
		m.Download.GameRunning = true
		if p := Present(m); p.Enabled || p.Primary == "关闭游戏" {
			t.Fatalf("未确认归属: %+v", p)
		}
		if next, fx := Reduce(m, Event{Kind: ManagedRequestClose, Token: m.Managed.Request}); next != m || len(fx) != 0 {
			t.Fatal("外部实例被操作")
		}
	}
}
