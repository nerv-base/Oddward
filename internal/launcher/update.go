// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const oddwardReleasesBaseURL = "https://github.com/nerv-base/Oddward/releases"

// UpdateOffer is what a check found.
type UpdateOffer struct {
	Version, Notes, Published string
	Size                      int64
	Newer                     bool
}

// UpdateNotesQuery asks for display-only Markdown release notes.
type UpdateNotesQuery struct {
	From           string
	To             string
	Fallback       string
	IncludeHistory bool
}

// UpdateNotesResult carries loaded Markdown release notes.
type UpdateNotesResult struct {
	Markdown string
	Source   string
	Versions int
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

// UpdateNotesBackend reads display-only Markdown release notes, cover artwork
// and post-update reading preferences. It never participates in update signing.
type UpdateNotesBackend interface {
	FetchNotes(ctx context.Context, q UpdateNotesQuery) (UpdateNotesResult, error)
	FetchImage(ctx context.Context, rawURL string) ([]byte, error)
	SaveLastSeenVersion(ctx context.Context, version string) error
	SaveShowNotesAfterUpdate(ctx context.Context, enabled bool) error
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
				return state.Event{
					Kind:            state.UpdateChecked,
					Token:           f.Token,
					Message:         o.Version,
					Body:            o.Notes,
					UpdatePublished: o.Published,
					Total:           o.Size,
					Enabled:         o.Newer,
				}
			})
		}
	case state.OpenUpdateRelease:
		if s.OpenURL != nil {
			s.OpenURL(releaseTagURL(f.Path))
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
	case state.FetchUpdateNotes:
		q := UpdateNotesQuery{
			From:           f.UpdateNotes.From,
			To:             f.UpdateNotes.To,
			Fallback:       f.UpdateNotes.Fallback,
			IncludeHistory: f.UpdateNotes.IncludeHistory,
		}
		if b := s.UpdateNotesBackend; b != nil {
			s.startWork(s.workOut, func(ctx context.Context) state.Event {
				res, err := b.FetchNotes(ctx, q)
				if err != nil {
					return state.Event{Kind: state.UpdateNotesFailed, Token: f.Token, Message: state.BriefError(err)}
				}
				return state.Event{
					Kind:                state.UpdateNotesLoaded,
					Token:               f.Token,
					Body:                res.Markdown,
					Message:             res.Source,
					UpdateNotesVersions: res.Versions,
				}
			})
		} else if strings.TrimSpace(q.Fallback) != "" {
			s.Dispatch(state.Event{
				Kind:                state.UpdateNotesLoaded,
				Token:               f.Token,
				Body:                q.Fallback,
				Message:             "manifest-fallback",
				UpdateNotesVersions: 1,
			})
		} else {
			s.Dispatch(state.Event{
				Kind:    state.UpdateNotesFailed,
				Token:   f.Token,
				Message: Localize("当前环境未连接更新公告源，请在 GitHub 查看发布说明。"),
			})
		}
	case state.SaveLastSeenVersion:
		if b := s.UpdateNotesBackend; b != nil {
			ctx, version := s.ctx, f.Path
			go b.SaveLastSeenVersion(ctx, version)
		}
	case state.SaveShowUpdateNotes:
		if b := s.UpdateNotesBackend; b != nil {
			ctx, enabled := s.ctx, f.Enabled
			go b.SaveShowNotesAfterUpdate(ctx, enabled)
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
	s.promptAfterUpdate()
	if s.UpdateBackend != nil && s.Model.CheckUpdates && !s.updateAutoChecked && s.Model.Update.Phase == state.SelfUpdateIdle {
		s.updateAutoChecked = true
		s.Dispatch(state.Event{Kind: state.UpdateCheck})
	}
}

func (s *Shell) promptAfterUpdate() {
	if !s.PlayOpening && s.PostUpdatePromptPending && !s.postUpdatePrompted && s.Model.Update.ShowNotesAfterUpdate &&
		s.Model.Update.Current != "" && s.Model.Overlay == state.NoOverlay && s.Model.Page == state.Home {
		s.postUpdatePrompted = true
		s.PostUpdatePromptPending = false
		s.Dispatch(state.Event{
			Kind:    state.UpdateOpenChangelog,
			Path:    s.PostUpdatePromptFrom,
			Message: s.Model.Update.Current,
			Enabled: true,
		})
	}
}

func megabytes(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }

func updatePercent(u state.UpdateState) int {
	if u.Size <= 0 {
		return 0
	}
	return int(u.Downloaded * 100 / u.Size)
}

func releaseTagURL(version string) string {
	v := strings.TrimSpace(strings.TrimPrefix(version, "v"))
	if v == "" {
		return oddwardReleasesBaseURL
	}
	return oddwardReleasesBaseURL + "/tag/v" + v
}

func (s *Shell) updateNotesDisplayMarkdown() string {
	u := s.Model.Update
	if strings.TrimSpace(u.NotesMarkdown) != "" {
		return u.NotesMarkdown
	}
	if u.DialogMode == state.UpdateDialogOffer && strings.TrimSpace(u.Notes) != "" {
		return u.Notes
	}
	return ""
}

// updatePill sits left of the window controls pill while a release waits.
func (s *Shell) updatePill() {
	c := ui.Current()
	u := s.Model.Update
	if !state.UpdateOffered(u.Phase) {
		return
	}
	label, icon := Localize("Oddward 新版本 v")+u.Version, "\uE896"
	switch u.Phase {
	case state.SelfUpdateDownloading:
		label = fmt.Sprintf(Localize("正在下载 %d%%"), updatePercent(u))
	case state.SelfUpdateReady:
		label, icon = Localize("重启以更新"), "\uE72C"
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
	b := ui.ButtonBase().Key("update-pill").Label(label).Tooltip(Localize("查看 Oddward 更新")).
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

// 双栏更新提示和单栏更新日志复用弹窗，进度刷新时保留正文滚动位置。
func (s *Shell) updateDialogMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	ui.Overlay(func() {
		ui.Box().Key("modal-backdrop").Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Background(style.RGBA(4, 6, 12, .74)),
			style.Dynamic(func() style.Attr {
				prefs := c.Preferences()
				return style.Of(s.overlayBackdropMotionAttrs(prefs.HighContrast || prefs.ReduceTransparency)...)
			}),
		)

		wrapAttrs := []style.Attr{
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(style.Center), style.Align(style.Center), style.Padding(sheetInset),
		}
		wrapAttrs = append(wrapAttrs, s.dialogMotionAttrs()...)
		wrap := ui.Row().Key("modal-panel-wrap").Style(wrapAttrs...).PassThrough(true).Modal()
		wrap.OverlayShortcut(0, ui.KeyEscape, func() {
			s.Dispatch(state.Event{Kind: state.Dismiss})
		})
		wrap.Children(func() {
			ui.DynamicOn(func() state.UpdateDialogMode {
				return sig.updateDialogMode.Get()
			}, func(mode state.UpdateDialogMode) {
				if mode == state.UpdateDialogChangelog {
					s.updateChangelogModal(c)
					return
				}
				s.updateOfferModal(c)
			})
		})
	})
}

// updateQuietCheckbox renders a low-key inline checkbox so secondary dialog
// preferences do not visually compete with the primary CTA button.
func (s *Shell) updateQuietCheckbox(key, label string, checked bool, event state.EventKind) {
	sig := ui.NewSignal(checked)
	tone := s.tone()
	fg := s.onTone()
	boxFill := style.RGBA(255, 255, 255, .05)
	boxBorder := style.RGBA(255, 255, 255, .24)
	if checked {
		boxFill = tone.Alpha(.88)
		boxBorder = tone
	}
	cb := ui.CheckboxBase(sig).Key(key).Label(label).Style(
		style.Align(style.Center), style.Gap(8), style.Padding(2, 0),
		style.TextColor(muted),
		style.Hover(style.TextColor(paper)),
	)
	cb.Children(func() {
		ui.Row().Style(
			style.Width(15), style.Height(15), style.Radius(4), style.NoShrink(true),
			style.Justify(style.Center), style.Align(style.Center),
			style.Background(boxFill), style.BorderWidth(1), style.BorderColor(boxBorder),
			style.TextColor(fg),
		).Children(func() {
			if checked {
				glyph("\uE73E", 10)
			}
		})
		ui.Text(label).Style(style.FontSize(12), style.SingleLine(true))
	}).OnChange(func() {
		s.Dispatch(state.Event{Kind: event, Enabled: sig.Peek()})
	})
}

func (s *Shell) updateOfferModal(c *ui.Context) {
	sig := s.ensureSignals()
	panel := ui.Row().Key("panel").Style(
		style.Width(func() style.Length {
			return style.Px(min(updateOfferDialogWidth, max(320, c.Size().Get().Width-2*sheetInset)))
		}),
		style.Height(func() style.Length {
			return style.Px(min(updateDialogMaxHeight, max(320, c.Size().Get().Height-2*sheetInset)))
		}),
		style.Padding(0), style.Gap(0), style.Radius(updateDialogRadius), style.Overflow(style.Clip),
		style.Shadow(style.BoxShadow{X: 0, Y: 28, Blur: 70, Spread: -4, Color: style.RGBA(0, 0, 0, .66)}),
	).Role(ui.RoleDialog).Label(Localize("Oddward 更新")).
		Style(style.Background(albumBase)).
		OnPressOutside(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })

	panel.Children(func() {
		// Left hero poster + version metadata + action rail.
		ui.Column().Key("update-left-pane").Style(
			style.Width(updateDialogLeftWidth), style.NoShrink(true), style.Height(style.Fill),
			style.Padding(24, 22, 22, 24), style.Gap(0),
		).Children(func() {
			ui.Dynamic(func() {
				_ = sig.overlayContent.Get()
				hero, _ := extractReleaseHeroCover(sig.updateNotesMD.Get())
				s.updateOfferLeftPane(c, hero)
			})
		})

		// Subtle inset hairline separating the poster rail from the changelog body.
		ui.Column().Style(style.Width(1), style.Height(style.Fill), style.Padding(24, 0)).Children(func() {
			ui.Box().Style(style.Width(1), style.Grow(1), style.Background(style.RGBA(255, 255, 255, .07)))
		})

		// Right reading canvas: starts immediately with title & release notes (hero cover promoted left).
		ui.Box().Key("update-right-pane").Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
			s.updateMarkdownSurface(c, updateCoverOfferMaxHeight, true, 28, 42, 34, 28)
		})

		ui.Box().Style(style.Position(style.Absolute), style.Top(14), style.Right(14)).Children(func() {
			s.iconButton("dismiss", Localize("关闭面板"), "\uE8BB", 28, func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
		})
	})
}

