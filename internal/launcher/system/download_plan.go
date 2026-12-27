// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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
	"github.com/nerv-base/Oddward/internal/launchsettings"
)

const (
	patchApplyAdmitted        = true // SPEC Phase 5B D1–D6 verified with official samples and same-update Full fallback.
	defaultFilesInFlight      = 4
	defaultConnectionsPerFile = 4
)

func downloadWork(root string) string { return filepath.Join(root, ".oddward") }
func (b *GameDownloadBackend) installStore() (*gameinstall.Store, error) {
	return gameinstall.NewStore(b.DB, filepath.Join(b.StateRoot, "installs"))
}
func (b *GameDownloadBackend) taskRoot(key string) string {
	return filepath.Join(b.StateRoot, "installs", key)
}
func (b *GameDownloadBackend) ensureDownloadTaskRoot(key string) error {
	if _, err := b.installStore(); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Join(b.StateRoot, "installs"))
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Mkdir(key, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	_, err = downloadDirectory(b.taskRoot(key), false)
	return err
}

func (b *GameDownloadBackend) preferences(ctx context.Context) (launchsettings.Downloads, error) {
	defaults := launchsettings.DefaultDownloads()
	if b.Settings == nil {
		return defaults, nil
	}
	stored, err := b.Settings.Load(ctx)
	if err != nil {
		return defaults, err
	}
	if stored.Downloads != (launchsettings.Downloads{}) {
		return stored.Downloads, nil
	}
	return defaults, nil
}
func (b *GameDownloadBackend) newDownloadEngine(ctx context.Context, p *downloadPlan, lease *gamedl.Lease) (*gamedl.Engine, error) {
	prefs, err := b.preferences(ctx)
	if err != nil {
		return nil, err
	}
	if err := b.ensureDownloadTaskRoot(p.key); err != nil {
		return nil, err
	}
	metadata := b.metadata()
	if p.alternateFirst && len(b.roots) == 0 {
		metadata.roots = []string{officialDownloadRoots[1], officialDownloadRoots[0]}
	}
	params := gamedl.Parameters{FilesInFlight: defaultFilesInFlight, ConnectionsPerFile: defaultConnectionsPerFile, RateLimitKiB: int64(prefs.RateLimitKiB)}
	return gamedl.New(gamedl.Options{
		DB: b.DB, WorkRoot: p.engineRoot(), StateRoot: b.taskRoot(p.key), Client: metadata.client, Resolve: metadata.resolve(p.delivery.Branch), Lease: lease,
		Parameters: params, UserAgent: "Oddward/" + b.Version,
		PrioritizeLargePatch: p.kind == state.DownloadUpdate,
	})
}

type downloadLocal struct {
	installed map[string]gameres.Object
	cached    map[gameres.Object]bool
}

func (l downloadLocal) Identity(path string) (gameres.Object, bool) {
	v, ok := l.installed[strings.ToUpper(path)]
	return v, ok
}
func (l downloadLocal) Trusted(path string, want gameres.Object) bool {
	got, ok := l.Identity(path)
	return ok && got == want
}
func (l downloadLocal) Cached(o gameres.Object) bool { return l.cached[o] }

func canonicalDownloadManifest(manifest gameres.ResList) (gameres.ResList, error) {
	files := append([]gameres.File(nil), manifest.Files...)
	packages := append([]gameres.Package(nil), manifest.Packages...)
	var err error
	for i := range files {
		files[i].Path, err = downloadTargetPath(files[i].Path)
		if err != nil {
			return gameres.ResList{}, err
		}
	}
	for i := range packages {
		packages[i].Entries = append([]gameres.Entry(nil), packages[i].Entries...)
		for j := range packages[i].Entries {
			packages[i].Entries[j].Path, err = downloadTargetPath(packages[i].Entries[j].Path)
			if err != nil {
				return gameres.ResList{}, err
			}
		}
	}
	tags := append([]gameres.TagGroup(nil), manifest.Tags...)
	for i := range tags {
		tags[i].Files = append([]gameres.File(nil), tags[i].Files...)
		for j := range tags[i].Files {
			tags[i].Files[j].Path, err = downloadTargetPath(tags[i].Files[j].Path)
			if err != nil {
				return gameres.ResList{}, err
			}
		}
		tags[i].Packages = append([]gameres.Package(nil), tags[i].Packages...)
		for j := range tags[i].Packages {
			tags[i].Packages[j].Entries = append([]gameres.Entry(nil), tags[i].Packages[j].Entries...)
			for k := range tags[i].Packages[j].Entries {
				tags[i].Packages[j].Entries[k].Path, err = downloadTargetPath(tags[i].Packages[j].Entries[k].Path)
				if err != nil {
					return gameres.ResList{}, err
				}
			}
		}
	}
	manifest.Files, manifest.Packages, manifest.Tags = files, packages, tags
	return manifest, nil
}

