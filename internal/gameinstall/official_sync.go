// SPDX-License-Identifier: GPL-3.0-or-later
package gameinstall

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/nerv-base/Oddward/internal/gameres"
)

const (
	officialPatcherConfigDir  = "NTELauncher/ResFilesM/1289/PatcherConfig/"
	officialPatcherConfigFile = "PatcherConfig.json"
)

type officialRawElement struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Inner   []byte     `xml:",innerxml"`
}

func (e officialRawElement) writeTo(w *bytes.Buffer, indent string) error {
	w.WriteString(indent)
	w.WriteByte('<')
	w.WriteString(e.XMLName.Local)
	for _, a := range e.Attrs {
		w.WriteByte(' ')
		w.WriteString(a.Name.Local)
		w.WriteString(`="`)
		if err := xml.EscapeText(w, []byte(a.Value)); err != nil {
			return err
		}
		w.WriteByte('"')
	}
	if len(bytes.TrimSpace(e.Inner)) == 0 {
		w.WriteString(" />\n")
		return nil
	}
	w.WriteByte('>')
	w.Write(e.Inner)
	w.WriteString("</")
	w.WriteString(e.XMLName.Local)
	w.WriteString(">\n")
	return nil
}

type officialConfigPreserved struct {
	localBranch      string
	appVersion       string
	updateResVersion string
	speed            string
	baseVerson       *officialRawElement
}

func parseOfficialConfigPreserved(data []byte) (officialConfigPreserved, error) {
	out := officialConfigPreserved{
		appVersion:       "0.0",
		updateResVersion: "0.0",
		speed:            "50",
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var rootFound bool
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return out, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !rootFound {
			if se.Name.Local != "config" {
				return out, gameres.ErrMalformedManifest
			}
			rootFound = true
			continue
		}
		switch se.Name.Local {
		case "LocalBranch":
			var s string
			if err := dec.DecodeElement(&s, &se); err != nil {
				return out, err
			}
			out.localBranch = strings.TrimSpace(s)
		case "AppVersion":
			var s string
			if err := dec.DecodeElement(&s, &se); err != nil {
				return out, err
			}
			if v := strings.TrimSpace(s); v != "" {
				out.appVersion = v
			}
		case "UpdateResVersion":
			var s string
			if err := dec.DecodeElement(&s, &se); err != nil {
				return out, err
			}
			if v := strings.TrimSpace(s); v != "" {
				out.updateResVersion = v
			}
		case "BaseVerson":
			var elem officialRawElement
			if err := dec.DecodeElement(&elem, &se); err != nil {
				return out, err
			}
			out.baseVerson = &elem
		case "Extra":
			var extra struct {
				Speed string `xml:"speed"`
			}
			if err := dec.DecodeElement(&extra, &se); err != nil {
				return out, err
			}
			if v := strings.TrimSpace(extra.Speed); v != "" {
				out.speed = v
			}
		default:
			if err := dec.Skip(); err != nil {
				return out, err
			}
		}
	}
	if !rootFound {
		return out, gameres.ErrMalformedManifest
	}
	return out, nil
}

type officialResListPreserved struct {
	baseVersions []officialRawElement
	removed      *officialRawElement
}

func parseOfficialResListPreserved(data []byte) (officialResListPreserved, error) {
	plain := data
	if bytes.HasPrefix(data, []byte("PatcherXML0")) {
		var err error
		plain, err = gameres.OpenContainer(data)
		if err != nil {
			return officialResListPreserved{}, err
		}
	}
	var out officialResListPreserved
	dec := xml.NewDecoder(bytes.NewReader(plain))
	var rootFound bool
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return out, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !rootFound {
			if se.Name.Local != "ResList" {
				return out, gameres.ErrMalformedManifest
			}
			rootFound = true
			continue
		}
		switch se.Name.Local {
		case "BaseVersion":
			var elem officialRawElement
			if err := dec.DecodeElement(&elem, &se); err != nil {
				return out, err
			}
			out.baseVersions = append(out.baseVersions, elem)
		case "Removed":
			var elem officialRawElement
			if err := dec.DecodeElement(&elem, &se); err != nil {
				return out, err
			}
			out.removed = &elem
		default:
			if err := dec.Skip(); err != nil {
				return out, err
			}
		}
	}
	if !rootFound {
		return out, gameres.ErrMalformedManifest
	}
	return out, nil
}