func (s *Shell) updateOfferLeftPane(c *ui.Context, hero releaseHeroCover) {
	u := s.Model.Update
	toneText := s.toneText()

	if hero.ImageURL != "" {
		posterH := updatePosterMaxHeight
		if u.External || u.Phase == state.SelfUpdateDownloading || u.Phase == state.SelfUpdateReady || u.Error != "" {
			posterH = updatePosterCompactHeight
		}
		s.renderHeroPoster(c, hero, updateDialogLeftWidth-46, posterH)
		ui.Box().Style(style.Grow(1))

		// Compact version + metadata strip right above actions.
		ui.Column().Key("update-version-card").Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(7)).Children(func() {
				ui.Icon(brandSymbol()).Style(style.Width(16), style.Height(16), style.TextColor(muted)).Label(Localize("Oddward 标志"))
				ui.Text(Localize("发现新版本")).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(paper))
				ui.Box().Style(style.Grow(1))
				if u.Current != "" {
					mono("v"+u.Current, 11.5).Style(style.TextColor(muted))
					ui.Box().Style(style.TextColor(muted)).Children(func() { glyph("\uEBE7", 11) })
				}
				mono("v"+u.Version, 13).Style(style.FontWeight(700), style.TextColor(toneText))
			})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				var meta []string
				if d := formatReleaseShortDate(u.Published); d != "" {
					meta = append(meta, d)
				}
				if u.Size > 0 {
					meta = append(meta, megabytes(u.Size))
				}
				if u.NotesVersions > 1 {
					meta = append(meta, fmt.Sprintf(Localize("已合并 %d 个版本"), u.NotesVersions))
				}
				if len(meta) > 0 {
					ui.Text(strings.Join(meta, " · ")).Style(style.Font(monoFont), style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
				}
				ui.Box().Style(style.Grow(1))
				if s.OpenURL != nil && !u.External {
					url := releaseTagURL(u.Version)
					b := ui.ButtonBase().Key("update-open-github").Label(Localize("在 GitHub 查看 Release")).
						Style(
							style.Padding(0), style.Gap(3), style.Align(style.Center),
							style.Background(style.Transparent), style.TextColor(muted),
							style.Hover(style.TextColor(toneText)),
						)
					b.Children(func() {
						ui.Text("GitHub").Style(style.FontSize(11.5), style.FontWeight(500), style.SingleLine(true))
						glyph("\uE8A7", 10.5)
					}).OnClick(func() { s.OpenURL(url) })
				}
			})
		})
		ui.Box().Style(style.Height(14))
	} else {
		// Graceful fallback when a release has no cover artwork: clean Starward-style spec rail.
		ui.Row().Style(style.Align(style.Center), style.Gap(7)).Children(func() {
			ui.Icon(brandSymbol()).Style(style.Width(18), style.Height(18), style.TextColor(muted)).Label(Localize("Oddward 标志"))
			ui.Text("Oddward").Style(style.Font(monoFont), style.FontSize(12.5), style.TextColor(muted))
		})
		ui.Box().Style(style.Height(8))
		ui.Text(Localize("发现新版本")).Style(style.FontSize(22), style.FontWeight(700), style.TextColor(paper))
		ui.Box().Style(style.Height(10))
		ui.Row().Key("update-version-card").Style(style.Align(style.Center), style.Gap(7)).Children(func() {
			if u.Current != "" {
				mono("v"+u.Current, 14).Style(style.TextColor(muted))
				ui.Box().Style(style.TextColor(muted)).Children(func() { glyph("\uEBE7", 13) })
			}
			mono("v"+u.Version, 15).Style(style.FontWeight(700), style.TextColor(toneText))
		})
		if u.NotesVersions > 1 {
			ui.Box().Style(style.Height(6))
			ui.Text(fmt.Sprintf(Localize("已合并 %d 个版本说明"), u.NotesVersions)).Style(style.FontSize(12), style.TextColor(muted))
		}
		ui.Box().Style(style.Height(18))
		ui.Column().Style(style.Width(style.Fill), style.Gap(9)).Children(func() {
			specRow := func(label, value string) {
				if value == "" {
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
					ui.Text(label).Style(style.Width(56), style.NoShrink(true), style.FontSize(12), style.TextColor(muted))
					ui.Text(value).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(paper), style.SingleLine(true))
				})
			}
			specRow(Localize("发布日期"), formatReleaseShortDate(u.Published))
			if u.Size > 0 {
				specRow(Localize("更新体积"), megabytes(u.Size))
			}
			if s.OpenURL != nil && !u.External {
				url := releaseTagURL(u.Version)
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
					ui.Text(Localize("相关链接")).Style(style.Width(56), style.NoShrink(true), style.FontSize(12), style.TextColor(muted))
					b := ui.ButtonBase().Key("update-open-github").Label(Localize("在 GitHub 查看 Release")).
						Style(
							style.Padding(0), style.Gap(4), style.Align(style.Center),
							style.Background(style.Transparent), style.TextColor(toneText),
							style.Hover(style.TextColor(paper)),
						)
					b.Children(func() {
						ui.Text("GitHub Release").Style(style.FontSize(12), style.FontWeight(500), style.SingleLine(true))
						glyph("\uE8A7", 11)
					}).OnClick(func() { s.OpenURL(url) })
				})
			}
		})
		ui.Box().Style(style.Grow(1))
	}

	switch u.Phase {
	case state.SelfUpdateDownloading:
		ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Width(style.Fill)).Children(func() {
				ui.Text(Localize("正在下载并校验")).Style(style.FontSize(12), style.TextColor(paper), style.Grow(1))
				mono(fmt.Sprintf("%d%%", updatePercent(u)), 12).Style(style.TextColor(toneText))
			})
			ui.ProgressBar(float64(updatePercent(u))/100).Key("update-progress").Label(Localize("更新下载进度")).Style(style.Width(style.Fill), style.Height(4), style.MinHeight(4))
			ui.Text(megabytes(u.Downloaded)+" / "+megabytes(u.Size)).Style(style.Font(monoFont), style.FontSize(11.5), style.TextColor(muted))
		})
		ui.Box().Style(style.Height(10))
	case state.SelfUpdateReady:
		ui.Text(Localize("新版本已就绪，重启后生效。")).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
		ui.Box().Style(style.Height(8))
	}
	if u.Error != "" {
		ui.Text(localizedFeedback(u.Error)).Style(style.FontSize(12), style.TextColor(warning), style.LineHeight(1.5))
		ui.Box().Style(style.Height(8))
	}
	blocked := state.UpdateBlocked(s.Model)
	if u.Phase == state.SelfUpdateReady && blocked {
		ui.Text(Localize("游戏或登录组件仍在运行，结束后再重启更新。")).Style(style.FontSize(12), style.TextColor(warning), style.LineHeight(1.5))
		ui.Box().Style(style.Height(8))
	}

	switch u.Phase {
	case state.SelfUpdateAvailable:
		label := Localize("立即更新")
		if u.External {
			label = Localize("下载 Linux 发行包")
			ui.Text(Localize("请选择原安装格式，AUR 用户请用包管理器升级。")).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
			ui.Box().Style(style.Height(8))
		}
		s.accentButton("update-now", label).Style(style.Height(38), style.Radius(19), style.Width(style.Fill)).AutoFocus().OnClick(func() {
			s.Dispatch(state.Event{Kind: state.UpdateDownload})
		})
		ui.Box().Style(style.Height(8))
	case state.SelfUpdateReady:
		if blocked {
			s.quietButton("update-restart", Localize("重启并更新"), true).Style(style.Height(38), style.Radius(19), style.Width(style.Fill))
		} else {
			s.accentButton("update-restart", Localize("重启并更新")).Style(style.Height(38), style.Radius(19), style.Width(style.Fill)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.UpdateRestart})
			})
		}
		ui.Box().Style(style.Height(8))
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		if u.Phase == state.SelfUpdateAvailable {
			s.quietButton("update-later", Localize("稍后"), false).Style(style.Width(74), style.NoShrink(true), style.Height(34), style.Radius(17), style.Padding(0, 12)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.Dismiss})
			})
			s.quietButton("update-skip", Localize("忽略此版本更新"), false).Style(style.Grow(1), style.Height(34), style.Radius(17), style.Padding(0, 12)).
				Tooltip(Localize("不再自动提示 v") + u.Version + Localize(" 更新，可在「关于」页手动检查")).
				OnClick(func() {
					s.Dispatch(state.Event{Kind: state.UpdateSkip})
				})
		} else {
			s.quietButton("update-later", Localize("稍后"), false).Style(style.Grow(1), style.Height(34), style.Radius(17)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.Dismiss})
			})
		}
	})

	ui.Box().Style(style.Height(12))
	s.updateQuietCheckbox("update-show-after-switch", Localize("重启后显示更新内容"), u.ShowNotesAfterUpdate, state.ToggleShowUpdateNotes)
}

