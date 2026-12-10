// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// UpdateOffer is what a check found.
type UpdateOffer struct {
	Version, Notes string
	Size           int64
	Newer          bool
}

// UpdateBackend checks for and stages the launcher's own updates. Stage
// works on the offer the last Check returned. Calls run off the UI thread
// except Restart, which only starts the stub.
type UpdateBackend interface {
	Check(ctx context.Context) (UpdateOffer, error)
	Stage(ctx context.Context, progress func(done, total int64)) error
	Restart() error
	SaveSkipped(ctx context.Context, version string) error
}

// NetworkBackend validates, applies and persists the network preference.
type NetworkBackend interface {
	Apply(ctx context.Context, n state.NetworkState) error
}

// startWork runs fn off the UI thread and hands its event back through out,
// which only the UI thread drains.
func (s *Shell) startWork(out chan state.Event, fn func(ctx context.Context) state.Event) {
	ctx, wake := s.ctx, s.wake
	go func() {
		ev := fn(ctx)
		select {
		case out <- ev:
			if wake != nil && ctx.Err() == nil {
				wake()
			}
		case <-ctx.Done():
		}
	}()
}

func (s *Shell) applyUpdateEffect(f state.Effect) bool {
	switch f.Kind {
	case state.CheckForUpdate:
		if b := s.UpdateBackend; b != nil {
			s.startWork(s.workOut, func(ctx context.Context) state.Event {
				o, err := b.Check(ctx)
				if err != nil {
					return state.Event{Kind: state.UpdateCheckFailed, Token: f.Token, Message: state.BriefError(err)}
				}
				return state.Event{Kind: state.UpdateChecked, Token: f.Token, Message: o.Version, Body: o.Notes, Total: o.Size, Enabled: o.Newer}
			})
		}
	case state.StageUpdate:
		if b := s.UpdateBackend; b != nil {
			progress, wake := s.updateProgress, s.wake
			s.startWork(s.workOut, func(ctx context.Context) state.Event {
				err := b.Stage(ctx, func(done, total int64) {
					ev := state.Event{Kind: state.UpdateProgress, Token: f.Token, Downloaded: done, Total: total}
					// Keep only the newest report; the UI reads it next frame.
					select {
					case <-progress:
					default:
					}
					select {
					case progress <- ev:
						if wake != nil {
							wake()
						}
					default:
					}
				})
				if err != nil {
					return state.Event{Kind: state.UpdateStageFailed, Token: f.Token, Message: state.BriefError(err)}
				}
				return state.Event{Kind: state.UpdateStaged, Token: f.Token}
			})
		}
	case state.SaveSkippedVersion:
		if b := s.UpdateBackend; b != nil {
			ctx, version := s.ctx, f.Path
			go b.SaveSkipped(ctx, version) // best effort: a lost skip only means one more prompt
		}
	case state.RestartForUpdate:
		if b := s.UpdateBackend; b != nil {
			if err := b.Restart(); err != nil {
				s.Dispatch(state.Event{Kind: state.UpdateRestarted, Message: "无法启动新版本：" + state.BriefError(err)})
			} else {
				s.Dispatch(state.Event{Kind: state.UpdateRestarted})
			}
		}
	case state.SaveNetwork:
		if b := s.NetworkBackend; b != nil {
			n := s.Model.Network
			s.startWork(s.workOut, func(ctx context.Context) state.Event {
				if err := b.Apply(ctx, n); err != nil {
					return state.Event{Kind: state.NetworkSaveFailed, Token: f.Token, Message: err.Error()}
				}
				return state.Event{Kind: state.NetworkSaved, Token: f.Token}
			})
		} else {
			s.Dispatch(state.Event{Kind: state.NetworkSaved, Token: f.Token})
		}
	default:
		return false
	}
	return true
}

// syncUpdate runs on the UI thread from tick.
func (s *Shell) syncUpdate() {
	for {
		// Progress reports are drained ahead of completion events: the staging
		// worker sends its last byte count and its "staged" result back to back,
		// and the ready transition must not win the race and drop that count.
		for {
			select {
			case ev := <-s.updateProgress:
				s.Dispatch(ev)
				continue
			default:
			}
			break
		}
		select {
		case ev := <-s.workOut:
			s.Dispatch(ev)
			continue
		default:
		}
		break
	}
	if s.UpdateBackend != nil && s.Model.CheckUpdates && !s.updateAutoChecked && s.Model.Update.Phase == state.SelfUpdateIdle {
		s.updateAutoChecked = true
		s.Dispatch(state.Event{Kind: state.UpdateCheck})
	}
}

func megabytes(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }

func updatePercent(u state.UpdateState) int {
	if u.Size <= 0 {
		return 0
	}
	return int(u.Downloaded * 100 / u.Size)
}

// updatePill sits left of the window controls pill while a release waits.
func (s *Shell) updatePill() {
	c := ui.Current()
	u := s.Model.Update
	if !state.UpdateOffered(u.Phase) {
		return
	}
	label, icon := "Oddward 新版本 v"+u.Version, "\uE896"
	switch u.Phase {
	case state.SelfUpdateDownloading:
		label = fmt.Sprintf("正在下载 %d%%", updatePercent(u))
	case state.SelfUpdateReady:
		label, icon = "重启以更新", "\uE72C"
	}
	display := func() string {
		width := c.Size().Get().Width
		if width > 0 && width < 1160 && u.Phase == state.SelfUpdateAvailable {
			return "v" + u.Version
		}
		return label
	}
	tone := s.tone()
	fg := s.onTone()
	hoverStyle := style.Of(
		style.Background(tone.Mix(pureWhite, .16)),
		style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 22, Spread: 0, Color: tone.Alpha(.55)}),
	)
	b := ui.ButtonBase().Key("update-pill").Label(label).Tooltip("查看 Oddward 更新").
		Style(
			style.Height(captionPillHeight), style.Radius(captionPillHeight/2), style.Padding(0, 13), style.Gap(6), style.Align(style.Center),
			style.Background(tone), style.TextColor(fg), style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.28)),
			style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: tone.Alpha(.38)}),
			style.Hover(hoverStyle), style.FocusVisible(hoverStyle),
			style.Pressed(style.Opacity(.86)),
		)
	b.Children(func() {
		glyph(icon, 12)
		ui.Text(display).Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true))
	}).OnClick(func() { s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails}) })
}

