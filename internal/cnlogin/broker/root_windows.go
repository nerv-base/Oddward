// SPDX-License-Identifier: GPL-3.0-or-later
//go:build windows

package broker

import (
	"path/filepath"
	"strings"
)

func validRoot(root string) bool {
	return filepath.IsAbs(root) && len(root) <= 32767 && !strings.ContainsRune(root, 0)
}
