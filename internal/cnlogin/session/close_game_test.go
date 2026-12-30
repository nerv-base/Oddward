// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/process"
)

type controlledGame struct {
	*fakeGame
	requests chan bool
	reused   atomic.Bool
}

func (g *controlledGame) Identity() process.Identity {
	id := g.fakeGame.Identity()
	if g.reused.Load() {
		id.CreationTime++
	}
	return id
}

func (g *controlledGame) CanCloseGame() bool { return true }
func (g *controlledGame) RequestGameClose(ctx context.Context, id process.Identity, force bool) error {
	g.requests <- force
	return nil
}

func TestCloseGameObservesExitBeforeEscalation(t *testing.T) {
	for _, scenario := range []string{"正常退出", "等待期间退出", "无响应", "取消等待", "进程复用", "前缀失配", "结束失败"} {
		t.Run(scenario, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := &controlledGame{fakeGame: &fakeGame{identity: process.Identity{PID: 123, CreationTime: 456}, wait: make(chan struct{})}, requests: make(chan bool, 2)}
				var detached atomic.Bool
				s := newSession(deps{host: newFakeHost(), game: g, ownsRunner: func() bool { return !detached.Load() }})
				go s.loop()
				defer s.Close()
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				done := make(chan error, 1)
				go func() { done <- s.CloseGame(ctx) }()
				if force := <-g.requests; force {
					t.Fatal("首次请求强制结束了游戏")
				}
				synctest.Wait()
				if !errors.Is(s.CloseGame(ctx), launch.ErrGameRunning) {
					t.Fatal("接受了重复请求")
				}
				if scenario != "正常退出" {
					time.Sleep(launch.GameCloseGrace - time.Millisecond)
					if len(g.requests) != 0 {
						t.Fatal("提前结束")
					}
				}
				var want error
				switch scenario {
				case "取消等待":
					cancel()
					want = context.Canceled
				case "进程复用":
					g.reused.Store(true)
					want = process.ErrIdentityMismatch
				case "前缀失配":
					detached.Store(true)
					want = process.ErrIdentityMismatch
				case "无响应", "结束失败":
					if force := <-g.requests; !force {
						t.Fatal("超时后缺少强制结束请求")
					}
					if scenario == "结束失败" {
						want = context.DeadlineExceeded
					}
				}
				if want == nil {
					close(g.wait)
					if _, err := s.Wait(ctx); err != nil {
						t.Fatal(err)
					}
				}
				if err := <-done; !errors.Is(err, want) || len(g.requests) != 0 {
					t.Fatalf("关闭结果: %v, 预期 %v", err, want)
				}
				if want != nil && s.ctx.Err() != nil {
					t.Fatal("关闭失败丢失观察")
				}
			})
		})
	}
}