func (s *Shell) updateChangelogModal(c *ui.Context) {
	sig := s.ensureSignals()
	ui.DynamicOn(func() bool {
		_ = sig.overlayContent.Get()
		if s.Model.Update.NotesIncludeHistory {
			return false
		}
		hero, _ := extractReleaseHeroCover(sig.updateNotesMD.Get())
		return hero.ImageURL != ""
	}, func(usePosterSplit bool) {
		if usePosterSplit {
			s.updatePosterChangelogModal(c)
			return
		}
		s.updateSinglePaneChangelogModal(c)
	})
}

func (s *Shell) updatePosterChangelogModal(c *ui.Context) {
	sig := s.ensureSignals()
	panel := ui.Row().Key("panel").Style(
		style.Width(func() style.Length {
			return style.Px(min(updateChangelogDialogWidth, max(320, c.Size().Get().Width-2*sheetInset)))
		}),
		style.Height(func() style.Length {
			return style.Px(min(updateDialogMaxHeight, max(320, c.Size().Get().Height-2*sheetInset)))
		}),
		style.Padding(0), style.Gap(0), style.Radius(updateDialogRadius), style.Overflow(style.Clip),
		style.Shadow(style.BoxShadow{X: 0, Y: 28, Blur: 70, Spread: -4, Color: style.RGBA(0, 0, 0, .66)}),
	).Role(ui.RoleDialog).Label(Localize("最近更新内容")).
		Style(style.Background(albumBase)).
		OnPressOutside(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })

	panel.Children(func() {
		ui.Column().Key("update-left-pane").Style(
			style.Width(updateDialogLeftWidth), style.NoShrink(true), style.Height(style.Fill),
			style.Padding(24, 22, 22, 24), style.Gap(0),
		).Children(func() {
			ui.Dynamic(func() {
				_ = sig.overlayContent.Get()
				u := s.Model.Update
				hero, _ := extractReleaseHeroCover(sig.updateNotesMD.Get())
				s.renderHeroPoster(c, hero, updateDialogLeftWidth-46, updatePosterMaxHeight)
				ui.Box().Style(style.Grow(1))

				ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(7)).Children(func() {
						ui.Icon(brandSymbol()).Style(style.Width(16), style.Height(16), style.TextColor(muted)).Label(Localize("Oddward 标志"))
						ui.Text(Localize("最近更新内容")).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(paper))
					})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
						if badge := changelogRangeBadge(u); badge != "" {
							mono(badge, 12.5).Style(style.FontWeight(600), style.TextColor(s.toneText()))
						}
						if u.NotesVersions > 1 {
							ui.Text(fmt.Sprintf(Localize("· 已合并 %d 个版本"), u.NotesVersions)).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
						}
					})
				})

				ui.Box().Style(style.Height(14))
				s.accentButton("changelog-ack", Localize("我知道了")).Style(style.Height(38), style.Radius(19), style.Width(style.Fill)).AutoFocus().OnClick(func() {
					s.Dispatch(state.Event{Kind: state.Dismiss})
				})
				if s.OpenURL != nil {
					ui.Box().Style(style.Height(8))
					targetURL := oddwardReleasesBaseURL
					if u.NotesTo != "" {
						targetURL = releaseTagURL(u.NotesTo)
					}
					s.quietButton("changelog-open-github", Localize("在 GitHub 查看"), false).Style(style.Width(style.Fill), style.Height(34), style.Radius(17)).OnClick(func() {
						s.OpenURL(targetURL)
					})
				}
				ui.Box().Style(style.Height(12))
				s.updateQuietCheckbox("changelog-show-after-switch", Localize("更新后自动显示"), u.ShowNotesAfterUpdate, state.ToggleShowUpdateNotes)
			})
		})

		ui.Column().Style(style.Width(1), style.Height(style.Fill), style.Padding(24, 0)).Children(func() {
			ui.Box().Style(style.Width(1), style.Grow(1), style.Background(style.RGBA(255, 255, 255, .07)))
		})

		ui.Box().Key("update-right-pane").Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
			s.updateMarkdownSurface(c, updateCoverReadMaxHeight, true, 28, 42, 34, 28)
		})

		ui.Box().Style(style.Position(style.Absolute), style.Top(14), style.Right(14)).Children(func() {
			s.iconButton("dismiss", Localize("关闭面板"), "\uE8BB", 28, func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
		})
	})
}

