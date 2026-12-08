package focusread

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Dir struct {
	Root string
}

func (d Dir) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := checkKey(key); err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(d.Root)
	if err != nil {
		return nil, errors.New("source directory cannot be read")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(key)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, ErrNotFound
	case errors.Is(err, fs.ErrPermission):
		return nil, ErrDenied
	case err != nil:
		return nil, errors.New("source object cannot be read")
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, ErrDenied
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrNotFound
	}
	f, err := os.Open(resolved)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return nil, ErrDenied
	case err != nil:
		return nil, ErrNotFound
	}
	return f, nil
}
