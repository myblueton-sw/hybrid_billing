//go:build windows

package evidencestore

import (
	"errors"
	"io/fs"
	"os"
)

func safeDir(info fs.FileInfo) bool {
	return info.Mode()&fs.ModeSymlink == 0 && info.IsDir()
}

func safeFile(info fs.FileInfo) bool {
	return info.Mode().IsRegular()
}

func openRegular(path string) (*os.File, error) {
	before, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, ErrNotFound
	case err != nil || !before.Mode().IsRegular():
		return nil, ErrUnsafe
	}
	file, err := os.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		return nil, ErrUnsafe
	}
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) {
		file.Close()
		return nil, ErrUnsafe
	}
	return file, nil
}

func createExclusive(path string) (*os.File, error) {
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return nil, ErrUnsafe
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

func syncDir(string) error { return nil }