func (s *Shell) updateSinglePaneChangelogModal(c *ui.Context) {
	sig := s.ensureSignals()
	dialogLabel := Localize("更新日志")
	if !s.Model.Update.NotesIncludeHistory {
		dialogLabel = Localize("最近更新内容")
	}
	panel := ui.Column().Key("panel").Style(
		style.Width(func() style.Length {
			return style.Px(min(updateHistoryDialogWidth, max(320, c.Size().Get().Width-2*sheetInset)))
		}),
		style.Height(func() style.Length {
			return style.Px(min(updateDialogMaxHeight, max(320, c.Size().Get().Height-2*sheetInset)))
		}),
		style.Padding(0), style.Gap(0), style.Radius(updateDialogRadius), style.Overflow(style.Clip),
		style.Shadow(style.BoxShadow{X: 0, Y: 28, Blur: 70, Spread: -4, Color: style.RGBA(0, 0, 0, .66)}),
	).Role(ui.RoleDialog).Label(dialogLabel).
		Style(style.Background(albumBase)).
		OnPressOutside(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })

	panel.Children(func() {
		ui.Dynamic(func() {
			_ = sig.overlayContent.Get()
			u := s.Model.Update
			title := Localize("更新日志")
			if !u.NotesIncludeHistory {
				title = Localize("最近更新内容")
			}
			ui.Row().Style(
				style.Width(style.Fill), style.Height(56), style.NoShrink(true),
				style.Padding(0, 16, 0, 28), style.Align(style.Center), style.Gap(10),
			).Children(func() {
				ui.Icon(brandSymbol()).Style(style.Width(20), style.Height(20), style.TextColor(muted)).Label(Localize("Oddward 标志"))
				ui.Text(title).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(paper))
				if badge := changelogRangeBadge(u); badge != "" {
					mono(badge, 12.5).Style(style.FontWeight(600), style.TextColor(s.toneText()))
				}
				if u.NotesVersions > 1 {
					ui.Text(fmt.Sprintf(Localize("· %d 个版本"), u.NotesVersions)).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
				}
				ui.Box().Style(style.Grow(1))
				if u.NotesStatus == state.UpdateNotesLoading {
					ui.Text(Localize("正在加载…")).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
				}
				s.iconButton("dismiss", Localize("关闭面板"), "\uE8BB", 28, func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .07)))

		s.updateMarkdownSurface(c, updateCoverReadMaxHeight, false, 22, 30, 30, 28)

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .07)))

		ui.Dynamic(func() {
			_ = sig.overlayContent.Get()
			u := s.Model.Update
			ui.Row().Style(
				style.Width(style.Fill), style.Height(54), style.NoShrink(true),
				style.Padding(0, 24, 0, 28), style.Align(style.Center), style.Gap(10),
			).Children(func() {
				s.updateQuietCheckbox("changelog-show-after-switch", Localize("更新后自动显示"), u.ShowNotesAfterUpdate, state.ToggleShowUpdateNotes)
				ui.Box().Style(style.Grow(1))
				if s.OpenURL != nil {
					targetURL := oddwardReleasesBaseURL
					if !u.NotesIncludeHistory && u.NotesTo != "" {
						targetURL = releaseTagURL(u.NotesTo)
					}
					s.quietButton("changelog-open-github", Localize("在 GitHub 查看"), false).Style(style.Height(34), style.Radius(17), style.Padding(0, 14)).OnClick(func() {
						s.OpenURL(targetURL)
					})
				}
				s.accentButton("changelog-ack", Localize("我知道了")).Style(style.Height(34), style.Radius(17), style.Padding(0, 20)).AutoFocus().OnClick(func() {
					s.Dispatch(state.Event{Kind: state.Dismiss})
				})
			})
		})
	})
}

func formatReleaseShortDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Local().Format("2006-01-02")
		}
	}
	if len(raw) >= 10 {
		return raw[:10]
	}
	return raw
}

func changelogRangeBadge(u state.UpdateState) string {
	if !u.NotesIncludeHistory && u.NotesFrom != "" && u.NotesTo != "" && u.NotesFrom != u.NotesTo {
		return "v" + u.NotesFrom + " → v" + u.NotesTo
	}
	if u.NotesTo != "" {
		return "v" + u.NotesTo
	}
	if u.Current != "" {
		return "v" + u.Current
	}
	return ""
}

func (s *Shell) updateMarkdownSurface(c *ui.Context, coverMaxH float32, stripHero bool, padTop, padRight, padBottom, padLeft float32) {
	sig := s.ensureSignals()
	mdOpts := s.updateMarkdownOptions(c, coverMaxH)
	mdSource := func() string {
		raw := sig.updateNotesMD.Get()
		if !stripHero {
			return raw
		}
		_, stripped := extractReleaseHeroCover(raw)
		return stripped
	}

	ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(120)).Children(func() {
		ui.Show(func() bool {
			return sig.updateNotesMD.Get() != ""
		}, func() {
			ui.ScrollView().Key("update-notes").Style(style.Width(style.Fill), style.Height(style.Fill)).Scrollbars(true).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(padTop, padRight, padBottom, padLeft)).Children(func() {
					markdown.View(mdSource, mdOpts)
				})
			})
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(26),
				style.Dynamic(func() style.Attr {
					prefs := c.Preferences()
					edge := style.RGBA(18, 21, 29, .92)
					if prefs.HighContrast || prefs.ReduceTransparency {
						edge = s.theme.Surface
					}
					return ui.GradientFill(ui.LinearGradient{
						Angle: 180,
						Stops: []ui.GradientStop{
							{Color: style.Transparent, At: 0},
							{Color: edge, At: 1},
						},
					})
				}),
			).PassThrough(true)
		}, func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(12), style.Padding(24)).Children(func() {
				ui.Dynamic(func() {
					_ = sig.overlayContent.Get()
					u := s.Model.Update
					switch u.NotesStatus {
					case state.UpdateNotesLoading:
						ui.Text(Localize("正在加载更新公告…")).Style(style.FontSize(13.5), style.TextColor(muted))
					case state.UpdateNotesError:
						msg := localizedFeedback(u.NotesError)
						if msg == "" {
							msg = Localize("加载更新公告失败。")
						}
						ui.Text(msg).Style(style.FontSize(13.5), style.TextColor(muted), style.LineHeight(1.6))
						ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
							s.accentButton("update-notes-retry", Localize("重试")).Style(style.Height(34), style.Radius(17), style.Padding(0, 18)).OnClick(func() {
								s.Dispatch(state.Event{Kind: state.UpdateNotesRetry})
							})
							if s.OpenURL != nil {
								s.quietButton("update-notes-open-web", Localize("在浏览器查看"), false).Style(style.Height(34), style.Radius(17), style.Padding(0, 14)).OnClick(func() {
									s.OpenURL(releaseTagURL(u.NotesTo))
								})
							}
						})
					default:
						ui.Text(Localize("这个版本没有附带说明。")).Style(style.FontSize(13.5), style.TextColor(muted))
					}
				})
			})
		})
	})
}

