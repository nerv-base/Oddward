// SPDX-License-Identifier: GPL-3.0-or-later

package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProtonSessionOwnership(t *testing.T) {
	cfg, helper := testProton(t, "#!/bin/sh\nexec sleep 20\n")
	prefix := filepath.Join(cfg.CompatData, "pfx")
	if err := os.MkdirAll(filepath.Join(prefix, "drive_c"), 0700); err != nil {
		t.Fatal(err)
	}
	p, err := Start(t.Context(), cfg, helper, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Terminate(time.Second)
	owns := p.SessionGuard()
	if !owns() {
		t.Fatal("未绑定此次 Proton 启动的进程组和前缀")
	}
	p.started++
	if owns() {
		t.Fatal("接受了复用的组长 PID")
	}
	p.started--
	if err := os.Rename(prefix, prefix+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prefix, "drive_c"), 0700); err != nil {
		t.Fatal(err)
	}
	if owns() {
		t.Fatal("接受了被替换的前缀")
	}
	if err := os.Mkdir(filepath.Join(prefix, "dosdevices"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(prefix+"-old", "drive_c"), filepath.Join(prefix, "dosdevices", "c:")); err != nil {
		t.Fatal(err)
	}
	if owns() {
		t.Fatal("C 盘相同也应拒绝被替换的前缀")
	}
}
