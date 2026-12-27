// SPDX-License-Identifier: GPL-3.0-or-later

package gameres

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

var (
	ErrTargetUnavailable = errors.New("game resource unavailable")
	ErrNoViableAction    = errors.New("no viable game resource action")
	ErrInsufficientSpace = errors.New("insufficient space for game resources")
)

type ActionKind uint8

const (
	ActionReuseInstalled ActionKind = iota + 1
	ActionInstallCached
	ActionPatch
	ActionFull
)

type SourceKind uint8

const (
	SourceCAS SourceKind = iota + 1
	SourcePakRange
	SourcePatchBlob
)

type Source struct {
	Kind   SourceKind
	Object Object
	Offset int64
	Size   int64
}

type Fallback struct {
	Action    ActionKind
	Full      Source
	Alternate Source // Optional CAS source if the full Pak range fails.
	Reason    string
}

type Target struct {
	Path    string
	Tag     string
	MD5     string
	Size    int64
	Action  ActionKind
	Full    Source
	Route   *Route
	Current Object
	// CacheSource 只引用本次工作根中按内容寻址、已核验的差分输入。
	CacheSource bool
	Fallback    *Fallback
	Reason      string
}

type Capabilities struct {
	PatchApply    bool
	MaxChainSteps int
	MaxPatchBlob  int64
	MaxPatchChain int64
	// MigrationBase 仅由官方跨分支迁移提供，路径来自核验过的旧版 baseTag 清单。
	MigrationBase map[string]Object
	Background    bool
	Prebuild      bool
}

// Local reports an immutable snapshot. Trusted must bind verification to the
// exact file at path, including its file identity, rather than a claimed version.
type Local interface {
	Identity(path string) (Object, bool)
	Trusted(path string, object Object) bool
	Cached(Object) bool
}

// PatchSources 由预下载核对提供。安装身份与缓存来源各自独立。
type PatchSources interface {
	PreloadSource(path, tag string) (Object, bool)
}

type Plan struct {
	Targets        []Target
	DownloadBytes  int64
	FullBytes      int64
	PatchBytes     int64
	ReusedBytes    int64
	OldReadBytes   int64
	RebuildBytes   int64
	CachedBytes    int64
	PeakAllocBytes int64
	Fallbacks      int
	Notes          []string
}

type ObjectStatus uint8

const (
	StatusUnknown ObjectStatus = iota
	StatusReachable
	StatusGone
)

// AvailabilitySnapshot is refreshed by the caller before planning. A missing
// object is unknown. BuildPlan does not sample the clock or probe the CDN.
type AvailabilitySnapshot struct {
	At           time.Time
	TTL          time.Duration
	Objects      map[Object]ObjectStatus
	PartialBytes map[Object]int64
}

// BudgetInput describes available space and measured rates. Planning models
// the work root and installation on one volume. A zero rate uses the default.
type BudgetInput struct {
	VolumeFreeBytes      int64
	CacheFreeBytes       int64
	ReserveBytes         int64
	BackupRetention      time.Duration
	ReclaimableNowBytes  int64
	NetBytesPerSecond    int64
	IOBytesPerSecond     int64
	VerifyBytesPerSecond int64
	// 仅用于全局排程，分别为一至四个重建任务的实测聚合产出速率。
	RebuildRates [4]int64
}

const (
	defaultMaxPatchBlob = 16 << 30
	defaultNetRate      = 900_000
	defaultIORate       = 939 << 20
	defaultVerifyRate   = 367 << 20
)

type planResource struct {
	path      string
	tag       string
	section   string
	id        Object
	full      Source
	duplicate bool
}

type actionCost struct {
	network, reads, rebuild, peak int64
	seconds                       float64
}

type candidate struct {
	target       Target
	cost         actionCost
	patchWorking int64
	allBlobs     int64
	fullCurrent  Object
	fallbackFull Source
	fallbackWhy  string
}

type actionChoice struct {
	preferred, compact candidate
	alternatives       *schedulePair
	searchLimited      bool
}

