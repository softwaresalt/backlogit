//go:build !windows

package schemacontract

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

type verificationRoot struct{ *os.File }

func openVerificationRoot(path string) (*verificationRoot, error) {
	absolute, anchor, parts, err := verificationRootComponents(path)
	if err != nil {
		return nil, err
	}
	fd, err := unix.Open(anchor, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, verificationOpenError(err)
	}
	for _, part := range parts {
		next, openErr := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if openErr != nil {
			openErr = verificationDirectoryOpenError(fd, part, openErr)
		}
		closeErr := unix.Close(fd)
		if openErr != nil {
			return nil, errors.Join(openErr, closeErr)
		}
		if closeErr != nil {
			return nil, errors.Join(closeErr, unix.Close(next))
		}
		fd = next
	}
	return &verificationRoot{os.NewFile(uintptr(fd), absolute)}, nil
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
		fd, err := unix.Openat(int(root.Fd()), ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return nil, verificationOpenError(err)
		}
		return os.NewFile(uintptr(fd), root.Name()), nil
	}
	parts, err := verificationPathParts(rel)
	if err != nil {
		return nil, err
	}
	fd, err := unix.Openat(int(root.Fd()), ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, verificationOpenError(err)
	}
	for i, part := range parts {
		flags := unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC
		if i < len(parts)-1 || directory {
			flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
		}
		next, openErr := unix.Openat(fd, part, flags, 0)
		if openErr != nil {
			openErr = verificationDirectoryOpenError(fd, part, openErr)
		}
		closeErr := unix.Close(fd)
		if openErr != nil {
			return nil, errors.Join(openErr, closeErr)
		}
		if closeErr != nil {
			return nil, errors.Join(closeErr, unix.Close(next))
		}
		fd = next
	}
	return os.NewFile(uintptr(fd), filepath.Join(root.Name(), rel)), nil
}

func verificationDirectoryOpenError(parent int, name string, err error) error {
	if errors.Is(err, unix.ENOTDIR) {
		var stat unix.Stat_t
		if statErr := unix.Fstatat(parent, name, &stat, unix.AT_SYMLINK_NOFOLLOW); statErr == nil &&
			stat.Mode&unix.S_IFMT != unix.S_IFLNK {
			return fmt.Errorf("verification path is not a directory: %w", fs.ErrInvalid)
		}
	}
	return verificationOpenError(err)
}

func verificationOpenError(err error) error {
	if errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOTDIR) {
		return fmt.Errorf("%w: %w", errVerificationRedirect, err)
	}
	if errors.Is(err, unix.ENOENT) {
		return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}
	return err
}
