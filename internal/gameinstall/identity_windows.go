//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package gameinstall

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func verifyFingerprint(f *os.File) (int64, time.Time, string, error) {
	h := windows.Handle(f.Fd())
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		if errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_INVALID_FUNCTION) {
			st, serr := f.Stat()
			if serr != nil {
				return 0, time.Time{}, "", serr
			}
			if !st.Mode().IsRegular() {
				return 0, time.Time{}, "", ErrInvalidState
			}
			return st.Size(), st.ModTime().UTC(), "unknown", nil
		}
		return 0, time.Time{}, "", err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		return 0, time.Time{}, "", ErrInvalidState
	}
	if ft, err := windows.GetFileType(h); err != nil || ft != windows.FILE_TYPE_DISK {
		return 0, time.Time{}, "", ErrInvalidState
	}
	size := int64(info.FileSizeHigh)<<32 | int64(info.FileSizeLow)
	mtime := time.Unix(0, info.LastWriteTime.Nanoseconds()).UTC()
	id := formatFileID(info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow)
	return size, mtime, id, nil
}

func verifyFileID(f *os.File) (string, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		if errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_INVALID_FUNCTION) {
			return "unknown", nil
		}
		return "", err
	}
	return formatFileID(info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), nil
}
