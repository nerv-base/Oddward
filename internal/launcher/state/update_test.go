// SPDX-License-Identifier: GPL-3.0-or-later

package state

import "testing"

func updatable() Model {
	m := InitialNormal()
	m.Managed.Phase = ManagedReady
	m.Update = UpdateState{Phase: SelfUpdateIdle, Current: "0.1.0", ShowNotesAfterUpdate: true}
	return m
}

func offer(m Model, version string, newer bool) Model {
	m, _ = Reduce(m, Event{Kind: UpdateChecked, Token: m.Update.Request, Message: version, Body: "修复若干问题", Total: 20 << 20, Enabled: newer})
	return m
}

func TestUpdateExternalOffersReleaseWithoutStaging(t *testing.T) {
	m := updatable()
	m.Update.External = true
	m, _ = Reduce(m, Event{Kind: UpdateCheck})
	m = offer(m, "0.2.0", true)
	label, hint := m.Update.DownloadPrompt()
	if label != "下载 Linux 发行包" || hint != "请选择原安装格式，AUR 用户请用包管理器升级。" {
		t.Fatalf("external prompt: %q %q", label, hint)
	}
	m, fx := Reduce(m, Event{Kind: UpdateDownload})
	if m.Update.Phase != SelfUpdateAvailable || m.Update.Size != 0 || len(fx) != 1 || fx[0].Kind != OpenUpdateRelease || fx[0].Path != "0.2.0" {
		t.Fatalf("external release: %+v %+v", m.Update, fx)
	}
}

func TestUpdateExternalKeepsPostUpdateNotesDuringCheck(t *testing.T) {
	m := updatable()
	m.Update.External = true
	m, _ = Reduce(m, Event{Kind: UpdateOpenChangelog, Path: "0.0.9", Enabled: true})
	m, _ = Reduce(m, Event{Kind: UpdateCheck})
	notes := Event{Kind: UpdateNotesLoaded, Token: m.Update.NotesRequest, Body: "本次更新内容", Message: "github-api", UpdateNotesVersions: 2}
	check := Event{Kind: UpdateChecked, Token: m.Update.Request, Message: "0.2.0", Body: "下版摘要", Enabled: true}
	for _, tc := range []struct {
		name          string
		first, second Event
	}{
		{"notes first", notes, check},
		{"check first", check, notes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := Reduce(m, tc.first)
			got, _ = Reduce(got, tc.second)
			u := got.Update
			if got.Overlay != UpdateDetails || u.DialogMode != UpdateDialogChangelog || u.LastSeenVersion != u.Current ||
				u.NotesTo != u.Current || u.NotesStatus != UpdateNotesReady || u.NotesMarkdown != notes.Body || u.NotesVersions != 2 {
				t.Fatalf("post-update notes lost: %+v", u)
			}
			if u.Phase != SelfUpdateAvailable || u.Version != check.Message || u.Notes != check.Body {
				t.Fatalf("newer release lost: %+v", u)
			}
		})
	}
}

func TestUpdateExternalClearsOldNotesWhenSwitchingTargets(t *testing.T) {
	m := updatable()
	m.Update.External = true
	m, _ = Reduce(m, Event{Kind: UpdateCheck})
	m = offer(m, "0.2.0", true)
	m, _ = Reduce(m, Event{Kind: UpdateOpenChangelog, Enabled: true})
	m, _ = Reduce(m, Event{Kind: UpdateNotesLoaded, Token: m.Update.NotesRequest, Body: "旧版公告", Message: "github-api", UpdateNotesVersions: 2})
	m, _ = Reduce(m, Event{Kind: Dismiss})
	m, fx := Reduce(m, Event{Kind: OpenOverlay, Overlay: UpdateDetails})
	u := m.Update
	if u.NotesStatus != UpdateNotesLoading || u.NotesMarkdown != "" || u.NotesSource != "" || u.NotesVersions != 0 {
		t.Fatalf("previous notes still visible: %+v", u)
	}
	if len(fx) != 1 || fx[0].Kind != FetchUpdateNotes || fx[0].UpdateNotes.To != u.Version || fx[0].UpdateNotes.Fallback != u.Notes {
		t.Fatalf("new release notes request: %+v", fx)
	}
}

