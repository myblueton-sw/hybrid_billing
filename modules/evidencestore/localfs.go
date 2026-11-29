package evidencestore

import (
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const tempPrefix = ".tmp-"

type localFS struct {
	root         string
	beforeRename func(temp string) error
}

func confine(root string, parts ...string) (string, error) {
	if root == "" || !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return "", ErrInvalid
	}
	joined := []string{root}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || filepath.IsAbs(part) || filepath.VolumeName(part) != "" || strings.ContainsAny(part, `/\:`) || filepath.Clean(part) != part {
			return "", ErrInvalid
		}
		joined = append(joined, part)
	}
	path := filepath.Join(joined...)
	inside, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(inside) || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", ErrInvalid
	}
	return path, nil
}

func openLocalFS(root string) (*localFS, error) {
	if _, err := confine(root); err != nil {
		return nil, err
	}
	if err := ensureDir(root); err != nil {
		return nil, err
	}
	return &localFS{root: root}, nil
}

func ensureDir(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return ErrUnsafe
		}
		info, err = os.Lstat(path)
	}
	if err != nil || !safeDir(info) {
		return ErrUnsafe
	}
	return nil
}

func checkDir(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ErrNotFound
	case err != nil || !safeDir(info):
		return ErrUnsafe
	}
	return nil
}

func workspaceDir(workspaceID string) string {
	return "ws-" + digestOf([]byte(workspaceID))
}

func (l *localFS) load(workspaceID, location string) ([]byte, error) {
	dir, err := confine(l.root, workspaceDir(workspaceID))
	if err != nil {
		return nil, err
	}
	path, err := confine(l.root, workspaceDir(workspaceID), location)
	if err != nil {
		return nil, err
	}
	if err := checkDir(l.root); err != nil {
		return nil, ErrUnsafe
	}
	if err := checkDir(dir); err != nil {
		return nil, err
	}
	file, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !safeFile(info) {
		return nil, ErrUnsafe
	}
	if info.Size() > maxRecord {
		return nil, ErrCorrupted
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxRecord+1))
	if err != nil || int64(len(raw)) > maxRecord {
		return nil, ErrCorrupted
	}
	return raw, nil
}

func (l *localFS) save(workspaceID, location string, encoded []byte) error {
	dir, err := confine(l.root, workspaceDir(workspaceID))
	if err != nil {
		return err
	}
	path, err := confine(l.root, workspaceDir(workspaceID), location)
	if err != nil {
		return err
	}
	if err := checkDir(l.root); err != nil {
		return ErrUnsafe
	}
	if err := ensureDir(dir); err != nil {
		return err
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return ErrConflict
	}
	temp, err := confine(l.root, workspaceDir(workspaceID), tempPrefix+rand.Text())
	if err != nil {
		return err
	}
	file, err := createExclusive(temp)
	if err != nil {
		return ErrUnsafe
	}
	renamed := false
	defer func() {
		if !renamed {
			os.Remove(temp)
		}
	}()
	_, werr := file.Write(encoded)
	serr := file.Sync()
	cerr := file.Close()
	if werr != nil || serr != nil || cerr != nil {
		return ErrRejected
	}
	if l.beforeRename != nil {
		if err := l.beforeRename(temp); err != nil {
			return ErrRejected
		}
	}
	if err := os.Rename(temp, path); err != nil {
		return ErrRejected
	}
	renamed = true
	if err := syncDir(dir); err != nil {
		return ErrRejected
	}
	return nil
}
