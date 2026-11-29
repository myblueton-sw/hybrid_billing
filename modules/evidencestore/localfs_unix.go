//go:build !windows

package evidencestore

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

func ownerOnly(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}

func safeDir(info fs.FileInfo) bool {
	return info.Mode()&fs.ModeSymlink == 0 && info.IsDir() && info.Mode().Perm() == 0o700 && ownerOnly(info)
}

func safeFile(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && info.Mode().Perm() == 0o600 && ownerOnly(info) && st.Nlink == 1
}

func openRegular(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, ErrNotFound
	case errors.Is(err, syscall.ELOOP):
		return nil, ErrUnsafe
	case err != nil:
		return nil, ErrUnsafe
	}
	return file, nil
}

func createExclusive(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !safeFile(info) {
		file.Close()
		os.Remove(path)
		return nil, ErrUnsafe
	}
	return file, nil
}

func syncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
