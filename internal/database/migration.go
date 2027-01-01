// SPDX-License-Identifier: GPL-3.0-or-later

package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// 每段迁移的序号和校验和与 SQL 变更在同一事务中记录。
type migration struct {
	version  int
	name     string
	body     string
	checksum string
}

var loadOnce = sync.OnceValues(loadMigrations)

// SchemaVersion reports the schema version this build writes. A database stored
// by a higher version is rejected instead of being opened.
func SchemaVersion() int {
	migrations, err := loadOnce()
	if err != nil || len(migrations) == 0 {
		return 0
	}
	return migrations[len(migrations)-1].version
}

// loadMigrations reads and validates the embedded migration set.
func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || path.Ext(entry.Name()) != ".sql" {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	migrations := make([]migration, 0, len(names))
	for i, name := range names {
		digits, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, fmt.Errorf("database: migration %q has no version prefix", name)
		}
		version, err := strconv.Atoi(digits)
		if err != nil {
			return nil, fmt.Errorf("database: migration %q has a bad version: %w", name, err)
		}
		if version != i+1 {
			return nil, fmt.Errorf("database: migration %q is version %d, want %d", name, version, i+1)
		}
		body, err := fs.ReadFile(migrationFiles, path.Join("migrations", name))
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(body)
		migrations = append(migrations, migration{
			version:  version,
			name:     name,
			body:     string(body),
			checksum: hex.EncodeToString(sum[:]),
		})
	}
	if len(migrations) == 0 {
		return nil, errors.New("database: no migrations embedded")
	}
	return migrations, nil
}

// 版本 8 是首个公开的 SQLite 版本。9 到 14 只新增表、索引和有默认值的列，
// 已发布的旧版可继续读写。以后增加迁移时必须重新核对这个范围。
func compatibleUpgrade(from, to int) bool {
	return from >= 8 && from < to && to == 14
}

type migrationReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// schema_migrations 记录实际执行的迁移，user_version 是已确认的版本。
// 即使升级中断，超出已确认版本的记录也要逐个校验，不能跳过空洞或未知迁移。
func verifiedMigrations(ctx context.Context, q migrationReader, current int, migrations []migration) (int, error) {
	if current > len(migrations) {
		return 0, fmt.Errorf("%w: file is version %d, this build writes %d; keep the launcher that upgraded it", ErrFutureSchema, current, len(migrations))
	}
	if current == 0 {
		return 0, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT version, checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return 0, classify(err, "read applied migrations")
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var version int
		var checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return 0, classify(err, "read applied migrations")
		}
		if version > len(migrations) {
			return 0, fmt.Errorf("%w: unknown migration %d", ErrFutureSchema, version)
		}
		if version != count+1 {
			return 0, fmt.Errorf("%w: migration %d out of sequence, expected %d", ErrCorrupt, version, count+1)
		}
		if checksum != migrations[count].checksum {
			return 0, fmt.Errorf("%w: migration %d does not match the recorded checksum", ErrCorrupt, version)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, classify(err, "read applied migrations")
	}
	if count != current && !compatibleUpgrade(current, count) {
		return 0, fmt.Errorf("%w: version %d has %d recorded migrations", ErrCorrupt, current, count)
	}
	return count, nil
}

func (db *DB) migrate(ctx context.Context, current int) error {
	migrations, err := loadOnce()
	if err != nil {
		return err
	}
	applied, err := verifiedMigrations(ctx, db.write, current, migrations)
	if err != nil || current == len(migrations) {
		return err
	}
	if current > 0 && applied < len(migrations) {
		if err := db.backupBeforeMigration(ctx, current); err != nil {
			return err
		}
	}
	deferVersion := db.opts.DeferSchemaVersion && compatibleUpgrade(current, len(migrations))
	if applied == len(migrations) && deferVersion {
		return nil
	}
	return db.applyMigrations(ctx, migrations, deferVersion)
}

// 取得写锁后重新核对已执行的迁移。整个批次一起提交，任一步失败时旧版仍可打开原库。
func (db *DB) applyMigrations(ctx context.Context, migrations []migration, deferVersion bool) error {
	var version int
	err := db.Tx(ctx, func(ctx context.Context, tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			return classify(err, "read schema version before migration")
		}
		applied, err := verifiedMigrations(ctx, tx, version, migrations)
		if err != nil {
			return err
		}
		for _, m := range migrations[applied:] {
			if _, err := tx.ExecContext(ctx, m.body); err != nil {
				return fmt.Errorf("database: migration %s failed: %w", m.name, err)
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO schema_migrations(version, name, checksum, applied_at) VALUES(?, ?, ?, ?)",
				m.version, m.name, m.checksum, db.now().UnixNano()); err != nil {
				return fmt.Errorf("database: record migration %s: %w", m.name, err)
			}
		}
		if deferVersion || version == len(migrations) {
			return nil
		}
		version = len(migrations)
		_, err = tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(version))
		return err
	})
	if err == nil {
		db.version.Store(int64(version))
	}
	return err
}

// ConfirmSchema 仅在启动桩已确认本次启动后调用。若进程在这一步前退出，下次
// 启动从校验过的迁移记录继续，保留回退期间旧版写入的数据。
func (db *DB) ConfirmSchema(ctx context.Context) error {
	if !db.opts.DeferSchemaVersion || db.Version() == SchemaVersion() {
		return nil
	}
	migrations, err := loadOnce()
	if err != nil {
		return err
	}
	return db.applyMigrations(ctx, migrations, false)
}

// backupBeforeMigration keeps a verified copy of the current file before the
// schema changes. A failed upgrade can then be inspected or restored instead of
// being guessed at.
func (db *DB) backupBeforeMigration(ctx context.Context, from int) error {
	if db.opts.NoBackup {
		return nil
	}
	dir := filepath.Join(db.Dir(), "backups")
	if err := ensureDataDir(dir, true); err != nil {
		return err
	}
	dest := filepath.Join(dir, fmt.Sprintf("pre-migration-v%d-%s.db", from, db.now().UTC().Format("20060102T150405.000000000")))
	if err := db.Backup(ctx, dest); err != nil {
		return fmt.Errorf("database: back up before upgrading schema from %d: %w", from, err)
	}
	return pruneBackups(dir, 3)
}

// pruneBackups removes the oldest pre-migration copies beyond keep.
func pruneBackups(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type backup struct {
		name string
		mod  time.Time
	}
	found := make([]backup, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		found = append(found, backup{name: entry.Name(), mod: info.ModTime()})
	}
	if len(found) <= keep {
		return nil
	}
	sort.Slice(found, func(i, j int) bool { return found[i].mod.After(found[j].mod) })
	for _, old := range found[keep:] {
		if err := os.Remove(filepath.Join(dir, old.name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (db *DB) now() time.Time {
	if db.opts.Now != nil {
		return db.opts.Now().UTC()
	}
	return time.Now().UTC()
}