type officialSyncEntry struct {
	path      string
	md5       string
	size      int64
	timestamp int64
	blocks    []gameres.Block
}

type officialSyncedTag struct {
	tag     string
	version string
	section string
	entries []officialSyncEntry
	resSize int64
}

// SyncOfficialMetadata updates coexisting official PatcherSDK metadata files
// (NTELauncher/UserData/Patcher/PatcherSDK/ResList.xml, config.xml, optional
// tmp/ResList.xml and tmp/lastdiff.xml, plus coexisting
// NTELauncher/ResFilesM/1289/PatcherConfig/PatcherConfig.json and matching
// edition templates on branch changes) after a published Oddward install or
// update so launching the game or the official NTELauncher later sees
// consistent version, branch, encryption flags, optional tag versions, and
// manifest cache state.
//
// If official config.xml is absent (for example, a fresh Oddward-only install),
// SyncOfficialMetadata never creates NTELauncher directories, and still updates
// any already-present PatcherConfig.json files. Same-branch tag metadata
// (<BaseVerson>, <BaseVersion>, <Removed>) is kept when compatible with the
// target config's tag schema, while cross-branch updates drop stale old-branch
// tag metadata before writing any newly synced optional tags. Every target file
// (baseTag and syncedTags) and supplied rawXML digest is verified before any
// official file is replaced atomically.
func SyncOfficialMetadata(ctx context.Context, root string, cfg gameres.Config, manifest gameres.ResList, branch string, rawXML gameres.ManifestXML, syncedTags []gameres.TagGroup) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if cfg.ResVersion == "" || cfg.ListHash == "" || manifest.Version == "" {
		return ErrInvalidState
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()

	cfgRel := adoptOfficialDir + "config.xml"
	if err := txnSafe(r, cfgRel, false); errors.Is(err, os.ErrNotExist) {
		return syncOfficialPatcherConfig(r, branch, cfg.UpdateBranch)
	} else if err != nil {
		return err
	}
	existingCfgBytes, err := stateReadBounded(r, cfgRel)
	if err != nil {
		return err
	}
	preservedCfg, err := parseOfficialConfigPreserved(existingCfgBytes)
	if err != nil {
		return err
	}

	var preservedRes officialResListPreserved
	resRel := adoptOfficialDir + "ResList.xml"
	if err := txnSafe(r, resRel, false); err == nil {
		existingResBytes, err := stateReadBounded(r, resRel)
		if err != nil {
			return err
		}
		preservedRes, err = parseOfficialResListPreserved(existingResBytes)
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	// Verify and seal optional remote manifest cache files before any mutation so
	// a digest mismatch leaves all coexisting official metadata untouched.
	var tmpResSealed, tmpDiffSealed []byte
	if len(rawXML.ResList) > 0 {
		if err := gameres.VerifyManifestHash(rawXML.ResList, strings.ToLower(cfg.ListHash)); err != nil {
			return fmt.Errorf("verify official tmp ResList.xml: %w", err)
		}
		tmpResSealed, err = gameres.SealContainer(rawXML.ResList)
		if err != nil {
			return err
		}
		if check, err := gameres.OpenContainer(tmpResSealed); err != nil || !bytes.Equal(check, rawXML.ResList) {
			return fmt.Errorf("verify sealed tmp ResList.xml: %w", err)
		}
	}
	if len(rawXML.LastDiff) > 0 {
		if cfg.DiffHash == "" {
			return fmt.Errorf("verify official tmp lastdiff.xml: %w", gameres.ErrManifestHash)
		}
		if err := gameres.VerifyManifestHash(rawXML.LastDiff, strings.ToLower(cfg.DiffHash)); err != nil {
			return fmt.Errorf("verify official tmp lastdiff.xml: %w", err)
		}
		tmpDiffSealed, err = gameres.SealContainer(rawXML.LastDiff)
		if err != nil {
			return err
		}
		if check, err := gameres.OpenContainer(tmpDiffSealed); err != nil || !bytes.Equal(check, rawXML.LastDiff) {
			return fmt.Errorf("verify sealed tmp lastdiff.xml: %w", err)
		}
	}

	// Build normalized flat baseTag entries and confirm every file exists on disk
	// with its exact published size before mutating official metadata.
	buildEntries := func(files []gameres.File, packages []gameres.Package) ([]officialSyncEntry, int64, error) {
		seen := map[string]bool{}
		var list []officialSyncEntry
		var totalSize int64
		addTarget := func(rawPath, hash string, size int64, blocks []gameres.Block) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			normalized, err := gameres.NormalizePath(rawPath)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(strings.ToLower(normalized), "client/") {
				normalized = "Client/WindowsNoEditor/" + normalized
			}
			if !strings.HasPrefix(strings.ToLower(normalized), "client/windowsnoeditor/") {
				return gameres.ErrPathUnsafe
			}
			key := strings.ToUpper(normalized)
			if seen[key] {
				return nil
			}
			seen[key] = true
			list = append(list, officialSyncEntry{
				path:   normalized,
				md5:    strings.ToLower(hash),
				size:   size,
				blocks: blocks,
			})
			totalSize += size
			return nil
		}
		for _, f := range files {
			if err := addTarget(f.Path, f.MD5, f.Size, f.Blocks); err != nil {
				return nil, 0, err
			}
		}
		for _, p := range packages {
			for _, e := range p.Entries {
				if err := addTarget(e.Path, e.MD5, e.Size, nil); err != nil {
					return nil, 0, err
				}
			}
		}
		// 先按清单顺序去重，再并发核对磁盘文件。所有检查完成前不发布元数据。
		err := txnRunParallel(ctx, len(list), func(_ context.Context, i int) error {
			entry := &list[i]
			if err := txnSafe(r, entry.path, false); err != nil {
				return err
			}
			st, err := r.Stat(entry.path)
			if err != nil {
				return err
			}
			if !st.Mode().IsRegular() || st.Size() != entry.size {
				return fmt.Errorf("official sync target mismatch: %s", entry.path)
			}
			entry.timestamp = st.ModTime().Unix()
			return nil
		})
		if err != nil {
			return nil, 0, err
		}
		return list, totalSize, nil
	}
	entries, resSize, err := buildEntries(manifest.Files, manifest.Packages)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return ErrInvalidState
	}

	tagSectionByName := make(map[string]string, len(cfg.BaseVersionTags))
	for _, ref := range cfg.BaseVersionTags {
		if ref.Tag != "" && ref.Section != "" {
			tagSectionByName[ref.Tag] = ref.Section
		}
	}
	var synced []officialSyncedTag
	syncedSeen := map[string]bool{}
	for _, tg := range syncedTags {
		if tg.Tag == "" || tg.Tag == "baseTag" || tg.Version == "" || syncedSeen[tg.Tag] {
			continue
		}
		syncedSeen[tg.Tag] = true
		tagEntries, tagSize, err := buildEntries(tg.Files, tg.Packages)
		if err != nil {
			return err
		}
		section := tagSectionByName[tg.Tag]
		if section == "" {
			section = officialTagSection(tg.Version)
		}
		synced = append(synced, officialSyncedTag{
			tag:     tg.Tag,
			version: tg.Version,
			section: section,
			entries: tagEntries,
			resSize: tagSize,
		})
	}

	tag := manifest.Tag
	if tag == "" {
		tag = "baseTag"
	}
	baseTag := cfg.BaseTag
	if baseTag == "" {
		baseTag = tag
	}
	if branch == "" {
		branch = preservedCfg.localBranch
	}
	if err := pruneOfficialTagMetadata(cfg, branch, &preservedCfg, &preservedRes); err != nil {
		return err
	}
	if err := mergeOfficialSyncedTags(&preservedCfg, &preservedRes, synced); err != nil {
		return err
	}

	resListPlain, err := formatOfficialResListXML(manifest.Version, tag, preservedRes, synced, entries)
	if err != nil {
		return err
	}
	if _, err := gameres.ParseResList(resListPlain); err != nil {
		return fmt.Errorf("validate synced ResList.xml: %w", err)
	}
	resListSealed, err := gameres.SealContainer(resListPlain)
	if err != nil {
		return err
	}
	if check, err := gameres.OpenContainer(resListSealed); err != nil || !bytes.Equal(check, resListPlain) {
		return fmt.Errorf("verify sealed ResList.xml: %w", err)
	}

	configXML, err := formatOfficialConfigXML(branch, cfg, preservedCfg, tag, baseTag, resSize, len(entries))
	if err != nil {
		return err
	}
	if _, err := gameres.ParseConfig(configXML); err != nil {
		return fmt.Errorf("validate synced config.xml: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	dirRel := strings.TrimSuffix(adoptOfficialDir, "/")
	if err := txnSafe(r, dirRel, false); err != nil {
		return err
	}
	dirRoot, err := r.OpenRoot(dirRel)
	if err != nil {
		return err
	}
	defer dirRoot.Close()

	// Write tmp cache manifests and ResList.xml before config.xml so config.xml
	// only advertises the new version and digests once matching files are durable.
	if len(tmpResSealed) > 0 || len(tmpDiffSealed) > 0 {
		if err := writeOfficialTmpCache(dirRoot, tmpResSealed, tmpDiffSealed, cfg.DiffHash == ""); err != nil {
			return err
		}
	}
	if err := officialAtomicWrite(dirRoot, "ResList.xml", resListSealed); err != nil {
		return err
	}
	if err := officialAtomicWrite(dirRoot, "config.xml", configXML); err != nil {
		return err
	}
	return syncOfficialPatcherConfig(r, branch, cfg.UpdateBranch)
}

func writeXMLAttr(w *bytes.Buffer, name, value string) error {
	w.WriteByte(' ')
	w.WriteString(name)
	w.WriteString(`="`)
	if err := xml.EscapeText(w, []byte(value)); err != nil {
		return err
	}
	w.WriteByte('"')
	return nil
}

func writeXMLElem(w *bytes.Buffer, indent, name, value string) error {
	w.WriteString(indent)
	w.WriteByte('<')
	w.WriteString(name)
	w.WriteByte('>')
	if err := xml.EscapeText(w, []byte(value)); err != nil {
		return err
	}
	w.WriteString("</")
	w.WriteString(name)
	w.WriteString(">\n")
	return nil
}

func formatOfficialResListXML(version, tag string, preserved officialResListPreserved, synced []officialSyncedTag, entries []officialSyncEntry) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\" ?>\n<ResList")
	if err := writeXMLAttr(&b, "version", version); err != nil {
		return nil, err
	}
	if err := writeXMLAttr(&b, "tag", tag); err != nil {
		return nil, err
	}
	b.WriteString(">\n")
	for _, bv := range preserved.baseVersions {
		if err := bv.writeTo(&b, "    "); err != nil {
			return nil, err
		}
	}
	for _, st := range synced {
		b.WriteString("    <BaseVersion")
		if err := writeXMLAttr(&b, "version", st.version); err != nil {
			return nil, err
		}
		if err := writeXMLAttr(&b, "tag", st.tag); err != nil {
			return nil, err
		}
		b.WriteString(">\n        <ResList>\n")
		for _, e := range st.entries {
			if err := writeOfficialResEntry(&b, "            ", e); err != nil {
				return nil, err
			}
		}
		b.WriteString("        </ResList>\n    </BaseVersion>\n")
	}
	if preserved.removed != nil {
		if err := preserved.removed.writeTo(&b, "    "); err != nil {
			return nil, err
		}
	}
	for _, e := range entries {
		if err := writeOfficialResEntry(&b, "    ", e); err != nil {
			return nil, err
		}
	}
	b.WriteString("</ResList>\n")
	return b.Bytes(), nil
}