// BuildPlan selects actions for baseTag resources using the supplied snapshots.
// A selected fallback must be rechecked at execution against free space and
// availability. No partial plan is returned on error.
func BuildPlan(m *ResList, g *PatchGraph, local Local, caps Capabilities, avail AvailabilitySnapshot, budget BudgetInput) (Plan, error) {
	return BuildPlanWithPolicy(m, g, local, caps, avail, budget, ResourcePolicy{})
}

// BuildPlanWithPolicy selects actions for baseTag resources plus any optional
// tag groups selected and filtered by policy (such as MoviesTag and
// ManageResTag). Tag targets may use patch routes scoped to their matching
// Section in lastdiff.
func BuildPlanWithPolicy(m *ResList, g *PatchGraph, local Local, caps Capabilities, avail AvailabilitySnapshot, budget BudgetInput, policy ResourcePolicy) (Plan, error) {
	resources, total, skippedTags, err := plannedResources(m, policy)
	if err != nil {
		return Plan{}, err
	}
	if budget.VolumeFreeBytes < 0 || budget.CacheFreeBytes < 0 || budget.ReserveBytes < 0 || budget.ReclaimableNowBytes < 0 ||
		budget.NetBytesPerSecond < 0 || budget.IOBytesPerSecond < 0 || budget.VerifyBytesPerSecond < 0 ||
		caps.MaxChainSteps < 0 || caps.MaxPatchBlob < 0 || caps.MaxPatchChain < 0 {
		return Plan{}, fmt.Errorf("%w: invalid planning inputs", ErrNoViableAction)
	}
	if budget.ReserveBytes == 0 {
		budget.ReserveBytes = max(2<<30, total/50)
	}
	free := min(budget.VolumeFreeBytes, budget.CacheFreeBytes)
	free += min(budget.ReclaimableNowBytes, math.MaxInt64-free)
	space := free - budget.ReserveBytes
	if space < 0 {
		return Plan{}, spaceError(uint64(budget.ReserveBytes), uint64(free))
	}
	notes := append([]string(nil), m.Warnings...)
	if skippedTags {
		notes = append(notes, "optional tags excluded from baseTag plan")
	}
	choices := make([]actionChoice, 0, len(resources))
	selected := make([]candidate, 0, len(resources))
	allocatedTargets := make(map[Object]bool)
	remainingVisits := 4 * maxEdgeVisits
	if caps.PatchApply && g != nil && g.byOld == nil && len(g.Edges) <= maxPatchEdges {
		// Index synthetic graphs once, without changing the caller's graph.
		g = &PatchGraph{Edges: g.Edges, byOld: indexPatchEdges(g.Edges)}
	}
	for _, r := range resources {
		// 同一断点文件只能抵扣一次。其余路径仍需完整的提交副本。
		r.duplicate = allocatedTargets[r.id]
		choice, err := chooseResource(r, m.CheckHash, g, local, caps, avail, budget, space, &remainingVisits)
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", r.path, err)
		}
		if choice.searchLimited {
			notes = append(notes, "patch search limit reached: "+r.path)
		}
		if choice.preferred.target.Action == ActionInstallCached {
			// Only the first target can take the cached allocation by rename.
			if r.duplicate {
				choice.preferred.cost.peak = r.id.Size
				choice.compact = choice.preferred
			}
		}
		if choice.preferred.target.Action != ActionReuseInstalled {
			allocatedTargets[r.id] = true
		}
		choices = append(choices, choice)
		selected = append(selected, choice.preferred)
	}
	blobs := make(map[Object]bool)
	peak := peakAllocation(selected, local, blobs, avail)
	if caps.Background && caps.Prebuild && peak > space {
		preferred := summarizePlan(selected, notes, local, avail, peak)
		if rolling := preferred.PrebuildPeak(local, avail); rolling <= space {
			preferred.PeakAllocBytes = rolling
			return preferred, nil
		}
	}
	if peak <= space {
		peak = improveSchedule(choices, selected, local, avail, budget, caps.Background, space, peak)
		return summarizePlan(selected, notes, local, avail, peak), nil
	}
	notes = append(notes, "space budget: reconsidered per-target actions")
	// Try the compact actions, then restore preferred actions in manifest
	// order wherever the exact whole-plan peak permits it. Shared blobs and
	// the single rebuild slot can make a larger individual action cheaper.
	//
	// Precompute suffix patch state for compact choices so each toggle evaluates
	// the exact whole-plan peak in O(1) amortized time instead of O(N).
	n := len(choices)
	for i, choice := range choices {
		selected[i] = choice.compact
	}
	suffixFinal := make([]int64, n)
	suffixPeak := make([]int64, n)
	suffixHasPatch := make([]bool, n)
	var sufFinal, sufPeak int64
	var hasSuf bool
	for i := n - 1; i >= 0; i-- {
		suffixFinal[i] = sufFinal
		suffixPeak[i] = sufPeak
		suffixHasPatch[i] = hasSuf
		c := choices[i].compact
		if c.target.Action == ActionPatch {
			w := c.patchWorking
			if hasSuf {
				sufPeak = max(w, c.target.Size+sufPeak)
			} else {
				sufPeak = w
				hasSuf = true
			}
			sufFinal += c.target.Size
		}
	}
	blobCounts := make(map[Object]int, len(blobs))
	var retained int64
	addCandidateRetained := func(c candidate) {
		if c.target.Action != ActionPatch {
			retained += c.cost.peak
			return
		}
		steps := c.target.Route.Steps
		for k, step := range steps {
			dup := false
			for j := 0; j < k; j++ {
				if steps[j].Blob == step.Blob {
					dup = true
					break
				}
			}
			if dup || isCached(local, step.Blob) {
				continue
			}
			if blobCounts[step.Blob] == 0 {
				retained += step.Blob.Size - avail.partial(step.Blob)
			}
			blobCounts[step.Blob]++
		}
	}
	removeCandidateRetained := func(c candidate) {
		if c.target.Action != ActionPatch {
			retained -= c.cost.peak
			return
		}
		steps := c.target.Route.Steps
		for k, step := range steps {
			dup := false
			for j := 0; j < k; j++ {
				if steps[j].Blob == step.Blob {
					dup = true
					break
				}
			}
			if dup || isCached(local, step.Blob) {
				continue
			}
			blobCounts[step.Blob]--
			if blobCounts[step.Blob] == 0 {
				retained -= step.Blob.Size - avail.partial(step.Blob)
			}
		}
	}
	for _, c := range selected {
		addCandidateRetained(c)
	}
	peak = retained + max(sufPeak, sufFinal)
	var preFinal, prePeak int64
	for i, choice := range choices {
		if choice.compact.target.Action != choice.preferred.target.Action || choice.compact.target.Route != choice.preferred.target.Route {
			removeCandidateRetained(choice.compact)
			addCandidateRetained(choice.preferred)
			cand := choice.preferred
			var candFinal, candPeak int64
			if cand.target.Action == ActionPatch {
				candFinal = preFinal + cand.target.Size + suffixFinal[i]
				candPeak = max(prePeak, preFinal+cand.patchWorking)
				if suffixHasPatch[i] {
					candPeak = max(candPeak, preFinal+cand.target.Size+suffixPeak[i])
				}
			} else {
				candFinal = preFinal + suffixFinal[i]
				candPeak = prePeak
				if suffixHasPatch[i] {
					candPeak = max(candPeak, preFinal+suffixPeak[i])
				}
			}
			updated := retained + max(candPeak, candFinal)
			if updated > space && updated >= peak {
				removeCandidateRetained(choice.preferred)
				addCandidateRetained(choice.compact)
			} else {
				selected[i] = choice.preferred
				peak = updated
			}
		}
		chosen := selected[i]
		if chosen.target.Action == ActionPatch {
			prePeak = max(prePeak, preFinal+chosen.patchWorking)
			preFinal += chosen.target.Size
		}
	}
	if peak > space {
		peak = tryMixedActions(choices, selected, local, blobs, avail, space, peak)
	}
	if peak > space {
		return Plan{}, spaceError(uint64(peak)+uint64(budget.ReserveBytes), uint64(free))
	}
	return summarizePlan(selected, notes, local, avail, peak), nil
}

