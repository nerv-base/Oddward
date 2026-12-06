// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package gamemedia

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

func validPathSyntax(path string) error {
	path = filepath.FromSlash(path)
	if len(path) < 3 || len(path) > 32768 || !utf8.ValidString(path) || path[1] != ':' || path[2] != '\\' || !((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) {
		return errors.New("gamemedia: expected an ordinary absolute local Windows path")
	}
	for _, part := range strings.Split(path[3:], `\`) {
		if strings.ContainsAny(part, ":*?<>|\"") || strings.IndexFunc(part, unicode.IsControl) >= 0 || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return errors.New("gamemedia: unsupported path component")
		}
		base := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		letters := []rune(base)
		portDevice := len(letters) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && strings.ContainsRune("123456789¹²³", letters[3])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || base == "CONIN$" || base == "CONOUT$" || portDevice {
			return errors.New("gamemedia: reserved Windows device component")
		}
	}
	return nil
}

// Like launchsettings, this accepts missing app-owned components and checks
// every existing ancestor before creating directories. It also checks directory
// handles for reparse attributes instead of relying only on os.FileMode.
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
		return errors.New("gamemedia: cache requires a local fixed or removable volume")
	}
	rest := path[len(root):]
	pos := 0
	for {
		end := strings.IndexByte(rest[pos:], '\\')
		var next int
		var isLeaf bool
		if end < 0 {
			next = len(rest)
			isLeaf = true
		} else {
			next = pos + end
		}
		part := rest[pos:next]
		if part != "" {
			if err := ctx.Err(); err != nil {
				return err
			}
			current := path[:len(root)+next]
			wantDirectory := !isLeaf || directory
			if wantDirectory {
				name, err := windows.UTF16PtrFromString(current)
				if err != nil {
					return err
				}
				attrs, err := windows.GetFileAttributes(name)
				if err != nil {
					if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
						return ctx.Err()
					}
					return err
				}
				if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
					return errors.New("gamemedia: reparse or multiple-link cache target is unsupported")
				}
				if attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
					return errors.New("gamemedia: cache ancestors must be directories")
				}
			} else {
				name, err := windows.UTF16PtrFromString(current)
				if err != nil {
					return err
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
				ft, ftErr := windows.GetFileType(handle)
				closeErr := windows.CloseHandle(handle)
				if err := errors.Join(infoErr, closeErr); err != nil {
					return err
				}
				if attributes.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || attributes.NumberOfLinks != 1 || attributes.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 || ftErr != nil || ft != windows.FILE_TYPE_DISK {
					return errors.New("gamemedia: reparse or multiple-link cache target is unsupported")
				}
			}
		}
		if isLeaf {
			break
		}
		pos = next + 1
	}
	return ctx.Err()
}

// openVerifiedReadFile checks ancestor directories and opens the leaf file once
// with FILE_SHARE_READ|FILE_SHARE_WRITE|FILE_SHARE_DELETE so concurrent atomic
// MoveFileEx replacements on Windows never hit ERROR_SHARING_VIOLATION, while
// verifying the opened handle directly.
func openVerifiedReadFile(ctx context.Context, path string) (*os.File, error) {
	if err := checkLocalPath(ctx, filepath.Dir(path), true); err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	const flags = windows.FILE_FLAG_OPEN_REPARSE_POINT | windows.FILE_FLAG_BACKUP_SEMANTICS
	var handle windows.Handle
	for attempt := 0; attempt < 4; attempt++ {
		handle, err = windows.CreateFile(name, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, flags, 0)
		if err == nil {
			break
		}
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return nil, &os.PathError{Op: "open", Path: path, Err: err}
		}
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) && attempt < 3 {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			time.Sleep(time.Duration(attempt+1) * time.Millisecond)
			continue
		}
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	var attributes windows.ByHandleFileInformation
	infoErr := windows.GetFileInformationByHandle(handle, &attributes)
	ft, ftErr := windows.GetFileType(handle)
	if infoErr != nil {
		_ = windows.CloseHandle(handle)
		return nil, infoErr
	}
	if attributes.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || attributes.NumberOfLinks != 1 || attributes.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 || ftErr != nil || ft != windows.FILE_TYPE_DISK {
		_ = windows.CloseHandle(handle)
		return nil, errors.New("gamemedia: reparse or multiple-link cache target is unsupported")
	}
	return os.NewFile(uintptr(handle), path), nil
}

// Both names are staged on the same volume; never delete the old name first.
func replaceFile(stage, destination string) error {
	from, err := windows.UTF16PtrFromString(stage)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

// replaceFileNoFlush atomically replaces a regenerable thumbnail cache file
// without forcing a synchronous disk write-through flush on every icon.
func replaceFileNoFlush(stage, destination string) error {
	from, err := windows.UTF16PtrFromString(stage)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING)
}
