//go:build windows

package schemacontract

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"golang.org/x/sys/windows"
)

func openVerificationFile(root, rel string) (*os.File, error) {
	parts, err := verificationPathParts(rel)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return nil, fmt.Errorf("encode verification root: %w", err)
	}
	dir, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, verificationOpenError(err)
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(dir, &info); err != nil {
		return nil, errors.Join(err, windows.CloseHandle(dir))
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return nil, errors.Join(errVerificationRedirect, windows.CloseHandle(dir))
	}
	for i, part := range parts {
		directory := i < len(parts)-1
		next, openErr := openVerificationChild(dir, part, directory)
		closeErr := windows.CloseHandle(dir)
		if openErr != nil {
			return nil, errors.Join(verificationOpenError(openErr), closeErr)
		}
		if closeErr != nil {
			return nil, errors.Join(closeErr, windows.CloseHandle(next))
		}
		if !directory {
			return os.NewFile(uintptr(next), filepath.Join(root, rel)), nil
		}
		dir = next
	}
	return nil, fmt.Errorf("verification path has no leaf: %w", os.ErrInvalid)
}

func openVerificationChild(parent windows.Handle, name string, directory bool) (windows.Handle, error) {
	objectName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, fmt.Errorf("encode verification component: %w", err)
	}
	attrs := windows.OBJECT_ATTRIBUTES{RootDirectory: parent, ObjectName: objectName, Attributes: windows.OBJ_CASE_INSENSITIVE}
	attrs.Length = uint32(reflect.TypeOf(attrs).Size())
	access := uint32(windows.GENERIC_READ | windows.SYNCHRONIZE)
	options := uint32(windows.FILE_SYNCHRONOUS_IO_NONALERT | windows.FILE_OPEN_REPARSE_POINT)
	if directory {
		access = windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE
		options |= windows.FILE_DIRECTORY_FILE
	}
	var iosb windows.IO_STATUS_BLOCK
	var handle windows.Handle
	if err := windows.NtCreateFile(&handle, access, &attrs, &iosb, nil, windows.FILE_ATTRIBUTE_NORMAL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, options, 0, 0); err != nil {
		return 0, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return 0, errors.Join(err, windows.CloseHandle(handle))
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return 0, errors.Join(errVerificationRedirect, windows.CloseHandle(handle))
	}
	if directory && info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return 0, errors.Join(errVerificationRedirect, windows.CloseHandle(handle))
	}
	return handle, nil
}

func verificationOpenError(err error) error {
	switch {
	case errors.Is(err, windows.STATUS_REPARSE_POINT_ENCOUNTERED), errors.Is(err, windows.STATUS_NOT_A_DIRECTORY):
		return fmt.Errorf("%w: %w", errVerificationRedirect, err)
	case errors.Is(err, windows.STATUS_OBJECT_NAME_NOT_FOUND), errors.Is(err, windows.STATUS_OBJECT_PATH_NOT_FOUND):
		return fmt.Errorf("%w: %w", os.ErrNotExist, err)
	}
	return err
}
