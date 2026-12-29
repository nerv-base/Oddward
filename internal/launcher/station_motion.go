// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	tuningDuration     = 480 * time.Millisecond
	launchTurnDuration = 560 * time.Millisecond
	selectorDuration   = 210 * time.Millisecond
)

func (s *Shell) trackStationMotion(e *state.Event, previous *state.Model) {
	sig := s.rx.sig
	if sig == nil {
		return
	}
	if !s.motion() || !s.radioHome() {
		sig.coverTurn = coverTurn{}
	} else if e.Kind == state.StationCoverStep && previous.CoverID() != s.Model.CoverID() {
		old := sig.coverTurn
		sig.coverTurn = coverTurn{
			start:     s.now,
			from:      old.angle(old.progress(s.now)),
			direction: math.Copysign(1, float64(e.StationIndex)),
		}
	}
	if !s.motion() || !s.Model.Station.Record.Open || previous.Station.Record.ID != s.Model.Station.Record.ID {
		sig.gearSelectedAt = time.Time{}
	} else if e.Kind == state.StationGear && previous.Station.Record.Piece != s.Model.Station.Record.Piece {
		sig.gearSelectedAt = s.now
	}
}

// 盘沿、反光与波形共用一次切换的起点。反向时从当前角度接续。
type coverTurn struct {
	start           time.Time
	from, direction float64
}

func (turn coverTurn) angle(progress float64) float64 {
	if progress < .28 {
		t := 1 - progress/.28
		return turn.from*t*t + turn.direction*tuningAngle*(1-t*t)
	}
	t := (progress - .28) / .72
	return turn.direction * tuningAngle * (1 - t*t*(3-2*t))
}

func (turn coverTurn) progress(now time.Time) float64 {
	return min(1, max(0, float64(now.Sub(turn.start))/float64(tuningDuration)))
}

func (turn coverTurn) frame(p *ui.Painter) float64 {
	if turn.direction == 0 {
		return 1
	}
	t := turn.progress(p.Now())
	if t < 1 {
		p.RepaintNext()
	}
	return t
}

func (turn coverTurn) rotation(p *ui.Painter) float64 {
	return turn.angle(turn.frame(p))
}

// 每格依次收窄、回弹，左右切换时波峰方向相反。
func (turn coverTurn) wave(t float64, i int) float32 {
	if t >= 1 {
		return 1
	}
	if turn.direction < 0 {
		i = 10 - i
	}
	phase := (t - .042*float64(i)) / .58
	if phase <= 0 || phase >= 1 {
		return 1
	}
	return 1 - float32(.55*math.Sin(2*math.Pi*phase)*math.Sin(math.Pi*phase))
}

type stationIndicator uint8

var (
	railIndicator    = newIndicator(0)
	poolIndicator    = newIndicator(1)
	sectionIndicator = newIndicator(2)
)

func newIndicator(id stationIndicator) *ui.Transition {
	return &ui.Transition{
		Match: id, Position: true, Size: true,
		Animation: ui.Animation{Duration: selectorDuration, Ease: ui.CubicBezier(.33, 0, .16, 1)},
	}
}

func (s *Shell) indicatorMotion(transition *ui.Transition) style.Attr {
	if !s.motion() {
		return style.Attr{}
	}
	return ui.Animate(transition)
}

// 延迟返回的封面只走剩余的路程，避免图片加载时重播动效。
func (turn coverTurn) arrive(art ui.Element) {
	if turn.direction == 0 {
		return
	}
	prefs := ui.Current().Preferences()
	fade := !prefs.HighContrast && !prefs.ReduceTransparency
	remaining := func(now time.Time) float32 {
		t := max(0, 1-float32(now.Sub(turn.start))/float32(pageEnterDuration))
		return t * t * t
	}
	initial := remaining(ui.Current().Now())
	if initial == 0 {
		return
	}
	offset := ui.NewSignal(initial)
	art.Style(style.Dynamic(func() style.Attr {
		t := offset.Get()
		position := style.X(float32(turn.direction) * coverArrivalDistance * t)
		if !fade {
			return position
		}
		return style.Of(position, style.Opacity(coverArtOpacity-.55*t))
	}))
	ui.OnFrame(func(frame ui.Frame) bool {
		t := remaining(frame.Now)
		offset.Set(t)
		return t > 0
	})
}
