// SPDX-License-Identifier: GPL-3.0-or-later

package state

import "testing"

func TestDownloadDiskFullBackendPauseIsResumableWithoutUserPauseRequest(t *testing.T) {
	for _, kind := range []DownloadKind{DownloadUpdate, DownloadPreload} {
		m := plannedDownload(t, kind)
		m, _ = Reduce(m, downloadEvent(m, DownloadStarted))
		m.Download.Downloaded = 30
		m.Download.Rate = 50
		m.Download.ETA = 2
		old := m.Download.Request
		m, fx := Reduce(m, Event{Kind: DownloadPaused, Token: old, Enabled: true, Body: "disk-full"})
		if len(fx) != 0 || m.Download.Phase != DownloadSuspended || m.Download.Note != "disk-full" || m.Download.Request == old || m.Download.Downloaded != 30 || m.Download.Rate != 0 || m.Download.ETA != 0 || !PresentDownload(m).CanResume {
			t.Fatalf("disk full did not suspend resumably: %+v %+v", m.Download, fx)
		}
		if kind == DownloadPreload && m.Download.Preload != PreloadStatePaused {
			t.Fatal("preload did not pause")
		}
		before := m
		m, _ = Reduce(m, Event{Kind: DownloadFailed, Token: old, Message: "写入失败"})
		if m != before {
			t.Fatal("old worker error replaced disk-full pause")
		}
		m, fx = Reduce(m, Event{Kind: DownloadResume})
		want := EffectDownloadRun
		if kind == DownloadPreload {
			want = EffectPreloadRun
		}
		requireDownloadEffect(t, m, fx, want)
	}
}
func TestDownloadDiskFullBeforeFirstStartedReportStillPauses(t *testing.T) {
	m := plannedDownload(t, DownloadInstall)
	m, _ = Reduce(m, Event{Kind: DownloadConfirm})
	m, fx := Reduce(m, Event{Kind: DownloadPaused, Token: m.Download.Request, Enabled: true, Body: "disk-full"})
	if len(fx) != 0 || m.Download.Phase != DownloadSuspended || m.Download.Note != "disk-full" || !PresentDownload(m).CanResume {
		t.Fatal("immediate checkpoint failure lost resume")
	}
}

func TestDownloadPauseAcknowledgementCannotInventUnsolicitedOrMutationPause(t *testing.T) {
	m := runningDownload(t)
	for _, e := range []Event{{Kind: DownloadPaused, Token: m.Download.Request}, {Kind: DownloadPaused, Token: m.Download.Request, Body: "disk-full"}, {Kind: DownloadPaused, Token: m.Download.Request, Enabled: true, Body: "network"}} {
		n, fx := Reduce(m, e)
		if n != m || len(fx) != 0 {
			t.Fatal("ordinary acknowledgement invented unsolicited pause")
		}
	}
	for _, phase := range []DownloadPhase{DownloadRebuilding, DownloadCommitting, DownloadRecoveryRequired, DownloadDone} {
		m.Download.Phase = phase
		n, fx := Reduce(m, Event{Kind: DownloadPaused, Token: m.Download.Request, Enabled: true, Body: "disk-full"})
		if n != m || len(fx) != 0 {
			t.Fatalf("phase %d became resumable without safe checkpoint", phase)
		}
	}
}

func TestLowMemoryCheckpointDuringPrebuild(t *testing.T) {
	m := plannedDownload(t, DownloadPreload)
	m, _ = Reduce(m, downloadEvent(m, PreloadStarted))
	m, _ = Reduce(m, downloadEvent(m, ApplyStarted))
	m, _ = Reduce(m, Event{Kind: DownloadPaused, Stage: StageApply, Token: m.Download.Request, Enabled: true, Body: "memory-low"})
	if p := PresentDownload(m); !p.CanResume || p.Note != "可用内存不足，任务已暂停，请关闭其他程序后继续" || m.Download.Preload != PreloadStatePaused {
		t.Fatalf("预重建未保留内存暂停原因 %v %q", p.CanResume, p.Note)
	}
	m, fx := Reduce(m, Event{Kind: DownloadResume})
	requireDownloadEffect(t, m, fx, EffectPreloadRun)
}

func TestDiskFullAfterPipelineDrainedCanResumeBeforeCommit(t *testing.T) {
	m := runningDownload(t)
	m, _ = Reduce(m, Event{Kind: ApplyStarted, Token: m.Download.Request, FilesTotal: 3})
	m, _ = Reduce(m, Event{Kind: DownloadPaused, Stage: StageApply, Token: m.Download.Request, Enabled: true, Body: "disk-full"})
	if m.Download.Phase != DownloadSuspended || !PresentDownload(m).CanResume {
		t.Fatal("重建已收敛，空间不足后无法从已验产物恢复")
	}
	m, fx := Reduce(m, Event{Kind: DownloadResume})
	requireDownloadEffect(t, m, fx, EffectDownloadRun)
}
