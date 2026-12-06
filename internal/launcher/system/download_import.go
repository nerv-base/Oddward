// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"path/filepath"

	"github.com/nerv-base/Oddward/internal/gamedl"
	"github.com/nerv-base/Oddward/internal/gameinstall"
)

// ImportLegacy adopts the download, install and preload records an older build kept
// as files. It runs once per start before any transfer can begin, so a paused task,
// a half-committed installation or a staged preload is still there afterwards.
func (b *GameDownloadBackend) ImportLegacy(ctx context.Context) error {
	installs, err := b.installStore()
	if err != nil {
		return err
	}
	if _, err := b.DB.RunImport(ctx, gameinstall.InstallDomain, gameinstall.InstallImportVersion, installs.ImportLegacy); err != nil {
		return err
	}
	root := filepath.Join(b.StateRoot, "installs")
	if err := gamedl.ImportLegacy(ctx, b.DB, root); err != nil {
		return err
	}
	return gameinstall.ImportPreloadLegacyAll(ctx, b.DB, root)
}
