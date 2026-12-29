// SPDX-License-Identifier: GPL-3.0-or-later

package gallery

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func TestWatcherCloseRacingStart(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Selfie"), 0700); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(openTestDB(t), ServiceOptions{ContentRootOverride: dir, PicturesDirOverride: dir, ArchiveDirOverride: filepath.Join(dir, "Archive")})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	defer svc.StopWatching()
	if err := svc.StartWatching(ctx, "", nil); err != nil || svc.watcher == nil {
		t.Fatalf("未启动监听 %v", err)
	}
	first := svc.watcher
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _ = svc.StartWatching(ctx, "", nil) })
	}
	svc.Close()
	wg.Wait()
	if svc.watcher != nil {
		t.Error("关闭后并发启动遗留了监听器")
	}
	if err := svc.StartWatching(ctx, "", nil); err == nil || svc.watcher != nil {
		t.Error("已关闭的服务再次创建了监听器")
	}
	select {
	case _, ok := <-first.Events():
		if ok {
			t.Fatal("旧监听器仍有事件")
		}
	default:
		t.Fatal("旧监听器未退出")
	}
}

func TestWatchCancellationWithPendingIO(t *testing.T) {
	dir := t.TempDir()
	for range 12 {
		ctx, cancel := context.WithCancel(t.Context())
		w, err := StartWatcher(ctx, []WatchRoot{{Path: dir}}, WatcherOptions{})
		if err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		var wg sync.WaitGroup
		wg.Go(cancel)
		wg.Go(w.Close)
		w.Close()
		wg.Wait()
		if _, ok := <-w.Events(); ok {
			t.Fatal("取消后仍有事件")
		}
	}
}
