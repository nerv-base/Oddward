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

func TestDownloadResumeDiskFullBeforeStarted(t *testing.T) {
	for _, tc := range []struct {
		name  string
		kind  DownloadKind
		stage DownloadStage
		run   EffectKind
	}{
		{"update-network", DownloadUpdate, StageNetwork, EffectDownloadRun},
		{"update-rebuild", DownloadUpdate, StageApply, EffectDownloadRun},
		{"preload-network", DownloadPreload, StageNetwork, EffectPreloadRun},
		{"preload-rebuild", DownloadPreload, StageApply, EffectPreloadRun},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := plannedDownload(t, tc.kind)
			started := DownloadStarted
			if tc.kind == DownloadPreload {
				started = PreloadStarted
			}
			m, _ = Reduce(m, downloadEvent(m, started))
			if tc.stage == StageApply {
				m, _ = Reduce(m, downloadEvent(m, ApplyStarted))
			}
			// 后端在恢复前检查空间，尚未上报启动就可能再次暂停。
			pause := Event{Kind: DownloadPaused, Stage: StageApply, Enabled: true, Body: "disk-full", Token: m.Download.Request}
			m, _ = Reduce(m, pause)
			pause.Token = m.Download.Request
			if n, _ := Reduce(m, pause); n != m {
				t.Fatal("未发起恢复时重复接受了资源暂停")
			}
			m, fx := Reduce(m, Event{Kind: DownloadResume})
			requireDownloadEffect(t, m, fx, tc.run)
			pause.Token = m.Download.Request
			m, fx = Reduce(m, pause)
			p := PresentDownload(m)
			if len(fx) != 0 || downloadBusy(m.Download) || m.Download.Phase != DownloadSuspended || m.Download.Stage != tc.stage || !p.CanResume || p.Note != DownloadNoteText("disk-full") {
				t.Fatalf("恢复时空间不足未回到可继续状态：busy=%v stage=%v note=%q", downloadBusy(m.Download), m.Download.Stage, p.Note)
			}
			if m.Download.Request == pause.Token {
				t.Fatal("暂停后未废弃上一轮请求编号")
			}
			m, fx = Reduce(m, Event{Kind: DownloadResume})
			requireDownloadEffect(t, m, fx, tc.run)
			if n, _ := Reduce(m, Event{Kind: started, Token: pause.Token}); n != m {
				t.Fatal("重试时接受了上一轮启动事件")
			}
			m, _ = Reduce(m, downloadEvent(m, started))
			if m.Download.Phase != DownloadRunning || m.Download.Note != "" {
				t.Fatal("释放空间后无法重新开始下载")
			}
		})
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
