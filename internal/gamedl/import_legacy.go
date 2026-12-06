// SPDX-License-Identifier: GPL-3.0-or-later

package gamedl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/nerv-base/Oddward/internal/database"
)

// ImportLegacy reconciles the legacy task mirrors of every installation beneath
// installsRoot into the database. The launcher calls it once at startup after
// opening the database. Each installation keeps its own task directory, so a
// state root whose files were written by an older build has to be folded in even
// when another installation already completed the import; Store.ImportLegacy
// handles that, and the whole operation stays a no-op when no legacy files exist.
func ImportLegacy(ctx context.Context, db *database.DB, installsRoot string) error {
	if err := ctx.Err(); err != nil {
		return classify("import tasks", "", err)
	}
	if db == nil {
		return failure(ErrPathUnsafe, "store database", "", nil)
	}
	if err := safeRootPath(installsRoot); errors.Is(err, os.ErrNotExist) {
		// A fresh launcher state has no installations yet; there is nothing to
		// reconcile and no directory to create.
		return nil
	} else if err != nil {
		return err
	}
	entries, err := os.ReadDir(installsRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dirs := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(installsRoot, entry.Name()))
		}
	}
	if len(dirs) == 0 {
		return nil
	}
	// Run the migration / MirrorStale check once across the shared database
	// instead of once per installation directory (which would re-hash every
	// task mirror across all installs N times).
	ran, err := db.RunImport(ctx, Domain, ImportVersion, func(ctx context.Context) (string, string, error) {
		var errs []error
		for _, dir := range dirs {
			store, err := NewStore(db, dir)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			store.mu.Lock()
			_, _, importErr := store.importLegacy(ctx)
			store.mu.Unlock()
			closeErr := store.Close()
			if importErr != nil {
				errs = append(errs, importErr)
				continue
			}
			if closeErr != nil {
				errs = append(errs, closeErr)
			}
		}
		if err := errors.Join(errs...); err != nil {
			return installsRoot, "", err
		}
		return installsRoot, "imported installations", nil
	})
	if err != nil || ran {
		return err
	}
	// Steady state: all recorded mirrors match. Query known task IDs once and
	// only open stores for installation directories holding unimported files.
	known, err := knownTaskIDs(ctx, db)
	if err != nil {
		return err
	}
	var errs []error
	for _, dir := range dirs {
		tasksDir := filepath.Join(dir, "tasks")
		taskEntries, err := os.ReadDir(tasksDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		missing := false
		for _, te := range taskEntries {
			if te.IsDir() || !strings.HasSuffix(te.Name(), ".json") {
				continue
			}
			if !known[strings.TrimSuffix(te.Name(), ".json")] {
				missing = true
				break
			}
		}
		if !missing {
			continue
		}
		store, err := NewStore(db, dir)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		store.mu.Lock()
		_, _, importErr := store.importLegacy(ctx)
		store.mu.Unlock()
		closeErr := store.Close()
		if importErr != nil {
			errs = append(errs, importErr)
			continue
		}
		if closeErr != nil {
			errs = append(errs, closeErr)
		}
	}
	return errors.Join(errs...)
}

func knownTaskIDs(ctx context.Context, db *database.DB) (map[string]bool, error) {
	rows, err := db.Query(ctx, `SELECT id FROM download_tasks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		known[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return known, nil
}