func (b *GameDownloadBackend) planDownload(ctx context.Context, req launcher.DownloadRequest, event state.Event, report func(state.Event)) (state.Event, error) {
	if req.Kind == state.DownloadPreload {
		return b.planPreload(ctx, req, event, report)
	}
	event.Kind = state.DownloadPlanFailed
	if err := b.guard(ctx, false); err != nil {
		return event, err
	}
	store, err := b.installStore()
	if err != nil {
		return event, err
	}
	var base gameinstall.InstallRecord
	root, branch := req.Root, state.GameEditionFHD
	if req.Branch != "" && state.GameEditionLabel(req.Branch) == "" {
		return event, errDownloadMetadata
	}
	if req.Kind == state.DownloadInstall {
		if req.Branch != "" {
			branch = req.Branch
		}
		root, err = downloadDirectory(root, true)
		if err != nil {
			return event, err
		}
		base, err = store.ReadInstall(root)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return event, err
		}
		if base.Root != "" {
			return event, gameinstall.ErrRecoveryRequired
		}
		if err = checkFreshDownloadTree(root); err != nil {
			return event, err
		}
	} else {
		root, err = downloadDirectory(root, false)
		if err != nil {
			return event, err
		}
		base, err = store.ReadInstall(root)
		if errors.Is(err, os.ErrNotExist) {
			return event, errors.New("请先接管并校验现有游戏安装")
		}
		if err != nil {
			return event, err
		}
		if base.BaselineMismatch || len(base.Targets) == 0 {
			return event, errors.New("现有安装缺少可验证的资源清单，请重新接管")
		}
		branch = base.Branch
		if req.Branch != "" && req.Branch != base.Branch {
			branch = req.Branch
		}
	}
	delivery, err := b.metadata().formalDelivery(ctx, branch)
	if err != nil {
		return event, err
	}
	if base.Root != "" && (base.Version != delivery.Config.ResVersion || base.ListHash != delivery.Config.ListHash) && base.VerifyCoverage != "full" && base.VerifyCoverage != "metadata" {
		return event, errors.New("更新前请完成现有安装的全量校验")
	}
	cache := ""
	if req.Kind == state.DownloadInstall {
		cache = req.CacheRoot
	}
	p, err := b.buildDownloadPlan(ctx, root, req.Kind, delivery, base, cache)
	if err != nil {
		return event, err
	}
	return b.presentDownloadPlan(p, event, report)
}

func downloadCacheCandidates(manifest gameres.ResList, graph *gameres.PatchGraph) map[gameres.Object]bool {
	candidates := map[gameres.Object]bool{}
	for _, f := range manifest.Files {
		candidates[gameres.Object{MD5: f.MD5, Size: f.Size}] = true
	}
	for _, pak := range manifest.Packages {
		for _, e := range pak.Entries {
			candidates[gameres.Object{MD5: e.MD5, Size: e.Size}] = true
		}
	}
	sections := map[string]bool{"": true}
	for _, tg := range manifest.Tags {
		if tg.Version != "" {
			sections[tg.Version] = true
		}
		for _, f := range tg.Files {
			candidates[gameres.Object{MD5: f.MD5, Size: f.Size}] = true
		}
		for _, pak := range tg.Packages {
			for _, e := range pak.Entries {
				candidates[gameres.Object{MD5: e.MD5, Size: e.Size}] = true
			}
		}
	}
	if graph != nil {
		for _, edge := range graph.Edges {
			if sections[edge.Section] {
				candidates[edge.Blob] = true
			}
		}
	}
	return candidates
}

