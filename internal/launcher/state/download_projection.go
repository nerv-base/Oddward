// SPDX-License-Identifier: GPL-3.0-or-later

package state

import "strconv"

// DownloadPresentation is the panel's pure aggregate projection. Zero rates
// and unknown times remain absent; it never estimates numbers from file counts.
type DownloadPresentation struct {
	CacheRoot, StorageNote, BudgetVolume                                        string
	CanSelectCache                                                              bool
	StageText, RouteText, Note, Error, NextAction                               string
	OfferVersion, PreloadOfferVersion                                           string
	OfferTagUpdate                                                              bool
	Branch, BranchLabel, InstallBranch                                          string
	CanSwitchBranch                                                             bool
	SwitchBranchTarget, SwitchBranchLabel                                       string
	Version, Current                                                            string
	Downloaded, Total, PatchBytes, Reused, Rate, ETA                            int64
	FilesDone, FilesTotal                                                       uint16
	Preloading, PolicyPaused                                                    bool
	ShowTransfer, ShowProgress, ShowRate, ShowETA                               bool
	CanCheckPreload, CanReconcile, CanDiscard                                   bool
	CanConfirm, CanPause, CanResume, CanCancel, CanVerify, CanApply, CanRecover bool
	AwaitingConfirmation, SpaceShort, FallbackNote                              bool
	Needed, Free, Suggested                                                     int64
}

