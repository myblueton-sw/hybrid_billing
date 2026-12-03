package energyuse

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

const (
	OpSettings = "settings"
	OpTake     = "take"
	OpRelease  = "release"

	RecordFrame = 200
)

type Settings struct {
	Limits       Limits `json:"limits"`
	JournalBytes int64  `json:"journal_bytes,omitempty"`
}

func (s Settings) valid() bool { return s.Limits.valid() && s.JournalBytes > 0 }

type Op struct {
	Kind      string    `json:"kind,omitempty"`
	At        time.Time `json:"at,omitempty"`
	Workspace string    `json:"workspace,omitempty"`
	ID        string    `json:"id,omitempty"`
	Actor     string    `json:"actor,omitempty"`
	Settings  *Settings `json:"settings,omitempty"`
	Use       *Use      `json:"use,omitempty"`
}

type Recorder interface {
	Record(op Op) error
	Size() int64
}

type recorderBox struct{ recorder Recorder }

func sizeOf(op Op) (int64, error) {
	data, err := json.Marshal(op)
	if err != nil {
		return 0, ErrInvalid
	}
	return int64(len(data)) + RecordFrame, nil
}

func (l *Ledger) recording() Recorder {
	box := l.recorder.Load()
	if l.replaying.Load() || box == nil {
		return nil
	}
	return box.recorder
}

func (l *Ledger) commit(op Op) error {
	recorder := l.recording()
	if recorder == nil {
		return nil
	}
	size, err := sizeOf(op)
	if err != nil {
		return err
	}
	l.mu.Lock()
	if l.total+size > l.settings.JournalBytes {
		l.mu.Unlock()
		return ErrCapacity
	}
	l.total += size
	l.mu.Unlock()
	if recorder.Record(op) != nil {
		l.failed.Store(true)
		return ErrJournal
	}
	return nil
}

func (l *Ledger) fresh() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.books) == 0 && l.recorder.Load() == nil && l.settings == Settings{}
}

func (l *Ledger) halt(format string, args ...any) error {
	l.replaying.Store(false)
	l.failed.Store(true)
	return fmt.Errorf("%w: %s", ErrJournal, fmt.Sprintf(format, args...))
}

func (l *Ledger) replay(op Op) error {
	if !validID(op.Workspace) || !validID(op.ID) || !validID(op.Actor) || op.Settings != nil {
		return ErrInvalid
	}
	switch op.Kind {
	case OpTake:
		if op.Use == nil {
			return ErrInvalid
		}
		use, formed := op.Use.canonical()
		if !formed || use != *op.Use {
			return ErrInvalid
		}
		held, unlock, err := l.admit(op.Workspace)
		defer unlock()
		switch {
		case err != nil:
			return err
		case op.ID != "use-"+strconv.Itoa(len(held.order)+1):
			return ErrConflict
		case held.active(use.Source, use.Consumer) != nil || held.claimed(use):
			return ErrClaimed
		case len(held.order) >= l.settings.Limits.Uses:
			return ErrLimit
		}
		held.store(op.ID, use, op.Actor, op.At)
		return nil
	case OpRelease:
		if op.Use != nil {
			return ErrInvalid
		}
		held, unlock := l.enter(op.Workspace)
		defer unlock()
		if held == nil || held.uses[op.ID] == nil || held.uses[op.ID].State != Active {
			return ErrNotFound
		}
		use := held.uses[op.ID]
		use.State, use.Releaser, use.Released = Released, op.Actor, op.At
		return nil
	}
	return ErrInvalid
}

func (l *Ledger) fits(current Settings) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.books) > current.Limits.Workspaces {
		return ErrLimit
	}
	for _, held := range l.books {
		if len(held.order) > current.Limits.Uses {
			return ErrLimit
		}
	}
	return nil
}

func (l *Ledger) Restore(ops []Op, recorder Recorder, current Settings) error {
	if l == nil || !l.built || !current.valid() {
		return ErrInvalid
	}
	if !l.fresh() {
		return ErrConflict
	}
	l.replaying.Store(true)
	var recorded *Settings
	for index, op := range ops {
		if op.At.IsZero() {
			return l.halt("record %d has no time", index+1)
		}
		l.mu.Lock()
		l.replayAt = op.At.UTC()
		l.mu.Unlock()
		if op.Kind == OpSettings {
			if op.Settings == nil || !op.Settings.valid() || op.Workspace != "" || op.ID != "" || op.Actor != "" || op.Use != nil {
				return l.halt("record %d holds settings that are not valid", index+1)
			}
			recorded = op.Settings
			l.mu.Lock()
			l.settings = *op.Settings
			l.mu.Unlock()
			continue
		}
		if recorded == nil {
			return l.halt("record %d comes before any settings", index+1)
		}
		if err := l.replay(op); err != nil {
			return l.halt("record %d (%s) does not replay: %v", index+1, op.Kind, err)
		}
	}
	l.replaying.Store(false)
	if err := l.fits(current); err != nil {
		return l.halt("the current settings do not hold what is stored: %v", err)
	}
	l.mu.Lock()
	l.settings = current
	if recorder != nil {
		l.total = recorder.Size()
	}
	l.mu.Unlock()
	if recorder == nil {
		return nil
	}
	l.recorder.Store(&recorderBox{recorder: recorder})
	if recorded != nil && *recorded == current {
		return nil
	}
	at, _ := l.tick()
	stored := current
	return l.commit(Op{Kind: OpSettings, At: at, Settings: &stored})
}
