// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"errors"

	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/process"
)

// nativeSession adapts the native login session to the game seam. The login
// window belongs to the session, so the launcher's own login panel stays off.
type nativeSession struct {
	session nativeSessionAPI
	control launcher.GameCloser
}

// NewGameSession 两个平台共用，关闭请求直达原会话，退出仍经过唯一的计时包装。
func NewGameSession(ctx context.Context, started interface {
	PlayTimeSession
	launcher.GameCloser
}, playTime *PlayTimeBackend) launcher.GameSession {
	return nativeSession{session: playTime.TrackSession(ctx, started), control: started}
}

func (s nativeSession) CanCloseGame() bool {
	return s.control != nil && s.control.CanCloseGame()
}

func (s nativeSession) CloseGame(ctx context.Context) error {
	if s.control == nil {
		return launcher.ErrGameOwnership
	}
	err := s.control.CloseGame(ctx)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, process.ErrIdentityMismatch):
		return launcher.ErrGameOwnership
	case errors.Is(err, launch.ErrCloseDenied):
		return errors.New("无法关闭游戏，权限不足。")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("等待游戏退出超时，请稍后重试。")
	default:
		return errors.New("关闭游戏失败，请稍后重试。")
	}
}

// nativeSessionAPI is the part of session.Session the game seam needs.
type nativeSessionAPI interface {
	Wait(context.Context) (uint32, error)
	Close() error
}

var errNativeLogin = errors.New("登录由原生登录窗口处理")

func (s nativeSession) Notices() <-chan launcher.GameNotice { return nil }

func (s nativeSession) Wait(ctx context.Context) error {
	code, err := s.session.Wait(ctx)
	if err != nil {
		return err
	}
	if code != 0 {
		return &launcher.GameExitError{Code: code}
	}
	return nil
}

func (s nativeSession) Close() error { return s.session.Close() }

func (nativeSession) SendCode(context.Context, string) error { return errNativeLogin }
func (nativeSession) LoginPhone(context.Context, string, string, bool) error {
	return errNativeLogin
}
func (nativeSession) LoginSaved(context.Context, string) error { return errNativeLogin }
func (nativeSession) Forget(context.Context, string) error     { return errNativeLogin }