func TestUpdateCheckIsFencedAndOffersOnlyNewerVersions(t *testing.T) {
	m, fx := Reduce(updatable(), Event{Kind: UpdateCheck})
	if m.Update.Phase != SelfUpdateChecking || len(fx) != 1 || fx[0].Kind != CheckForUpdate || fx[0].Token != m.Update.Request {
		t.Fatalf("check: %+v %+v", m.Update, fx)
	}
	stale, _ := Reduce(m, Event{Kind: UpdateChecked, Token: m.Update.Request - 1, Message: "0.2.0", Enabled: true})
	if stale.Update.Phase != SelfUpdateChecking {
		t.Fatal("stale result applied")
	}
	if got := offer(m, "0.1.0", false); got.Update.Phase != SelfUpdateCurrent {
		t.Fatalf("same version: %+v", got.Update)
	}
	got := offer(m, "0.2.0", true)
	if got.Update.Phase != SelfUpdateAvailable || got.Update.Version != "0.2.0" || got.Update.Notes != "修复若干问题" || got.Update.Size != 20<<20 {
		t.Fatalf("offer: %+v", got.Update)
	}
	failed, _ := Reduce(m, Event{Kind: UpdateCheckFailed, Token: m.Update.Request, Message: "网络不可用"})
	if failed.Update.Phase != SelfUpdateFailed || failed.Update.Error != "网络不可用" {
		t.Fatalf("failed: %+v", failed.Update)
	}
}

func TestUnsupportedBuildsNeverCheck(t *testing.T) {
	m := InitialNormal()
	m.Update = UpdateState{Phase: SelfUpdateUnsupported, Note: "开发构建"}
	if next, fx := Reduce(m, Event{Kind: UpdateCheck, Enabled: true}); next.Update.Phase != SelfUpdateUnsupported || len(fx) != 0 {
		t.Fatalf("%+v %+v", next.Update, fx)
	}
}

func TestSkippedVersionStaysQuietUntilAskedFor(t *testing.T) {
	m := updatable()
	m.Update.Skipped = "0.2.0"
	m, _ = Reduce(m, Event{Kind: UpdateCheck})
	if got := offer(m, "0.2.0", true); got.Update.Phase != SelfUpdateCurrent {
		t.Fatalf("automatic check offered a skipped version: %+v", got.Update)
	}
	if got := offer(m, "0.3.0", true); got.Update.Phase != SelfUpdateAvailable {
		t.Fatal("a newer release than the skipped one must be offered")
	}
	m, _ = Reduce(m, Event{Kind: UpdateCheck, Enabled: true})
	if got := offer(m, "0.2.0", true); got.Update.Phase != SelfUpdateAvailable {
		t.Fatal("a manual check must offer the skipped version")
	}
}

