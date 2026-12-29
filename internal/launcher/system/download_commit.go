// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nerv-base/Oddward/internal/gamedl"
	"github.com/nerv-base/Oddward/internal/gameinstall"
	"github.com/nerv-base/Oddward/internal/gameres"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// errDownloadBootstrapConfig refuses to replace a Patch_Windows.json that exists
// but cannot be read or parsed: overwriting it would destroy local configuration.
var errDownloadBootstrapConfig = errors.New("安装目录中的启动配置无法读取，已中止更新以避免覆盖现有设置")

func (b *GameDownloadBackend) commitDownload(ctx context.Context, req launcher.DownloadRequest, event state.Event, report func(state.Event)) (result state.Event, resultErr error) {
	event.Kind = state.DownloadRecoveryNeeded
	p := b.getPlan(req.Root)
	if p == nil {
		return event, errDownloadPlanMissing
	}
	// 游戏占用、空间不足等提交前失败仍可复用计划。进入事务后由恢复日志接管。
	commitStarted := false
	defer func() {
		if resultErr == nil || commitStarted || invalidPlan(resultErr) {
			b.forgetPlan(req.Root, p)
		}
	}()
	// Failures before the preload record and the transaction journal exist leave
	// the installation untouched, so they stay retryable instead of demanding a
	// recovery the user has no way to complete.
	fail := func(err error) (state.Event, error) {
		if p.kind == state.DownloadPreload {
			event.Kind = state.PreloadFailed
			if errors.Is(err, gameinstall.ErrRecoveryRequired) {
				event.Kind = state.DownloadRecoveryNeeded
			} else if errors.Is(err, gameinstall.ErrStaleState) {
				event.Kind = state.PreloadStale
			}
		}
		return event, err
	}
	guard := func(ctx context.Context) error { return b.guard(ctx, true) }
	if err := guard(ctx); err != nil {
		return fail(err)
	}
	exclusion, err := acquireDownloadMutation(p.root)
	if err != nil {
		return fail(err)
	}
	defer exclusion.Close()
	lease, err := gamedl.Acquire(downloadWork(p.root))
	if err != nil {
		return fail(err)
	}
	defer lease.Close()
	if err = b.checkPlanBase(ctx, p); err != nil {
		return fail(err)
	}
	if p.kind == state.DownloadPreload {
		if err = b.preloadBeforeApply(ctx, p); err != nil {
			return fail(err)
		}
	}
	engine, err := b.openPlanEngine(ctx, p, lease)
	if err != nil {
		return fail(err)
	}
	defer engine.Close()
	// 未提前准备或产物失效的目标在正式提交前完成重建。
	if p.kind == state.DownloadPreload && p.hasPatch() {
		defer b.flushRebuildSample(ctx, p)
		report(state.Event{Kind: state.ApplyStarted, FilesTotal: uint16(p.patchTargets())})
		if _, err = b.applyDownloadPatches(ctx, p, engine, report); err != nil {
			return fail(err)
		}
	}
	store, err := b.installStore()
	if err != nil {
		return fail(err)
	}
	candidate := gameinstall.InstallRecord{
		Schema: 2, InstallKey: p.key, Root: p.root, Mode: "oddward", State: "ready", Branch: p.delivery.Branch, Version: p.delivery.Config.ResVersion, ListHash: p.delivery.Config.ListHash,
		ManifestDigest: p.delivery.Config.ListHash, CreatedAt: time.Now().UTC(), VerifyCoverage: "none",
	}
	if len(p.syncedTags) > 0 {
		candidate.TagVersions = make(map[string]string, len(p.syncedTags))
		for _, tag := range p.syncedTags {
			candidate.TagVersions[tag.Tag] = tag.Version
		}
	}
	if p.kind == state.DownloadInstall {
		candidate.Mode = "fresh"
	}
	input := gameinstall.TxnInput{Root: p.root, WorkRoot: downloadWork(p.root), TxnID: p.id, Guard: guard, BackupRetention: 0,
		FreeBytes: func(context.Context) (int64, error) { return b.space(p.root) }, RequiredFreeBytes: p.margin,
		Repair:                p.base.Root != "" && p.base.Version == candidate.Version && p.base.ListHash == candidate.ListHash,
		AllowMetadataBaseline: p.kind != state.DownloadInstall,
	}
	// Reused installation files and all staged sources are verified again by
	// Commit before any replacement. Move a shared blob only on its last use.
	remaining := make(map[gameres.Object]int)
	for _, t := range p.plan.Targets {
		if t.Action != gameres.ActionReuseInstalled {
			remaining[gameres.Object{MD5: t.MD5, Size: t.Size}]++
		}
	}
	var copies patchControl
	prefix := "."
	if p.externalCache != "" {
		input.SourceRoot = p.engineRoot()
		input.ExternalCopied = func(n int64, elapsed time.Duration) {
			w := &copies.windows[0][1]
			w.elapsed += elapsed
			w.bytes += n
			if w.elapsed >= 2*time.Second && w.bytes >= 64<<20 && len(copies.observations) < 48 {
				copies.recordWindow(w, 1, false, time.Now(), 0)
				*w = patchWindow{}
			}
		}
	} else {
		prefix, err = filepath.Rel(input.WorkRoot, p.engineRoot())
		if err != nil || strings.HasPrefix(prefix, "..") {
			return fail(gameres.ErrPathUnsafe)
		}
	}
	for _, t := range p.plan.Targets {
		file := gameinstall.TxnFile{Path: t.Path, MD5: t.MD5, Size: t.Size, Origin: "installed", AllowExisting: t.Tag != ""}
		object := gameres.Object{MD5: t.MD5, Size: t.Size}
		if t.Action != gameres.ActionReuseInstalled {
			path, err := engine.BlobPath(object)
			if err != nil {
				return fail(err)
			}
			file.Source = filepath.ToSlash(filepath.Join(prefix, filepath.FromSlash(path)))
			file.Origin = "blob"
			if st, ok := engine.CheckBlobStamp(object); ok {
				input.TrustedBlobs = append(input.TrustedBlobs, gameinstall.VerifiedBlobStamp{
					Source:       file.Source,
					MD5:          st.MD5,
					Size:         st.Size,
					VolumeSerial: st.VolumeSerial,
					IndexHigh:    st.IndexHigh,
					IndexLow:     st.IndexLow,
					MtimeUnix:    st.MtimeUnix,
					ChangeTime:   st.ChangeTime,
				})
			}
			remaining[object]--
			file.Retain = input.SourceRoot == "" && remaining[object] > 0
			if file.Retain {
				input.RequiredFreeBytes += file.Size
			}
		}
		input.Files = append(input.Files, file)
		candidate.SetTargetTag(file.Path, t.Tag)
		candidate.Targets = append(candidate.Targets, gameinstall.InstallTarget{Path: file.Path, MD5: file.MD5, Size: file.Size})
	}
	input.Candidate = candidate
	if p.kind == state.DownloadInstall || (p.base.Root != "" && p.base.Branch != p.delivery.Branch) {
		input.Bootstrap, err = b.stageBootstrap(ctx, p)
		if err != nil {
			return fail(err)
		}
	}
	input.OnCommitStart = func() error {
		if p.kind == state.DownloadPreload {
			// From here on the preload record and the transaction journal own the
			// installation, so failures require recovery rather than a retry.
			event.Kind = state.DownloadRecoveryNeeded
			if err := b.preloadApplying(ctx, p); err != nil {
				return err
			}
		}
		commitStarted = true
		report(state.Event{Kind: state.DownloadCommitStart})
		return nil
	}
	meter := newThroughputMeter()
	var lastBytes int64
	input.Progress = func(tp gameinstall.TxnProgress) {
		if p.kind == state.DownloadPreload && !commitStarted {
			return
		}
		if delta := tp.BytesDone - lastBytes; delta > 0 {
			meter.Record(delta)
			lastBytes = tp.BytesDone
		}
		rate, eta := meter.Snapshot(tp.BytesDone, tp.BytesTotal)
		report(state.Event{
			Kind:       state.DownloadProgress,
			Stage:      state.StageCommit,
			Downloaded: tp.BytesDone,
			Total:      tp.BytesTotal,
			Rate:       rate,
			ETASecs:    eta,
			FilesDone:  uint16(min(tp.FilesDone, math.MaxUint16)),
			FilesTotal: uint16(min(tp.FilesTotal, math.MaxUint16)),
		})
	}
	// 重建和补下载可能持续较久，持锁提交前重新核对官方分支头和安装基线。
	if p.delivery.Graph != nil && p.delivery.ConfigResponse.URL != "" && p.kind != state.DownloadInstall {
		branch := p.delivery.Branch
		if p.kind == state.DownloadPreload || p.delivery.MigratedFrom == p.base.Branch && p.base.Branch != "" {
			branch = p.base.Branch
		}
		cfg, _, resolved, err := b.metadata().formalConfig(ctx, branch)
		if err != nil {
			return fail(err)
		}
		if resolved != p.delivery.Branch || cfg.ResVersion != p.delivery.Config.ResVersion || cfg.ListHash != p.delivery.Config.ListHash || cfg.DiffHash != p.delivery.Config.DiffHash || cfg.CheckHash != p.delivery.Config.CheckHash {
			return fail(gameinstall.ErrStaleState)
		}
		if err = b.checkPlanBase(ctx, p); err != nil {
			return fail(err)
		}
	}
	status, err := store.Commit(ctx, input)
	if err != nil && !(status.Published && !status.LaunchBlocked && errors.Is(err, gameinstall.ErrCleanupPending)) {
		if !commitStarted {
			return fail(err)
		}
		if p.kind == state.DownloadPreload {
			err = errors.Join(err, b.preloadApplyFailed(context.WithoutCancel(ctx), p))
		}
		return event, err
	}
	if !status.Published || status.LaunchBlocked {
		return event, gameinstall.ErrRecoveryRequired
	}
	// The installation record is committed, but the success event may only be
	// published once every remaining step succeeded: a failure here must surface
	// as a recovery requirement instead of writing the version into the UI.
	if p.kind == state.DownloadInstall {
		if p.externalCache != "" && b.StateRoot != "" {
			copies.checkpoint(ctx, b.StateRoot, operationHistoryKey("copy", p))
		}
		if err := publishRuntimeComponents(p.root); err != nil {
			return event, err
		}
	}
	if p.kind == state.DownloadPreload {
		if err = b.preloadCommitted(ctx, p); err != nil {
			return event, err
		}
	}
	// Best effort after publication. A fresh runtime may include a default
	// PatcherConfig.json even when there is no PatcherSDK user data yet.
	_ = gameinstall.SyncOfficialMetadata(ctx, p.root, p.delivery.Config, p.delivery.Manifest, p.delivery.Branch, p.delivery.XML, p.syncedTags)
	event.Kind, event.Message, event.Branch = state.DownloadCommitted, candidate.Version, candidate.Branch
	if p.kind == state.DownloadPreload {
		event.Kind = state.PreloadApplied
	}
	// The installation record is already published. Cache retirement and
	// collection are maintenance, so a failure here cannot undo the commit.
	if e := retirePatchDownloads(ctx, p, engine); e == nil {
		_ = engine.Retire(ctx, p.id)
	}
	_ = engine.Close()
	if p.kind == state.DownloadPreload && p.preload != nil && p.preload.State == gameinstall.PreloadCompleted {
		b.cleanupPreloadWork(p.root, *p.preload)
	}
	b.collectDownloadCache(ctx, p, lease)
	return event, nil
}

