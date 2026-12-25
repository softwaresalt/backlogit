//go:build !windows

package config

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func openWorkspaceArtifactSchemaRecord(workspacePath, name string) (*os.File, error) {
	dirFD, err := unix.Open(
		workspacePath,
		unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("open pinned workspace directory: %w", err)
	}
	fileFD, openErr := unix.Openat(
		dirFD,
		name,
		unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC,
		0,
	)
	closeErr := unix.Close(dirFD)
	if openErr != nil {
		err := errors.Join(openErr, closeErr)
		if errors.Is(openErr, unix.ELOOP) {
			return nil, fmt.Errorf(
				"workspace artifact schema requirement %q is redirected: %w: %w",
				name,
				ErrWorkspaceSchemaUnsupported,
				err,
			)
		}
		return nil, fmt.Errorf("open workspace artifact schema requirement atomically: %w", err)
	}
	if closeErr != nil {
		return nil, errors.Join(
			fmt.Errorf("close pinned workspace directory: %w", closeErr),
			unix.Close(fileFD),
		)
	}
	return os.NewFile(uintptr(fileFD), name), nil
}
