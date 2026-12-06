// SPDX-License-Identifier: GPL-3.0-or-later

package gameres

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkParseResList_2000Files(b *testing.B) {
	var sb strings.Builder
	sb.Grow(2000 * 140)
	sb.WriteString(`<ResList version="1.2.3" tag="baseTag">`)
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&sb, `<Res filename="Client/WindowsNoEditor/Content/Paks/pak_%04d.pak" filesize="%d" md5="%032x"/>`, i, 1024*(i+1), i+1)
	}
	sb.WriteString(`</ResList>`)
	raw := []byte(sb.String())
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, err := ParseResList(raw)
		if err != nil || len(m.Files) != 2000 {
			b.Fatalf("ParseResList: len=%d err=%v", len(m.Files), err)
		}
	}
}

func BenchmarkBuildPlan_2000Files_TightSpace(b *testing.B) {
	const n = 2000
	files := make([]File, n)
	installed := make(map[string]Object, n)
	trusted := make(map[Object]bool, n)
	avail := make(map[Object]ObjectStatus, n*2)
	edges := make([]PatchEntry, 0, 200)
	for i := 0; i < n; i++ {
		p := fmt.Sprintf("Client/WindowsNoEditor/Content/File_%04d.pak", i)
		oldObj := Object{MD5: fmt.Sprintf("%032x", i+1), Size: int64(4096 + i*16)}
		newObj := oldObj
		if i < 200 {
			newObj = Object{MD5: fmt.Sprintf("%032x", 100000+i), Size: int64(8192 + i*32)}
			blob := Object{MD5: fmt.Sprintf("%032x", 200000+i), Size: 1024}
			edges = append(edges, PatchEntry{Old: oldObj, New: newObj, Blob: blob, Version: "current"})
			avail[blob] = StatusReachable
			avail[newObj] = StatusReachable
		}
		files[i] = File{Path: p, MD5: newObj.MD5, Size: newObj.Size}
		installed[p] = oldObj
		trusted[oldObj] = true
	}
	m := &ResList{Tag: "baseTag", CheckHash: "current", Files: files}
	g := &PatchGraph{Edges: edges}
	local := planLocal{installed: installed, trusted: trusted}
	caps := Capabilities{PatchApply: true}
	snap := AvailabilitySnapshot{Objects: avail}
	// Space tight enough to trigger mixed-action evaluation.
	budget := BudgetInput{VolumeFreeBytes: 3600000, CacheFreeBytes: 3600000, ReserveBytes: 1 << 20}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := BuildPlan(m, g, local, caps, snap, budget)
		if err != nil || len(p.Targets) != n {
			b.Fatalf("BuildPlan: len=%d err=%v", len(p.Targets), err)
		}
	}
}