// versionSetting is the settings row with the version and a manual check.
func (s *Shell) versionSetting() {
	u := s.Model.Update
	version, status := Localize("开发版本"), ""
	if u.Current != "" {
		version = "v" + u.Current
	}
	switch u.Phase {
	case state.SelfUpdateIdle:
		status = Localize("尚未检查更新")
	case state.SelfUpdateChecking:
		status = Localize("正在检查更新…")
	case state.SelfUpdateCurrent:
		if u.Skipped != "" && u.Skipped != u.Current {
			status = Localize("已忽略 v") + u.Skipped + Localize(" 更新")
		} else {
			status = Localize("已是最新版本")
		}
	case state.SelfUpdateFailed:
		status = localizedFeedback(u.Error)
	case state.SelfUpdateAvailable, state.SelfUpdateDownloading, state.SelfUpdateReady:
		status = Localize("发现新版本 v") + u.Version
	}
	ui.Row().Key("version-setting").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(Localize("当前版本")).Style(style.FontSize(14), style.FontWeight(500), style.TextColor(muted))
				mono(version, 13.5).Style(style.FontWeight(700), style.TextColor(paper))
			})
			if status != "" {
				ui.Text(status).Style(style.FontSize(12), style.TextColor(muted), style.LineHeight(1.5))
			}
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			s.quietButton("open-changelog", Localize("更新日志"), false).Style(style.Height(34), style.Radius(17), style.Padding(0, 14)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.UpdateOpenChangelog, Message: u.Current})
			})
			if state.UpdateOffered(u.Phase) {
				s.accentButton("open-update", Localize("查看更新")).Style(style.Height(34), style.Radius(17), style.Padding(0, 16)).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.UpdateDetails})
				})
			} else {
				busy := u.Phase == state.SelfUpdateUnsupported || u.Phase == state.SelfUpdateChecking
				s.quietButton("check-update", Localize("检查更新"), busy).Style(style.Height(34), style.Radius(17), style.Padding(0, 14)).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.UpdateCheck, Enabled: true})
				})
			}
		})
	})
}