func PresentDownload(m Model) DownloadPresentation {
	d := m.Download
	cacheRoot := DownloadCacheRoot(m)
	p := DownloadPresentation{Version: d.Version, Current: d.Current, Branch: d.Branch, BranchLabel: GameEditionLabel(d.Branch), InstallBranch: effectiveInstallBranch(d.InstallBranch), Downloaded: d.Downloaded, Total: d.Total, PatchBytes: d.PatchBytes, Reused: d.Reused, FilesDone: d.FilesDone, FilesTotal: d.FilesTotal, Note: DownloadNoteText(d.Note), Error: d.Error, AwaitingConfirmation: d.AwaitingConfirmation, SpaceShort: d.SpaceShort, FallbackNote: d.FallbackNote, Needed: d.Needed, Free: d.Free, Suggested: d.Suggested}
	if target, ok := GameEditionAlternate(d.Branch); ok {
		p.SwitchBranchTarget = target
		p.SwitchBranchLabel = GameEditionLabel(target)
		p.CanSwitchBranch = m.NormalMode && m.Managed.Root != "" && !pendingGameInstall(d) &&
			!downloadUnfinished(d) && !ManagedBusy(m.Managed.Phase) && !ManagedActive(m.Managed.Phase) &&
			DownloadWriteBlocked(m) == ""
	}
	if d.Stage == StageNetwork && d.RebuildFiles > 0 {
		p.FilesDone, p.FilesTotal = d.RebuiltFiles, d.RebuildFiles
	}
	p.CacheRoot, p.CanSelectCache, p.BudgetVolume = cacheRoot, canSelectDownloadCache(m), "安装卷"
	if d.CrossVolume {
		p.StorageNote = "跨卷安装：下载暂存位于另一磁盘；校验后复制到安装卷，仍需预留完整安装空间"
	}
	if d.CacheBudget {
		p.BudgetVolume = "下载暂存卷"
	}
	if downloadOfferIdle(m) && d.offerResultRoot != "" && SameManagedRoot(d.offerResultRoot, m.Managed.Root) {
		p.OfferVersion, p.PreloadOfferVersion, p.OfferTagUpdate = d.OfferVersion, d.PreloadOfferVersion, d.OfferTagUpdate
	}
	switch d.Stage {
	case StagePlanning:
		p.StageText = "正在获取版本信息 / 规划更新"
	case StageNetwork:
		p.StageText = "正在下载"
	case StageVerify:
		p.StageText = "正在校验"
	case StageApply:
		p.StageText = "正在重建文件"
	case StageCommit:
		p.StageText = "正在提交更新"
	case StageFinalize:
		p.StageText = "正在完成"
	case StageComponents:
		p.StageText = "正在准备运行组件"
	default:
		p.StageText = "尚未开始"
	}
	switch d.Phase {
	case DownloadSuspended:
		p.StageText = "下载已暂停"
	case DownloadDone:
		p.StageText = "任务已完成"
	case DownloadError:
		p.StageText = "操作未完成"
	case DownloadRecoveryRequired:
		p.StageText = "上次更新未完成"
	case DownloadStale:
		p.StageText = "目标版本信息已变化"
	}
	switch d.Route {
	case RouteAllReuse:
		p.RouteText = "文件已是最新，无需下载"
	case RoutePatch:
		p.RouteText = "使用官方差分补丁"
	case RouteFull:
		p.RouteText = "当前没有可用补丁，将下载完整资源"
	case RouteMixed:
		p.RouteText = "使用官方差分补丁与完整资源"
	default:
		p.RouteText = "正在确认下载路线"
	}
	if d.FallbackNote && p.Note == "" {
		p.Note = DownloadNoteText("fallback-full")
	}
	if d.Kind == DownloadPreload && d.Phase == DownloadRunning && d.Stage == StageNetwork && d.GameRunning && !d.OfficialRunning && !d.pausePending && !d.cancelPending && p.Note == "" && p.Error == "" {
		limit := int(m.Station.GameLimitKiB)
		if limit <= 0 || limit > 1048576 {
			limit = 0
		}
		if user := d.Settings.RateLimitKiB; user > 0 && (limit == 0 || user < limit) {
			limit = user
		}
		if m.Station.PausePreload {
			p.Note = "游戏运行中，预下载将在游戏退出后继续"
		} else if limit > 0 {
			p.Note = "游戏运行中，预下载限速上限为 " + strconv.Itoa(limit) + " KiB/s"
		}
	}
	p.ShowProgress = d.Total > 0 && downloadStageHasThroughput(d.Stage) && d.Phase != DownloadPreparing
	activeThroughput := (d.Stage == StageNetwork && d.Phase == DownloadRunning) ||
		(d.Stage == StageComponents && d.Phase == DownloadRunning) ||
		(d.Stage == StageVerify && d.Phase == DownloadVerifying) ||
		(d.Stage == StageApply && (d.Phase == DownloadRebuilding || d.Kind == DownloadPreload && d.Phase == DownloadRunning)) ||
		(d.Stage == StageCommit && d.Phase == DownloadCommitting)
	// 为当前阶段保留固定位置。暂停时只显示已确认的进度。
	p.ShowTransfer = !d.AwaitingConfirmation && (activeThroughput || d.Phase == DownloadSuspended)
	p.Preloading = p.ShowTransfer && d.Kind == DownloadPreload && !d.preloadAutoApply
	if p.Preloading {
		switch {
		case d.Phase == DownloadSuspended:
			p.StageText = "预下载已暂停"
		case d.Stage == StageNetwork:
			p.StageText = "预下载中"
		case d.Stage == StageVerify:
			p.StageText = "预下载校验中"
		}
	}
	p.PolicyPaused = p.Preloading && d.GameRunning && m.Station.PausePreload &&
		d.Phase == DownloadRunning && d.Stage == StageNetwork && !d.pausePending && !d.cancelPending
	if p.PolicyPaused {
		activeThroughput = false
		p.StageText = "预下载已暂停"
		p.NextAction = "游戏运行中，预下载将在游戏退出后继续"
	}
	if p.Preloading && d.Phase == DownloadRunning && (d.Stage == StageNetwork || d.Stage == StageApply) && m.Station.Prebuild && d.RebuildFiles > 0 && d.RebuiltFiles < d.RebuildFiles {
		if d.GameRunning {
			p.NextAction = "游戏运行中，文件准备已暂停"
			if d.Stage == StageApply {
				activeThroughput = false
			}
		} else {
			p.StageText = "正在提前准备游戏文件"
		}
	}
	if d.pausePending {
		p.StageText = "正在暂停"
	}
	if d.cancelPending {
		p.StageText = "正在取消"
	}
	if activeThroughput && !d.pausePending && !d.cancelPending {
		p.Rate, p.ETA = d.Rate, d.ETA
		p.ShowRate = d.Rate > 0
		p.ShowETA = d.ETA > 0
	}
	networkOK := DownloadNetworkBlocked(m) == ""
	waiting := d.pausePending || d.cancelPending
	p.CanConfirm = d.AwaitingConfirmation && !d.SpaceShort && !waiting && d.operation == downloadOperationNone && networkOK
	if d.Phase == DownloadVerifying {
		p.CanConfirm = p.CanConfirm && DownloadWriteBlocked(m) == ""
	}
	p.CanPause = (d.Phase == DownloadRunning || d.Phase == DownloadVerifying) && !waiting
	p.CanResume = d.Phase == DownloadSuspended && !waiting && networkOK
	p.CanCancel = downloadUnfinished(d) && !downloadMutation(d) && d.Phase != DownloadRecoveryRequired && !d.cancelPending
	p.CanVerify = m.Managed.Root != "" && !downloadUnfinished(d) && (!m.NormalMode || !ManagedBusy(m.Managed.Phase) && !ManagedActive(m.Managed.Phase))
	p.CanCheckPreload = m.Managed.Root != "" && !downloadUnfinished(d) && networkOK && downloadCanDiscoverPreload(d)
	p.CanReconcile = m.Managed.Root != "" && !downloadUnfinished(d) && (d.Preload == PreloadStateWaitingRelease || d.Preload == PreloadStateStaged || d.Preload == PreloadStatePaused || d.Preload == PreloadStateStale)
	// Discarding only removes the staged preload, but an unfinished ordinary task
	// still owns the plan and work tree it would clear.
	p.CanDiscard = !downloadUnfinished(d) && d.Preload != PreloadStateUnavailable && d.Preload != PreloadStateApplying && d.Preload != PreloadStateRecoveryRequired
	p.CanApply = d.Preload == PreloadStateApplicable && !downloadUnfinished(d) && DownloadWriteBlocked(m) == ""
	p.CanRecover = d.Phase == DownloadRecoveryRequired && d.operation != downloadOperationRecover
	if d.Note != "" {
		p.NextAction = DownloadNoteText(d.Note)
	}
	if d.Phase == DownloadError {
		p.NextAction = "请重试；若持续失败请联系维护者"
	}
	if d.SpaceShort {
		p.NextAction = DownloadNoteText("disk-short")
	}
	if d.Phase == DownloadRecoveryRequired {
		p.NextAction = "请完成上次更新；无法恢复时请联系维护者"
		p.CanConfirm, p.CanPause, p.CanResume, p.CanCancel, p.CanVerify, p.CanApply = false, false, false, false, false, false
	}
	if d.Preload == PreloadStateReconcile {
		p.StageText = "正在核对正式版本"
	}
	if d.Preload == PreloadStatePaused && d.Phase == DownloadIdle {
		p.StageText = "预下载未完成，更新时将自动复用已下载内容"
	}
	if d.Preload == PreloadStateWaitingRelease {
		p.StageText = "预下载已完成，更新时自动使用"
		if d.RebuildFiles > 0 && d.RebuiltFiles == d.RebuildFiles && d.Kind == DownloadPreload {
			p.StageText = "已准备就绪，等待版本开放"
		}
	}
	if d.Preload == PreloadStateApplicable {
		p.StageText = "预下载已就绪，可以应用"
	}
	return p
}
