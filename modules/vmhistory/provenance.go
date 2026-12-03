package vmhistory

import (
	"slices"
	"time"
)

const (
	maxOrigins = 4
	maxRecord  = 999999999
)

type Origin struct {
	Collection string `json:",omitempty"`
	Artifact   string `json:",omitempty"`
	Record     int    `json:",omitempty"`
	Proposal   string `json:",omitempty"`
}

func (o Origin) collected() bool {
	return o.Proposal == "" && validID(o.Collection) && validID(o.Artifact) && o.Record >= 0 && o.Record <= maxRecord
}

func delivered(origins []Origin) (Origin, bool) {
	if len(origins) != 1 || !origins[0].collected() {
		return Origin{}, false
	}
	return origins[0], true
}

func copyOrigins(origins []Origin) []Origin {
	return append([]Origin(nil), origins...)
}

type Standing string

const (
	Effective    Standing = "effective"
	Running      Standing = "collection_running"
	Unavailable  Standing = "dependency_unavailable"
	Superseded   Standing = "collection_superseded"
	NotCountable Standing = "collection_not_countable"
)

var standingOrder = []Standing{Running, Unavailable, Superseded, NotCountable}

type Collections interface {
	Standing(workspaceID, collection string) Standing
}

type UseAnswer string

const (
	UseFree    UseAnswer = "free"
	UseHeld    UseAnswer = "fact_in_use"
	UseUnknown UseAnswer = "dependency_unavailable"
)

type Uses interface {
	InUse(workspaceID, source, asset string, from, to time.Time) UseAnswer
}

type Ports struct {
	Collections   Collections
	Uses          Uses
	Organisations Organisations
}

func (r *Registry) Wire(ports Ports) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ports = ports
}

func (r *Registry) wired() Ports {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ports
}

type judge struct {
	replay    bool
	workspace string
	port      Collections
	seen      map[string]Standing
	found     map[Standing]bool
}

func (r *Registry) judge(workspaceID string) *judge {
	return &judge{replay: r.replaying.Load(), workspace: workspaceID, port: r.wired().Collections, seen: map[string]Standing{}, found: map[Standing]bool{}}
}

func (j *judge) ask(collection string) Standing {
	if held, asked := j.seen[collection]; asked {
		return held
	}
	answer := Unavailable
	if j.port != nil {
		answer = j.port.Standing(j.workspace, collection)
	}
	if answer != Effective && !slices.Contains(standingOrder, answer) {
		answer = Unavailable
	}
	j.seen[collection] = answer
	return answer
}

func (j *judge) of(origins []Origin) Standing {
	answers := map[Standing]bool{}
	for _, origin := range origins {
		if origin.Proposal != "" {
			return Effective
		}
		answer := j.ask(origin.Collection)
		if answer == Effective {
			return Effective
		}
		answers[answer] = true
	}
	if answers[NotCountable] {
		delete(answers, Superseded)
	}
	for _, standing := range standingOrder {
		if answers[standing] {
			return standing
		}
	}
	return NotCountable
}

func (j *judge) note(origins []Origin) {
	if standing := j.of(origins); standing != Effective {
		j.found[standing] = true
	}
}

func (j *judge) reasons() []string {
	var out []string
	for _, standing := range standingOrder {
		if j.found[standing] {
			out = append(out, string(standing))
		}
	}
	return out
}

func (j *judge) fork() *judge {
	return &judge{workspace: j.workspace, port: j.port, seen: j.seen, found: map[Standing]bool{}}
}

func (j *judge) add(origins []Origin, given Origin) ([]Origin, bool) {
	for _, origin := range origins {
		if origin.Proposal == "" && origin.Collection == given.Collection {
			return nil, false
		}
	}
	if !j.replay && j.of(origins) == Effective {
		return nil, false
	}
	out := append(copyOrigins(origins), given)
	if len(out) > maxOrigins {
		out = out[len(out)-maxOrigins:]
	}
	return out, true
}

func proposed(origins []Origin) bool {
	return len(origins) > 0 && origins[0].Proposal != ""
}
