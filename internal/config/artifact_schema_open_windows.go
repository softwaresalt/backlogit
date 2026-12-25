//go:build windows

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"golang.org/x/sys/windows"
)

func openWorkspaceArtifactSchemaRecord(workspacePath, name string) (*os.File, error) {
	dirName, err := windows.UTF16PtrFromString(workspacePath)
	if err != nil {
		return nil, fmt.Errorf("encode workspace directory: %w", err)
	}
	dirHandle, err := windows.CreateFile(
		dirName,
		windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("open pinned workspace directory: %w", err)
	}
	dir := os.NewFile(uintptr(dirHandle), workspacePath)
	defer func() {
		// The relative leaf open is complete before the pinned directory closes.
		_ = dir.Close()
	}()
	var dirInfo windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(dirHandle, &dirInfo); err != nil {
		return nil, fmt.Errorf("inspect pinned workspace directory: %w", err)
	}
	if dirInfo.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 ||
		dirInfo.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, fmt.Errorf("redirected or non-directory workspace: %w", os.ErrPermission)
	}

	objectName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, fmt.Errorf("encode artifact schema record name: %w", err)
	}
	attrs := windows.OBJECT_ATTRIBUTES{
		RootDirectory: windows.Handle(dir.Fd()),
		ObjectName:    objectName,
		Attributes:    windows.OBJ_CASE_INSENSITIVE,
	}
	attrs.Length = uint32(reflect.TypeOf(attrs).Size())

	var iosb windows.IO_STATUS_BLOCK
	var handle windows.Handle
	err = windows.NtCreateFile(
		&handle,
		windows.GENERIC_READ|windows.SYNCHRONIZE,
		&attrs,
		&iosb,
		nil,
		windows.FILE_ATTRIBUTE_NORMAL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.FILE_OPEN,
		windows.FILE_SYNCHRONOUS_IO_NONALERT|windows.FILE_OPEN_REPARSE_POINT,
		0,
		0,
	)
	if err != nil {
		switch {
		case errors.Is(err, windows.STATUS_OBJECT_NAME_NOT_FOUND):
			return nil, fmt.Errorf("artifact schema record absent: %w", os.ErrNotExist)
		case errors.Is(err, windows.STATUS_OBJECT_PATH_NOT_FOUND):
			return nil, fmt.Errorf("artifact schema record absent: %w", os.ErrNotExist)
		default:
			return nil, fmt.Errorf("open workspace artifact schema requirement atomically: %w", err)
		}
	}

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return nil, errors.Join(
			fmt.Errorf("inspect opened artifact schema record: %w", err),
			windows.CloseHandle(handle),
		)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, errors.Join(
			fmt.Errorf(
				"workspace artifact schema requirement %q is redirected: %w",
				name,
				ErrWorkspaceSchemaUnsupported,
			),
			windows.CloseHandle(handle),
		)
	}
	return os.NewFile(uintptr(handle), filepath.Join(workspacePath, name)), nil
}
