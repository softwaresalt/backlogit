//go:build !windows

package schemacontract

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestB05VerificationSkipsFIFOWithoutOpening(t *testing.T) {
	root := t.TempDir()
	queue := filepath.Join(root, ".backlogit", "queue")
	require.NoError(t, os.MkdirAll(queue, 0o755))
	path := filepath.Join(queue, "pipe.md")
	require.NoError(t, unix.Mkfifo(path, 0o600))
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.True(t, report.OK)
	assert.Zero(t, report.Total)
	assert.Empty(t, report.Findings)
	data, err := readVerificationFile(path, 100)
	require.NoError(t, err)
	assert.Nil(t, data)
}
