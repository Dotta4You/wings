package system

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yml")

	require.NoError(t, WriteFileAtomic(p, []byte("first"), 0o600))
	before, err := os.Stat(p)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), before.Mode().Perm())

	// The mode of an existing file is kept, and links to it stay links.
	require.NoError(t, os.Chmod(p, 0o640))
	link := filepath.Join(dir, "link.yml")
	require.NoError(t, os.Symlink("config.yml", link))
	require.NoError(t, WriteFileAtomic(link, []byte("second"), 0o600))

	st, err := os.Lstat(link)
	require.NoError(t, err)
	require.NotZero(t, st.Mode()&os.ModeSymlink)
	after, err := os.Stat(p)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o640), after.Mode().Perm())
	require.False(t, os.SameFile(before, after), "expected the file to be replaced, not written in place")
	b, err := os.ReadFile(p)
	require.NoError(t, err)
	require.Equal(t, "second", string(b))

	// No temporary files are left behind.
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func TestWriteFileAtomicReportsErrors(t *testing.T) {
	require.Error(t, WriteFileAtomic(filepath.Join(t.TempDir(), "missing", "config.yml"), nil, 0o600))
}
