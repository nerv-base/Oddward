// SPDX-License-Identifier: GPL-3.0-or-later

// Package runner launches the Windows cnhelper executable through a Linux
// compatibility layer. It owns process setup and cleanup for the runner only;
// broker framing and login state stay in their own packages.
package runner