func writeOfficialResEntry(b *bytes.Buffer, indent string, e officialSyncEntry) error {
	b.WriteString(indent)
	b.WriteString("<Res")
	if err := writeXMLAttr(b, "filename", e.path); err != nil {
		return err
	}
	if err := writeXMLAttr(b, "md5", e.md5); err != nil {
		return err
	}
	if err := writeXMLAttr(b, "timestamp", strconv.FormatInt(e.timestamp, 10)); err != nil {
		return err
	}
	if err := writeXMLAttr(b, "filesize", strconv.FormatInt(e.size, 10)); err != nil {
		return err
	}
	if len(e.blocks) == 0 {
		b.WriteString(" />\n")
		return nil
	}
	if err := writeXMLAttr(b, "blockSize", strconv.Itoa(len(e.blocks))); err != nil {
		return err
	}
	b.WriteString(">\n")
	blockIndent := indent + "    "
	for _, blk := range e.blocks {
		b.WriteString(blockIndent)
		b.WriteString("<Block")
		if err := writeXMLAttr(b, "index", strconv.Itoa(blk.Index)); err != nil {
			return err
		}
		if err := writeXMLAttr(b, "start", strconv.FormatInt(blk.Start, 10)); err != nil {
			return err
		}
		if err := writeXMLAttr(b, "size", strconv.FormatInt(blk.Size, 10)); err != nil {
			return err
		}
		if err := writeXMLAttr(b, "md5", strings.ToLower(blk.MD5)); err != nil {
			return err
		}
		b.WriteString(" />\n")
	}
	b.WriteString(indent)
	b.WriteString("</Res>\n")
	return nil
}

