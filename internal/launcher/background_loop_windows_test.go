// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"image"
	"io"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// 用一帧有明确片尾的视频触发真实播放器的结束信号。
type finiteBackground struct {
	sent     bool
	duration time.Duration
}

func (d *finiteBackground) Duration() time.Duration { return d.duration }

func (d *finiteBackground) Next() (ui.VideoFrame, error) {
	if d.sent {
		return ui.VideoFrame{}, io.EOF
	}
	d.sent = true
	return ui.VideoFrame{Image: image.NewRGBA(image.Rect(0, 0, 16, 9)), Duration: d.duration}, nil
}

func (d *finiteBackground) Rewind() error {
	d.sent = false
	return nil
}

func loopingBackground(t *testing.T, duration time.Duration) *Shell {
	t.Helper()
	s := NewShell(settled(state.Ready))
	t.Cleanup(s.Dispose)
	s.Model.Media = state.MediaPlaying
	p, err := ui.NewVideoPlayer(&finiteBackground{duration: duration})
	if err != nil {
		t.Fatal(err)
	}
	s.Player = p.SetMuted(true)
	return s
}

func TestBackgroundReplayDrainsPreviousFrame(t *testing.T) {
	s := loopingBackground(t, 6*time.Second)
	tt := ui.NewTester(s.stageMount, 1024, 631)
	tt.Advance(time.Second)
	p := s.Player
	baseline := tt.Timers()
	for i := range 50 {
		tt.Advance(p.Duration() - p.Position())
		waitFor(t, tt, "到达片尾", p.Ended)
		// 同一帧中其他事件也会同步播放状态，不能提前重播或重复排队。
		for range 5 {
			s.syncMediaPlayState()
		}
		if p.Playing() || tt.Timers() > baseline+1 {
			t.Fatalf("第 %d 轮片尾仍有旧调度，播放=%v，定时器=%d，基线=%d", i+1, p.Playing(), tt.Timers(), baseline)
		}
		tt.Advance(100 * time.Millisecond)
		if !p.Playing() || p.Position() <= 0 || p.Position() >= time.Second || tt.Timers() > baseline {
			t.Fatalf("第 %d 轮重播异常，位置=%v，定时器=%d，基线=%d", i+1, p.Position(), tt.Timers(), baseline)
		}
	}
}

func TestBackgroundReplayRespectsPause(t *testing.T) {
	s := loopingBackground(t, 6*time.Second)
	tt := ui.NewTester(s.View, 1024, 631)
	p := s.Player
	tt.Advance(p.Duration() - p.Position())
	waitFor(t, tt, "到达片尾", p.Ended)
	tt.SetWindowHidden(true)
	tt.Advance(time.Second)
	if p.Playing() {
		t.Fatal("隐藏时不应重播")
	}
	tt.SetWindowHidden(false)
	tt.Advance(100 * time.Millisecond)
	if !p.Playing() || p.Position() == 0 {
		t.Fatal("恢复可见后未继续播放")
	}
}

func TestBackgroundReplayShortClip(t *testing.T) {
	s := loopingBackground(t, 500*time.Millisecond)
	tt := ui.NewTester(s.stageMount, 1024, 631)
	p := s.Player
	tt.Advance(p.Duration())
	waitFor(t, tt, "短片结束", p.Ended)
	tt.Advance(100 * time.Millisecond)
	if !p.Playing() || !p.Loop() {
		t.Fatal("定位到片头后的一秒内应复用原生循环，避免重复定位")
	}
	// 即使在定位期间暂停，恢复后也必须能再次收到片尾信号。
	p.Pause()
	tt.Advance(time.Second)
	if p.Loop() {
		t.Fatal("定位结束后应恢复按片尾重播")
	}
}
