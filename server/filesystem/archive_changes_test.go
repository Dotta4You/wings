package filesystem

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// hookWriter calls hook before the first write.
type hookWriter struct {
	bytes.Buffer
	hook func()
}

func (w *hookWriter) Write(p []byte) (int, error) {
	if w.hook != nil {
		w.hook()
		w.hook = nil
	}
	return w.Buffer.Write(p)
}

// A file that is truncated while it is read does not fail the archive, and does
// not affect the files after it.
func TestArchivePadsFileThatShrinks(t *testing.T) {
	fsys := newArchiveTestFilesystem(t)
	const size = 32 << 20
	big := make([]byte, size)
	_, _ = rand.Read(big)
	p := filepath.Join(fsys.Path(), "a.log")
	require.NoError(t, os.WriteFile(p, big, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(fsys.Path(), "b.txt"), []byte("after"), 0o644))

	w := &hookWriter{hook: func() { _ = os.Truncate(p, 10) }}
	require.NoError(t, (&Archive{Filesystem: fsys}).Stream(context.Background(), w))

	gz, err := gzip.NewReader(&w.Buffer)
	require.NoError(t, err)
	tr := tar.NewReader(gz)
	hdr, err := tr.Next()
	require.NoError(t, err)
	require.Equal(t, "a.log", hdr.Name)
	got, err := io.ReadAll(tr)
	require.NoError(t, err)
	require.Len(t, got, size)
	require.NotEqual(t, big, got, "the file was not truncated while it was read")
	hdr, err = tr.Next()
	require.NoError(t, err)
	require.Equal(t, "b.txt", hdr.Name)
	got, err = io.ReadAll(tr)
	require.NoError(t, err)
	require.Equal(t, "after", string(got))
}

// A file that is removed after it was listed is left out.
func TestArchiveSkipsFileThatVanishes(t *testing.T) {
	fsys := newArchiveTestFilesystem(t)
	p := filepath.Join(fsys.Path(), "gone.txt")
	require.NoError(t, os.WriteFile(p, []byte("data"), 0o644))
	st, err := os.Lstat(p)
	require.NoError(t, err)
	require.NoError(t, os.Remove(p))

	root, err := fsys.openRoot()
	require.NoError(t, err)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	a := &Archive{Filesystem: fsys, w: NewTarProgress(tw, nil)}
	require.NoError(t, a.addToArchive(root, "gone.txt", "gone.txt", iofs.FileInfoToDirEntry(st)))
	require.NoError(t, tw.Close())
	_, err = tar.NewReader(&buf).Next()
	require.ErrorIs(t, err, io.EOF)
}

func TestArchiveMayContainFiles(t *testing.T) {
	a := &Archive{Files: []string{"world/region/a.mca", "plugins/", "logs"}}
	for dir, want := range map[string]bool{
		"world": true, "world/region": true, "world/data": false, "world2": false,
		"plugins": true, "plugins/x/y": true, "logs": true, "logs-old": false,
	} {
		require.Equal(t, want, a.mayContainFiles(dir), dir)
	}
}

// Files in backups can have mode bits which os.Root does not accept.
func TestWriteIgnoresSpecialModeBits(t *testing.T) {
	fsys := newArchiveTestFilesystem(t)
	for _, bit := range []os.FileMode{os.ModeSetuid, os.ModeSetgid, os.ModeSticky} {
		require.NoError(t, fsys.Write("tool", strings.NewReader("x"), 1, 0o755|bit))
		st, err := os.Stat(filepath.Join(fsys.Path(), "tool"))
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o755), st.Mode())
	}
}
