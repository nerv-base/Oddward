// SPDX-License-Identifier: GPL-3.0-or-later

package launch

import (
	"context"
	"errors"
	"time"

	"github.com/nerv-base/Oddward/internal/process"
)

const GameCloseGrace = 5 * time.Second

var ErrCloseDenied = errors.New("launch: insufficient permission to close game")

// GameControl 只接受本次启动时绑定的身份，调用者无法指定其他进程。
type GameControl interface {
	CanCloseGame() bool
	RequestGameClose(ctx context.Context, id process.Identity, force bool) error
}
