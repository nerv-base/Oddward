// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type TelemetryBackend interface {
	Available() bool
	Active(context.Context) error
	Clear() error
	ValidReport(message, details string) bool
	ReportDetails(ctx context.Context, code, id, message, diagnostics, log string) (string, error)
}

type ReportJournal interface {
	Phase(download, managed uint8)
	Failure(part, previous, current string)
	Snapshot(download, managed uint8) string
	Clear()
}

type StationServices struct {
	BackgroundOverride             bool
	Notify                         func(context.Context, string) error
	Telemetry                      TelemetryBackend
	TelemetryVersion, TelemetryURL string
	CloudSystem                    string
	CloudStack                     string
	CloudLog                       ReportJournal
	SaveStation                    func(state.StationPreferences) error
	PreloadPolicy                  func(int64, bool)
	PrebuildPolicy                 func(bool)
	ShowWindow                     func()
	WindowVisible                  func() bool
}
type stationTasks struct {
	feedback      cloudDraft
	results       chan state.Event
	pending       *state.StationPreferences
	writes        sync.WaitGroup
	lock          sync.Mutex
	writing       bool
	cancel        context.CancelFunc
	reportID      string
	hidden        bool
	hiddenRequest uint64
	revision      uint64
	clearing      chan struct{}
}

func (s *Shell) stationWindow(previous state.Model) {
	p := s.Model.Managed
	// 仅认领本次成功启动后由我们收起的窗口。观察丢失不代表游戏已退出。
	if previous.Managed.Phase == state.ManagedStarting && p.Phase == state.ManagedRunning && s.Model.Station.HideOnLaunch && s.HideWindow != nil && s.ShowWindow != nil {
		if s.WindowVisible == nil || s.WindowVisible() {
			s.station.hidden = true
			s.station.hiddenRequest = p.Request
			s.HideWindow()
		}
	}
	if s.station.hidden && previous.Managed.Phase == state.ManagedRunning && p.Phase != state.ManagedRunning {
		if (p.Phase == state.ManagedExited || p.Phase == state.ManagedFailed) && s.station.hiddenRequest == p.Request && s.Model.Station.RestoreOnExit && s.ShowWindow != nil && (s.WindowVisible == nil || !s.WindowVisible()) {
			s.ShowWindow()
		}
		s.WindowOperated()
	}
}

func (s *Shell) WindowOperated() { s.station.hidden = false }

func (s *Shell) syncStation() {
	t := &s.station
	if t.results == nil {
		t.results = make(chan state.Event, 4)
		s.stationPolicy()
		if s.Model.Station.Welcome.Version == "" {
			s.setActive(s.Model.Station.Telemetry)
		}
	}
	for {
		select {
		case e := <-t.results:
			if e.Kind == state.StationSaveError {
				if e.Token != t.revision {
					continue
				}
				if e.Enabled && s.Model.Station.Telemetry {
					s.setActive(false)
				}
				if s.Model.Station.Welcome.Saving && !s.Model.Station.Telemetry {
					s.setActive(false)
				}
				if !e.Enabled && s.Model.Station.Telemetry && t.cancel == nil && (s.Model.Station.Welcome.Version == "" || s.Model.Station.Welcome.Saving) {
					s.setActive(true)
				}
			}
			s.Dispatch(e)
		default:
			return
		}
	}
}

func (s *Shell) stationPolicy() {
	if s.PrebuildPolicy != nil {
		s.PrebuildPolicy(s.Model.Station.Prebuild)
	}
	if s.PreloadPolicy != nil {
		s.PreloadPolicy(s.Model.Station.GameLimitKiB, s.Model.Station.PausePreload)
	}
}

func (s *Shell) setActive(on bool) {
	t := &s.station
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	backend := s.Telemetry
	if backend == nil {
		return
	}
	if !on {
		if t.clearing != nil {
			select {
			case <-t.clearing:
			default:
				return
			}
		}
		done := make(chan struct{})
		t.clearing = done
		t.writes.Add(1)
		go func() { defer t.writes.Done(); defer close(done); _ = backend.Clear() }()
		return
	}
	if !backend.Available() {
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	t.cancel = cancel
	cleared := t.clearing
	go func() {
		if cleared != nil {
			select {
			case <-ctx.Done():
				return
			case <-cleared:
			}
		}

		for ctx.Err() == nil {
			_ = backend.Active(ctx)
			now := time.Now().UTC()
			timer := time.NewTimer(now.Truncate(24 * time.Hour).Add(24 * time.Hour).Sub(now))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
}

func (s *Shell) stationResult(e state.Event) {
	select {
	case s.station.results <- e:
		s.wake()
	case <-s.ctx.Done():
	}
}

func (s *Shell) persistStation() {
	s.stationPolicy()
	p := s.Model.Station.StationPreferences
	t := &s.station
	if !p.Telemetry && t.cancel != nil {
		s.setActive(false)
	}
	if s.SaveStation == nil {
		return
	}
	// 串行写入，队列中只保留最近一次完整选择。退出前等待已接受的写入。
	t.lock.Lock()
	defer t.lock.Unlock()
	t.revision++
	t.pending = &p
	if t.writing {
		return
	}
	t.writing = true
	t.writes.Add(1)
	go func() {
		defer t.writes.Done()
		for {
			t.lock.Lock()
			if t.pending == nil {
				t.writing = false
				t.lock.Unlock()
				return
			}
			next, revision := *t.pending, t.revision
			t.pending = nil
			t.lock.Unlock()
			err := s.SaveStation(next)
			s.stationResult(state.Event{Kind: state.StationSaveError, Enabled: err != nil, Token: revision})
		}
	}()
}

func newReportID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func (s *Shell) sendReport() {
	backend := s.Telemetry
	if backend == nil || !backend.Available() {
		s.Dispatch(state.Event{Kind: state.StationResult})
		return
	}
	if s.station.reportID == "" {
		s.Dispatch(state.Event{Kind: state.StationResult})
		return
	}
	code, id := s.Model.Station.ReportCode, s.station.reportID
	message, details, attachment := s.station.feedback.payload()
	go func() {
		receipt, err := backend.ReportDetails(s.ctx, code, id, message, details, attachment)
		if err != nil {
			receipt = ""
		}
		s.stationResult(state.Event{Kind: state.StationResult, Message: receipt})
	}()
}
