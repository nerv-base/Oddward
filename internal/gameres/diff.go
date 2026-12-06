// SPDX-License-Identifier: GPL-3.0-or-later

package gameres

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// PatchEntry maps an old file identity to a new identity using a patch blob.
type PatchEntry struct {
	Old, New Object
	Blob     Object
	Version  string  // Hash of the manifest that owns New.
	Section  string  // Section resversion, empty for a top-level baseTag patch.
	Blocks   []Block // Layout metadata only. Whole-blob verification is still required.
}

type xmlDiffPatch struct {
	Old     string     `xml:"oldfile,attr"`
	New     string     `xml:"newfile,attr"`
	Blob    string     `xml:"patch,attr"`
	Version string     `xml:"v,attr"`
	Blocks  []xmlBlock `xml:"Block"`
}

// ParseDiffList parses a decoded lastdiff manifest and keeps both baseTag and
// Section edges in document order.
func ParseDiffList(data []byte) (*PatchGraph, error) {
	const (
		nodeIgnore uint8 = iota
		nodePatchList
		nodeSection
		nodePatch
	)
	type rawPatchEntry struct {
		section string
		patch   xmlDiffPatch
	}
	var stack [maxXMLDepth + 1]uint8
	var entries []rawPatchEntry
	var curSection string
	var curPatch *xmlDiffPatch
	err := walkXML(data, "PatchList", func(depth int, tok xml.StartElement) error {
		parent := stack[depth-1]
		name := tok.Name.Local
		stack[depth] = nodeIgnore
		switch {
		case depth == 1:
			stack[depth] = nodePatchList
		case parent == nodePatchList && name == "Section":
			stack[depth] = nodeSection
			curSection = ""
			for _, a := range tok.Attr {
				if a.Name.Local == "resversion" {
					curSection = a.Value
				}
			}
			if strings.TrimSpace(curSection) == "" {
				return fmt.Errorf("%w: missing patch section version", ErrMalformedManifest)
			}
		case (parent == nodePatchList || parent == nodeSection) && name == "Patch":
			if len(entries) >= maxPatchEdges {
				return ErrTooLarge
			}
			stack[depth] = nodePatch
			var p xmlDiffPatch
			for _, a := range tok.Attr {
				switch a.Name.Local {
				case "oldfile":
					p.Old = a.Value
				case "newfile":
					p.New = a.Value
				case "patch":
					p.Blob = a.Value
				case "v":
					p.Version = a.Value
				}
			}
			section := ""
			if parent == nodeSection {
				section = curSection
			}
			entries = append(entries, rawPatchEntry{section: section, patch: p})
			curPatch = &entries[len(entries)-1].patch
		case parent == nodePatch && name == "Block":
			var b xmlBlock
			for _, a := range tok.Attr {
				switch a.Name.Local {
				case "index":
					b.Index = a.Value
				case "start":
					b.Start = a.Value
				case "size":
					b.Size = a.Value
				case "md5":
					b.MD5 = a.Value
				}
			}
			curPatch.Blocks = append(curPatch.Blocks, b)
		}
		return nil
	}, func(depth int, _ string) {
		switch stack[depth] {
		case nodePatch:
			curPatch = nil
		case nodeSection:
			curSection = ""
		}
	})
	if err != nil {
		return nil, err
	}
	graph := &PatchGraph{Edges: make([]PatchEntry, 0, len(entries))}
	for _, entry := range entries {
		edge, err := entry.patch.decode(entry.section)
		if err != nil {
			return nil, fmt.Errorf("patch %d: %w", len(graph.Edges), err)
		}
		graph.Edges = append(graph.Edges, edge)
	}
	graph.byOld = indexPatchEdges(graph.Edges)
	return graph, nil
}

func (p xmlDiffPatch) decode(section string) (PatchEntry, error) {
	edge := PatchEntry{
		Old: diffObject(p.Old), New: diffObject(p.New), Blob: diffObject(p.Blob),
		Version: p.Version, Section: section,
	}
	if !validObject(edge.Old, maxFileBytes) || !validObject(edge.New, maxFileBytes) ||
		!validObject(edge.Blob, maxFileBytes) || strings.TrimSpace(edge.Version) == "" {
		return PatchEntry{}, fmt.Errorf("%w: invalid patch identity or version", ErrMalformedManifest)
	}
	blocks, err := decodeBlocks(p.Blocks, edge.Blob.Size)
	if err != nil {
		return PatchEntry{}, err
	}
	edge.Blocks = blocks
	return edge, nil
}

func diffObject(s string) Object {
	md5, size, _ := strings.Cut(s, ".")
	return Object{MD5: md5, Size: decimal(size)}
}
