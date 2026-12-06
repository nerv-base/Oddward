// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package database

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

type cachedPrivateACL struct {
	userSID *windows.SID
	sysSID  *windows.SID
	fileSD  *windows.SECURITY_DESCRIPTOR
	dirSD   *windows.SECURITY_DESCRIPTOR
	fileACL *windows.ACL
	dirACL  *windows.ACL
}

var loadPrivateACL = sync.OnceValues(func() (*cachedPrivateACL, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	userSIDStr := user.User.Sid.String()
	userSID, err := windows.StringToSid(userSIDStr)
	if err != nil {
		return nil, err
	}
	sysSID, err := windows.StringToSid("S-1-5-18")
	if err != nil {
		return nil, err
	}
	fileSD, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + userSIDStr + ")(A;;FA;;;SY)")
	if err != nil {
		return nil, err
	}
	dirSD, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + userSIDStr + ")(A;OICI;FA;;;SY)")
	if err != nil {
		return nil, err
	}
	fileACL, _, err := fileSD.DACL()
	if err != nil {
		return nil, err
	}
	dirACL, _, err := dirSD.DACL()
	if err != nil {
		return nil, err
	}
	return &cachedPrivateACL{
		userSID: userSID,
		sysSID:  sysSID,
		fileSD:  fileSD,
		dirSD:   dirSD,
		fileACL: fileACL,
		dirACL:  dirACL,
	}, nil
})