// When neither an individual switch nor the compact plan fits, a group may
// still share a blob or rebuild slot. Try combinations for small groups only.
func tryMixedActions(choices []actionChoice, selected []candidate, local Local, blobs map[Object]bool, avail AvailabilitySnapshot, space, peak int64) int64 {
	const maxMixedChoices = 8
	var varying []int
	for i, choice := range choices {
		if choice.compact.target.Action != choice.preferred.target.Action || choice.compact.target.Route != choice.preferred.target.Route {
			varying = append(varying, i)
			if len(varying) > maxMixedChoices {
				return peak
			}
		}
	}
	for mask := 1<<len(varying) - 1; mask > 0; mask-- {
		for bit, i := range varying {
			selected[i] = choices[i].compact
			if mask&(1<<bit) != 0 {
				selected[i] = choices[i].preferred
			}
		}
		updated := peakAllocation(selected, local, blobs, avail)
		if updated <= space {
			return updated
		}
		peak = min(peak, updated)
	}
	return peak
}

// All downloaded blobs can coexist with staged files. Final outputs persist
// while the intermediates for one chain at a time share the rebuild slot.
func peakAllocation(selected []candidate, local Local, blobs map[Object]bool, avail AvailabilitySnapshot) int64 {
	clear(blobs)
	var retained, finalPatchBytes, peakPatchBytes int64
	for _, c := range selected {
		if c.target.Action != ActionPatch {
			retained += c.cost.peak
			continue
		}
		route := *c.target.Route
		peakPatchBytes = max(peakPatchBytes, finalPatchBytes+c.patchWorking)
		finalPatchBytes += c.target.Size
		for _, step := range route.Steps {
			if !blobs[step.Blob] && !isCached(local, step.Blob) {
				retained += step.Blob.Size - avail.partial(step.Blob)
				blobs[step.Blob] = true
			}
		}
	}
	return retained + max(peakPatchBytes, finalPatchBytes)
}

