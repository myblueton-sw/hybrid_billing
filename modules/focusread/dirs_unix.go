//go:build unix

package focusread

import (
	"fmt"
	"os"
	"syscall"
)

func platformSupported() error { return nil }

func private(flag string, info os.FileInfo) error {
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s: readable or writable by other users; use owner-only permissions", flag)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Getuid() {
		return fmt.Errorf("%s: not owned by the running user", flag)
	}
	return nil
}