func formatOfficialConfigXML(branch string, cfg gameres.Config, preserved officialConfigPreserved, tag, baseTag string, resSize int64, resCount int) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\" ?>\n<config>\n")
	if branch != "" {
		if err := writeXMLElem(&b, "    ", "LocalBranch", branch); err != nil {
			return nil, err
		}
	}
	if err := writeXMLElem(&b, "    ", "ResVersion", cfg.ResVersion); err != nil {
		return nil, err
	}
	if err := writeXMLElem(&b, "    ", "AppVersion", preserved.appVersion); err != nil {
		return nil, err
	}
	if err := writeXMLElem(&b, "    ", "UpdateResVersion", preserved.updateResVersion); err != nil {
		return nil, err
	}
	if err := writeXMLElem(&b, "    ", "Tag", tag); err != nil {
		return nil, err
	}
	if err := writeXMLElem(&b, "    ", "ResSize", strconv.FormatInt(resSize, 10)); err != nil {
		return nil, err
	}
	if err := writeXMLElem(&b, "    ", "ResCount", strconv.Itoa(resCount)); err != nil {
		return nil, err
	}
	if preserved.baseVerson != nil {
		if err := preserved.baseVerson.writeTo(&b, "    "); err != nil {
			return nil, err
		}
	}
	b.WriteString("    <Extra>\n")
	if cfg.DiffHash != "" {
		if err := writeXMLElem(&b, "        ", "diffHash", strings.ToLower(cfg.DiffHash)); err != nil {
			return nil, err
		}
	}
	if err := writeXMLElem(&b, "        ", "listHash", strings.ToLower(cfg.ListHash)); err != nil {
		return nil, err
	}
	b.WriteString("        <BaseTag>\n            <item")
	if err := writeXMLAttr(&b, "name", baseTag); err != nil {
		return nil, err
	}
	b.WriteString(" />\n        </BaseTag>\n")
	if err := writeXMLElem(&b, "        ", "speed", preserved.speed); err != nil {
		return nil, err
	}
	if cfg.Compressed {
		if err := writeXMLElem(&b, "        ", "Compressed", "1"); err != nil {
			return nil, err
		}
	}
	if cfg.Encrypt {
		if err := writeXMLElem(&b, "        ", "Encrypt", "1"); err != nil {
			return nil, err
		}
	}
	b.WriteString("    </Extra>\n")
	if cfg.CheckHash != "" {
		if err := writeXMLElem(&b, "    ", "Hash", cfg.CheckHash); err != nil {
			return nil, err
		}
	}
	b.WriteString("</config>\n")
	return b.Bytes(), nil
}