func summarizePlan(selected []candidate, notes []string, local Local, avail AvailabilitySnapshot, peak int64) Plan {
	p := Plan{
		Targets:        make([]Target, 0, len(selected)),
		PeakAllocBytes: peak,
		Notes:          append([]string(nil), notes...),
	}
	patchBlobs, downloadedFull, noted := map[Object]bool{}, map[Object]bool{}, map[Object]bool{}
	for _, chosen := range selected {
		t, cost := chosen.target, chosen.cost
		id := Object{MD5: t.MD5, Size: t.Size}
		switch t.Action {
		case ActionReuseInstalled:
			t.Reason = "ReuseInstalled " + id.String() + ": verified installed file equals target"
			p.ReusedBytes += t.Size
		case ActionInstallCached:
			t.Reason = "InstallCached " + id.String() + ": stage verified cached bytes"
			p.CachedBytes += t.Size
		case ActionFull:
			t.Reason = fmt.Sprintf("Full: current=%s target=%s source=%s download=%d peak=%d estimate=%.3fs",
				chosen.fullCurrent, id, t.Full, cost.network, cost.peak, cost.seconds)
			p.FullBytes += t.Size
			// 下载器按目标身份保存断点和发布对象，包内 Range 与 CAS 也可共享。
			if !downloadedFull[id] {
				downloadedFull[id] = true
				p.DownloadBytes += cost.network
			}
			p.noteUnknown(t.Full.Object, avail, noted)
		case ActionPatch:
			t.Route.cloneBlocks()
			var chain strings.Builder
			for idx, step := range t.Route.Steps {
				if idx > 0 {
					chain.WriteString(", ")
				}
				chain.WriteString(step.Old.String())
				chain.WriteString(" -> ")
				chain.WriteString(step.New.String())
				chain.WriteString(" via ")
				chain.WriteString(step.Blob.String())
			}
			t.Reason = fmt.Sprintf("Patch: current=%s target=%s steps=[%s] patch=%d full=%d cached=%d old-read=%d rebuild=%d peak=%d estimate=%.3fs fallback=Full %s (%s)",
				t.Route.Source, id, chain.String(), cost.network, t.Size, chosen.allBlobs-t.Route.PatchBytes, cost.reads, cost.rebuild, cost.peak, cost.seconds, chosen.fallbackFull, chosen.fallbackWhy)
			p.FullBytes += t.Size
			p.OldReadBytes += cost.reads
			p.RebuildBytes += cost.rebuild
			for _, step := range t.Route.Steps {
				if !isCached(local, step.Blob) && !patchBlobs[step.Blob] {
					patchBlobs[step.Blob] = true
					p.PatchBytes += step.Blob.Size - avail.partial(step.Blob)
					p.noteUnknown(step.Blob, avail, noted)
				}
			}
		}
		if t.Fallback != nil {
			p.Fallbacks++
			p.noteUnknown(t.Fallback.Full.Object, avail, noted)
		}
		p.Targets = append(p.Targets, t)
	}
	p.DownloadBytes += p.PatchBytes
	return p
}

