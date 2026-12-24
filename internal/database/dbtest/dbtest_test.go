// SPDX-License-Identifier: GPL-3.0-or-later

package dbtest

import (
	"testing"

	"github.com/nerv-base/Oddward/internal/database"
)

func TestOpenClonesMigratedSchemaWithoutSharingWrites(t *testing.T) {
	ctx := t.Context()
	migratedAt := func(db *database.DB) int64 {
		t.Helper()
		var stamp int64
		if err := db.QueryRow(ctx, "SELECT applied_at FROM schema_migrations WHERE version = 1").Scan(&stamp); err != nil {
			t.Fatal(err)
		}
		return stamp
	}
	first := Open(t)
	if _, err := first.Exec(ctx, "INSERT INTO app_meta(key, value) VALUES('fixture', 'first')"); err != nil {
		t.Fatal(err)
	}
	second := Open(t)
	var count int
	if err := second.QueryRow(ctx, "SELECT count(*) FROM app_meta WHERE key = 'fixture'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("second database inherited writes from first")
	}
	if migratedAt(first) != migratedAt(second) {
		t.Fatal("fresh fixtures ran migrations independently")
	}
}
