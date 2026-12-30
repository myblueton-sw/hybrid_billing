package server

import (
	"os"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
)

func openFiles(t *testing.T) int {
	t.Helper()
	dir, err := os.Open("/dev/fd")
	if err != nil {
		t.Skip("no descriptor directory on this platform")
	}
	defer dir.Close()
	entries, err := dir.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestTestWorldsCloseTheirFiles(t *testing.T) {
	before := openFiles(t)
	for i := 0; i < 3; i++ {
		t.Run("worlds", func(t *testing.T) {
			setup(t, SeedNone).ready()
			f := setup(t, SeedSample).ready()
			if _, err := f.restartWith(nil); err != nil {
				t.Fatal(err)
			}
			n := newBundleWorld(t)
			n.granted(t, n.a, n.bUser, decisionledger.BundlePreparer)
			n.restart(nil)
		})
	}
	if after := openFiles(t); after > before {
		t.Errorf("open files grew from %d to %d", before, after)
	}
}