func plannedResources(m *ResList, policy ResourcePolicy) ([]planResource, int64, bool, error) {
	if m == nil || m.Tag != "baseTag" {
		return nil, 0, false, fmt.Errorf("%w: baseTag resource list required", ErrNoViableAction)
	}
	selectedTags := policy.FilterTags(m.Tags)
	skippedTags := len(m.Tags) > len(selectedTags)
	capHint := len(m.Files)
	for _, p := range m.Packages {
		capHint += len(p.Entries)
	}
	for _, tg := range selectedTags {
		capHint += len(tg.Files)
		for _, p := range tg.Packages {
			capHint += len(p.Entries)
		}
	}
	resources := make([]planResource, 0, capHint)
	var total int64
	seen := make(targetSet, capHint)
	add := func(path, tag, section string, id Object, source Source) error {
		original := path
		path, err := NormalizePath(path)
		if err != nil {
			return err
		}
		if path != original || !validObject(id, maxFileBytes) {
			return fmt.Errorf("%w: invalid normalized target", ErrMalformedManifest)
		}
		dual, err := seen.add(path, id, source.Kind == SourcePakRange)
		if err != nil || dual {
			return err
		}
		resources = append(resources, planResource{path: path, tag: tag, section: section, id: id, full: source})
		total += id.Size
		if total > maxTargetBytes {
			return ErrTooLarge
		}
		return nil
	}
	addGroup := func(tag, section string, files []File, packages []Package) error {
		for _, f := range files {
			id := Object{f.MD5, f.Size}
			if err := add(f.Path, tag, section, id, Source{Kind: SourceCAS, Object: id, Size: id.Size}); err != nil {
				return err
			}
		}
		for _, p := range packages {
			for _, e := range p.Entries {
				if !validObject(p.Pak, maxPakBytes) || e.Pak != p.Pak || e.Size <= 0 || e.Offset < 0 || e.Offset > p.Pak.Size-e.Size {
					return fmt.Errorf("%w: invalid package range", ErrMalformedManifest)
				}
				if err := add(e.Path, tag, section, Object{e.MD5, e.Size}, Source{SourcePakRange, p.Pak, e.Offset, e.Size}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := addGroup("", "", m.Files, m.Packages); err != nil {
		return nil, 0, false, err
	}
	for _, tg := range selectedTags {
		if err := addGroup(tg.Tag, tg.Version, tg.Files, tg.Packages); err != nil {
			return nil, 0, false, err
		}
	}
	if len(resources) == 0 {
		return nil, 0, false, ErrNoViableAction
	}
	return resources, total, skippedTags, seen.validate()
}

func chooseResource(r planResource, checkHash string, g *PatchGraph, local Local, caps Capabilities, avail AvailabilitySnapshot, b BudgetInput, space int64, remainingVisits *int) (actionChoice, error) {
	t := Target{Path: r.path, Tag: r.tag, MD5: r.id.MD5, Size: r.id.Size}
	var current Object
	var trusted bool
	if local != nil {
		if found, ok := local.Identity(r.path); ok {
			current = found
			trusted = validObject(current, maxFileBytes) && local.Trusted(r.path, current)
		}
	}
	if trusted && current == r.id {
		t.Action = ActionReuseInstalled
		c := candidate{target: t}
		return actionChoice{preferred: c, compact: c}, nil
	}
	if isCached(local, r.id) {
		t.Action = ActionInstallCached
		c := candidate{target: t}
		return actionChoice{preferred: c, compact: c}, nil
	}
	full := fullCandidate(t, r, current, avail, b)
	fullGone := avail.Objects[full.target.Full.Object] == StatusGone
	var possible []candidate
	var limited bool
	if !fullGone {
		possible = append(possible, full)
	}
	if caps.PatchApply && g != nil && (r.section != "" || checkHash != "") {
		var sources []Object
		if trusted {
			sources = append(sources, current)
		}
		if snapshots, ok := local.(PatchSources); ok {
			if obj, ok := snapshots.PreloadSource(r.path, r.tag); ok && validObject(obj, maxFileBytes) && (!trusted || obj != current) {
				sources = append(sources, obj)
			}
		}
		limit := caps.MaxPatchBlob
		if limit == 0 || limit > defaultMaxPatchBlob {
			limit = defaultMaxPatchBlob
		}
		chainLimit := caps.MaxPatchChain
		if chainLimit == 0 {
			chainLimit = limit
		} else {
			chainLimit = min(chainLimit, defaultMaxPatchBlob)
		}
		for _, source := range sources {
			routes, exhausted := g.routes(source, r.id, func(o Object) bool { return isCached(local, o) }, caps.MaxChainSteps, func(e PatchEntry) bool {
				if e.Section != r.section {
					return false
				}
				if r.section == "" && e.New == r.id && e.Version != checkHash {
					// 旧 v 只接受已绑定到当前投递的直达边；未核验图、不同路径和中转均走严格规则。
					if g.verifiedCheckHash != checkHash || e.Version == "" || !trusted || source != current ||
						e.Old != current || caps.MigrationBase[r.path] != current {
						return false
					}
				}
				return e.Blob.Size <= limit && (isCached(local, e.Blob) || avail.Objects[e.Blob] != StatusGone)
			}, remainingVisits)
			limited = limited || exhausted
			for _, route := range routes {
				var total int64
				for _, step := range route.Steps {
					total += step.Blob.Size
				}
				if total <= chainLimit {
					option := patchCandidate(t, r, route, full.target, fullGone, b, local, avail)
					option.target.Current = current
					option.target.CacheSource = !trusted || source != current
					possible = append(possible, option)
				}
			}
		}
	}
	if len(possible) == 0 {
		if limited {
			return actionChoice{}, fmt.Errorf("%w: patch search limit reached", ErrTargetUnavailable)
		}
		return actionChoice{}, ErrTargetUnavailable
	}
	fastest, compact := math.Inf(1), possible[0]
	for _, option := range possible {
		if option.cost.peak < compact.cost.peak || option.cost.peak == compact.cost.peak && option.cost.seconds < compact.cost.seconds {
			compact = option
		}
		if option.cost.peak <= space {
			fastest = min(fastest, option.cost.seconds)
		}
	}
	if math.IsInf(fastest, 1) {
		return actionChoice{}, spaceError(uint64(compact.cost.peak), uint64(space))
	}
	var chosen, lean, quick candidate
	for _, option := range possible {
		if option.cost.peak <= space {
			if quick.target.Action == 0 || option.cost.seconds < quick.cost.seconds {
				quick = option
			}
			if lean.target.Action == 0 || option.cost.network < lean.cost.network || option.cost.network == lean.cost.network && option.cost.seconds < lean.cost.seconds {
				lean = option
			}
		}
		if option.cost.peak > space || option.cost.seconds > fastest*1.05 {
			continue
		}
		if chosen.target.Action == 0 || option.cost.network < chosen.cost.network ||
			(option.cost.network == chosen.cost.network && option.target.Action == ActionPatch && chosen.target.Action == ActionFull) {
			chosen = option
		}
	}
	if caps.Background {
		chosen = lean
	}
	choice := actionChoice{preferred: chosen, compact: compact, searchLimited: limited}
	if lean.target.Action != quick.target.Action || lean.target.Route != quick.target.Route {
		choice.alternatives = &schedulePair{lean: lean, fastest: quick}
	}
	return choice, nil
}

func fullCandidate(t Target, r planResource, current Object, avail AvailabilitySnapshot, b BudgetInput) candidate {
	t.Action, t.Full = ActionFull, r.full
	cas := Source{Kind: SourceCAS, Object: r.id, Size: r.id.Size}
	if t.Full.Kind == SourcePakRange {
		// 包已撤回时，独立对象沿用普通文件的规则，只有明确撤回才排除。
		if avail.Objects[t.Full.Object] == StatusGone && avail.Objects[r.id] != StatusGone {
			t.Full = cas
		} else if avail.Objects[r.id] == StatusReachable {
			t.Fallback = &Fallback{Action: ActionFull, Full: cas, Reason: "use target CAS if Pak range fails"}
		}
	}
	c := actionCost{network: r.id.Size - avail.partial(r.id), peak: r.id.Size}
	if !r.duplicate {
		c.peak = c.network
	}
	c.seconds = estimateSeconds(c.network, r.id.Size, r.id.Size, b)
	return candidate{target: t, cost: c, fullCurrent: current}
}

func patchCandidate(t Target, r planResource, route Route, full Target, fullGone bool, b BudgetInput, local Local, avail AvailabilitySnapshot) candidate {
	t.Action, t.Route, t.Current = ActionPatch, &route, route.Source
	reason := "download the full target if reconstruction fails"
	if fullGone {
		reason = "full source is currently gone; recheck availability before trying"
	}
	t.Fallback = &Fallback{Action: ActionFull, Full: full.Full, Reason: reason}
	if full.Fallback != nil {
		t.Fallback.Alternate = full.Fallback.Full
	}
	working := patchWorkingBytes(route)
	c := actionCost{network: route.PatchBytes, peak: route.PatchBytes + working}
	var allBlobs int64
	for i, step := range route.Steps {
		c.reads += step.Old.Size
		c.rebuild += step.New.Size
		dup := false
		for j := 0; j < i; j++ {
			if route.Steps[j].Blob == step.Blob {
				dup = true
				break
			}
		}
		if !dup {
			allBlobs += step.Blob.Size
			if !isCached(local, step.Blob) {
				c.network -= avail.partial(step.Blob)
				c.peak -= avail.partial(step.Blob)
			}
		}
	}
	c.seconds = estimateSeconds(c.network, c.reads+c.rebuild, r.id.Size, b)
	return candidate{target: t, cost: c, patchWorking: working, allBlobs: allBlobs, fallbackFull: full.Full, fallbackWhy: reason}
}

// The original installed file is already accounted for in free space. Later
// intermediate inputs coexist with their output until the step is verified.
func patchWorkingBytes(route Route) int64 {
	var peak int64
	for i, step := range route.Steps {
		working := step.New.Size
		if i > 0 {
			working += step.Old.Size
		}
		peak = max(peak, working)
	}
	return peak
}

func estimateSeconds(network, disk, verify int64, b BudgetInput) float64 {
	netRate, ioRate, verifyRate := b.NetBytesPerSecond, b.IOBytesPerSecond, b.VerifyBytesPerSecond
	if netRate == 0 {
		netRate = defaultNetRate
	}
	if ioRate == 0 {
		ioRate = defaultIORate
	}
	if verifyRate == 0 {
		verifyRate = defaultVerifyRate
	}
	return float64(network)/float64(netRate) + float64(disk)/float64(ioRate) + float64(verify)/float64(verifyRate)
}

func isCached(local Local, object Object) bool { return local != nil && local.Cached(object) }

func (p *Plan) noteUnknown(o Object, avail AvailabilitySnapshot, noted map[Object]bool) {
	if avail.Objects[o] == StatusUnknown && !noted[o] {
		p.Notes = append(p.Notes, "availability unknown: "+o.String())
		noted[o] = true
	}
}

func (s Source) String() string {
	if s.Kind == SourcePakRange {
		return fmt.Sprintf("PakRange %s at %d+%d", s.Object, s.Offset, s.Size)
	}
	return "CAS " + s.Object.String()
}

func spaceError(need, available uint64) error {
	return fmt.Errorf("%w: need %d bytes, have %d bytes", ErrInsufficientSpace, need, available)
}