func (s *Shell) updatePanel() {
	u := s.Model.Update
	toneText := s.toneText()
	ui.Column().Key("update-content").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Gap(14)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text("v"+u.Version).Style(style.Font(monoFont), style.FontSize(30), style.FontWeight(700), style.TextColor(toneText))
			ui.Row().Style(style.Height(24), style.Padding(0, 10), style.Radius(12), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10))).Children(func() {
				ui.Text("当前 v"+u.Current+" · "+megabytes(u.Size)).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
			})
		})
		ui.Text("更新说明").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(muted))
		notes := u.Notes
		if notes == "" {
			notes = "这个版本没有附带说明。"
		}
		ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(60), style.Radius(14), style.Padding(12, 14), style.Background(style.RGBA(255, 255, 255, .04)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08))).Children(func() {
			ui.ScrollView().Key("update-notes").Style(style.Width(style.Fill), style.Height(style.Fill)).Scrollbars(true).Children(func() {
				ui.Text(notes).Style(style.FontSize(13), style.LineHeight(1.75))
			})
		})
		switch u.Phase {
		case state.SelfUpdateDownloading:
			ui.Row().Style(style.Width(style.Fill)).Children(func() {
				ui.Text("正在下载并校验").Style(style.FontSize(13), style.Grow(1))
				mono(fmt.Sprintf("%d%%", updatePercent(u)), 13).Style(style.TextColor(toneText))
			})
			ui.ProgressBar(float64(updatePercent(u))/100).Key("update-progress").Label("更新下载进度").Style(style.Width(style.Fill), style.Height(4), style.MinHeight(4))
			ui.Text(megabytes(u.Downloaded)+" / "+megabytes(u.Size)+" · 当前版本不受影响").Style(style.FontSize(12), style.TextColor(muted))
		case state.SelfUpdateReady:
			ui.Text("新版本已就绪，重启后生效。旧版本会保留一份，以便出错时回退。").Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))
		}
		if u.Error != "" {
			ui.Text(u.Error).Style(style.FontSize(12), style.TextColor(warning), style.LineHeight(1.5))
		}
		blocked := state.UpdateBlocked(s.Model)
		if u.Phase == state.SelfUpdateReady && blocked {
			ui.Text("游戏或登录组件仍在运行，结束后再重启更新。").Style(style.FontSize(12), style.TextColor(warning), style.LineHeight(1.5))
		}
		switch u.Phase {
		case state.SelfUpdateAvailable:
			s.accentButton("update-now", "立即更新").Style(style.Height(44), style.Radius(22), style.Width(style.Fill)).AutoFocus().OnClick(func() {
				s.Dispatch(state.Event{Kind: state.UpdateDownload})
			})
		case state.SelfUpdateReady:
			if blocked {
				s.quietButton("update-restart", "重启并更新", true).Style(style.Height(44), style.Radius(22), style.Width(style.Fill))
				break
			}
			s.accentButton("update-restart", "重启并更新").Style(style.Height(44), style.Radius(22), style.Width(style.Fill)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.UpdateRestart})
			})
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			s.quietButton("update-later", "稍后", false).Style(style.Grow(1), style.Height(40)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.Dismiss})
			})
			if u.Phase == state.SelfUpdateAvailable {
				s.quietButton("update-skip", "跳过此版本", false).Style(style.Grow(1), style.Height(40)).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.UpdateSkip})
				})
			}
		})
	})
}

// versionSetting is the settings row with the version and a manual check.
func (s *Shell) versionSetting() {
	u := s.Model.Update
	version, status := "开发版本", ""
	if u.Current != "" {
		version = "v" + u.Current
	}
	switch u.Phase {
	case state.SelfUpdateIdle:
		status = "尚未检查更新"
	case state.SelfUpdateChecking:
		status = "正在检查更新…"
	case state.SelfUpdateCurrent:
		status = "已是最新版本"
	case state.SelfUpdateFailed:
		status = u.Error
	case state.SelfUpdateAvailable, state.SelfUpdateDownloading, state.SelfUpdateReady:
		status = "发现新版本 v" + u.Version
	}
	ui.Row().Key("version-setting").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text("当前版本").Style(style.FontSize(14), style.FontWeight(500))
				ui.Row().Style(style.Height(22), style.Padding(0, 8), style.Radius(11), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .08))).Children(func() {
					mono(version, 11).Style(style.TextColor(paper))
				})
			})
			if status != "" {
				ui.Text(status).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
			}
		})
		if state.UpdateOffered(u.Phase) {
			s.accentButton("open-update", "查看更新").Style(style.Height(34), style.Radius(17), style.Padding(0, 14)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails})
			})
		} else {
			busy := u.Phase == state.SelfUpdateUnsupported || u.Phase == state.SelfUpdateChecking
			s.quietButton("check-update", "检查更新", busy).Style(style.Height(34), style.Radius(10), style.Padding(0, 14)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.UpdateCheck, Enabled: true})
			})
		}
	})
}
