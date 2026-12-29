// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"testing"

	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func TestDownloadPlanLifetime(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	b := &GameDownloadBackend{processes: func(context.Context) (downloadProcesses, error) { return downloadProcesses{official: true}, nil }}
	keep := &downloadPlan{root: other}
	b.putPlan(other, keep)
	for _, tc := range []struct {
		effect state.EffectKind
		want   state.EventKind
		retain bool
	}{
		{state.EffectDownloadPause, state.DownloadPaused, true},
		{state.EffectDownloadCancel, state.DownloadCancelled, false},
		{state.EffectDownloadPlan, state.DownloadPlanFailed, false},
		{state.EffectDownloadRun, state.DownloadFailed, false},
		{state.EffectDownloadCommit, state.DownloadRecoveryNeeded, true},
	} {
		b.putPlan(root, &downloadPlan{kind: state.DownloadUpdate, root: root})
		req := launcher.DownloadRequest{Effect: state.Effect{Kind: tc.effect}, Root: root, Kind: state.DownloadUpdate}
		got := b.HandleDownload(t.Context(), req, nil)
		if got.Kind != tc.want || (b.getPlan(root) != nil) != tc.retain || b.getPlan(other) != keep {
			t.Errorf("操作 %v 事件 %v 保留计划=%t", tc.effect, got.Kind, b.getPlan(root) != nil)
		}
	}
}

func TestInstallDraftCache(t *testing.T) {
	root := t.TempDir()
	b := &GameDownloadBackend{}
	b.putPlan(root, &downloadPlan{kind: state.DownloadInstall, root: root})
	b.ForgetInstallDraft(root)
	if b.getPlan(root) != nil {
		t.Fatal("仍持有已丢弃的规划")
	}
	update := &downloadPlan{kind: state.DownloadUpdate, root: root}
	b.putPlan(root, update)
	b.ForgetInstallDraft(root)
	if b.getPlan(root) != update {
		t.Fatal("误删更新任务")
	}
}
