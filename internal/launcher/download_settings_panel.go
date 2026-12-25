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
	s.Dispatch(state.Event{Kind: state.SelectLauncherSettingsSection, Index: uint8(state.SettingsNetwork), ShowMaintenance: true})
}

// downloadSectionMount mounts the launcher's transfer and network page with
// stable TextInputs across validation and backend save updates.
func (s *Shell) downloadSectionMount() {
	sig := s.ensureSignals()
	formErr := ui.NewSignal(s.DownloadForm.Error)
	content := ui.Column().Key("download-settings-content").Style(style.Width(style.Fill), style.Gap(launcherSettingsGap))
	content.Children(func() {
		heading := func(label string) ui.Element {
			return ui.Text(label).Style(style.FontSize(21), style.FontWeight(700), style.TextColor(paper))
		}
		top := heading(Localize("传输策略"))
		s.downloadRateMount(sig, formErr)
		ui.Dynamic(func() { _ = sig.settings.Get(); s.connectivityCard() })
		heading(Localize("游戏期间"))
		ui.Dynamic(func() { _ = sig.settings.Get(); s.stationLimits() })
		heading(Localize("代理与镜像"))
		s.settingsGroupCard("network-card", s.networkPanelMount)
		maintenance := heading(Localize("暂存目录"))
		ui.Dynamic(func() {
			_ = sig.settings.Get()
			s.settingsGroupCard("download-maintenance-card", s.downloadMaintenance)
		})
		ui.DynamicOn(func() bool {
			_ = sig.settings.Get()
			return s.Model.ShowMaintenance
		}, func(jump bool) {
			target := top
			if jump {
				target = maintenance
			}
			target.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Start})
		})
	})
}

func (s *Shell) downloadRateMount(sig *shellSignals, formErr *ui.Signal[string]) {
	s.settingsGroupCard("download-rate-card", func() {
		saving := func() bool {
			_ = sig.settings.Get()
			return s.Model.Download.SettingsSaving
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Center)).Children(func() {
			var caption ui.Element
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(Localize("游戏下载")).Style(style.FontSize(14.5), style.FontWeight(600))
				caption = ui.Text(Localize("限速（KiB/s，0 为不限）")).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				s.textField(sig.downloadRate).Key("download-rate").LabelledBy(caption).
					Style(style.Width(116), style.Height(34), style.Padding(6, 12), style.Radius(10), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .12)), style.Background(style.RGBA(255, 255, 255, .05)), style.Font(monoFont), style.TextColor(paper), style.FontSize(13.5)).
					Disabled(saving).
					OnChange(func() {
						s.DownloadForm.Rate = sig.downloadRate.Peek()
					})
				ui.Dynamic(func() {
					_ = sig.settings.Get()
					s.quietButton("download-save-settings", Localize("保存限速"), s.Model.Download.SettingsSaving).Style(style.Height(34), style.Radius(stationButtonRadius), style.Padding(0, 14)).OnClick(func() {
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
		})
		ui.Text(Localize("自动恢复和差分更新始终开启；差分不可用时会下载完整资源。")).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.LineHeight(1.5))
		ui.Dynamic(func() {
			_ = sig.settings.Get()
			message := formErr.Get()
			d := s.Model.Download
			if message == "" {
				message = d.SettingsError
			}
			if message != "" {
				ui.Text(localizedFeedback(message)).Style(style.FontSize(downloadCaptionSize), style.TextColor(warning), style.LineHeight(1.5))
			} else if d.SettingsSaved {
				ui.Text(Localize("下载设置已保存")).Style(style.FontSize(downloadCaptionSize), style.TextColor(s.toneText()))
			}
		})
	})

}

