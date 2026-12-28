package checkpoint

import (
	"crypto/sha256"
	"io"

	"github.com/myblueton-sw/hybrid_billing/internal/demostate"
)

const MaxBytes = demostate.MaxBytes

var ErrInvalid = demostate.ErrInvalid

type Snapshot struct{ *demostate.Codec }

type Registry interface {
	DemoCheckpoint(*demostate.Codec, string) error
}

func Read(r io.Reader, digest [32]byte) (*Snapshot, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil || len(b) > MaxBytes || sha256.Sum256(b) != digest {
		return nil, ErrInvalid
	}
	return &Snapshot{demostate.Reader(b)}, nil
}

func Writer() *Snapshot {
	return &Snapshot{demostate.Writer()}
}

func (s *Snapshot) Registries(workspace string, registries ...Registry) error {
	for _, r := range registries {
		if err := r.DemoCheckpoint(s.Codec, workspace); err != nil {
			return err
		}
	}
	return nil
}
