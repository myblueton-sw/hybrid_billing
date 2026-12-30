package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

const simulationMax = 8 << 20
const simulationInterval = 10 * time.Second

type simulationSource struct {
	cents    int
	Access   *sampleAccess `json:",omitempty"`
	Status   string
	Next     int64
	Needed   int
	Receipts []demoload.DemoDelivery
}

type simulationState struct {
	Version   int
	Workspace string
	Revision  int
	Limit     int
	Auto      bool
	Sources   map[string]simulationSource
}
type simulationFile struct {
	State simulationState
	Check [32]byte
}
type focusSimulation struct {
	pollInputs func() ([]scheduledInput, error)
	inputs     func() ([]scheduledInput, error)
	fixtures   *focusSimulation
	ledgers    [2]*sampleLedger
	nextPoll   time.Time
	background bool
	mu         sync.Mutex
	cycle      *demoCycle
	file       string
	state      simulationState
	failure    error
}
type simulationCommand struct {
	Action   string
	Provider string
	Revision int
	Limit    int
	Auto     *bool
}

var errSimulation = errors.New("invalid demo collection")
var errSimulationConflict = errors.New("demo state changed")

func simulationBytes(source simulationSource) int {
	size := 0
	for _, r := range source.Receipts {
		for _, p := range r.Parts {
			size += len(p)
		}
	}
	return size
}
func (s simulationState) used() int {
	n := 0
	for _, src := range s.Sources {
		n += simulationBytes(src)
	}
	return n
}

func sourceProfile(id string) (demoload.FocusProfile, bool) {
	for _, p := range demoload.FocusProfiles() {
		if p.ID == id {
			return p, true
		}
	}
	return demoload.FocusProfile{}, false
}

func (s simulationState) valid() bool {
	if s.Version != 1 || s.Workspace != SampleWorkspace || s.Revision < 1 || s.Limit < 8192 || s.Limit > simulationMax || s.Sources == nil || s.used() > s.Limit {
		return false
	}
	for id, src := range s.Sources {
		p, ok := sourceProfile(id)
		if !ok || len(src.Receipts) > demoload.DemoDays {
			return false
		}
		if src.held() {
			if src.Access == nil || src.Access.check(p) != src.Status || len(src.Receipts) != 0 || src.Needed != 0 || src.Next != 0 {
				return false
			}
			continue
		}
		if src.Access == nil {
			src.Access = sampleIdentity(p, "connect")
		}
		if src.Access.check(p) != "" {
			return false
		}
		switch src.Status {
		case "complete":
			if len(src.Receipts) != demoload.DemoDays {
				return false
			}
		case "running", "paused", "blocked", "preparing":
			if len(src.Receipts) == demoload.DemoDays || src.Status == "preparing" && p.Route != "report" {
				return false
			}
		default:
			return false
		}
		if (src.Status == "blocked") != (src.Needed > 0) || (src.Status == "running" || src.Status == "preparing") != (src.Next > 0) {
			return false
		}
		for j, r := range src.Receipts {
			if r.Day != j+1 {
				return false
			}
			if src.apply(p, r) != nil {
				return false
			}
		}
		s.Sources[id] = src
	}
	return true
}

func simulationDigest(s simulationState) [32]byte {
	data, _ := json.Marshal(s)
	return sha256.Sum256(data)
}

func openSimulation(dir string) *focusSimulation {
	m := &focusSimulation{cycle: openCycle(dir), file: filepath.Join(dir, "sample-focus-v1.json"), state: simulationState{1, SampleWorkspace, 1, 4 << 20, false, map[string]simulationSource{}}}
	info, err := os.Lstat(m.file)
	if errors.Is(err, os.ErrNotExist) {
		return m
	}
	m.failure = errSimulation
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2*simulationMax {
		return m
	}
	data, err := os.ReadFile(m.file)
	if err != nil {
		return m
	}
	var saved simulationFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&saved) != nil || dec.Decode(new(any)) != io.EOF || saved.Check != simulationDigest(saved.State) || !saved.State.valid() {
		return m
	}
	m.state = saved.State
	m.failure = nil
	return m
}

func (m *focusSimulation) save(next simulationState) error {
	if m.failure != nil {
		return m.failure
	}
	file, err := os.CreateTemp(filepath.Dir(m.file), ".sample-focus-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(simulationFile{next, simulationDigest(next)})
	if err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(file.Name(), m.file)
	}
	if err != nil {
		return err
	}
	m.state = next
	return nil
}

