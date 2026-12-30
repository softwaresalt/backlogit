//go:build !windows

package schemacontract

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func openVerificationFile(root, rel string) (*os.File, error) {
	parts, err := verificationPathParts(rel)
	if err != nil {
		return nil, err
	}
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, verificationOpenError(err)
	}
	for _, part := range parts[:len(parts)-1] {
		next, openErr := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		closeErr := unix.Close(fd)
		if openErr != nil {
			return nil, errors.Join(verificationOpenError(openErr), closeErr)
		}
		if closeErr != nil {
			return nil, errors.Join(closeErr, unix.Close(next))
		}
		fd = next
	}
	leaf, openErr := unix.Openat(fd, parts[len(parts)-1], unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	closeErr := unix.Close(fd)
	if openErr != nil {
		return nil, errors.Join(verificationOpenError(openErr), closeErr)
	}
	if closeErr != nil {
		return nil, errors.Join(closeErr, unix.Close(leaf))
	}
	return os.NewFile(uintptr(leaf), filepath.Join(root, rel)), nil
}

func verificationOpenError(err error) error {
	if errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOTDIR) {
		return fmt.Errorf("%w: %w", errVerificationRedirect, err)
	}
	return err
}
