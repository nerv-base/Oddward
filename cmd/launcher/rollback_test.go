// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/buildinfo"
	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/launchsettings"
	"github.com/nerv-base/Oddward/internal/netcfg"
	"github.com/nerv-base/Oddward/internal/selfupdate"
)

// 用历史版本实际收录的迁移建库。回退时严格按旧版的版本上限和校验和打开，
// 避免用新版 Open 自动迁移，从而掩盖旧版启动失败。
func openPreviousDatabase(t *testing.T, path string, version int) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var current int
	if err := db.QueryRow("PRAGMA user_version").Scan(&current); err != nil {
		t.Fatal(err)
	}
	if current > version {
		t.Fatalf("旧版无法打开数据库：文件版本 %d，旧版最高支持 %d", current, version)
	}
	for n := 1; n <= version; n++ {
		files, err := filepath.Glob(fmt.Sprintf("../../internal/database/migrations/%04d_*.sql", n))
		if err != nil || len(files) != 1 {
			t.Fatalf("迁移 %d：%v，%v", n, files, err)
		}
		body, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		sum := fmt.Sprintf("%x", sha256.Sum256(body))
		if n <= current {
			var got string
			if err := db.QueryRow("SELECT checksum FROM schema_migrations WHERE version=?", n).Scan(&got); err != nil || got != sum {
				t.Fatalf("旧版迁移 %d 校验失败：%s，%v", n, got, err)
			}
			continue
		}
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO schema_migrations VALUES(?,?,?,1)", n, filepath.Base(files[0]), sum); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", n)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestRollbackAcrossSQLiteVersions(t *testing.T) {
	prior := buildinfo.Version
	t.Cleanup(func() { buildinfo.Version = prior })
	for _, tc := range []struct {
		version string
		schema  int
	}{{"0.4.2", 8}, {"0.5.0", 9}, {"0.5.1", 12}} {
		t.Run(tc.version, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, database.FileName)
			oldDir := installedApp(t, root, tc.version)
			if err := selfupdate.MarkHealthy(oldDir); err != nil {
				t.Fatal(err)
			}
			old := openPreviousDatabase(t, path, tc.schema)
			if _, err := old.Exec("INSERT INTO app_meta VALUES('example','before')"); err != nil {
				t.Fatal(err)
			}
			if err := old.Close(); err != nil {
				t.Fatal(err)
			}

			// 新版已经能使用新增的表和列，但在首帧之前异常退出。
			buildinfo.Version = "1.0.0"
			newDir := installedApp(t, root, buildinfo.Version)
			start := func(exe string, _ []string) (<-chan error, error) {
				exit := make(chan error, 1)
				if filepath.Dir(exe) == newDir {
					db, err := openLauncherDatabase(t.Context(), root, exe)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := db.Exec(t.Context(), "SELECT layout FROM voicepack_txns, playtime_session_deletions LIMIT 0"); err != nil {
						t.Fatal(err)
					}
					if err := db.Close(); err != nil {
						t.Fatal(err)
					}
					exit <- errors.New("首帧前退出")
					return exit, nil
				}
				fallback := openPreviousDatabase(t, path, tc.schema)
				if _, err := fallback.Exec("UPDATE app_meta SET value='fallback' WHERE key='example' AND value='before'"); err != nil {
					t.Fatal(err)
				}
				if err := fallback.Close(); err != nil {
					t.Fatal(err)
				}
				return exit, nil
			}
			app, err := selfupdate.Launch(root, nil, start, time.Second)
			if err != nil || app.Dir != oldDir {
				t.Fatalf("回退到 %q：%v", app.Dir, err)
			}

			// 修复版重新启动，复用已完成的迁移，并读到回退期间的写入。
			buildinfo.Version = "1.0.1"
			fixed := installedApp(t, root, buildinfo.Version)
			exe := filepath.Join(fixed, selfupdate.AppExe)
			db, err := openLauncherDatabase(t.Context(), root, exe)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var value string
			if err := db.QueryRow(t.Context(), "SELECT value FROM app_meta WHERE key='example'").Scan(&value); err != nil || value != "fallback" {
				t.Fatalf("回退期间的写入丢失：%q，%v", value, err)
			}
			s := launcher.NewShell(state.InitialNormal())
			defer s.Dispose()
			selfUpdate(s, exe, root, db, netcfg.New(netcfg.Default(), nil), nil, launchsettings.Settings{})
			if s.Shown == nil {
				t.Fatal("安装版没有注册首帧回执")
			}
			// 同名目录阻止写入健康标记，此时仍要能回退。
			marker := filepath.Join(fixed, ".healthy")
			if err := os.Mkdir(marker, 0700); err != nil {
				t.Fatal(err)
			}
			s.Shown()
			if db.Version() != tc.schema {
				t.Fatalf("健康标记写入失败时数据库版本变为 %d", db.Version())
			}
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			s.Shown()
			var version int
			if err := db.QueryRow(t.Context(), "PRAGMA user_version").Scan(&version); err != nil || version != database.SchemaVersion() || db.Version() != version {
				t.Fatalf("首帧后数据库版本 %d，%v", version, err)
			}
			backups, err := filepath.Glob(filepath.Join(root, "backups", "pre-migration-*.db"))
			if err != nil || len(backups) != 1 {
				t.Fatalf("重试升级应复用第一次的备份：%v，%v", backups, err)
			}
			if err := database.Verify(t.Context(), backups[0], tc.schema); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestRollbackKeepsBothBuildsData is the release-level contract of the SQLite
// move. A new build migrates the user's files, writes the same files back as
// mirrors, and then crashes before it becomes healthy. The stub falls back to
// the previous build, which keeps editing those files. The next start must pick
// that edit up instead of silently dropping it.
func TestRollbackKeepsBothBuildsData(t *testing.T) {
	root := t.TempDir()
	settingsFile := filepath.Join(root, "launcher-v1.json")
	dbPath := filepath.Join(root, database.FileName)
	ctx := context.Background()

	// The previous build is installed, started once and healthy. Its data is the
	// JSON file: there is no database yet.
	oldApp := installedApp(t, root, "0.1.0")
	if err := os.WriteFile(settingsFile, []byte(`{"version":6,"gameRoot":"C:\\Games\\old","riskVersion":"","skippedVersion":"","network":{"proxy":"","proxyURL":"","mirror":false,"mirrorPrefix":""},"downloads":{"rateLimitKiB":0},"ui":{"closeToTray":true,"accentFollow":true,"checkUpdates":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := selfupdate.MarkHealthy(oldApp); err != nil {
		t.Fatal(err)
	}
	// The new build was staged next to it.
	newApp := installedApp(t, root, "0.2.0")

	// The new build starts: it opens the database, imports the file, and then the
	// user changes the game path, which rewrites the file as a mirror.
	newBuild, err := database.Open(ctx, database.Options{Path: dbPath, NoBackup: true})
	if err != nil {
		t.Fatalf("new build database: %v", err)
	}
	store, err := launchsettings.NewStore(newBuild, settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newBuild.RunImport(ctx, launchsettings.Domain, launchsettings.ImportVersion, store.ImportLegacy); err != nil {
		t.Fatalf("import: %v", err)
	}
	imported, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("load imported: %v", err)
	}
	if imported.GameRoot != `C:\Games\old` {
		t.Fatalf("imported game root = %q", imported.GameRoot)
	}
	if err := store.Update(ctx, func(s *launchsettings.Settings) { s.GameRoot = `C:\Games\new`; s.UI.CheckUpdates = false }); err != nil {
		t.Fatalf("update: %v", err)
	}

	// The new build never becomes healthy and exits with an error: the window
	// never opened, so update.go never wrote the marker. The stub must fall back
	// to the healthy previous build.
	started := make([]string, 0, 2)
	stub := selfupdate.Starter(func(exe string, args []string) (<-chan error, error) {
		started = append(started, exe)
		exited := make(chan error, 1)
		if strings.Contains(exe, "app-0.2.0") {
			// A build whose database cannot be opened exits non-zero before it
			// ever opens a window, so no healthy marker is written.
			exited <- errors.New("exit status 1")
		}
		return exited, nil
	})
	if err := newBuild.Close(); err != nil {
		t.Fatalf("close crashed build: %v", err)
	}
	app, err := selfupdate.Launch(root, nil, stub, 2*time.Second)
	if err != nil {
		t.Fatalf("stub launch: %v", err)
	}
	if app.Dir != oldApp {
		t.Fatalf("stub started %q, want the healthy fallback %q", app.Dir, oldApp)
	}
	if len(started) < 2 || !strings.Contains(started[0], "app-0.2.0") {
		t.Fatalf("stub tried %v before the fallback", started)
	}
	if _, err := os.Lstat(filepath.Join(newApp, ".failed")); err != nil {
		t.Fatalf("crashed version not marked failed: %v", err)
	}

	// The previous build is trusted, so the stub does not wait on it. What the
	// user saw before rolling back is still in the file it writes.
	rolledBack, err := os.ReadFile(settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rolledBack), `C:\\Games\\new`) || !strings.Contains(string(rolledBack), `"checkUpdates":false`) {
		t.Fatalf("rolled-back build cannot see the new choices: %s", rolledBack)
	}

	// The user changes the game path again while running the old build: that
	// build rewrites only the JSON file.
	edited := strings.Replace(string(rolledBack), `C:\\Games\\new`, `C:\\Games\\edited`, 1)
	if err := os.WriteFile(settingsFile, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	// The fixed build starts again. The database already has the migration done,
	// so it must notice the file was rewritten by the other build and import it.
	next, err := database.Open(ctx, database.Options{Path: dbPath, NoBackup: true})
	if err != nil {
		t.Fatalf("second start: %v", err)
	}
	defer next.Close()
	stale, err := next.MirrorStale(ctx, launchsettings.Domain)
	if err != nil {
		t.Fatalf("mirror stale: %v", err)
	}
	if !stale {
		t.Fatal("a file edited by the rolled-back build must be seen as an edit to import")
	}
	nextStore, err := launchsettings.NewStore(next, settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	importedAgain, err := next.RunImport(ctx, launchsettings.Domain, launchsettings.ImportVersion, nextStore.ImportLegacy)
	if err != nil {
		t.Fatalf("reconcile import: %v", err)
	}
	if !importedAgain {
		t.Fatal("reconcile import was skipped")
	}
	after, err := nextStore.Load(ctx)
	if err != nil {
		t.Fatalf("load reconciled: %v", err)
	}
	if after.GameRoot != `C:\Games\edited` {
		t.Fatalf("reconciled game root = %q, want the rolled-back build's edit", after.GameRoot)
	}
	if after.UI.CheckUpdates {
		t.Fatal("reconcile dropped the last choice the new build made")
	}
}

// installedApp creates a ready, not yet healthy app folder under root.
func installedApp(t *testing.T, root, version string) string {
	t.Helper()
	dir := filepath.Join(root, "app-"+version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{selfupdate.AppExe, ".ready"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("MZ"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, selfupdate.StubExe), []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}
