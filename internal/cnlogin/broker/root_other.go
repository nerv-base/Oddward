// SPDX-License-Identifier: GPL-3.0-or-later
//go:build !windows

package broker

import "strings"

// validRoot checks Windows install root syntax even when the client runs on a
// non-Windows host, because the helper executes inside the Wine prefix and
// receives a Windows path in startPayload.Root.
func validRoot(root string) bool {
	if root == "" || len(root) > 32767 || strings.IndexByte(root, 0) >= 0 {
		return false
	}
	if len(root) >= 3 && isASCIILetter(root[0]) && root[1] == ':' && (root[2] == '\\' || root[2] == '/') {
		return true
	}
	// UNC path: \\server\share or //server/share.
	if len(root) >= 3 && (root[0] == '\\' || root[0] == '/') && root[1] == root[0] && root[2] != root[0] {
		return true
	}
	return false
}

func isASCIILetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
