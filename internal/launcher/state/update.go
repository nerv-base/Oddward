// SPDX-License-Identifier: GPL-3.0-or-later

package state

// UpdatePhase is where the launcher's own update stands. The shell checks
// and stages off the UI thread; Reduce only records what it reported.
type UpdatePhase uint8

const (
	// 开发构建或未配置更新的安装，具体原因见 Note。
	SelfUpdateUnsupported UpdatePhase = iota
	SelfUpdateIdle
	SelfUpdateChecking
	SelfUpdateCurrent
	SelfUpdateFailed
	SelfUpdateAvailable
	SelfUpdateDownloading
	SelfUpdateReady
)

// UpdateNotesStatus tracks loading of rich Markdown release notes.
type UpdateNotesStatus uint8

const (
	UpdateNotesIdle UpdateNotesStatus = iota
	UpdateNotesLoading
	UpdateNotesReady
	UpdateNotesError
)

// UpdateDialogMode distinguishes the dual-pane update offer dialog from the
// single-pane changelog / post-update reading dialog.
type UpdateDialogMode uint8

const (
	UpdateDialogOffer UpdateDialogMode = iota
	UpdateDialogChangelog
)

// UpdateNotesEffect carries parameters for FetchUpdateNotes.
type UpdateNotesEffect struct {
	From           string
	To             string
	Fallback       string
	IncludeHistory bool
}

// UpdateState is the self-update projection the titlebar and panels draw.
type UpdateState struct {
	// External 由系统包管理器或用户替换程序，清单只用来检查版本。
	External bool
	Phase    UpdatePhase
	Current  string
	Note     string
	// The offered release.
	Version, Notes, Published string
	Size                      int64
	Downloaded                int64
	Error                     string
	// Skipped is the version the user chose to skip; automatic checks stay
	// quiet about it.
	Skipped string
	// ShowNotesAfterUpdate controls whether post-update changelog opens once
	// after upgrading to a newer release.
	ShowNotesAfterUpdate bool
	// LastSeenVersion is the most recent version whose post-update notes were
	// acknowledged or suppressed.
	LastSeenVersion string
	// DialogMode and Notes* drive the Starward-inspired Markdown release notes view.
	DialogMode          UpdateDialogMode
	NotesFrom           string
	NotesTo             string
	NotesIncludeHistory bool
	NotesStatus         UpdateNotesStatus
	NotesMarkdown       string
	NotesSource         string
	NotesVersions       int
	NotesError          string
	NotesRequest        uint64
	manual              bool
	Request             uint64
}

// UpdateDetails is the update panel.
const UpdateDetails Overlay = 40

const (
	// UpdateCheck asks for a check; Enabled marks a manual one.
	UpdateCheck EventKind = 220 + iota
	// UpdateChecked: Message version, Body notes, Total size, Enabled newer.
	UpdateChecked
	UpdateCheckFailed
	UpdateDownload
	UpdateProgress
	UpdateStaged
	UpdateStageFailed
	UpdateSkip
	UpdateRestart
	UpdateRestarted
	// UpdateOpenChangelog opens UpdateDetails in reading mode (About changelog
	// or post-update auto-announcement when Enabled is true).
	UpdateOpenChangelog
	UpdateNotesLoaded
	UpdateNotesFailed
	UpdateNotesRetry
	ToggleShowUpdateNotes
	UpdatePrefsLoaded
)

const (
	CheckForUpdate EffectKind = 220 + iota
	StageUpdate
	// SaveSkippedVersion persists Effect.Path.
	SaveSkippedVersion
	RestartForUpdate
	FetchUpdateNotes
	SaveLastSeenVersion
	SaveShowUpdateNotes
	OpenUpdateRelease
)

// UpdateOffered reports whether a release is waiting for the user.
func UpdateOffered(p UpdatePhase) bool {
	return p == SelfUpdateAvailable || p == SelfUpdateDownloading || p == SelfUpdateReady
}

// DownloadPrompt 返回更新按钮文案和对应安装方式的提示。
func (u UpdateState) DownloadPrompt() (label, hint string) {
	if u.External {
		return "下载 Linux 发行包", "请选择原安装格式，AUR 用户请用包管理器升级。"
	}
	return "立即更新", ""
}