func TestUpdatePanelOffersDownloadSkipAndLater(t *testing.T) {
	m := updatable()
	if next, _ := Reduce(m, Event{Kind: OpenOverlay, Overlay: UpdateDetails}); next.Overlay != NoOverlay {
		t.Fatal("panel opened without an offer")
	}
	m, _ = Reduce(m, Event{Kind: UpdateCheck})
	m = offer(m, "0.2.0", true)
	m, _ = Reduce(m, Event{Kind: OpenOverlay, Overlay: UpdateDetails})
	if m.Overlay != UpdateDetails {
		t.Fatal("panel did not open")
	}
	skipped, fx := Reduce(m, Event{Kind: UpdateSkip})
	if skipped.Update.Phase != SelfUpdateCurrent || skipped.Update.Skipped != "0.2.0" || skipped.Overlay != NoOverlay ||
		len(fx) != 1 || fx[0].Kind != SaveSkippedVersion || fx[0].Path != "0.2.0" {
		t.Fatalf("skip: %+v %+v", skipped.Update, fx)
	}
	later, _ := Reduce(m, Event{Kind: Dismiss})
	if later.Update.Phase != SelfUpdateAvailable || later.Overlay != NoOverlay {
		t.Fatal("later must keep the offer")
	}
	if label, hint := m.Update.DownloadPrompt(); label != "立即更新" || hint != "" {
		t.Fatalf("installed prompt: %q %q", label, hint)
	}
	m, fx = Reduce(m, Event{Kind: UpdateDownload})
	if m.Update.Phase != SelfUpdateDownloading || len(fx) != 1 || fx[0].Kind != StageUpdate || fx[0].Token != m.Update.Request {
		t.Fatalf("download: %+v %+v", m.Update, fx)
	}
	m, _ = Reduce(m, Event{Kind: UpdateProgress, Token: m.Update.Request, Downloaded: 5 << 20, Total: 20 << 20})
	if m.Update.Downloaded != 5<<20 {
		t.Fatalf("progress: %+v", m.Update)
	}
	if again, fx := Reduce(m, Event{Kind: UpdateCheck, Enabled: true}); again.Update.Phase != SelfUpdateDownloading || len(fx) != 0 {
		t.Fatal("a check interrupted the download")
	}
	broken, _ := Reduce(m, Event{Kind: UpdateStageFailed, Token: m.Update.Request, Message: "磁盘空间不足"})
	if broken.Update.Phase != SelfUpdateAvailable || broken.Update.Error != "磁盘空间不足" {
		t.Fatalf("stage failure must allow retry: %+v", broken.Update)
	}
	m, _ = Reduce(m, Event{Kind: UpdateStaged, Token: m.Update.Request})
	if m.Update.Phase != SelfUpdateReady || m.Update.Error != "" {
		t.Fatalf("staged: %+v", m.Update)
	}
	m, fx = Reduce(m, Event{Kind: UpdateRestart})
	if len(fx) != 1 || fx[0].Kind != RestartForUpdate {
		t.Fatalf("restart: %+v", fx)
	}
	done, fx := Reduce(m, Event{Kind: UpdateRestarted})
	if !done.Closed || len(fx) == 0 || fx[len(fx)-1].Kind != CloseWindow {
		t.Fatalf("restarted: %+v %+v", done.Closed, fx)
	}
}

func TestUpdateWaitsWhileTheGameOrLoginIsBusy(t *testing.T) {
	m := updatable()
	m, _ = Reduce(m, Event{Kind: UpdateCheck})
	m = offer(m, "0.2.0", true)
	m.Managed.Phase = ManagedRunning
	// Staging only writes a new folder, so it may run beside the game.
	m, fx := Reduce(m, Event{Kind: UpdateDownload})
	if len(fx) != 1 {
		t.Fatal("download refused while the game runs")
	}
	m, _ = Reduce(m, Event{Kind: UpdateStaged, Token: m.Update.Request})
	if !UpdateBlocked(m) {
		t.Fatal("restart not blocked while the game runs")
	}
	if _, fx := Reduce(m, Event{Kind: UpdateRestart}); len(fx) != 0 {
		t.Fatal("restarted while the game runs")
	}
	m.Managed.Phase = ManagedReady
	if UpdateBlocked(m) {
		t.Fatal("still blocked")
	}
	for _, flow := range []Flow{Downloading, Paused, Verifying, Launching, Running} {
		m.Flow = flow
		if !UpdateBlocked(m) {
			t.Fatalf("restart not blocked in flow %v", flow)
		}
	}
}

