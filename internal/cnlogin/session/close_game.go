// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/process"
)

// CanCloseGame 仅在启动时记录的身份、宿主能力和平台归属都仍然有效时开放入口。
func (s *Session) CanCloseGame() bool {
	id := s.Identity()
	return id.PID != 0 && id.CreationTime != 0 && s.ctx.Err() == nil &&
		s.deps.game.Identity() == id && s.deps.game.CanCloseGame() &&
		(s.deps.ownsRunner == nil || s.deps.ownsRunner())
}

// CloseGame 不接管 Wait。正常退出或观察结束时 stop 会取消本会话的等待。
func (s *Session) CloseGame(ctx context.Context) error {
	if !s.closeGameMu.TryLock() {
		return launch.ErrGameRunning
	}
	defer s.closeGameMu.Unlock()
	if err := s.requestClose(ctx, false); err != nil {
		return err
	}
	timer := time.NewTimer(launch.GameCloseGrace)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	if err := s.requestClose(ctx, true); err != nil {
		return err
	}
	select {
	case <-s.ctx.Done():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Session) requestClose(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.CanCloseGame() {
		return process.ErrIdentityMismatch
	}
	return s.deps.game.RequestGameClose(ctx, s.gameID, force)
}
