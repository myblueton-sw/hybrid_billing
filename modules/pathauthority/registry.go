package pathauthority

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/internal/grantauthority"
)

func NewRegistry(limits Limits, authority Authority, targets Targets, effects Effects, clock func() time.Time) (*Registry, error) {
	return grantauthority.NewRegistry(grantauthority.Domain{Version: "path-authority-v1", GrantPrefix: GrantPrefix, Capabilities: Capabilities()}, limits, authority, targets, effects, clock)
}
