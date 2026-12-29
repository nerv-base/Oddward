// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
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

func preloadSystemRootLease(root string) (*gamedl.Lease, error) { return acquireDownloadWork(root) }
func preloadSystemMakeWork(root string, r gameinstall.PreloadRecord) error {
	anchor, err := os.OpenRoot(downloadWork(root))
	if err != nil {
		return err
	}
	defer anchor.Close()
	relative := ""
	for _, part := range []string{"preload", r.Branch, r.Version} {
		if strings.ContainsAny(part, "/\\\\") || part == "." || part == ".." {
			return gameres.ErrPathUnsafe
		}
		if _, err = gameres.NormalizePath("X/" + part); err != nil {
			return err
		}
		relative = filepath.Join(relative, part)
		if err = anchor.Mkdir(relative, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		info, e := anchor.Lstat(relative)
		if e != nil {
			return e
		}
		if !info.IsDir() || downloadReparse(info) {
			return gameres.ErrPathUnsafe
		}
	}
	_, err = downloadDirectory(preloadSystemWork(root, r), false)
	return err
}

// preparePreloadWork is called only while the root installation lease is held.
func (b *GameDownloadBackend) preparePreloadWork(p *downloadPlan) error {
	if p.preload == nil {
		return gameinstall.ErrPreloadRecord
	}
	expected := preloadSystemWork(p.root, *p.preload)
	if p.workRoot != "" && !strings.EqualFold(p.workRoot, expected) {
		return gameres.ErrPathUnsafe
	}
	p.workRoot = expected
	return preloadSystemMakeWork(p.root, *p.preload)
}

func (b *GameDownloadBackend) preloadDiscovery(ctx context.Context, root string) (gameinstall.PreloadInput, gameDelivery, gameinstall.InstallRecord, error) {
	root, base, local, err := b.preloadBase(ctx, root)
	if err != nil {
		return gameinstall.PreloadInput{}, gameDelivery{}, base, err
	}
	ad, _, _, err := b.metadata().formalConfig(ctx, base.Branch)
	if err != nil {
		return gameinstall.PreloadInput{}, gameDelivery{}, base, err
	}
	return b.preloadFromAdvertisement(ctx, root, base, local, ad)
}

func (b *GameDownloadBackend) preloadFromAdvertisement(ctx context.Context, root string, base gameinstall.InstallRecord, local downloadLocal, ad gameres.Config) (gameinstall.PreloadInput, gameDelivery, gameinstall.InstallRecord, error) {
	processes, err := b.observe(ctx)
	if err != nil {
		return gameinstall.PreloadInput{}, gameDelivery{}, base, errDownloadProcessCheck
	}
	free, err := b.space(root)
	if err != nil {
		return gameinstall.PreloadInput{}, gameDelivery{}, base, err
	}
	rates, _ := b.downloadPerfRates(ctx, root)
	input := gameinstall.PreloadInput{Advertisement: ad, CurrentBranch: base.Branch, CurrentVersion: base.Version, BaselineTrusted: true, OfficialRunning: processes.official, Local: local, Capabilities: gameres.Capabilities{PatchApply: patchApplyAdmitted}, Budget: gameres.BudgetInput{VolumeFreeBytes: free, CacheFreeBytes: free, ReserveBytes: max(2<<30, ad.ResSize/50), NetBytesPerSecond: rates.NetBytesPerSecond, VerifyBytesPerSecond: rates.HashBytesPerSecond, IOBytesPerSecond: rates.IOBytesPerSecond}, Now: time.Now().UTC()}
	if ad.PreReleaseStatus != "start" || b.preloadQuery == nil {
		return input, gameDelivery{}, base, nil
	}
	if _, e := gameres.VersionConfigURL(b.metadata().roots[0], ad.PreReleaseBranch, ad.PreReleaseVersion); e != nil || !downloadVersion.MatchString(ad.PreReleaseVersion) {
		return input, gameDelivery{}, base, nil
	}
	d, err := b.preloadQuery(ctx, ad.PreReleaseBranch, ad.PreReleaseVersion)
	if err != nil {
		return input, gameDelivery{}, base, err
	}
	d, input.Snapshot, err = downloadPreloadEvidence(d, b.metadata().roots, true)
	if err != nil {
		return input, gameDelivery{}, base, err
	}
	if d.Branch != ad.PreReleaseBranch || d.Config.ResVersion != ad.PreReleaseVersion {
		return input, gameDelivery{}, base, errDownloadMetadata
	}
	// 预发布公告已绑定目标分支及版本，手动画质切换不具备这一证据。
	if base.Branch != d.Branch && ad.PreReleaseBranch == d.Branch {
		d.MigratedFrom = base.Branch
	}
	input.Capabilities = b.patchCapabilities(ctx, base, d)
	input.Capabilities.Background = true
	input.Budget.RebuildRates = b.rebuildRates(root, true)
	b.prebuild.Lock()
	input.Capabilities.Prebuild = b.prebuild.enabled && !processes.game && !b.prebuild.launching
	b.prebuild.Unlock()
	input.ResourcePolicy = gameinstall.ResourcePolicy(root)
	d.Manifest.Tags = input.ResourcePolicy.FilterTags(d.Manifest.Tags)
	input.Budget.ReserveBytes = max(2<<30, (d.Config.ResSize+tagGroupBytes(d.Manifest.Tags))/50)
	input.Availability.PartialBytes = b.probePreloadCached(ctx, root, d, local)
	if freshFree, ferr := b.space(root); ferr == nil {
		input.Budget.VolumeFreeBytes = freshFree
		input.Budget.CacheFreeBytes = freshFree
	}
	input.Local = local
	return input, d, base, nil
}

// preloadRecordExpired reports whether a persisted preload record is already
// stale or past its retention window (14 days or 2+ newer formal releases).
// Applying and recovery-required records are protected by an active transaction
// and are never treated as adoptable expired caches.
func preloadRecordExpired(r gameinstall.PreloadRecord, now time.Time) bool {
	if r.State == gameinstall.PreloadApplying || r.State == gameinstall.PreloadRecoveryRequired {
		return false
	}
	return r.State == gameinstall.PreloadStale ||
		(!r.SavedAt.IsZero() && now.Sub(r.SavedAt) > 14*24*time.Hour) ||
		len(r.ObservedFormalVersions) >= 2
}

// preloadProtectedFromAdoption reports whether an ordinary update to
// formalVersion must leave r's preload directory untouched:
//   - Applying and recovery-required records are owned by an active transaction.
//   - Unexpired preloads targeting a strictly newer version than formalVersion
//     (e.g. a staged future release while installing an intermediate hotfix)
//     must remain intact.
//
// Stale, expired, or overtaken (r.Version <= formalVersion) preloads can have
// their verified blobs moved into the formal update cache.
func preloadProtectedFromAdoption(r gameinstall.PreloadRecord, formalVersion string, now time.Time) bool {
	if r.State == gameinstall.PreloadApplying || r.State == gameinstall.PreloadRecoveryRequired {
		return true
	}
	if preloadRecordExpired(r, now) {
		return false
	}
	if !downloadVersion.MatchString(r.Version) || !downloadVersion.MatchString(formalVersion) {
		return true
	}
	return downloadVersionNewer(r.Version, formalVersion)
}

// probePreloadCached checks an already-existing preload work directory for
// verified cached blobs without creating directories. When matching files exist,
// it acquires the installation lease and subordinate stage lease briefly to
// verify them via cache/stamps.json so EvaluatePreload and StartPreload budget
// only the remaining uncached bytes.
func (b *GameDownloadBackend) probePreloadCached(ctx context.Context, root string, d gameDelivery, local downloadLocal) map[gameres.Object]int64 {
	for _, part := range []string{d.Branch, d.Config.ResVersion} {
		if part == "" || strings.ContainsAny(part, `/\`) || part == "." || part == ".." {
			return nil
		}
		if _, err := gameres.NormalizePath("X/" + part); err != nil {
			return nil
		}
	}
	if _, err := downloadDirectory(downloadWork(root), false); err != nil {
		return nil
	}
	workDir := preloadSystemWork(root, gameinstall.PreloadRecord{Branch: d.Branch, Version: d.Config.ResVersion})
	if _, err := downloadDirectory(workDir, false); err != nil {
		return nil
	}
	blobsDir := filepath.Join(workDir, "cache", "blobs")
	if fi, err := os.Lstat(blobsDir); err != nil || !fi.IsDir() || downloadReparse(fi) {
		return nil
	}
	var cacheGraph *gameres.PatchGraph
	if patchApplyAdmitted && len(local.installed) > 0 {
		cacheGraph = d.Graph
	}
	matching := preloadMatchingBlobs(d.Manifest, cacheGraph, local, blobsDir)
	key, err := gameinstall.InstallKey(root)
	if err != nil {
		return nil
	}
	rootLease, err := gamedl.Acquire(downloadWork(root))
	if err != nil {
		return nil
	}
	defer rootLease.Close()
	subPlan := &downloadPlan{root: root, key: key, delivery: d, workRoot: workDir}
	engine, err := b.newDownloadEngine(ctx, subPlan, nil)
	if err != nil {
		return nil
	}
	defer engine.Close()
	partial := engine.PartialBytes(ctx, downloadCacheCandidates(d.Manifest, cacheGraph))
	verified, err := engine.VerifyBlobsFast(ctx, matching)
	if err != nil {
		return nil
	}
	for obj := range verified {
		local.cached[obj] = true
	}
	return partial
}

// 只探测计划实际选中的缺失补丁。所有官方节点均明确撤回时重新选路，
// 暂时不可达不否决候选，已验缓存和只差本地校验的断点也不依赖远端。
func (b *GameDownloadBackend) preloadPatchWithdrawn(ctx context.Context, record gameinstall.PreloadRecord, availability *gameres.AvailabilitySnapshot) bool {
	var missing []gameres.Object
	for _, f := range record.Files {
		if f.Kind == gameinstall.PreloadBlobPatch && f.State != gameinstall.PreloadFileStaged && availability.PartialBytes[f.Object] < f.Object.Size {
			missing = append(missing, f.Object)
		}
	}
	snapshot := b.downloadAvailability(ctx, record.Branch, missing, time.Now().UTC())
	for _, status := range snapshot.Objects {
		if status == gameres.StatusGone {
			snapshot.PartialBytes = availability.PartialBytes
			*availability = snapshot
			return true
		}
	}
	return false
}

func (b *GameDownloadBackend) planPreload(ctx context.Context, req launcher.DownloadRequest, event state.Event, report func(state.Event)) (state.Event, error) {
	event.Kind = state.DownloadPlanFailed
	input, delivery, base, err := b.preloadDiscovery(ctx, req.Root)
	if err != nil {
		return event, err
	}
	draft, err := gameinstall.StartPreload(ctx, input)
	if err != nil {
		if draft.Verdict.State != gameinstall.PreloadAvailable && draft.Verdict.Reason != "" {
			return event, errors.New(draft.Verdict.Reason)
		}
		return event, err
	}
	root, err := downloadDirectory(req.Root, false)
	if err != nil {
		return event, err
	}
	key, err := gameinstall.InstallKey(root)
	if err != nil {
		return event, err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return event, err
	}
	p := &downloadPlan{
		root: root, key: key, id: hex.EncodeToString(nonce[:]), kind: state.DownloadPreload,
		delivery: delivery, syncedTags: delivery.Manifest.Tags, base: base, free: input.Budget.VolumeFreeBytes, margin: input.Budget.ReserveBytes,
	}
	lease, err := preloadSystemRootLease(p.root)
	if err != nil {
		return event, err
	}
	defer lease.Close()
	_, current, local, err := b.preloadBase(ctx, p.root)
	if err != nil {
		return event, err
	}
	if current.Version != base.Version || current.ListHash != base.ListHash || current.ManifestDigest != base.ManifestDigest {
		return event, gameinstall.ErrStaleState
	}
	scanExistingTagTargets(ctx, p.root, p.syncedTags, local)
	p.workRoot = preloadSystemWork(p.root, draft.Record)
	if err = preloadSystemMakeWork(p.root, draft.Record); err != nil {
		return event, err
	}
	engine, err := b.newDownloadEngine(ctx, p, nil)
	if err != nil {
		return event, err
	}
	defer engine.Close()
	var cacheGraph *gameres.PatchGraph
	if patchApplyAdmitted && len(local.installed) > 0 {
		cacheGraph = delivery.Graph
	}
	input.Availability.PartialBytes = engine.PartialBytes(ctx, downloadCacheCandidates(delivery.Manifest, cacheGraph))
	candidates := preloadMatchingBlobs(delivery.Manifest, cacheGraph, local, filepath.Join(p.workRoot, "cache", "blobs"))
	if len(candidates) > 0 {
		verified, err := engine.VerifyBlobsFast(ctx, candidates)
		if err != nil {
			return event, err
		}
		for obj := range verified {
			local.cached[obj] = true
		}
	}
	free, err := b.space(p.root)
	if err != nil {
		return event, err
	}
	p.free = free
	input.Budget.VolumeFreeBytes = free
	input.Budget.CacheFreeBytes = free
	input.Local = local
	planned, err := gameinstall.StartPreload(ctx, input)
	if err == nil && b.preloadPatchWithdrawn(ctx, planned.Record, &input.Availability) {
		input.Now = time.Now().UTC()
		planned, err = gameinstall.StartPreload(ctx, input)
	}
	if err != nil {
		if planned.Verdict.State != gameinstall.PreloadAvailable && planned.Verdict.Reason != "" {
			return event, errors.New(planned.Verdict.Reason)
		}
		return event, err
	}
	store, err := b.preloadStore(p.root)
	if err != nil {
		return event, err
	}
	planned.Record.TaskID = p.id
	if err = store.Save(ctx, planned.Record); err != nil {
		return event, err
	}
	p.preload = &planned.Record
	p.plan = planned.Plan
	p.need = p.plan.PeakAllocBytes + p.margin
	return b.presentDownloadPlan(p, event, report)
}

func (b *GameDownloadBackend) preloadCommand(ctx context.Context, req launcher.DownloadRequest, event state.Event, report func(state.Event)) (state.Event, error) {
	if req.Effect.Kind == state.EffectPreloadDiscard {
		return b.preloadDiscard(ctx, req, event)
	}
	event.Kind = state.PreloadChecked
	if req.Effect.Enabled {
		return b.preloadReconcile(ctx, req, event, report)
	}
	input, _, _, err := b.preloadDiscovery(ctx, req.Root)
	if err != nil {
		return event, err
	}
	verdict := gameinstall.EvaluatePreload(input)
	event.Enabled = verdict.State == gameinstall.PreloadAvailable
	event.Message, event.Body = verdict.Version, verdict.Reason
	if input.Advertisement.PreReleaseStatus == "start" && b.preloadQuery == nil {
		event.Body = "unverified"
	}
	return event, nil
}

// The engine has already validated every transfer. Reopen each retained blob to
// bind the persisted staged state to the dedicated cache, without copying it.
func (b *GameDownloadBackend) preloadStaged(ctx context.Context, p *downloadPlan, engine *gamedl.Engine) error {
	if p.preload == nil {
		return gameinstall.ErrPreloadRecord
	}
	r := *p.preload
	r.TaskID = p.id
	original := r.Files
	r.Files = append([]gameinstall.PreloadFile(nil), r.Files...)
	objects := make([]gameres.Object, 0, len(r.Files))
	for _, file := range r.Files {
		objects = append(objects, file.Object)
	}
	for _, target := range r.Targets {
		if target.Action == gameres.ActionPatch {
			objects = append(objects, target.Object)
		}
	}
	verified, err := engine.VerifyBlobsFast(ctx, objects)
	if err != nil {
		return err
	}
	prepared := r.PromotePrepared(func(id gameres.Object) bool { _, ok := verified[id]; return ok })
	for i, file := range r.Files {
		if _, ok := verified[file.Object]; !ok {
			if _, _, err = engine.VerifyBlobFast(ctx, file.Object, nil); err != nil {
				return err
			}
		}
		r.Files[i].State = gameinstall.PreloadFileStaged
	}
	store, err := b.preloadStore(p.root)
	if err != nil {
		return err
	}
	// Planning/download state is independent of the engine's resumable task state.
	r.State = gameinstall.PreloadVerifying
	r.UpdatedAt = time.Now().UTC()
	if err = store.Save(ctx, r); err != nil {
		return err
	}
	r, err = store.Transition(ctx, r, gameinstall.PreloadStaged, time.Now().UTC())
	if err != nil {
		return err
	}
	r, err = store.Transition(ctx, r, gameinstall.PreloadWaitingRelease, time.Now().UTC())
	if err != nil {
		return err
	}
	p.preload = &r
	// The preload record now owns these verified blobs; a resumable transfer task
	// must not survive as a second independent reference after staging.
	if err = engine.Retire(ctx, p.id); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if prepared {
		b.retirePreparedInputs(ctx, p, engine, original)
	}
	return nil
}

// 回收失败时保留占用，后续核对或提交清理。只有已持久化的新记录才能走到这里。
type inputRetirer interface {
	RetireInputs(context.Context, []gameres.Object, []gameres.Object, map[gameres.Object]bool) error
}

func (b *GameDownloadBackend) retirePreparedInputs(ctx context.Context, p *downloadPlan, e inputRetirer, original []gameinstall.PreloadFile) {
	refs, err := b.preloadReferenceScan(ctx, p.root, *p.preload)
	if err != nil {
		return
	}
	var outputs, inputs []gameres.Object
	for _, f := range p.preload.Files {
		refs[f.Object] = true
		if f.Kind == gameinstall.PreloadBlobFull && f.State == gameinstall.PreloadFileStaged {
			outputs = append(outputs, f.Object)
		}
	}
	for _, f := range original {
		if !refs[f.Object] {
			inputs = append(inputs, f.Object)
		}
	}
	if len(inputs) > 0 {
		_ = e.RetireInputs(ctx, inputs, outputs, refs)
	}
}

func (b *GameDownloadBackend) preloadCommitted(ctx context.Context, p *downloadPlan) error {
	if p.preload == nil {
		return nil
	}
	store, err := b.preloadStore(p.root)
	if err != nil {
		return err
	}
	r, err := store.Load(ctx, p.preload.Branch, p.preload.Version)
	if err != nil {
		return err
	}
	if r.State == gameinstall.PreloadCompleted {
		return nil
	}
	r, err = store.Transition(ctx, r, gameinstall.PreloadCompleted, time.Now().UTC())
	if err == nil {
		p.preload = &r
	}
	return err
}
func (b *GameDownloadBackend) preloadRestore(ctx context.Context, root string) (string, string, error) {
	r, err := b.preloadLatest(ctx, root)
	if errors.Is(err, os.ErrNotExist) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	lease, err := preloadSystemRootLease(root)
	if err != nil {
		return "", "", err
	}
	defer lease.Close()
	store, err := b.preloadStore(root)
	if err != nil {
		return "", "", err
	}
	if r.State == gameinstall.PreloadApplying || r.State == gameinstall.PreloadRecoveryRequired {
		return r.Version, "recovery-required", gameinstall.ErrRecoveryRequired
	}
	if preloadRecordExpired(r, time.Now().UTC()) {
		return r.Version, "stale", nil
	}
	if _, err = downloadDirectory(preloadSystemWork(root, r), false); err != nil {
		// A record can outlive its staging directory (the user or a cleaner
		// removed it). Reporting an error here would demand recovery on every
		// startup and block an ordinary hotfix resume, so the preload is simply
		// stale: it owns no bytes and the next reconcile re-plans from scratch.
		if errors.Is(err, os.ErrNotExist) {
			return r.Version, "stale", nil
		}
		return r.Version, "stale", err
	}
	workDir := preloadSystemWork(root, r)
	stage, err := gamedl.Acquire(workDir)
	if err != nil {
		return "", "", err
	}
	defer stage.Close()
	key, err := gameinstall.InstallKey(root)
	if err != nil {
		return "", "", err
	}
	r, err = store.RecoverWith(ctx, r, time.Now().UTC(), func(vctx context.Context, objects []gameres.Object) (map[gameres.Object]bool, error) {
		if err := b.ensureDownloadTaskRoot(key); err != nil {
			return nil, err
		}
		engine, err := gamedl.New(gamedl.Options{
			DB:        b.DB,
			WorkRoot:  workDir,
			StateRoot: b.taskRoot(key),
			Client:    http.DefaultClient,
			Resolve: func(context.Context, gameres.Source) ([]string, error) {
				return nil, errors.New("network disabled during restore")
			},
			Lease:     stage,
			UserAgent: "Oddward/" + b.Version,
		})
		if err != nil {
			return nil, err
		}
		defer engine.Close()
		stamps, err := engine.VerifyBlobsFast(vctx, objects)
		if err != nil {
			return nil, err
		}
		out := make(map[gameres.Object]bool, len(stamps))
		for obj := range stamps {
			out[obj] = true
		}
		return out, nil
	})
	if err != nil {
		return "", "", err
	}
	switch r.State {
	case gameinstall.PreloadStaged, gameinstall.PreloadWaitingRelease, gameinstall.PreloadReconcile, gameinstall.PreloadApplicable:
		return r.Version, "waiting-release", nil
	case gameinstall.PreloadPaused, gameinstall.PreloadDownloading, gameinstall.PreloadPlanning, gameinstall.PreloadVerifying:
		return r.Version, "paused", nil
	default:
		return r.Version, "stale", nil
	}
}

func preloadSystemOwnTask(task gamedl.Task, r gameinstall.PreloadRecord, key string) bool {
	return task.Kind == gamedl.TaskPreloadFiles && task.InstallKey == key && task.ListHash == r.ListHash && (task.ID == r.TaskID || task.Branch == r.Branch && task.TargetVersion == r.Version)
}

func (b *GameDownloadBackend) preloadReferenceScan(ctx context.Context, root string, discard gameinstall.PreloadRecord) (map[gameres.Object]bool, error) {
	refs := map[gameres.Object]bool{}
	key, err := gameinstall.InstallKey(root)
	if err != nil {
		return nil, err
	}
	tasks, err := gamedl.NewStore(b.DB, b.taskRoot(key))
	if err != nil {
		return nil, err
	}
	defer tasks.Close()
	list, err := tasks.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, task := range list {
		if preloadSystemOwnTask(task, discard, key) {
			continue
		}
		for _, transfer := range task.Transfers {
			refs[transfer.Object] = true
		}
		for _, target := range task.Targets {
			refs[target.Object] = true
		}
		for _, rebuild := range task.Rebuilds {
			refs[rebuild.Target] = true
			for _, step := range rebuild.Steps {
				refs[step.Old] = true
				refs[step.New] = true
				refs[step.Blob] = true
			}
		}
	}
	records, err := b.preloadRecords(ctx, root)
	if err != nil {
		return nil, err
	}
	for _, other := range records {
		if other.Branch == discard.Branch && other.Version == discard.Version {
			continue
		}
		for _, file := range other.Files {
			refs[file.Object] = true
		}
	}
	// Retained transaction journals are separately owned and cannot be inferred
	// from file names. Refuse GC while the transaction layer reports pending work.
	install, err := b.installStore()
	if err != nil {
		return nil, err
	}
	status, err := install.TransactionStatus(ctx, root, downloadWork(root))
	if err != nil {
		return nil, err
	}
	if status.LaunchBlocked || status.Resume {
		return nil, gameinstall.ErrRecoveryRequired
	}
	return refs, nil
}
func (b *GameDownloadBackend) preloadDiscard(ctx context.Context, req launcher.DownloadRequest, event state.Event) (state.Event, error) {
	event.Kind = state.PreloadFailed
	if err := b.guard(ctx, false); err != nil {
		return event, err
	}
	r, err := b.preloadLatest(ctx, req.Root)
	if errors.Is(err, os.ErrNotExist) {
		if p := b.getPlan(req.Root); p != nil && p.kind == state.DownloadPreload {
			b.forgetPlan(req.Root, p)
		}
		event.Kind = state.PreloadDiscarded
		return event, nil
	}
	if err != nil {
		return event, err
	}
	lease, err := preloadSystemRootLease(req.Root)
	if err != nil {
		return event, err
	}
	defer lease.Close()
	store, err := b.preloadStore(req.Root)
	if err != nil {
		return event, err
	}
	if r.State == gameinstall.PreloadRecoveryRequired || r.State == gameinstall.PreloadApplying {
		return event, gameinstall.ErrRecoveryRequired
	}
	if _, err = downloadDirectory(preloadSystemWork(req.Root, r), false); err == nil {
		stage, e := gamedl.Acquire(preloadSystemWork(req.Root, r))
		if e != nil {
			return event, e
		}
		defer func() {
			if stage != nil {
				_ = stage.Close()
			}
		}()
		var hadRefs bool
		if err = gameinstall.DiscardPreload(ctx, store, r, func(ctx context.Context) (map[gameres.Object]bool, error) {
			refs, e := b.preloadReferenceScan(ctx, req.Root, r)
			hadRefs = len(refs) > 0
			return refs, e
		}); err != nil {
			return event, err
		}
		_ = stage.Close()
		stage = nil
		if !hadRefs {
			b.cleanupPreloadWork(req.Root, r)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return event, err
	} else if err = gameinstall.DiscardPreload(ctx, store, r, func(ctx context.Context) (map[gameres.Object]bool, error) {
		return b.preloadReferenceScan(ctx, req.Root, r)
	}); err != nil {
		return event, err
	}
	r, err = store.Load(ctx, r.Branch, r.Version)
	if err != nil {
		return event, err
	}
	if _, err = store.Transition(ctx, r, gameinstall.PreloadUnavailable, time.Now().UTC()); err != nil {
		return event, err
	}
	if p := b.getPlan(req.Root); p != nil && p.preload != nil && strings.EqualFold(p.preload.Branch, r.Branch) && p.preload.Version == r.Version {
		b.forgetPlan(req.Root, p)
	}
	event.Kind = state.PreloadDiscarded
	return event, nil
}

// cleanupPreloadWork removes one completed or discarded preload's dedicated
// subtree after its engine and stage lease have closed. The caller holds the
// root installation lease. Failures are non-fatal maintenance.
func (b *GameDownloadBackend) cleanupPreloadWork(root string, r gameinstall.PreloadRecord) {
	if r.Branch == "" || r.Version == "" {
		return
	}
	for _, part := range []string{r.Branch, r.Version} {
		if strings.ContainsAny(part, `/\`) || part == "." || part == ".." {
			return
		}
		if _, err := gameres.NormalizePath("X/" + part); err != nil {
			return
		}
	}
	work := preloadSystemWork(root, r)
	if _, err := downloadDirectory(work, false); err != nil {
		return
	}
	safe := true
	_ = filepath.WalkDir(work, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			safe = false
			return err
		}
		info, lerr := d.Info()
		if lerr != nil || downloadReparse(info) {
			safe = false
			return gameres.ErrPathUnsafe
		}
		return nil
	})
	if !safe {
		return
	}
	anchor, err := os.OpenRoot(downloadWork(root))
	if err != nil {
		return
	}
	defer anchor.Close()
	_ = anchor.RemoveAll(filepath.Join("preload", r.Branch, r.Version))
	_ = anchor.Remove(filepath.Join("preload", r.Branch))
	_ = anchor.Remove("preload")
}

// 每次完成一条独立链后，先将完整文件引用写入预下载记录，再定向回收补丁。
func (b *GameDownloadBackend) checkpointPrepared(ctx context.Context, p *downloadPlan, cache *gamedl.RunCache, id gameres.Object) error {
	r := *p.preload
	if !r.PromotePrepared(func(o gameres.Object) bool { return o == id }) {
		return nil
	}
	store, err := b.preloadStore(p.root)
	if err != nil {
		return err
	}
	r.UpdatedAt = time.Now().UTC()
	if err = store.Save(ctx, r); err != nil {
		return err
	}
	original := p.preload.Files
	p.preload = &r
	b.retirePreparedInputs(ctx, p, cache, original)
	return nil
}

// 暂停时旧任务仍描述补丁依赖。持久化的完整引用替代这些依赖，
// 其余断点按对象保留，完整对象在 Run 中照常复核。
func resumePrepared(ctx context.Context, p *downloadPlan, e *gamedl.Engine) error {
	prepared := make(map[string]gameres.Object)
	for _, t := range p.preload.Targets {
		if t.Action == gameres.ActionInstallCached {
			prepared[t.Path] = t.Object
		}
	}
	retired := false
	for i, t := range p.plan.Targets {
		if t.Action != gameres.ActionPatch || prepared[t.Path] != (gameres.Object{MD5: t.MD5, Size: t.Size}) {
			continue
		}
		if !retired {
			if err := e.Retire(ctx, p.id); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			retired = true
		}
		t.Action, t.Route, t.CacheSource = gameres.ActionInstallCached, nil, false
		p.plan.Targets[i] = t
	}
	return nil
}
