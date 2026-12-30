//go:build !windows

package schemacontract

import "io/fs"

func verificationRedirected(info fs.FileInfo) bool {
	return info.Mode()&fs.ModeSymlink != 0
}
