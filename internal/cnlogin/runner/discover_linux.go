// SPDX-License-Identifier: GPL-3.0-or-later
//go:build linux

package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// steamRoots are Steam data directories under the user's home, including the
// Flatpak Steam layout. They are searched for steamapps/common/Proton*.
var steamRoots = []string{
	".steam/steam",
	".steam/root",
	".local/share/Steam",
	".var/app/com.valvesoftware.Steam/data/Steam",
}

// DiscoverProton scans common Steam locations under the current user's home
// for a Proton entry point. Manual configuration remains possible and should
// take precedence when supplied.
func DiscoverProton() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("%w: home directory unavailable", ErrProton)
	}
	return findProtonIn(home)
}

func findProtonIn(home string) (string, error) {
	if home == "" || !filepath.IsAbs(home) {
		return "", fmt.Errorf("%w: home directory must be absolute", ErrProton)
	}
	for _, rel := range steamRoots {
		common := filepath.Join(home, rel, "steamapps", "common")
		entries, err := os.ReadDir(common)
		if err != nil {
			continue
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			if !entry.IsDir() || len(entry.Name()) < len("Proton") || entry.Name()[:len("Proton")] != "Proton" {
				continue
			}
			names = append(names, entry.Name())
		}
		sort.Strings(names)
		for _, name := range names {
			candidate := filepath.Join(common, name, "proton")
			info, err := os.Stat(candidate)
			if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
				return candidate, nil
			}
		}
	}
	return "", fmt.Errorf("%w: no Proton installation found", ErrProton)
}