func officialAtomicWrite(dir *os.Root, name string, data []byte) (resultErr error) {
	if err := txnSafe(dir, name, true); err != nil {
		return err
	}
	tmp := ".oddward-sync-" + rand.Text() + ".tmp"
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if resultErr != nil {
			_ = dir.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return dir.Rename(tmp, name)
}

func writeOfficialTmpCache(dirRoot *os.Root, resSealed, diffSealed []byte, removeStaleDiff bool) error {
	if err := txnSafe(dirRoot, "tmp", true); err != nil {
		return err
	}
	if _, err := dirRoot.Stat("tmp"); errors.Is(err, os.ErrNotExist) {
		if err := dirRoot.Mkdir("tmp", 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	} else if err != nil {
		return err
	}
	tmpRoot, err := dirRoot.OpenRoot("tmp")
	if err != nil {
		return err
	}
	defer tmpRoot.Close()
	if len(resSealed) > 0 {
		if err := officialAtomicWrite(tmpRoot, "ResList.xml", resSealed); err != nil {
			return err
		}
	}
	if len(diffSealed) > 0 {
		if err := officialAtomicWrite(tmpRoot, "lastdiff.xml", diffSealed); err != nil {
			return err
		}
	} else if removeStaleDiff {
		if err := txnSafe(tmpRoot, "lastdiff.xml", false); err == nil {
			if err := tmpRoot.Remove("lastdiff.xml"); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func syncOfficialPatcherConfig(r *os.Root, branch, updateBranch string) error {
	if branch == "" && updateBranch == "" {
		return nil
	}
	dirs := []string{strings.TrimSuffix(officialPatcherConfigDir, "/")}
	if strings.HasSuffix(branch, "_FHD") {
		dirs = append(dirs, officialPatcherConfigDir+"fhd")
	} else if strings.HasSuffix(branch, "_HD") {
		dirs = append(dirs, officialPatcherConfigDir+"hd")
	}
	for _, dirRel := range dirs {
		if err := syncOneOfficialPatcherConfig(r, dirRel, branch, updateBranch); err != nil {
			return err
		}
	}
	return nil
}

func syncOneOfficialPatcherConfig(r *os.Root, dirRel, branch, updateBranch string) error {
	rel := dirRel + "/" + officialPatcherConfigFile
	if err := txnSafe(r, rel, false); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	raw, err := stateReadBounded(r, rel)
	if err != nil {
		return err
	}
	var merged map[string]any
	if err := json.Unmarshal(raw, &merged); err != nil || merged == nil {
		return fmt.Errorf("parse official %s: %w", officialPatcherConfigFile, err)
	}
	changed := false
	if branch != "" && merged["branchName"] != branch {
		merged["branchName"] = branch
		changed = true
	}
	if updateBranch != "" && merged["updateBranchName"] != updateBranch {
		merged["updateBranchName"] = updateBranch
		changed = true
	}
	if !changed {
		return nil
	}
	payload, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	if err := txnSafe(r, dirRel, false); err != nil {
		return err
	}
	cfgRoot, err := r.OpenRoot(dirRel)
	if err != nil {
		return err
	}
	defer cfgRoot.Close()
	return officialAtomicWrite(cfgRoot, officialPatcherConfigFile, payload)
}

func mergeOfficialSyncedTags(preservedCfg *officialConfigPreserved, preservedRes *officialResListPreserved, synced []officialSyncedTag) error {
	if len(synced) == 0 {
		return nil
	}
	replaced := make(map[string]bool, len(synced))
	for _, st := range synced {
		replaced[st.tag] = true
	}
	if len(preservedRes.baseVersions) > 0 {
		kept := preservedRes.baseVersions[:0]
		for _, bv := range preservedRes.baseVersions {
			if !replaced[xmlAttrValue(bv.Attrs, "tag")] {
				kept = append(kept, bv)
			}
		}
		preservedRes.baseVersions = kept
	}
	var existing []officialRawElement
	if preservedCfg.baseVerson != nil {
		var err error
		existing, err = decodeOfficialBaseVersonChildren(preservedCfg.baseVerson.Inner)
		if err != nil {
			return err
		}
		kept := existing[:0]
		for _, elem := range existing {
			if !replaced[xmlAttrValue(elem.Attrs, "Tag")] {
				kept = append(kept, elem)
			}
		}
		existing = kept
	}
	var inner bytes.Buffer
	inner.WriteByte('\n')
	for _, elem := range existing {
		if err := elem.writeTo(&inner, "        "); err != nil {
			return err
		}
	}
	for _, st := range synced {
		inner.WriteString("        <Res")
		if err := writeXMLAttr(&inner, "section", st.section); err != nil {
			return err
		}
		if err := writeXMLAttr(&inner, "version", st.version); err != nil {
			return err
		}
		if err := writeXMLAttr(&inner, "Tag", st.tag); err != nil {
			return err
		}
		if err := writeXMLAttr(&inner, "ResSize", strconv.FormatInt(st.resSize, 10)); err != nil {
			return err
		}
		if err := writeXMLAttr(&inner, "ResCount", strconv.Itoa(len(st.entries))); err != nil {
			return err
		}
		inner.WriteString(" />\n")
	}
	inner.WriteString("    ")
	if preservedCfg.baseVerson == nil {
		preservedCfg.baseVerson = &officialRawElement{
			XMLName: xml.Name{Local: "BaseVerson"},
			Attrs:   []xml.Attr{{Name: xml.Name{Local: "appVersion"}, Value: "0.0"}},
		}
	}
	preservedCfg.baseVerson.Inner = inner.Bytes()
	return nil
}

func decodeOfficialBaseVersonChildren(inner []byte) ([]officialRawElement, error) {
	dec := xml.NewDecoder(bytes.NewReader(inner))
	var children []officialRawElement
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var elem officialRawElement
		if err := dec.DecodeElement(&elem, &se); err != nil {
			return nil, err
		}
		if elem.XMLName.Local == "Res" {
			children = append(children, elem)
		}
	}
	return children, nil
}

func officialTagSection(version string) string {
	parts := strings.Split(version, ".")
	if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
		return parts[0] + "." + parts[1]
	}
	return version
}

func pruneOfficialTagMetadata(cfg gameres.Config, branch string, preservedCfg *officialConfigPreserved, preservedRes *officialResListPreserved) error {
	// Cross-branch updates switch optional tag schemas completely (for example
	// PC_150 pakchunk101/102 -> PC_160_FHD ManageResTag/MoviesTag). Carrying old
	// <BaseVerson> entries across branches makes PatcherSDK compare old higher
	// tag versions against the new branch's lower initial tag versions and abort.
	if branch != "" && preservedCfg.localBranch != "" && branch != preservedCfg.localBranch {
		preservedCfg.baseVerson = nil
		preservedRes.baseVersions = nil
		preservedRes.removed = nil
		return nil
	}
	if len(cfg.BaseVersionTags) == 0 {
		return nil
	}
	allowed := make(map[string]gameres.ConfigTagVersion, len(cfg.BaseVersionTags))
	for _, ref := range cfg.BaseVersionTags {
		allowed[ref.Tag] = ref
	}
	if preservedCfg.baseVerson != nil {
		kept, err := filterOfficialBaseVersonChildren(preservedCfg.baseVerson.Inner, allowed)
		if err != nil {
			return err
		}
		if len(kept) == 0 {
			preservedCfg.baseVerson = nil
		} else {
			var inner bytes.Buffer
			inner.WriteByte('\n')
			for _, elem := range kept {
				if err := elem.writeTo(&inner, "        "); err != nil {
					return err
				}
			}
			inner.WriteString("    ")
			preservedCfg.baseVerson.Inner = inner.Bytes()
		}
	}
	if len(preservedRes.baseVersions) > 0 {
		kept := preservedRes.baseVersions[:0]
		for _, bv := range preservedRes.baseVersions {
			tag := xmlAttrValue(bv.Attrs, "tag")
			ver := xmlAttrValue(bv.Attrs, "version")
			if officialTagCompatible(allowed, tag, "", ver) {
				kept = append(kept, bv)
			}
		}
		preservedRes.baseVersions = kept
	}
	return nil
}

func filterOfficialBaseVersonChildren(inner []byte, allowed map[string]gameres.ConfigTagVersion) ([]officialRawElement, error) {
	dec := xml.NewDecoder(bytes.NewReader(inner))
	var kept []officialRawElement
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var elem officialRawElement
		if err := dec.DecodeElement(&elem, &se); err != nil {
			return nil, err
		}
		if elem.XMLName.Local != "Res" {
			continue
		}
		tag := xmlAttrValue(elem.Attrs, "Tag")
		section := xmlAttrValue(elem.Attrs, "section")
		ver := xmlAttrValue(elem.Attrs, "version")
		if officialTagCompatible(allowed, tag, section, ver) {
			kept = append(kept, elem)
		}
	}
	return kept, nil
}

func officialTagCompatible(allowed map[string]gameres.ConfigTagVersion, tag, section, version string) bool {
	ref, ok := allowed[tag]
	if !ok {
		return false
	}
	if section != "" && ref.Section != "" && section != ref.Section {
		return false
	}
	if version != "" && ref.Version != "" {
		if cmp, ok := compareOfficialDottedVersion(version, ref.Version); ok && cmp > 0 {
			return false
		}
	}
	return true
}

func xmlAttrValue(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if a.Name.Local == name {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

func compareOfficialDottedVersion(a, b string) (int, bool) {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := max(len(pa), len(pb))
	for i := range n {
		var va, vb int64
		if i < len(pa) {
			v, err := strconv.ParseInt(pa[i], 10, 64)
			if err != nil || v < 0 {
				return 0, false
			}
			va = v
		}
		if i < len(pb) {
			v, err := strconv.ParseInt(pb[i], 10, 64)
			if err != nil || v < 0 {
				return 0, false
			}
			vb = v
		}
		if va < vb {
			return -1, true
		}
		if va > vb {
			return 1, true
		}
	}
	return 0, true
}
