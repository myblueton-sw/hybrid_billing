package server

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/relationships"
)

type orgBinder struct{ orgs *organizations.Registry }

type partyDirectory map[string]organizations.Party

func (b orgBinder) Directory(workspaceID string) (relationships.Directory, error) {
	workspace, parties, err := b.orgs.Snapshot(workspaceID)
	switch {
	case errors.Is(err, organizations.ErrNotFound):
		return nil, relationships.ErrNotFound
	case err != nil:
		return nil, err
	case workspace.State != organizations.Active:
		return nil, relationships.ErrState
	}
	return partyDirectory(parties), nil
}

func (d partyDirectory) Node(id string) relationships.Node {
	party, found := d[id]
	if !found {
		return relationships.Node{}
	}
	active := party.State == organizations.Active
	switch party.Kind {
	case organizations.LegalEntity:
		return relationships.Node{Class: relationships.NodeLegalEntity, LegalEntity: party.ID, Active: active}
	case organizations.InternalUnit:
		return relationships.Node{Class: relationships.NodeUnit, LegalEntity: party.ParentID, Active: active && d[party.ParentID].State == organizations.Active}
	}
	return relationships.Node{}
}

func partyLegalEntity(party organizations.Party) string {
	if party.Kind == organizations.InternalUnit {
		return party.ParentID
	}
	return party.ID
}
