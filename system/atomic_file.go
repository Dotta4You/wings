package system

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// WriteFileAtomic replaces the contents of a file such that a crash or a full
// disk leaves either the old or the new contents, never an empty or partial file.
// The mode is used if the file does not exist, otherwise its mode and owner are
// kept, like os.WriteFile does.
//
// The file is written directly if it cannot be replaced, such as when it is a
// bind mount or when its directory is not writable.
func WriteFileAtomic(name string, data []byte, mode os.FileMode) error {
	// Replace the file a link refers to, not the link.
	target, err := filepath.EvalSymlinks(name)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		// This also handles links to files that do not exist yet.
		if _, lerr := os.Lstat(name); lerr == nil {
			return os.WriteFile(name, data, mode)
		}
		target = name
	}

	f, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return os.WriteFile(target, data, mode)
	}
	tmp := f.Name()
	defer func() {
		_ = f.Close()
		// Does nothing once the file has been renamed.
		_ = os.Remove(tmp)
	}()

	if st, err := os.Stat(target); err == nil {
		if !st.Mode().IsRegular() {
			return os.WriteFile(target, data, mode)
		}
		mode = st.Mode().Perm()
		if sys, ok := st.Sys().(*syscall.Stat_t); ok {
			if err := f.Chown(int(sys.Uid), int(sys.Gid)); err != nil {
				return os.WriteFile(target, data, mode)
			}
		}
	}
	if err := f.Chmod(mode); err != nil {
		return fmt.Errorf("system: failed to set mode of temporary file: %w", err)
	}
	// Do not fall back to a direct write from here on. If the disk is full, that
	// would truncate the existing file.
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("system: failed to write temporary file: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("system: failed to sync temporary file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("system: failed to close temporary file: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		return os.WriteFile(target, data, mode)
	}
	return nil
}
