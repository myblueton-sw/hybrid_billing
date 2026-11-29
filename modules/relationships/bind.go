package relationships

import "errors"

type NodeClass uint8

const (
	NodeOther NodeClass = iota
	NodeLegalEntity
	NodeUnit
)

type Node struct {
	Class       NodeClass
	LegalEntity string
	Active      bool
}

type Directory interface {
	Node(id string) Node
}

type Binder interface {
	Directory(workspaceID string) (Directory, error)
}

func unavailable(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, ErrState)
}

func (r *Registry) directory(workspaceID string) (Directory, error) {
	if r.binder == nil {
		return nil, nil
	}
	return r.binder.Directory(workspaceID)
}

func (found *revision) bind(dir Directory, set map[Violation]struct{}) {
	if dir == nil {
		return
	}
	for id, entries := range found.timelines {
		member := dir.Node(id.id)
		flag := func(rule Rule) { set[Violation{Kind: id.kind, Member: id.id, Rule: rule}] = struct{}{} }
		switch id.kind {
		case Hierarchy:
			if member.Class == NodeLegalEntity {
				flag(RuleBinding)
			}
			for _, entry := range entries {
				target := dir.Node(entry.Target)
				switch {
				case target.Class == NodeOther:
					flag(RuleBinding)
				case member.Class == NodeUnit && target.LegalEntity != member.LegalEntity:
					flag(RuleLegalEntity)
				}
			}
		case Payer:
			if member.Class != NodeOther {
				flag(RuleBinding)
			}
			for _, entry := range entries {
				if dir.Node(entry.Target).Class != NodeLegalEntity {
					flag(RuleBinding)
				}
			}
		default:
			if member.Class != NodeOther {
				flag(RuleBinding)
			}
			for _, entry := range entries {
				if dir.Node(entry.Target).Class != NodeOther {
					flag(RuleBinding)
				}
			}
		}
	}
}
