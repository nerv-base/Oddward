// SPDX-License-Identifier: GPL-3.0-or-later

// Package dbtest opens throwaway databases for tests. It keeps every test's
// database inside its own temporary directory so parallel packages never share a
// file, and it refuses the automatic pre-migration backup so tests cannot leave
// backups behind.
package dbtest

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/nerv-base/Oddward/internal/database"
)

// Run the real migrations once per test binary. Close checkpoints the WAL
// before we snapshot the main file, so the image needs no sidecar files.
var emptyDatabase = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "oddward-dbtest-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, database.FileName)
	db, err := database.Open(context.Background(), database.Options{Path: path, NoBackup: true})
	if err != nil {
		return nil, err
	}
	if err := db.Close(); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

// Open returns a migrated database in a fresh temporary directory.
func Open(tb testing.TB) *database.DB {
	tb.Helper()
	image, err := emptyDatabase()
	if err != nil {
		tb.Fatalf("prepare test database: %v", err)
	}
	dir := tb.TempDir()
	if err := os.WriteFile(filepath.Join(dir, database.FileName), image, 0600); err != nil {
		tb.Fatalf("copy test database: %v", err)
	}
	return OpenAt(tb, dir)
}

// OpenAt returns a migrated database at <dir>/oddward.db.
func OpenAt(tb testing.TB, dir string) *database.DB {
	tb.Helper()
	db, err := database.Open(context.Background(), database.Options{
		Path:     filepath.Join(dir, database.FileName),
		NoBackup: true,
	})
	if err != nil {
		tb.Fatalf("open test database: %v", err)
	}
	tb.Cleanup(func() {
		if err := db.Close(); err != nil {
			tb.Errorf("close test database: %v", err)
		}
	})
	return db
}
