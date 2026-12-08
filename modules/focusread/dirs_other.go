//go:build !unix

package focusread

import (
	"errors"
	"os"
)

var errNoOwnerCheck = errors.New("the owner-only permission check is not available on this platform; refusing to start")

func platformSupported() error { return errNoOwnerCheck }

func private(string, os.FileInfo) error { return errNoOwnerCheck }
