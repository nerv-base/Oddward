// SPDX-License-Identifier: GPL-3.0-or-later

// Package gameid defines the synthetic application identity shared between the
// Linux Proton launch environment and user-level desktop integration.
package gameid

const (
	// SteamAppID is the synthetic SteamAppId exported to Proton. DW-Proton's
	// winewayland driver derives the Wayland app_id from this value.
	SteamAppID = "oddward_nte"
	// WindowAppID is the resulting Wayland app_id and desktop StartupWMClass.
	WindowAppID = "steam_app_" + SteamAppID
	// DesktopFile is the managed desktop entry basename.
	DesktopFile = "oddward-nte.desktop"
	// IconName is the icon theme name referenced by the managed desktop entry.
	IconName = "oddward-nte"
)