func TestUpdateOfferFetchesRichNotesAndFencesStaleReplies(t *testing.T) {
	m := updatable()
	m, _ = Reduce(m, Event{Kind: UpdateCheck})
	m, _ = Reduce(m, Event{
		Kind:            UpdateChecked,
		Token:           m.Update.Request,
		Message:         "0.4.1",
		Body:            "短摘要",
		UpdatePublished: "2026-12-15T06:00:00Z",
		Total:           11 << 20,
		Enabled:         true,
	})
	if m.Update.Published != "2026-12-15T06:00:00Z" {
		t.Fatalf("published = %q", m.Update.Published)
	}
	m, fx := Reduce(m, Event{Kind: OpenOverlay, Overlay: UpdateDetails})
	if m.Overlay != UpdateDetails || m.Update.DialogMode != UpdateDialogOffer || m.Update.NotesStatus != UpdateNotesLoading {
		t.Fatalf("open offer: overlay=%v mode=%v status=%v", m.Overlay, m.Update.DialogMode, m.Update.NotesStatus)
	}
	if len(fx) != 1 || fx[0].Kind != FetchUpdateNotes || fx[0].UpdateNotes.From != "0.1.0" || fx[0].UpdateNotes.To != "0.4.1" || fx[0].UpdateNotes.IncludeHistory {
		t.Fatalf("unexpected fetch effect: %+v", fx)
	}
	// Stale token is ignored.
	stale, _ := Reduce(m, Event{Kind: UpdateNotesLoaded, Token: m.Update.NotesRequest - 1, Body: "# stale"})
	if stale.Update.NotesStatus != UpdateNotesLoading || stale.Update.NotesMarkdown != "" {
		t.Fatalf("stale notes applied: %+v", stale.Update)
	}
	m, _ = Reduce(m, Event{Kind: UpdateNotesLoaded, Token: m.Update.NotesRequest, Body: "# Oddward v0.4.1", Message: "github-api", UpdateNotesVersions: 2})
	if m.Update.NotesStatus != UpdateNotesReady || m.Update.NotesMarkdown != "# Oddward v0.4.1" || m.Update.NotesVersions != 2 {
		t.Fatalf("loaded notes: %+v", m.Update)
	}
	// Re-opening the same offer reuses already loaded Markdown without refetching.
	m, _ = Reduce(m, Event{Kind: Dismiss})
	m, fx = Reduce(m, Event{Kind: OpenOverlay, Overlay: UpdateDetails})
	if len(fx) != 0 || m.Update.NotesStatus != UpdateNotesReady {
		t.Fatalf("re-open should reuse notes: fx=%+v status=%v", fx, m.Update.NotesStatus)
	}
}

func TestPostUpdateAutoChangelogAndAboutHistory(t *testing.T) {
	m := updatable()
	m.Update.Current = "0.4.1"
	m.Update.LastSeenVersion = "0.3.3"

	// Auto post-update prompt records LastSeenVersion and loads (0.3.3, 0.4.1].
	m, fx := Reduce(m, Event{Kind: UpdateOpenChangelog, Path: "0.3.3", Message: "0.4.1", Enabled: true})
	if m.Overlay != UpdateDetails || m.Update.DialogMode != UpdateDialogChangelog || m.Update.LastSeenVersion != "0.4.1" {
		t.Fatalf("post-update open: overlay=%v mode=%v lastSeen=%q", m.Overlay, m.Update.DialogMode, m.Update.LastSeenVersion)
	}
	if len(fx) != 2 || fx[0].Kind != SaveLastSeenVersion || fx[0].Path != "0.4.1" || fx[1].Kind != FetchUpdateNotes || fx[1].UpdateNotes.IncludeHistory {
		t.Fatalf("post-update effects: %+v", fx)
	}

	// Failure and retry inside changelog dialog.
	m, _ = Reduce(m, Event{Kind: UpdateNotesFailed, Token: m.Update.NotesRequest, Message: "网络超时"})
	if m.Update.NotesStatus != UpdateNotesError || m.Update.NotesError != "网络超时" {
		t.Fatalf("notes failed: %+v", m.Update)
	}
	m, fx = Reduce(m, Event{Kind: UpdateNotesRetry})
	if m.Update.NotesStatus != UpdateNotesLoading || len(fx) != 1 || fx[0].Kind != FetchUpdateNotes {
		t.Fatalf("retry: status=%v fx=%+v", m.Update.NotesStatus, fx)
	}

	// Toggling ShowNotesAfterUpdate works directly inside the update dialog.
	m, fx = Reduce(m, Event{Kind: ToggleShowUpdateNotes})
	if m.Update.ShowNotesAfterUpdate || len(fx) != 1 || fx[0].Kind != SaveShowUpdateNotes || fx[0].Enabled {
		t.Fatalf("toggle show notes: show=%v fx=%+v", m.Update.ShowNotesAfterUpdate, fx)
	}

	// Manual changelog from About works even on unsupported dev builds and requests history.
	dev := InitialNormal()
	dev.Update = UpdateState{Phase: SelfUpdateUnsupported, Current: "", ShowNotesAfterUpdate: true}
	dev, fx = Reduce(dev, Event{Kind: UpdateOpenChangelog})
	if dev.Overlay != UpdateDetails || dev.Update.DialogMode != UpdateDialogChangelog || len(fx) != 1 || !fx[0].UpdateNotes.IncludeHistory {
		t.Fatalf("manual dev changelog: overlay=%v fx=%+v", dev.Overlay, fx)
	}
}
