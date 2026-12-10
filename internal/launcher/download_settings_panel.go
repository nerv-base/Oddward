// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// DownloadForm holds only unsaved text edits. Validation and active preferences
// remain in the reducer; the backend acknowledges persistence before activation.
type DownloadForm struct {
	Rate  string
	Error string
}

func (s *Shell) resetDownloadForm() {
	p := s.Model.Download.Settings
	s.DownloadForm = DownloadForm{Rate: strconv.Itoa(p.RateLimitKiB)}
	s.syncFormSignals()
}

func (s *Shell) openDownloadSettings() {
	s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
	s.Dispatch(state.Event{Kind: state.SelectLauncherSettingsSection, Index: uint8(state.SettingsNetwork)})
}

// downloadSectionMount mounts the launcher's transfer and network page with
// stable TextInputs across validation and backend save updates.
func (s *Shell) downloadSectionMount() {
	sig := s.ensureSignals()
	formErr := ui.NewSignal(s.DownloadForm.Error)
	content := ui.Column().Key("download-settings-content").Style(style.Width(style.Fill), style.Gap(launcherSettingsGap))
	content.Children(func() {
		s.settingsGroupCard("download-rate-card", func() {
			ui.Text("游戏下载").Style(style.FontSize(15), style.FontWeight(600))
			caption := ui.Text("限速（KiB/s，0 为不限）").Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
			saving := func() bool {
				_ = sig.settings.Get()
				return s.Model.Download.SettingsSaving
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.TextInput(sig.downloadRate).Key("download-rate").LabelledBy(caption).
					Style(style.Grow(1), style.Height(downloadInputHeight), style.Padding(6, 12), style.Radius(10), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .12)), style.Background(style.RGBA(255, 255, 255, .05)), style.TextColor(paper), style.FontSize(downloadBodySize)).
					Disabled(saving).
					OnChange(func() {
						s.DownloadForm.Rate = sig.downloadRate.Peek()
					})
				ui.Dynamic(func() {
					_ = sig.settings.Get()
					s.quietButton("download-save-settings", "保存限速", s.Model.Download.SettingsSaving).Style(style.Height(downloadInputHeight), style.Radius(10)).OnClick(func() {
						s.DownloadForm.Rate = sig.downloadRate.Peek()
						rate, err := strconv.Atoi(s.DownloadForm.Rate)
						if err != nil || rate < 0 {
							s.DownloadForm.Error = "限速请填写非负整数"
							formErr.Set(s.DownloadForm.Error)
							return
						}
						s.DownloadForm.Error = ""
						formErr.Set("")
						s.Dispatch(state.Event{Kind: state.DownloadSettingsApply, DownloadSettings: state.DownloadPreferences{RateLimitKiB: rate}})
					})
				})
			})
			ui.Text("自动恢复和差分更新始终开启；差分不可用时会下载完整资源。").Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.LineHeight(1.5))
			ui.Dynamic(func() {
				_ = sig.settings.Get()
				message := formErr.Get()
				d := s.Model.Download
				if message == "" {
					message = d.SettingsError
				}
				if message != "" {
					ui.Text(message).Style(style.FontSize(downloadCaptionSize), style.TextColor(warning), style.LineHeight(1.5))
				} else if d.SettingsSaved {
					ui.Text("下载设置已保存").Style(style.FontSize(downloadCaptionSize), style.TextColor(s.toneText()))
				}
			})
		})
		s.settingsGroupCard("network-card", func() {
			s.networkPanelMount()
		})
		s.settingsGroupCard("download-maintenance-card", func() {
			ui.Dynamic(func() {
				_ = sig.settings.Get()
				s.downloadMaintenance()
			})
		})
	})
}

func (s *Shell) downloadMaintenance() {
	p := state.PresentDownload(s.Model)
	d := s.Model.Download
	toneText := s.toneText()
	ui.Text("更新与预下载").Style(style.FontSize(15), style.FontWeight(600))
	ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(10), style.Background(style.RGBA(255, 255, 255, .04)), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(toneText))
		ui.Text(p.StageText).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Grow(1))
	})
	if p.PreloadOfferVersion != "" {
		ui.Text("可预下载版本："+p.PreloadOfferVersion).Style(style.FontSize(downloadCaptionSize), style.TextColor(toneText))
	}
	if p.OfferVersion != "" {
		ui.Text("可用正式版本："+p.OfferVersion).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
	}
	if p.NextAction != "" && p.NextAction != p.StageText {
		ui.Text(p.NextAction).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.LineHeight(1.5))
	}
	if p.CacheRoot != "" {
		ui.Text("下载暂存目录："+p.CacheRoot).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.SingleLine(true))
	}
	if p.StorageNote != "" {
		ui.Text(p.StorageNote).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.LineHeight(1.5))
	}
	if p.SpaceShort && p.Note != "" {
		ui.Text(p.Note).Style(style.FontSize(downloadCaptionSize), style.TextColor(warning), style.LineHeight(1.5))
	}
	if p.AwaitingConfirmation || p.SpaceShort {
		ui.Textf("%s最低所需：%.1f MB", p.BudgetVolume, float64(p.Needed)/(1<<20)).Style(style.FontSize(downloadCaptionSize), style.TextColor(warning))
		ui.Textf("%s可用空间：%.1f MB", p.BudgetVolume, float64(p.Free)/(1<<20)).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
	}
	action := func(key, label string, enabled bool, event state.EventKind) {
		s.quietButton(key, label, !enabled).Style(style.Width(style.Fill), style.Height(downloadButtonHeight)).OnClick(func() {
			s.Dispatch(state.Event{Kind: event})
		})
	}
	if p.CanPause {
		action("settings-download-pause", "暂停下载", true, state.DownloadPause)
	}
	if p.CanResume {
		action("settings-download-resume", "继续下载", true, state.DownloadResume)
	}
	if p.CanCancel {
		s.quietButton("settings-download-cancel", "取消任务", false).Style(style.Width(style.Fill), style.Height(downloadButtonHeight)).OnClick(s.confirmDownloadCancel)
	}
	install := d.Kind == state.DownloadInstall && !d.Located && !d.Verified
	if s.Model.Managed.Root != "" && (d.Phase == state.DownloadIdle || d.Phase == state.DownloadDone) {
		label := "检查游戏更新"
		if install {
			label = "规划安装"
		}
		s.quietButton("settings-download-plan", label, false).Style(style.Width(style.Fill), style.Height(downloadButtonHeight)).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.DownloadRequest, Enabled: install})
		})
	}
	if p.CanCheckPreload {
		action("settings-preload-check", "检查预下载", true, state.PreloadCheckRequest)
	}
	if p.CanCheckPreload && (d.Preload == state.PreloadStateAvailable || p.PreloadOfferVersion != "") {
		action("settings-preload-start", "开始预下载", true, state.PreloadRequest)
	}
	if p.CanApply {
		action("settings-preload-apply", "应用预下载", true, state.PreloadApplyRequest)
	}
	if p.CanReconcile {
		action("settings-preload-reconcile", "核对正式版本", true, state.PreloadReconcileRequest)
	}
	if p.CanDiscard {
		action("settings-preload-discard", "清理预下载", true, state.PreloadDiscardRequest)
	}
	if p.CanSelectCache {
		action("settings-cache-select", "选择下载暂存目录", true, state.DownloadCacheSelect)
	}
	if p.CanRecover {
		action("settings-download-recover", "完成上次更新", true, state.DownloadRecoverRequest)
	}
}