func (b *GameDownloadBackend) stageBootstrap(ctx context.Context, p *downloadPlan) ([]gameinstall.TxnFile, error) {
	branch := p.delivery.Config.UpdateBranch
	if branch == "" {
		branch = bootstrapUpdateBranch
	}
	if _, err := gameres.ConfigURL(p.delivery.ConfigResponse.Root, branch); err != nil {
		return nil, err
	}
	cdn := []string{p.delivery.ConfigResponse.Root}
	var config any = struct {
		AppID        string   `json:"appId"`
		AppVersion   string   `json:"appVersion"`
		MinVersion   string   `json:"minVersion"`
		Branch       string   `json:"branchName"`
		UpdateBranch string   `json:"updateBranchName"`
		ResourceURLs []string `json:"gameResUrl"`
		AssetURLs    []string `json:"gameUpdateAssetUrl"`
	}{bootstrapAppID, "0.0", "0.0", p.delivery.Branch, branch, cdn, cdn}
	if p.base.Root != "" {
		merged, ok, mergeErr := mergeBranchBootstrap(p.root, p.delivery.Branch, branch, cdn)
		if mergeErr != nil {
			return nil, mergeErr
		}
		if ok {
			config = merged
		}
	}
	provenance := struct {
		URL          string    `json:"url"`
		Observed     time.Time `json:"observedAt"`
		ETag         string    `json:"etag,omitempty"`
		LastModified string    `json:"lastModified,omitempty"`
		ListHash     string    `json:"listHash"`
		Version      string    `json:"resVersion"`
	}{p.delivery.ConfigResponse.URL, p.delivery.ConfigResponse.ObservedAt, p.delivery.ConfigResponse.ETag, p.delivery.ConfigResponse.LastModified, p.delivery.Config.ListHash, p.delivery.Config.ResVersion}
	root, err := os.OpenRoot(downloadWork(p.root))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err := root.Mkdir("bootstrap", 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	if _, err := downloadDirectory(filepath.Join(downloadWork(p.root), "bootstrap"), false); err != nil {
		return nil, err
	}
	scratch, err := root.OpenRoot("bootstrap")
	if err != nil {
		return nil, err
	}
	defer scratch.Close()
	return stageBootstrapFiles(ctx, scratch, p.id, config, provenance)
}

func stageBootstrapFiles(ctx context.Context, scratch *os.Root, taskID string, config, provenance any) ([]gameinstall.TxnFile, error) {
	var files []gameinstall.TxnFile
	for _, item := range []struct {
		name  string
		value any
	}{{"Patch_Windows.json", config}, {"Patch_Windows.source.json", provenance}} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		payload, err := json.Marshal(item.value)
		if err != nil {
			return nil, err
		}
		hash := md5.Sum(payload)
		digest := hex.EncodeToString(hash[:])
		name := taskID + "-" + item.name + "-" + digest
		if err := stageBootstrapFile(scratch, name, payload); err != nil {
			return nil, err
		}
		files = append(files, gameinstall.TxnFile{Path: downloadContent + "PatcherConfig/" + item.name, Source: "bootstrap/" + name, MD5: digest, Size: int64(len(payload)), Origin: "bootstrap"})
	}
	return files, nil
}