func (s simulationState) copy() simulationState {
	c := s
	c.Sources = map[string]simulationSource{}
	for id, src := range s.Sources {
		src.Receipts = slices.Clone(src.Receipts)
		c.Sources[id] = src
	}
	return c
}

func (s *simulationState) advance(now time.Time) (bool, error) {
	changed := false
	used := s.used()
	for _, p := range demoload.FocusProfiles() {
		src, ok := s.Sources[p.ID]
		if !ok || src.Next > now.Unix() || src.Status != "running" && src.Status != "preparing" {
			continue
		}
		if src.Access.check(p) != "" {
			return false, errSimulation
		}
		changed = true
		if p.Route == "report" && src.Status != "preparing" {
			src.Status = "preparing"
			src.Next = now.Unix() + 2
			s.Sources[p.ID] = src
			continue
		}
		d, err := p.Delivery(len(src.Receipts) + 1)
		if err != nil {
			return false, err
		}
		size := 0
		for _, b := range d.Parts {
			size += len(b)
		}
		for s.Auto && used+size > s.Limit && s.Limit < simulationMax {
			s.Limit = min(simulationMax, s.Limit*2)
		}
		if used+size > s.Limit {
			src.Status = "blocked"
			src.Needed = size
			src.Next = 0
		} else {
			if err = src.apply(p, d); err != nil {
				return false, err
			}
			used += size
			src.Receipts = append(src.Receipts, d)
			src.Status = "running"
			src.Needed = 0
			src.Next = now.Add(simulationInterval).Unix()
			if len(src.Receipts) == demoload.DemoDays {
				src.Status = "complete"
				src.Next = 0
			}
		}
		s.Sources[p.ID] = src
	}
	return changed, nil
}

func (m *focusSimulation) tick(now time.Time) {
	if now.IsZero() {
		return
	}
	m.mu.Lock()
	if !now.Before(m.nextPoll) {
		m.nextPoll = now.Add(time.Minute)
		if m.background {
			m.mu.Unlock()
			for i := range m.ledgers {
				m.refreshLedger(i, now)
			}
			m.mu.Lock()
			m.nextPoll = now.Add(time.Minute)
			if m.ledgers[0].failure != nil {
				m.nextPoll = now.Add(5 * time.Second)
			}
		} else {
			for i := range m.ledgers {
				m.pollLedger(i, now)
			}
		}
	}
	if m.cycle != nil && m.failure == nil {
		m.cycle.failure = m.cycle.tick(now)
	}
	defer m.mu.Unlock()
	if m.failure != nil {
		return
	}
	next := m.state.copy()
	changed, err := next.advance(now)
	if err == nil && changed {
		err = m.save(next)
	}
	if err != nil {
		m.failure = err
	}
}

func (m *focusSimulation) change(cmd simulationCommand, now time.Time) error {
	if m.state.Revision != cmd.Revision {
		return errSimulationConflict
	}
	next := m.state.copy()
	if cmd.Action != "capacity" && (cmd.Limit != 0 || cmd.Auto != nil) {
		return errSimulation
	}
	switch cmd.Action {
	case "capacity":
		if cmd.Provider != "" || cmd.Auto == nil || cmd.Limit < max(8192, next.used()) || cmd.Limit > simulationMax {
			return errSimulation
		}
		next.Limit, next.Auto = cmd.Limit, *cmd.Auto
		for id, src := range next.Sources {
			if src.Status == "blocked" {
				src.Status = "running"
				src.Needed = 0
				src.Next = now.Unix()
				next.Sources[id] = src
			}
		}
	case "connect", "missingIdentity", "missingGrant", "missingDelivery", "retry":
		if err := next.authorize(cmd, now); err != nil {
			return err
		}
	case "pause", "resume":
		src, ok := next.Sources[cmd.Provider]
		if !ok || src.held() || src.Status == "complete" || (src.Status == "paused") != (cmd.Action == "resume") {
			return errSimulation
		}
		src.Status = "paused"
		src.Next = 0
		src.Needed = 0
		if cmd.Action == "resume" {
			src.Status = "running"
			src.Next = now.Unix()
		}
		next.Sources[cmd.Provider] = src
	default:
		return errSimulation
	}
	next.Revision++
	if _, err := next.advance(now); err != nil {
		return err
	}
	return m.save(next)
}
