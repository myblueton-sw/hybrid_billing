package server

import (
	"errors"
	"sync"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

var errLinkUnavailable = errors.New("no collection linker is configured")

type chargeLinks struct {
	mu     sync.Mutex
	linker intake.Linker
}

func (c *chargeLinks) use(linker intake.Linker) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.linker = linker
}

func (c *chargeLinks) link(at intake.Subject, collection string) (intake.Link, error) {
	c.mu.Lock()
	linker := c.linker
	c.mu.Unlock()
	if linker == nil {
		return intake.Link{}, errLinkUnavailable
	}
	return linker.Link(at, collection)
}