func (s *Shell) downloadMaintenance() {
	p := state.PresentDownload(s.Model)
	d := s.Model.Download
	toneText := s.toneText()

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Text(Localize("更新与预下载")).Style(style.FontSize(14.5), style.FontWeight(600), style.Grow(1))
		ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(toneText)).PassThrough(true)
			ui.Text(Localize(p.StageText)).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(paper.Alpha(.86)), style.SingleLine(true))
		})
	})

	s.settingRow("prebuild", "", Localize("提前准备游戏文件"), Localize("预下载时在游戏关闭后重建文件，可缩短开服等待，但会增加磁盘读写和临时空间占用。"), s.Model.Station.Prebuild, false, state.StationPrebuild)
	if (d.Stage == state.StageNetwork || d.Stage == state.StagePlanning) && d.Reused > 0 {
		ui.Textf(Localize("复用 %s · 还需下载 %s"), installSize(d.Reused), installSize(max(0, d.Total-d.Downloaded))).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
	}
	if d.Stage == state.StageNetwork && d.RebuildFiles > 0 {
		ui.Text(rebuildSummary(d)).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
	}
	if p.PreloadOfferVersion != "" {
		ui.Text(Localize("可预下载版本：")+p.PreloadOfferVersion).Style(style.FontSize(downloadCaptionSize), style.TextColor(toneText))
	}
	if p.OfferVersion != "" {
		ui.Text(Localize("可用正式版本：")+p.OfferVersion).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
	}
	if p.NextAction != "" && p.NextAction != p.StageText {
		ui.Text(Localize(p.NextAction)).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.LineHeight(1.5))
	}
	if p.CacheRoot != "" {
		ui.Text(Localize("下载暂存目录：")+p.CacheRoot).Style(style.Font(monoFont), style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true)).Tooltip(p.CacheRoot)
	}
	if p.StorageNote != "" {
		ui.Text(Localize(p.StorageNote)).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.LineHeight(1.5))
	}
	if p.Error != "" {
		ui.Text(localizedFeedback(p.Error)).Style(style.FontSize(downloadCaptionSize), style.TextColor(warning), style.LineHeight(1.5))
	} else if p.Note != "" && (p.Note != p.NextAction || p.SpaceShort) {
		color := muted
		if p.SpaceShort {
			color = warning
		}
		ui.Text(localizedFeedback(p.Note)).Style(style.FontSize(downloadCaptionSize), style.TextColor(color), style.LineHeight(1.5))
	}
	if p.AwaitingConfirmation || p.SpaceShort {
		ui.Textf(Localize("%s最低所需：%.1f MB"), p.BudgetVolume, float64(p.Needed)/(1<<20)).Style(style.FontSize(downloadCaptionSize), style.TextColor(warning))
		ui.Textf(Localize("%s可用空间：%.1f MB"), p.BudgetVolume, float64(p.Free)/(1<<20)).Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
	}

	type maintBtn struct {
		key, label string
		onClick    func()
	}
	var actions []maintBtn
	addEv := func(key, label string, event state.EventKind) {
		actions = append(actions, maintBtn{key: key, label: label, onClick: func() {
			s.Dispatch(state.Event{Kind: event})
		}})
	}
	if p.CanPause {
		addEv("settings-download-pause", Localize("暂停下载"), state.DownloadPause)
	}
	if p.CanResume {
		addEv("settings-download-resume", Localize("继续下载"), state.DownloadResume)
	}
	if p.CanCancel {
		actions = append(actions, maintBtn{key: "settings-download-cancel", label: Localize("取消任务"), onClick: s.confirmDownloadCancel})
	}
	install := d.Kind == state.DownloadInstall && !d.Located && !d.Verified
	if s.Model.Managed.Root != "" && (d.Phase == state.DownloadIdle || d.Phase == state.DownloadDone) {
		label := Localize("检查游戏更新")
		if install {
			label = Localize("规划安装")
		}
		actions = append(actions, maintBtn{key: "settings-download-plan", label: label, onClick: func() {
			s.Dispatch(state.Event{Kind: state.DownloadRequest, Enabled: install})
		}})
	}
	if p.CanCheckPreload {
		addEv("settings-preload-check", Localize("检查预下载"), state.PreloadCheckRequest)
	}
	if p.CanCheckPreload && (d.Preload == state.PreloadStateAvailable || p.PreloadOfferVersion != "") {
		addEv("settings-preload-start", Localize("开始预下载"), state.PreloadRequest)
	}
	if p.CanApply {
		addEv("settings-preload-apply", Localize("应用预下载"), state.PreloadApplyRequest)
	}
	if p.CanReconcile {
		addEv("settings-preload-reconcile", Localize("核对正式版本"), state.PreloadReconcileRequest)
	}
	if p.CanDiscard {
		addEv("settings-preload-discard", Localize("清理预下载"), state.PreloadDiscardRequest)
	}
	if p.CanSelectCache {
		addEv("settings-cache-select", Localize("选择下载暂存目录"), state.DownloadCacheSelect)
	}
	if p.CanRecover {
		addEv("settings-download-recover", Localize("完成上次更新"), state.DownloadRecoverRequest)
	}

	// Render maintenance buttons cleanly in compact rows of up to 3 instead of
	// full-width 650px stacked slabs.
	for start := 0; start < len(actions); start += 3 {
		end := min(start+3, len(actions))
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
			for _, a := range actions[start:end] {
				a := a
				s.quietButton(a.key, a.label, false).Style(style.Height(34), style.Radius(stationButtonRadius), style.Padding(0, 16)).OnClick(a.onClick)
			}
		})
	}
}