func (b *GameDownloadBackend) buildDownloadPlan(ctx context.Context, root string, kind state.DownloadKind, delivery gameDelivery, base gameinstall.InstallRecord, cache string) (*downloadPlan, error) {
	manifest, err := canonicalDownloadManifest(delivery.Manifest)
	if err != nil {
		return nil, err
	}
	policy := gameinstall.ResourcePolicy(root)
	selectedTags := policy.FilterTags(manifest.Tags)
	manifest.Tags = selectedTags
	key, err := gameinstall.InstallKey(root)
	if err != nil {
		return nil, err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	p := &downloadPlan{root: root, key: key, id: hex.EncodeToString(nonce[:]), kind: kind, delivery: delivery, syncedTags: selectedTags, base: base}
	if cache != "" {
		if kind != state.DownloadInstall || base.Root != "" {
			return nil, gameres.ErrPathUnsafe
		}
		p.externalCache, p.workRoot, err = b.externalDownloadCache(root, cache, key)
		if err != nil {
			return nil, err
		}
	}
	local := downloadLocal{installed: map[string]gameres.Object{}, cached: map[gameres.Object]bool{}}
	if base.Root != "" {
		store, err := b.installStore()
		if err != nil {
			return nil, err
		}
		trusted, err := store.PlanTargets(ctx, root)
		if err != nil {
			return nil, err
		}
		for _, target := range trusted {
			local.installed[strings.ToUpper(target.Path)] = gameres.Object{MD5: target.MD5, Size: target.Size}
		}
		if len(selectedTags) > 0 {
			scanExistingTagTargets(ctx, root, selectedTags, local)
		}
	}
	caps := b.patchCapabilities(ctx, base, delivery)
	var cacheGraph *gameres.PatchGraph
	if caps.PatchApply && len(local.installed) > 0 {
		cacheGraph = delivery.Graph
	}
	var partial map[gameres.Object]int64
	if _, err = os.Lstat(p.engineRoot()); err == nil {
		engine, err := b.newDownloadEngine(ctx, p, nil)
		if err != nil {
			return nil, err
		}
		defer engine.Close()
		candidates := downloadCacheCandidates(manifest, cacheGraph)
		partial = engine.PartialBytes(ctx, candidates)
		var present []gameres.Object
		for object := range candidates {
			if err = ctx.Err(); err != nil {
				return nil, err
			}
			if _, err := engine.BlobPath(object); err == nil {
				present = append(present, object)
			}
		}
		if len(present) > 0 {
			verified, err := engine.VerifyBlobsFast(ctx, present)
			if err != nil {
				return nil, err
			}
			for object := range verified {
				local.cached[object] = true
			}
		}
		if kind == state.DownloadUpdate && p.externalCache == "" {
			b.adoptStalePreloadBlobs(ctx, p, engine, manifest, cacheGraph, local)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	space, err := b.space(root)
	if err != nil {
		return nil, err
	}
	margin := max(2<<30, (delivery.Config.ResSize+tagGroupBytes(selectedTags))/50)
	rates, _ := b.downloadPerfRates(ctx, root)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	budget := gameres.BudgetInput{
		VolumeFreeBytes: space, CacheFreeBytes: space, ReserveBytes: margin, BackupRetention: 0,
		NetBytesPerSecond: rates.NetBytesPerSecond, VerifyBytesPerSecond: rates.HashBytesPerSecond, IOBytesPerSecond: rates.IOBytesPerSecond,
	}
	if delivery.Graph != nil && kind == state.DownloadUpdate {
		budget.RebuildRates = b.rebuildRates(root, false)
	}
	objects := downloadProbeCandidates(manifest, delivery.Graph, local, caps.PatchApply)
	availability := b.downloadAvailability(ctx, delivery.Branch, objects, time.Now())
	availability.PartialBytes = partial
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.plan, err = gameres.BuildPlanWithPolicy(&manifest, delivery.Graph, local, caps, availability, budget, policy)
	if errors.Is(err, gameres.ErrInsufficientSpace) {
		budget.VolumeFreeBytes, budget.CacheFreeBytes = math.MaxInt64, math.MaxInt64
		p.plan, err = gameres.BuildPlanWithPolicy(&manifest, delivery.Graph, local, caps, availability, budget, policy)
	}
	if err != nil {
		return nil, err
	}
	p.need, p.free, p.margin = p.plan.PeakAllocBytes+margin, space, margin
	if p.externalCache != "" {
		if err := b.budgetExternalDownload(p); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (b *GameDownloadBackend) presentDownloadPlan(p *downloadPlan, event state.Event, report func(state.Event)) (state.Event, error) {
	b.putPlan(p.root, p)
	var patch, full bool
	for _, target := range p.plan.Targets {
		patch = patch || target.Action == gameres.ActionPatch
		full = full || target.Action == gameres.ActionFull
	}
	route := state.RouteAllReuse
	switch {
	case patch && full:
		route = state.RouteMixed
	case patch:
		route = state.RoutePatch
	case full:
		route = state.RouteFull
	}
	reused := p.plan.ReusedBytes + p.plan.CachedBytes
	report(state.Event{Kind: state.DownloadRoutePlanned, Index: uint8(route), Total: p.plan.DownloadBytes, PatchBytes: p.plan.PatchBytes, Reused: reused})
	event.Kind = state.DownloadPlanned
	event.Message = p.delivery.Config.ResVersion
	event.Total, event.Reused, event.FilesTotal = p.plan.DownloadBytes, reused, uint16(len(p.plan.Targets))
	event.Needed, event.Free, event.Enabled = p.need, p.free, p.need > p.free
	if p.externalCache != "" {
		event.Body, event.Focused = "cross-volume", p.cacheBudget
	}
	return event, nil
}

func checkFreshDownloadTree(root string) error {
	dir, err := os.Open(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(2)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if len(names) == 0 {
		return nil
	}
	if len(names) == 1 && names[0] == ".oddward" {
		_, err := downloadDirectory(downloadWork(root), false)
		return err
	}
	return errors.New("首次安装要求空目录")
}

// preloadMatchingBlobs returns the uncached manifest/patch objects that already
// exist as regular non-reparse files of exact expected size inside blobsDir.
func preloadMatchingBlobs(manifest gameres.ResList, graph *gameres.PatchGraph, local downloadLocal, blobsDir string) []gameres.Object {
	needed := map[gameres.Object]bool{}
	needTarget := func(path string, obj gameres.Object) bool {
		return !local.Trusted(path, obj) && !local.Cached(obj)
	}
	for _, f := range manifest.Files {
		obj := gameres.Object{MD5: f.MD5, Size: f.Size}
		if needTarget(f.Path, obj) {
			needed[obj] = true
		}
	}
	for _, pak := range manifest.Packages {
		for _, e := range pak.Entries {
			obj := gameres.Object{MD5: e.MD5, Size: e.Size}
			if needTarget(e.Path, obj) {
				needed[obj] = true
			}
		}
	}
	for _, tg := range manifest.Tags {
		for _, f := range tg.Files {
			obj := gameres.Object{MD5: f.MD5, Size: f.Size}
			if needTarget(f.Path, obj) {
				needed[obj] = true
			}
		}
		for _, pak := range tg.Packages {
			for _, e := range pak.Entries {
				obj := gameres.Object{MD5: e.MD5, Size: e.Size}
				if needTarget(e.Path, obj) {
					needed[obj] = true
				}
			}
		}
	}
	if graph != nil {
		for _, edge := range relevantPatchEdges(manifest, graph, local, needTarget) {
			if !local.Cached(edge.Blob) {
				needed[edge.Blob] = true
			}
		}
	}
	if len(needed) == 0 {
		return nil
	}
	var matching []gameres.Object
	for obj := range needed {
		if fi, err := os.Lstat(filepath.Join(blobsDir, obj.String())); err == nil && fi.Mode().IsRegular() && !downloadReparse(fi) && fi.Size() == obj.Size {
			matching = append(matching, obj)
		}
	}
	return matching
}

// adoptStalePreloadBlobs salvages matching verified blobs from stale, expired,
// unowned, or overtaken (version <= formal update version) preload subtrees
// into the installation's main cache via same-volume atomic rename, preserving
// stamps while leaving active future preloads and transaction-protected records
// untouched.
func (b *GameDownloadBackend) adoptStalePreloadBlobs(ctx context.Context, p *downloadPlan, engine *gamedl.Engine, manifest gameres.ResList, graph *gameres.PatchGraph, local downloadLocal) {
	preloadRoot := filepath.Join(downloadWork(p.root), "preload")
	info, err := os.Lstat(preloadRoot)
	if err != nil || !info.IsDir() || downloadReparse(info) {
		return
	}
	now := time.Now().UTC()
	protected := map[string]bool{}
	recordsByKey := map[string]gameinstall.PreloadRecord{}
	if records, err := b.preloadRecords(ctx, p.root); err == nil {
		for _, r := range records {
			dirKey := strings.ToUpper(r.Branch + "/" + r.Version)
			recordsByKey[dirKey] = r
			if preloadProtectedFromAdoption(r, p.delivery.Config.ResVersion, now) {
				protected[dirKey] = true
			}
		}
	} else {
		// If we cannot verify which preload directories are protected, fail closed.
		return
	}
	branches, err := os.ReadDir(preloadRoot)
	if err != nil {
		return
	}
	for _, br := range branches {
		if ctx.Err() != nil || !br.IsDir() {
			continue
		}
		brInfo, err := br.Info()
		if err != nil || downloadReparse(brInfo) {
			continue
		}
		brDir := filepath.Join(preloadRoot, br.Name())
		versions, err := os.ReadDir(brDir)
		if err != nil {
			continue
		}
		for _, ver := range versions {
			if ctx.Err() != nil || !ver.IsDir() {
				continue
			}
			verInfo, err := ver.Info()
			if err != nil || downloadReparse(verInfo) {
				continue
			}
			dirKey := strings.ToUpper(br.Name() + "/" + ver.Name())
			if protected[dirKey] {
				continue
			}
			workDir := filepath.Join(brDir, ver.Name())
			blobsDir := filepath.Join(workDir, "cache", "blobs")
			if fi, err := os.Lstat(blobsDir); err != nil || !fi.IsDir() || downloadReparse(fi) {
				continue
			}
			matching := preloadMatchingBlobs(manifest, graph, local, blobsDir)
			if len(matching) == 0 {
				continue
			}
			subPlan := &downloadPlan{root: p.root, key: p.key, delivery: p.delivery, workRoot: workDir}
			preEngine, err := b.newDownloadEngine(ctx, subPlan, nil)
			if err != nil {
				continue
			}
			adopted := 0
			verified, verr := preEngine.VerifyBlobsFast(ctx, matching)
			if verr == nil {
				for _, obj := range matching {
					if ctx.Err() != nil {
						break
					}
					if _, ok := verified[obj]; !ok {
						continue
					}
					if err := engine.AdoptBlob(ctx, preEngine, obj, true); err == nil {
						local.cached[obj] = true
						adopted++
					}
				}
			}
			_ = preEngine.Close()
			if adopted > 0 {
				if rec, ok := recordsByKey[dirKey]; ok && rec.State != gameinstall.PreloadStale {
					if store, serr := b.preloadStore(p.root); serr == nil {
						rec.State = gameinstall.PreloadStale
						rec.UpdatedAt = time.Now().UTC()
						_ = store.Save(ctx, rec)
					}
				}
			}
		}
	}
}

// 历史边需要两端的官方清单和明确的分支迁移。没有旧清单时仍可用当前版本补丁。
func (b *GameDownloadBackend) patchCapabilities(ctx context.Context, base gameinstall.InstallRecord, next gameDelivery) gameres.Capabilities {
	caps := gameres.Capabilities{PatchApply: patchApplyAdmitted}
	if !caps.PatchApply || next.Graph == nil || base.Branch == "" || base.Branch == next.Branch ||
		next.MigratedFrom != base.Branch || !downloadVersionNewer(next.Config.ResVersion, base.Version) {
		return caps
	}
	historical := false
	for _, edge := range next.Graph.Edges {
		if edge.Section == "" && edge.Version != next.Config.CheckHash {
			historical = true
			break
		}
	}
	if !historical {
		return caps
	}
	probe, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	old, err := b.metadata().delivery(probe, base.Branch, base.Version)
	if err != nil || old.Config.ListHash != base.ListHash {
		return caps
	}
	m, err := canonicalDownloadManifest(old.Manifest)
	if err != nil {
		return caps
	}
	caps.MigrationBase = make(map[string]gameres.Object, len(m.Files))
	for _, f := range m.Files {
		caps.MigrationBase[f.Path] = gameres.Object{MD5: f.MD5, Size: f.Size}
	}
	return caps
}
