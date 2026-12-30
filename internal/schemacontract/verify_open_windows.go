//go:build windows

package schemacontract

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"golang.org/x/sys/windows"
)

type verificationRoot struct{ *os.File }

func openVerificationRoot(path string) (*verificationRoot, error) {
	absolute, anchor, parts, err := verificationRootComponents(path)
	if err != nil {
		return nil, err
	}
	absolute, err = verificationWindowsLongPath(absolute)
	if err != nil {
		return nil, err
	}
	anchor, err = verificationWindowsLongPath(anchor)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(anchor)
	if err != nil {
		return nil, fmt.Errorf("encode verification root: %w", err)
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES|windows.FILE_LIST_DIRECTORY|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, verificationOpenError(err)
	}
	if err := verificationWindowsHandle(handle, anchor, true); err != nil {
		return nil, errors.Join(err, windows.CloseHandle(handle))
	}
	for _, part := range parts {
		next, openErr := openVerificationChild(handle, part, true)
		closeErr := windows.CloseHandle(handle)
		if openErr != nil {
			return nil, errors.Join(verificationOpenError(openErr), closeErr)
		}
		if closeErr != nil {
			return nil, errors.Join(closeErr, windows.CloseHandle(next))
		}
		handle = next
	}
	if err := verificationWindowsHandle(handle, absolute, true); err != nil {
		return nil, errors.Join(err, windows.CloseHandle(handle))
	}
	return &verificationRoot{os.NewFile(uintptr(handle), absolute)}, nil
}

func openVerificationDirectory(root *verificationRoot, rel string) (*verificationRoot, error) {
	file, err := openVerificationPath(root, rel, true)
	if err != nil {
		return nil, err
	}
	return &verificationRoot{file}, nil
}

func openVerificationFile(root *verificationRoot, rel string) (*os.File, error) {
	return openVerificationPath(root, rel, false)
}

func openVerificationPath(root *verificationRoot, rel string, directory bool) (*os.File, error) {
	if rel == "." && directory {
		var handle windows.Handle
		err := windows.DuplicateHandle(windows.CurrentProcess(), windows.Handle(root.Fd()), windows.CurrentProcess(), &handle, 0, false, windows.DUPLICATE_SAME_ACCESS)
		if err != nil {
			return nil, fmt.Errorf("duplicate verification root: %w", err)
		}
		return os.NewFile(uintptr(handle), root.Name()), nil
	}
	parts, err := verificationPathParts(rel)
	if err != nil {
		return nil, err
	}
	var handle windows.Handle
	err = windows.DuplicateHandle(windows.CurrentProcess(), windows.Handle(root.Fd()), windows.CurrentProcess(), &handle, 0, false, windows.DUPLICATE_SAME_ACCESS)
	if err != nil {
		return nil, fmt.Errorf("duplicate verification root: %w", err)
	}
	for i, part := range parts {
		next, openErr := openVerificationChild(handle, part, i < len(parts)-1 || directory)
		closeErr := windows.CloseHandle(handle)
		if openErr != nil {
			return nil, errors.Join(verificationOpenError(openErr), closeErr)
		}
		if closeErr != nil {
			return nil, errors.Join(closeErr, windows.CloseHandle(next))
		}
		handle = next
	}
	return os.NewFile(uintptr(handle), filepath.Join(root.Name(), rel)), nil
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
		access = windows.FILE_READ_ATTRIBUTES | windows.FILE_LIST_DIRECTORY | windows.SYNCHRONIZE
		options |= windows.FILE_DIRECTORY_FILE
	}
	var iosb windows.IO_STATUS_BLOCK
	var handle windows.Handle
	if err := windows.NtCreateFile(&handle, access, &attrs, &iosb, nil, windows.FILE_ATTRIBUTE_NORMAL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, options, 0, 0); err != nil {
		if directory && errors.Is(err, windows.STATUS_NOT_A_DIRECTORY) {
			leaf, leafErr := openVerificationChild(parent, name, false)
			if leafErr == nil {
				return 0, errors.Join(fs.ErrInvalid, windows.CloseHandle(leaf))
			}
			if errors.Is(leafErr, errVerificationRedirect) {
				return 0, leafErr
			}
		}
		return 0, err
	}
	parentPath, err := verificationWindowsFinalPath(parent)
	if err != nil {
		return 0, errors.Join(err, windows.CloseHandle(handle))
	}
	if err := verificationWindowsHandle(handle, filepath.Join(parentPath, name), directory); err != nil {
		return 0, errors.Join(err, windows.CloseHandle(handle))
	}
	return handle, nil
}

func verificationWindowsHandle(handle windows.Handle, expected string, directory bool) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return fmt.Errorf("stat verification handle: %w", err)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errVerificationRedirect
	}
	if directory && info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return fmt.Errorf("verification path is not a directory: %w", fs.ErrInvalid)
	}
	final, err := verificationWindowsFinalPath(handle)
	if err != nil {
		return err
	}
	if !strings.EqualFold(final, expected) {
		return fmt.Errorf("%w: opened path %s differs from %s", errVerificationRedirect, final, expected)
	}
	return nil
}

func verificationWindowsFinalPath(handle windows.Handle) (string, error) {
	buffer := make([]uint16, 32768)
	n, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
	if err != nil {
		return "", fmt.Errorf("resolve verification handle path: %w", err)
	}
	if n == 0 || n >= uint32(len(buffer)) {
		return "", fmt.Errorf("invalid verification handle path: %w", fs.ErrInvalid)
	}
	return verificationWindowsNormalize(windows.UTF16ToString(buffer[:n])), nil
}

func verificationWindowsLongPath(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", fmt.Errorf("encode verification path: %w", err)
	}
	buffer := make([]uint16, 32768)
	n, err := windows.GetLongPathName(name, &buffer[0], uint32(len(buffer)))
	if err != nil {
		return "", fmt.Errorf("expand verification path: %w", err)
	}
	if n == 0 || n >= uint32(len(buffer)) {
		return "", fmt.Errorf("invalid verification path spelling: %w", fs.ErrInvalid)
	}
	return verificationWindowsNormalize(windows.UTF16ToString(buffer[:n])), nil
}

func verificationWindowsNormalize(path string) string {
	if len(path) >= len(`\\?\UNC\`) && strings.EqualFold(path[:len(`\\?\UNC\`)], `\\?\UNC\`) {
		return `\\` + path[len(`\\?\UNC\`):]
	}
	return strings.TrimPrefix(path, `\\?\`)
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