// A failed preflight can leave verified bootstrap files in place. Publish each
// source only after it is complete so a retry may safely reuse identical bytes.
func stageBootstrapFile(scratch *os.Root, name string, payload []byte) error {
	info, err := scratch.Lstat(name)
	if err == nil {
		if !info.Mode().IsRegular() || downloadReparse(info) || info.Size() != int64(len(payload)) {
			return gameres.ErrPathUnsafe
		}
		existing, err := scratch.Open(name)
		if err != nil {
			return err
		}
		defer existing.Close()
		opened, err := existing.Stat()
		if err != nil {
			return err
		}
		if !os.SameFile(info, opened) {
			return gameres.ErrPathUnsafe
		}
		data, err := io.ReadAll(io.LimitReader(existing, int64(len(payload))+1))
		if err != nil {
			return err
		}
		if !bytes.Equal(data, payload) {
			return errors.New("staged bootstrap identity mismatch")
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	temporary := "bootstrap-" + rand.Text() + ".tmp"
	f, err := scratch.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer scratch.Remove(temporary)
	_, writeErr := f.Write(payload)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return scratch.Rename(temporary, name)
}

// mergeBranchBootstrap preserves existing Patch_Windows.json keys (such as
// server-list URLs) when a cross-branch update switches branchName. An absent
// file allows the caller's template; an unreadable or malformed file aborts the
// bootstrap instead of silently overwriting configuration the user may still
// need (for example server-list URLs).
func mergeBranchBootstrap(root, branch, updateBranch string, cdn []string) (map[string]any, bool, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	f, err := r.Open(downloadContent + "PatcherConfig/Patch_Windows.json")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) == 0 || len(data) > 1<<20 {
		return nil, false, errDownloadBootstrapConfig
	}
	var merged map[string]any
	if err := json.Unmarshal(data, &merged); err != nil || merged == nil {
		return nil, false, errDownloadBootstrapConfig
	}
	merged["appId"] = bootstrapAppID
	merged["branchName"] = branch
	merged["updateBranchName"] = updateBranch
	if _, ok := merged["gameResUrl"]; !ok {
		merged["gameResUrl"] = cdn
	}
	if _, ok := merged["gameUpdateAssetUrl"]; !ok {
		merged["gameUpdateAssetUrl"] = cdn
	}
	return merged, true, nil
}
