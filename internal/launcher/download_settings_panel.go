// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strconv"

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
}

func (s *Shell) openDownloadSettings() {
	s.Dispatch(state.Event{Kind: state.Navigate, Page: state.LauncherSettings})
	s.Dispatch(state.Event{Kind: state.SelectLauncherSettingsSection, Index: uint8(state.SettingsNetwork)})
}

// downloadSection is the launcher's transfer and network page: grouped into
// three clean crystalline cards for download limit, proxy/mirror, and maintenance.
func (s *Shell) downloadSection(c *ui.Context) {
	content := ui.Column(c.Key("download-settings-content")).FillWidth().Gap(launcherSettingsGap)
	ready := ui.Local(content, "download-form-ready", func() bool { return false })
	if !*ready {
		s.resetDownloadForm()
		*ready = true
	}
	content.Children(func() {
		form, d := &s.DownloadForm, s.Model.Download
		s.settingsGroupCard(c, "download-rate-card", func() {
			ui.Text(c, "游戏下载").FontSize(15).FontWeight(600)
			caption := ui.Text(c, "限速（KiB/s，0 为不限）").FontSize(downloadCaptionSize).TextColor(muted)
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("download-rate"), &form.Rate).LabelledBy(caption).Grow(1).Height(downloadInputHeight).
					Padding(6, 12).Radius(10).Border(1, ui.RGBA(255, 255, 255, .12)).Background(ui.RGBA(255, 255, 255, .05)).
					TextColor(paper).FontSize(downloadBodySize).Disabled(d.SettingsSaving)
				s.quietButton(c, "download-save-settings", "保存限速", d.SettingsSaving).Height(downloadInputHeight).Radius(10).OnClick(func() {
					rate, err := strconv.Atoi(form.Rate)
					if err != nil || rate < 0 {
						form.Error = "限速请填写非负整数"
						return
					}
					form.Error = ""
					s.Dispatch(state.Event{Kind: state.DownloadSettingsApply, DownloadSettings: state.DownloadPreferences{RateLimitKiB: rate}})
				})
			})
			ui.Text(c, "自动恢复和差分更新始终开启；差分不可用时会下载完整资源。").FontSize(downloadCaptionSize).TextColor(muted).LineHeight(1.5)
			message := form.Error
			if message == "" {
				message = d.SettingsError
			}
			if message != "" {
				ui.Text(c, message).FontSize(downloadCaptionSize).TextColor(warning).LineHeight(1.5)
			} else if d.SettingsSaved {
				ui.Text(c, "下载设置已保存").FontSize(downloadCaptionSize).TextColor(s.toneText())
			}
		})
		s.settingsGroupCard(c, "network-card", func() {
			s.networkPanel(c)
		})
		s.settingsGroupCard(c, "download-maintenance-card", func() {
			s.downloadMaintenance(c)
		})
	})
}

func (s *Shell) downloadMaintenance(c *ui.Context) {
	p := state.PresentDownload(s.Model)
	d := s.Model.Download
	toneText := s.toneText()
	ui.Text(c, "更新与预下载").FontSize(15).FontWeight(600)
	ui.Row(c).FillWidth().Padding(8, 12).Radius(10).Background(ui.RGBA(255, 255, 255, .04)).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(toneText)
		ui.Text(c, p.StageText).FontSize(13).FontWeight(500).SingleLine().Grow(1)
	})
	if p.PreloadOfferVersion != "" {
		ui.Text(c, "可预下载版本："+p.PreloadOfferVersion).FontSize(downloadCaptionSize).TextColor(toneText)
	}
	if p.OfferVersion != "" {
		ui.Text(c, "可用正式版本："+p.OfferVersion).FontSize(downloadCaptionSize).TextColor(muted)
	}
	if p.NextAction != "" && p.NextAction != p.StageText {
		ui.Text(c, p.NextAction).FontSize(downloadCaptionSize).TextColor(muted).LineHeight(1.5)
	}
	if p.CacheRoot != "" {
		ui.Text(c, "下载暂存目录："+p.CacheRoot).FontSize(downloadCaptionSize).TextColor(muted).SingleLine()
	}
	if p.StorageNote != "" {
		ui.Text(c, p.StorageNote).FontSize(downloadCaptionSize).TextColor(muted).LineHeight(1.5)
	}
	if p.SpaceShort && p.Note != "" {
		ui.Text(c, p.Note).FontSize(downloadCaptionSize).TextColor(warning).LineHeight(1.5)
	}
	if p.AwaitingConfirmation || p.SpaceShort {
		ui.Text(c, fmt.Sprintf("%s最低所需：%.1f MB", p.BudgetVolume, float64(p.Needed)/(1<<20))).FontSize(downloadCaptionSize).TextColor(warning)
		ui.Text(c, fmt.Sprintf("%s可用空间：%.1f MB", p.BudgetVolume, float64(p.Free)/(1<<20))).FontSize(downloadCaptionSize).TextColor(muted)
	}
	action := func(key, label string, enabled bool, event state.EventKind) {
		s.quietButton(c, key, label, !enabled).FillWidth().Height(downloadButtonHeight).OnClick(func() {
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
		s.quietButton(c, "settings-download-cancel", "取消任务", false).FillWidth().Height(downloadButtonHeight).OnClick(s.confirmDownloadCancel)
	}
	install := d.Kind == state.DownloadInstall && !d.Located && !d.Verified
	if s.Model.Managed.Root != "" && (d.Phase == state.DownloadIdle || d.Phase == state.DownloadDone) {
		label := "检查游戏更新"
		if install {
			label = "规划安装"
		}
		s.quietButton(c, "settings-download-plan", label, false).FillWidth().Height(downloadButtonHeight).OnClick(func() {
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