// UpdateBlocked reports whether restarting into a new version now would cut
// off a running game, login or task the launcher is watching.
func UpdateBlocked(m Model) bool {
	return downloadLaunchBlocked(m) || m.Download.GameRunning || Active(m.Flow) || m.Flow == Paused || m.Flow == Running ||
		m.NormalMode && (ManagedBusy(m.Managed.Phase) || ManagedActive(m.Managed.Phase))
}

func reduceUpdate(m Model, e Event) (Model, []Effect, bool) {
	u := &m.Update
	switch e.Kind {
	case OpenOverlay:
		if e.Overlay != UpdateDetails {
			return m, nil, false
		}
		if UpdateOffered(u.Phase) && m.Overlay != ConfirmQuit {
			m.Overlay = UpdateDetails
			m.Bar = MediaBarHidden
			prevFrom, prevTo, prevHist := u.NotesFrom, u.NotesTo, u.NotesIncludeHistory
			u.DialogMode = UpdateDialogOffer
			u.NotesFrom, u.NotesTo, u.NotesIncludeHistory = u.Current, u.Version, false
			sameTarget := prevFrom == u.NotesFrom && prevTo == u.NotesTo && prevHist == u.NotesIncludeHistory
			if !sameTarget || u.NotesStatus != UpdateNotesReady || u.NotesMarkdown == "" {
				return requestUpdateNotes(m, u.Notes)
			}
		}
	case UpdateOpenChangelog:
		if m.Overlay == ConfirmQuit {
			break
		}
		if e.Enabled && m.Overlay != NoOverlay {
			// Do not interrupt an already-open modal during automatic startup prompt.
			break
		}
		target := e.Message
		if target == "" {
			target = u.Current
		}
		includeHistory := !e.Enabled
		prevFrom, prevTo, prevHist := u.NotesFrom, u.NotesTo, u.NotesIncludeHistory
		m.Overlay = UpdateDetails
		m.Bar = MediaBarHidden
		u.DialogMode = UpdateDialogChangelog
		u.NotesFrom, u.NotesTo, u.NotesIncludeHistory = e.Path, target, includeHistory
		var fx []Effect
		if e.Enabled && target != "" && u.LastSeenVersion != target {
			u.LastSeenVersion = target
			fx = append(fx, Effect{Kind: SaveLastSeenVersion, Path: target})
		}
		sameTarget := prevFrom == u.NotesFrom && prevTo == u.NotesTo && prevHist == u.NotesIncludeHistory
		if !sameTarget || u.NotesStatus != UpdateNotesReady || u.NotesMarkdown == "" {
			next, fetchFx, _ := requestUpdateNotes(m, "")
			return next, append(fx, fetchFx...), true
		}
		return m, fx, true
	case UpdateNotesLoaded:
		if e.Token != u.NotesRequest {
			break
		}
		u.NotesStatus = UpdateNotesReady
		u.NotesMarkdown = e.Body
		u.NotesSource = e.Message
		u.NotesVersions = e.UpdateNotesVersions
		if u.NotesVersions <= 0 && u.NotesMarkdown != "" {
			u.NotesVersions = 1
		}
		u.NotesError = ""
	case UpdateNotesFailed:
		if e.Token != u.NotesRequest {
			break
		}
		u.NotesStatus = UpdateNotesError
		u.NotesError = e.Message
		if u.NotesError == "" {
			u.NotesError = "加载更新公告失败"
		}
	case UpdateNotesRetry:
		if m.Overlay != UpdateDetails {
			break
		}
		fallback := ""
		if u.DialogMode == UpdateDialogOffer {
			fallback = u.Notes
		}
		return requestUpdateNotes(m, fallback)
	case ToggleShowUpdateNotes:
		if (m.Page == LauncherSettings && m.Overlay == NoOverlay) || m.Overlay == UpdateDetails {
			u.ShowNotesAfterUpdate = !u.ShowNotesAfterUpdate
			return m, []Effect{{Kind: SaveShowUpdateNotes, Enabled: u.ShowNotesAfterUpdate}}, true
		}
	case UpdatePrefsLoaded:
		u.LastSeenVersion = e.Message
		u.ShowNotesAfterUpdate = e.Enabled
	case UpdateCheck:
		switch u.Phase {
		case SelfUpdateIdle, SelfUpdateCurrent, SelfUpdateFailed, SelfUpdateAvailable:
			u.Request++
			u.Phase, u.Error, u.manual = SelfUpdateChecking, "", e.Enabled
			return m, []Effect{{Kind: CheckForUpdate, Token: u.Request}}, true
		case SelfUpdateChecking:
			// Asking during an automatic check makes its result a manual one.
			u.manual = u.manual || e.Enabled
		}
	case UpdateChecked, UpdateCheckFailed:
		if e.Token != u.Request || u.Phase != SelfUpdateChecking {
			break
		}
		if e.Kind == UpdateCheckFailed {
			u.Phase, u.Error = SelfUpdateFailed, e.Message
			if u.Error == "" {
				u.Error = "检查更新失败"
			}
			break
		}
		if !e.Enabled || e.Message == u.Skipped && !u.manual {
			u.Phase = SelfUpdateCurrent
			break
		}
		u.Phase, u.Version, u.Notes, u.Published, u.Size, u.Downloaded = SelfUpdateAvailable, e.Message, e.Body, e.UpdatePublished, e.Total, 0
		if u.External {
			u.Size = 0 // 签名清单中的大小属于 Windows 更新包。
		}
	case UpdateDownload:
		if u.Phase == SelfUpdateAvailable {
			if u.External {
				return m, []Effect{{Kind: OpenUpdateRelease, Path: u.Version}}, true
			}
			u.Request++
			u.Phase, u.Error, u.Downloaded = SelfUpdateDownloading, "", 0
			return m, []Effect{{Kind: StageUpdate, Token: u.Request}}, true
		}
	case UpdateProgress:
		if e.Token == u.Request && u.Phase == SelfUpdateDownloading && e.Downloaded >= 0 && (e.Total <= 0 || e.Downloaded <= e.Total) {
			u.Downloaded = e.Downloaded
		}
	case UpdateStaged, UpdateStageFailed:
		if e.Token != u.Request || u.Phase != SelfUpdateDownloading {
			break
		}
		if e.Kind == UpdateStaged {
			u.Phase, u.Error = SelfUpdateReady, ""
		} else {
			u.Phase, u.Error = SelfUpdateAvailable, e.Message
			if u.Error == "" {
				u.Error = "下载更新失败"
			}
		}
	case UpdateSkip:
		if u.Phase == SelfUpdateAvailable {
			u.Skipped, u.Phase = u.Version, SelfUpdateCurrent
			if m.Overlay == UpdateDetails {
				m.Overlay = NoOverlay
			}
			return m, []Effect{{Kind: SaveSkippedVersion, Path: u.Version}}, true
		}
	case UpdateRestart:
		if u.Phase == SelfUpdateReady && !UpdateBlocked(m) {
			return m, []Effect{{Kind: RestartForUpdate}}, true
		}
	case UpdateRestarted:
		// Message reports a stub that could not be started; stay open.
		if u.Phase == SelfUpdateReady && e.Message != "" {
			u.Error = e.Message
		} else if u.Phase == SelfUpdateReady {
			m.Closed = true
			m.Token++
			return m, []Effect{{Kind: CancelOperation}, {Kind: CloseWindow}}, true
		}
	default:
		return m, nil, false
	}
	return m, nil, true
}

func requestUpdateNotes(m Model, fallback string) (Model, []Effect, bool) {
	u := &m.Update
	u.NotesRequest++
	// 后台检查和升级后阅读可以同时进行。仅在请求公告时清空上一份正文和来源。
	u.NotesStatus = UpdateNotesLoading
	u.NotesMarkdown, u.NotesSource, u.NotesVersions = "", "", 0
	u.NotesError = ""
	return m, []Effect{{
		Kind:  FetchUpdateNotes,
		Token: u.NotesRequest,
		UpdateNotes: UpdateNotesEffect{
			From:           u.NotesFrom,
			To:             u.NotesTo,
			Fallback:       fallback,
			IncludeHistory: u.NotesIncludeHistory,
		},
	}}, true
}
