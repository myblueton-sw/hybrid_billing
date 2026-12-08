package focusread

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Dirs struct {
	Secrets   string
	Downloads string
	Data      string
	Source    string
}

func CheckDirs(d Dirs) error {
	if err := platformSupported(); err != nil {
		return err
	}
	if d.Secrets == "" || d.Downloads == "" {
		return errors.New("secrets-dir and downloads-dir are required")
	}
	if d.Data == "" {
		return errors.New("data is required")
	}
	named := []struct{ flag, path string }{{"secrets-dir", d.Secrets}, {"downloads-dir", d.Downloads}}
	if d.Source != "" {
		named = append(named, struct{ flag, path string }{"source-dir", d.Source})
	}
	for _, n := range named {
		if err := checkDir(n.flag, n.path, n.flag != "source-dir"); err != nil {
			return err
		}
	}
	pairs := []struct{ a, b, aName, bName string }{
		{d.Secrets, d.Data, "secrets-dir", "data"},
		{d.Downloads, d.Data, "downloads-dir", "data"},
		{d.Data, d.Secrets, "data", "secrets-dir"},
		{d.Data, d.Downloads, "data", "downloads-dir"},
		{d.Secrets, d.Downloads, "secrets-dir", "downloads-dir"},
		{d.Downloads, d.Secrets, "downloads-dir", "secrets-dir"},
	}
	for _, p := range pairs {
		if inside(p.a, p.b) {
			return fmt.Errorf("%s must not be inside or equal to %s", p.aName, p.bName)
		}
	}
	return nil
}

func checkDir(flag, path string, owned bool) error {
	resolved, err := resolve(path)
	if err != nil {
		return fmt.Errorf("%s does not exist or cannot be read", flag)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a directory", flag)
	}
	if inRepository(resolved) {
		return fmt.Errorf("%s is inside a Git work tree", flag)
	}
	if owned {
		if err := private(flag, info); err != nil {
			return err
		}
	}
	return nil
}

func resolve(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func inRepository(resolved string) bool {
	for p := resolved; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
			return true
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}

func inside(child, parent string) bool {
	parentInfo, err := os.Stat(parent)
	if err != nil {
		return false
	}
	start, err := filepath.Abs(child)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(start); err == nil {
		start = resolved
	}
	for p := start; ; p = filepath.Dir(p) {
		if info, err := os.Stat(p); err == nil && os.SameFile(info, parentInfo) {
			return true
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}

func ensurePrivateDir(flag, path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return fmt.Errorf("%s: cannot create a directory", flag)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%s: a path component is not a directory", flag)
	}
	return private(flag, info)
}

func privateFile(flag, path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: a secrets entry is not a regular file", flag)
	}
	return private(flag, info)
}