func hasPrivateDACL(h windows.Handle, directory bool) bool {
	cached, err := loadPrivateACL()
	if err != nil {
		return false
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return false
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 2 {
		return false
	}
	var wantFlags uint8
	if directory {
		wantFlags = windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE
	}
	seenUser, seenSys := false, false
	for i := uint32(0); i < 2; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return false
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
			ace.Header.AceFlags != wantFlags ||
			ace.Mask&0x1f01ff != 0x1f01ff {
			return false
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		switch {
		case !seenUser && sid.Equals(cached.userSID):
			seenUser = true
		case !seenSys && sid.Equals(cached.sysSID):
			seenSys = true
		default:
			return false
		}
	}
	return seenUser && seenSys
}

// checkDataPath validates that path can only ever resolve to a plain local file.
// The database holds account ciphertext, so following a junction, a symlink or a
// network redirect out of the user's profile is refused rather than repaired.
func checkDataPath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%w: empty path", ErrUnsafePath)
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return "", fmt.Errorf("%w: %s is not absolute", ErrUnsafePath, path)
	}
	volume := filepath.VolumeName(clean)
	root := volume + `\`
	if volume == "" {
		return "", fmt.Errorf("%w: %s has no volume", ErrUnsafePath, path)
	}
	// A database directly on a volume root would be created next to the system
	// directory and would make ensureDataDir modify the root's own DACL.
	if strings.EqualFold(clean, root) {
		return "", fmt.Errorf("%w: %s is a volume root", ErrUnsafePath, path)
	}
	if strings.EqualFold(filepath.Dir(clean), root) {
		return "", fmt.Errorf("%w: %s is directly on a volume root", ErrUnsafePath, path)
	}
	wide, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return "", err
	}
	kind := windows.GetDriveType(wide)
	if kind != windows.DRIVE_FIXED && kind != windows.DRIVE_REMOVABLE {
		return "", fmt.Errorf("%w: %s is not on a local fixed or removable volume", ErrUnsafePath, path)
	}
	current := root
	parts := strings.Split(clean[len(root):], `\`)
	for i, part := range parts {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		last := i == len(parts)-1
		if !last {
			w, err := windows.UTF16PtrFromString(current)
			if err != nil {
				return "", err
			}
			attrs, err := windows.GetFileAttributes(w)
			if err != nil {
				if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
					return clean, nil
				}
				return "", &os.PathError{Op: "lstat", Path: current, Err: err}
			}
			if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
				return "", fmt.Errorf("%w: %s is a reparse point", ErrUnsafePath, current)
			}
			if attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
				return "", fmt.Errorf("%w: %s has the wrong type", ErrUnsafePath, current)
			}
			continue
		}
		if err := checkReparseFree(current, false); err != nil {
			if errors.Is(err, os.ErrNotExist) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
				return clean, nil
			}
			return "", err
		}
	}
	return clean, nil
}

// checkReparseFree opens path without following the final component and rejects
// reparse points. A directory that is really a junction is reported as one.
func checkReparseFree(path string, directory bool) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	attrs := uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if directory {
		attrs |= windows.FILE_FLAG_BACKUP_SEMANTICS
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, attrs, 0)
	if err != nil {
		return &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("%w: %s is a reparse point", ErrUnsafePath, path)
	}
	if (info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory {
		return fmt.Errorf("%w: %s has the wrong type", ErrUnsafePath, path)
	}
	if !directory && info.NumberOfLinks != 1 {
		return fmt.Errorf("%w: %s has hard links", ErrUnsafePath, path)
	}
	return nil
}

// ensureDataDir creates the missing components of dir and gives the directory
// that will hold the database a protected DACL: only the current user and SYSTEM
// may read it, which covers oddward.db, -wal and -shm through inheritance.
func ensureDataDir(dir string, writable bool) error {
	if dir == "" || dir == "." {
		return fmt.Errorf("%w: empty data directory", ErrUnsafePath)
	}
	if filepath.Dir(dir) == dir {
		// Never replace the DACL of a volume root.
		return fmt.Errorf("%w: %s is a volume root", ErrUnsafePath, dir)
	}
	missing := make([]string, 0, 4)
	current := dir
	for {
		_, err := os.Lstat(current)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		missing = append(missing, current)
		parent := filepath.Dir(current)
		if parent == current {
			return fmt.Errorf("%w: %s has no existing ancestor", ErrUnsafePath, dir)
		}
		current = parent
	}
	if len(missing) > 0 && !writable {
		return &os.PathError{Op: "open", Path: dir, Err: os.ErrNotExist}
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := privateMkdirIfMissing(missing[i]); err != nil {
			return err
		}
	}
	if !writable {
		return nil
	}
	return protectDirectory(dir)
}

// privateMkdirIfMissing creates one directory with the private DACL.
func privateMkdirIfMissing(path string) error {
	sd, err := privateSecurity(true)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	err = windows.CreateDirectory(name, &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	})
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return &os.PathError{Op: "mkdir", Path: path, Err: err}
	}
	return nil
}

// protectFiles ensures the private DACL is applied to the database file and to
// the WAL and shared-memory files when they exist.
func (db *DB) protectFiles() error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		path := db.path + suffix
		if err := ensureFileProtected(path); err != nil {
			if errors.Is(err, os.ErrNotExist) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
				continue
			}
			return err
		}
	}
	return nil
}

// privateSecurity returns the cached protected DACL granting full control to
// the current user and SYSTEM only.
func privateSecurity(directory bool) (*windows.SECURITY_DESCRIPTOR, error) {
	cached, err := loadPrivateACL()
	if err != nil {
		return nil, err
	}
	if directory {
		return cached.dirSD, nil
	}
	return cached.fileSD, nil
}

// setPrivateHandle replaces the DACL of an open handle and marks it protected so
// the object stops inheriting from its parent.
func setPrivateHandle(h windows.Handle, directory bool) error {
	cached, err := loadPrivateACL()
	if err != nil {
		return err
	}
	acl := cached.fileACL
	if directory {
		acl = cached.dirACL
	}
	return windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}

// openReparseSafe opens path without following its final component.
func openReparseSafe(path string, access uint32, directory bool) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	attrs := uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if directory {
		attrs |= windows.FILE_FLAG_BACKUP_SEMANTICS
	}
	h, err := windows.CreateFile(name, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, attrs, 0)
	if err != nil {
		return 0, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return h, nil
}

// protectDirectory verifies that dir is a plain directory and applies the
// private DACL only when its existing DACL does not already match.
func protectDirectory(path string) error {
	h, err := openReparseSafe(path, windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL, true)
	if err != nil {
		return err
	}
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(h, &info)
	if err == nil && (info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0) {
		windows.CloseHandle(h)
		return fmt.Errorf("%w: %s is not a plain directory", ErrUnsafePath, path)
	}
	if err == nil && hasPrivateDACL(h, true) {
		windows.CloseHandle(h)
		return nil
	}
	windows.CloseHandle(h)
	if err != nil {
		return err
	}
	wh, err := openReparseSafe(path, windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL|windows.WRITE_DAC, true)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(wh)
	return setPrivateHandle(wh, true)
}

func ensureFileProtected(path string) error {
	h, err := openReparseSafe(path, windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL, false)
	if err != nil {
		return err
	}
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(h, &info)
	if err != nil {
		windows.CloseHandle(h)
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(h)
		return fmt.Errorf("%w: %s is a reparse point", ErrUnsafePath, path)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		windows.CloseHandle(h)
		return fmt.Errorf("%w: %s has the wrong type", ErrUnsafePath, path)
	}
	if info.NumberOfLinks != 1 {
		windows.CloseHandle(h)
		return fmt.Errorf("%w: %s has hard links", ErrUnsafePath, path)
	}
	if hasPrivateDACL(h, false) {
		windows.CloseHandle(h)
		return nil
	}
	windows.CloseHandle(h)
	return protectFile(path)
}

// protectFile gives a regular file the private DACL.
func protectFile(path string) error {
	h, err := openReparseSafe(path, windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL|windows.WRITE_DAC, false)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("%w: %s is a reparse point", ErrUnsafePath, path)
	}
	return setPrivateHandle(h, false)
}
