// SPDX-License-Identifier: GPL-3.0-or-later
package gamedl

import (
	"context"
	"sync"

	"github.com/nerv-base/Oddward/internal/gameres"
)

const largePatchConnections = 7

type concurrencyLimits struct {
	paused                          bool
	mu                              sync.Mutex
	files, connections, activeFiles int
	priority                        gameres.Object
	changed                         chan struct{}
}

func (l *concurrencyLimits) setPriority(object gameres.Object) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.priority = object
	l.wakeLocked()
}

// 大补丁使用七路，其余三个文件各三路。调度器收紧任一限制时恢复普通准入。
func (l *concurrencyLimits) requestLimitLocked(object gameres.Object) int {
	if l.priority.Size == 0 || l.files != 4 || l.connections != 4 {
		return l.connections
	}
	if object == l.priority {
		return largePatchConnections
	}
	return 3
}

func (l *concurrencyLimits) wakeLocked() {
	if l.changed != nil {
		close(l.changed)
	}
	l.changed = make(chan struct{})
}

// ConcurrencyLimits 返回当前生效的准入限制，供临时调度结束时恢复。
func (e *Engine) ConcurrencyLimits() (files, connections int) {
	l := &e.admission
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.files, l.connections
}

// SetConcurrencyLimits updates admission limits within the configured ceilings.
// Existing files and requests drain normally. Waiting admissions wake on changes
// or cancellation; the setter is safe during Run and from progress callbacks.
func (e *Engine) SetConcurrencyLimits(files, connections int) error {
	if files < 1 || files > e.options.Parameters.FilesInFlight || connections < 1 || connections > e.options.Parameters.ConnectionsPerFile {
		return failure(ErrPathUnsafe, "concurrency limits", "", nil)
	}
	l := &e.admission
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.files != files || l.connections != connections {
		l.files = files
		l.connections = connections
		l.wakeLocked()
	}
	return nil
}

// SetNetworkPaused 设置独立于用户取消和手动暂停的请求准入开关。
func (e *Engine) SetNetworkPaused(paused bool) {
	l := &e.admission
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.paused != paused {
		l.paused = paused
		l.wakeLocked()
	}
}

func (l *concurrencyLimits) acquire(ctx context.Context, f *fileTransfer) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		l.mu.Lock()
		available := l.activeFiles < l.files
		if f != nil {
			available = f.activeRequests < l.requestLimitLocked(f.transfer.Object)
		}
		if available && !l.paused {
			if f == nil {
				l.activeFiles++
			} else {
				f.activeRequests++
			}
			l.mu.Unlock()
			return nil
		}
		if l.changed == nil {
			l.changed = make(chan struct{})
		}
		changed := l.changed
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}
func (l *concurrencyLimits) release(f *fileTransfer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f == nil {
		l.activeFiles--
	} else {
		f.activeRequests--
	}
	l.wakeLocked()
}
