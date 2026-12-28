package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

type sampleAccess struct {
	Account, Grant, Target string
}

func sampleIdentity(p demoload.FocusProfile, action string) *sampleAccess {
	a := &sampleAccess{Account: p.Account(), Grant: p.Grant, Target: p.ID + "/" + p.Route + "/" + demoload.DemoPeriod}
	switch action {
	case "missingIdentity":
		a.Account = ""
	case "missingGrant":
		a.Grant = ""
	case "missingDelivery":
		a.Target = ""
	}
	return a
}

func (a *sampleAccess) check(p demoload.FocusProfile) string {
	if a == nil || a.Account != p.Account() {
		return "identity"
	}
	if a.Grant == "" || a.Grant != p.Grant {
		return "permission"
	}
	if a.Target != p.ID+"/"+p.Route+"/"+demoload.DemoPeriod {
		return "delivery"
	}
	return ""
}

func (src simulationSource) held() bool {
	switch src.Status {
	case "identity", "permission", "delivery":
		return true
	}
	return false
}

func (s *simulationState) authorize(cmd simulationCommand, now time.Time) error {
	added := false
	for _, p := range demoload.FocusProfiles() {
		if p.ID != cmd.Provider && !(cmd.Provider == "all" && cmd.Action == "connect") {
			continue
		}
		prev, exists := s.Sources[p.ID]
		if cmd.Action == "retry" {
			if !exists || !prev.held() {
				return errSimulation
			}
		} else if exists {
			continue
		}
		access := sampleIdentity(p, cmd.Action)
		src := simulationSource{Access: access, Status: access.check(p)}
		if src.Status == "" {
			src.Status = "running"
			src.Next = now.Unix()
		}
		s.Sources[p.ID] = src
		added = true
	}
	if !added {
		return errSimulation
	}
	return nil
}
