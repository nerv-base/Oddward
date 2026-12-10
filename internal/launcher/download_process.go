// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// DownloadProcessObserver optionally supplies fresh process facts independently
// of download workers, including tasks paused by the official launcher.
// The system implementation owns process discovery and identity checks.
type DownloadProcessObserver interface {
	ObserveDownloadProcesses(context.Context) (official, game bool, err error)
}

const downloadProcessInterval = 2 * time.Second

type downloadProcessObservation struct {
	root           string
	token          uint64
	official, game bool
	err            error
}

type downloadProcessWork struct {
	out          chan downloadProcessObservation
	pending      bool
	next         time.Time
	observed     bool
	lastRoot     string
	lastToken    uint64
	lastOfficial bool
	lastGame     bool
}

func (s *Shell) syncDownloadProcesses(c *ui.Context) {
	work := &s.download.process
	if work.out != nil {
		select {
		case result := <-work.out:
			work.pending = false
			work.next = s.now.Add(downloadProcessInterval)
			if result.err == nil && result.root == s.Model.Managed.Root && result.token == s.Model.Download.Request && result.token != 0 {
				if !work.observed || work.lastRoot != result.root || work.lastToken != result.token || work.lastOfficial != result.official || work.lastGame != result.game {
					work.observed = true
					work.lastRoot, work.lastToken = result.root, result.token
					work.lastOfficial, work.lastGame = result.official, result.game
					s.Dispatch(state.Event{Kind: state.DownloadProcessesObserved, Token: result.token, Enabled: result.official, Focused: result.game, Since: time.Now()})
				}
			}
		default:
		}
	}
	observer, ok := s.GameDownloads.(DownloadProcessObserver)
	if !ok || !s.Model.NormalMode || s.Model.Managed.Root == "" || s.Model.Download.Request == 0 || s.ctx.Err() != nil {
		if s.rx.sig != nil {
			cancelTimer(&s.rx.sig.downloadProcCancel)
		}
		return
	}
	schedule := func(d time.Duration) {
		if c == nil || s.rx.sig == nil {
			return
		}
		cancelTimer(&s.rx.sig.downloadProcCancel)
		s.rx.sig.downloadProcCancel = c.After(max(d, time.Millisecond), func() {
			s.rx.sig.downloadProcCancel = nil
			s.pump()
		})
	}
	if work.pending {
		schedule(downloadProcessInterval)
		return
	}
	if !work.next.IsZero() && s.now.Before(work.next) {
		schedule(work.next.Sub(s.now))
		return
	}
	if work.out == nil {
		work.out = make(chan downloadProcessObservation, 1)
	}
	work.pending = true
	work.next = s.now.Add(downloadProcessInterval)
	schedule(downloadProcessInterval)
	root, token, out, lifetime, wake := s.Model.Managed.Root, s.Model.Download.Request, work.out, s.ctx, s.wake
	go func() {
		ctx, cancel := context.WithTimeout(lifetime, downloadProcessInterval)
		defer cancel()
		official, game, err := observer.ObserveDownloadProcesses(ctx)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		result := downloadProcessObservation{root: root, token: token, official: official, game: game, err: err}
		select {
		case out <- result:
		case <-lifetime.Done():
			return
		}
		if wake != nil {
			wake()
		}
	}()
}
