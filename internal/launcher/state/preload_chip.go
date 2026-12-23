// SPDX-License-Identifier: GPL-3.0-or-later

package state

// PreloadPresentation is the compact dock chip beside the primary action. It
// only covers preloading: an update or install always owns the primary button,
// so the two never describe competing tasks.
type PreloadPresentation struct {
	DetailVersion string
	Visible       bool
	Label         string
	Detail        string
	Action        EventKind
	Enabled       bool
}

// PresentPreload projects the preload chip. It hides itself whenever a real
// update or install is under way, so the dock keeps one primary story.
func PresentPreload(m Model) PreloadPresentation {
	d := m.Download
	if !m.NormalMode || m.Page != Home || m.Managed.Root == "" || m.Overlay == OverlayInstallPath {
		return PreloadPresentation{}
	}
	if ManagedBusy(m.Managed.Phase) || ManagedActive(m.Managed.Phase) || downloadMutation(d) {
		return PreloadPresentation{}
	}
	if d.Kind == DownloadPreload && d.preloadAutoApply {
		return PreloadPresentation{}
	}
	// A paused or unconfirmed ordinary task owns the dock: offering preload
	// reconciliation next to it would start a second, competing download.
	if d.Kind != DownloadPreload && downloadUnfinished(d) {
		return PreloadPresentation{}
	}
	p := PresentDownload(m)
	// When a formal update is available, the primary "更新游戏" button takes over
	// and automatically reconciles and reuses any staged preload.
	if p.OfferVersion != "" && (p.OfferVersion != p.Current || p.OfferTagUpdate) {
		return PreloadPresentation{}
	}
	networkOK := DownloadNetworkBlocked(m) == ""
	chip := func(label, detail string, action EventKind, enabled bool) PreloadPresentation {
		return PreloadPresentation{Visible: true, Label: label, Detail: detail, Action: action, Enabled: enabled}
	}
	offer := func() PreloadPresentation {
		out := chip("预下载", "检测到可预下载的版本", PreloadRequest, p.CanCheckPreload)
		if p.PreloadOfferVersion != "" {
			out.Detail = "可预下载版本 %s"
			out.DetailVersion = p.PreloadOfferVersion
		}
		return out
	}
	switch {
	case d.Preload == PreloadStateReconcile:
		return chip("预下载核对中", "正在核对正式版本", 0, false)
	case d.Kind == DownloadPreload && d.AwaitingConfirmation && d.SpaceShort:
		return chip("预下载：空间不足", DownloadNoteText("disk-short"), PreloadRequest, true)
	case d.Kind == DownloadPreload && d.Phase == DownloadRunning:
		return chip("预下载中", "点击暂停预下载", DownloadPause, p.CanPause)
	case d.Kind == DownloadPreload && d.Phase == DownloadSuspended:
		return chip("预下载已暂停", "点击继续预下载", DownloadResume, p.CanResume)
	case d.Kind == DownloadPreload && (d.Phase == DownloadPreparing || d.Phase == DownloadVerifying):
		label := "预下载准备中"
		if d.Phase == DownloadVerifying {
			label = "预下载校验中"
		}
		return chip(label, p.StageText, 0, false)
	case d.Kind == DownloadPreload && d.Phase == DownloadError && d.Preload == PreloadStateFailed:
		return chip("预下载失败", p.Error, PreloadRequest, networkOK && !downloadUnfinished(d) && downloadCanDiscoverPreload(d))
	case d.Preload == PreloadStatePaused:
		return chip("继续预下载", "已有部分预下载内容，点击继续下载剩余文件", PreloadRequest, p.CanCheckPreload)
	case d.Preload == PreloadStateWaitingRelease || d.Preload == PreloadStateStaged:
		detail := "预下载已完成，正式版更新时自动使用"
		if p.Error != "" {
			detail = p.Error
		}
		return chip("预下载已就绪", detail, 0, false)
	case d.Preload == PreloadStateApplicable:
		return chip("预下载已就绪", "点击安装预下载内容", PreloadApplyRequest, p.CanApply)
	case d.Kind == DownloadPreload && (d.Phase == DownloadError || d.Phase == DownloadStale):
		return chip("预下载失败", p.Error, PreloadRequest, networkOK && !downloadUnfinished(d) && downloadCanDiscoverPreload(d))
	case d.Preload == PreloadStateAvailable:
		return offer()
	case (d.Preload == PreloadStateUnavailable || d.Preload == PreloadStateCompleted || d.Preload == PreloadStateStale) && p.PreloadOfferVersion != "" && d.Phase != DownloadRunning:
		return offer()
	default:
		return PreloadPresentation{}
	}
}
