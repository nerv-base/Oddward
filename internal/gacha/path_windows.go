// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package gacha

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Missing components are allowed for app-owned parents. Existing ancestors are
// checked before creation. Reparse points and linked files are never followed.
func checkLocalPath(ctx context.Context, path string, directory bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root := filepath.VolumeName(path) + `\`
	wide, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return err
	}
	kind := windows.GetDriveType(wide)
	if kind != windows.DRIVE_FIXED && kind != windows.DRIVE_REMOVABLE {
		return errors.New("gacha requires a local fixed or removable volume")
	}
	current := root
	parts := strings.Split(path[len(root):], `\`)
	for i, part := range parts {
		if err := ctx.Err(); err != nil {
			return err
		}
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		wantDirectory := i != len(parts)-1 || directory
		name, err := windows.UTF16PtrFromString(current)
		if err != nil {
			return err
		}
		if wantDirectory {
			attrs, err := windows.GetFileAttributes(name)
			if err != nil {
				if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
					return ctx.Err()
				}
				return err
			}
			if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
				return errors.New("gacha path must not contain reparse points or multi-link files")
			}
			if attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
				return errors.New("gacha ancestors must be directories")
			}
			continue
		}
		handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
				return ctx.Err()
			}
			return err
		}
		var attributes windows.ByHandleFileInformation
		infoErr := windows.GetFileInformationByHandle(handle, &attributes)
		closeErr := windows.CloseHandle(handle)
		if err := errors.Join(infoErr, closeErr); err != nil {
			return err
		}
		if attributes.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || attributes.NumberOfLinks != 1 {
			return errors.New("gacha path must not contain reparse points or multi-link files")
		}
		if attributes.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
			return errors.New("gacha target must be a regular file")
		}
	}
	return ctx.Err()
}

// moveFile renames one file and flushes the rename. It never replaces an
// existing destination, so quarantine keeps a same-second backup intact.
func moveFile(from, to string) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	destination, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(source, destination, windows.MOVEFILE_WRITE_THROUGH)
}
