package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

const (
	connectorJournalDir  = "connectors"
	connectorJournalName = "journal"
	trustJournalName     = "trust"
	recordConfig         = "config"
	recordOp             = "op"
	recordSpend          = "spend"
)

type journalConfig struct {
	SubjectKey string `json:"subject_key"`
}

type journalSpend struct {
	Lineage string `json:"lineage"`
}

type connectorRecorder struct {
	journal *appendjournal.Journal
}

func (c connectorRecorder) Record(op connectors.Op) error { return c.journal.Append(recordOp, op) }

type trustRecorder struct {
	journal *appendjournal.Journal
}

func (c trustRecorder) Record(op trust.Op) error { return c.journal.Append(recordOp, op) }

type journalContents struct {
	ops     []connectors.Op
	spends  []string
	key     string
	started bool
}

func strictDecode(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(into)
}

func readJournal(entries []appendjournal.Entry) (journalContents, error) {
	read := journalContents{}
	for _, entry := range entries {
		var err error
		switch entry.Kind {
		case recordConfig:
			var config journalConfig
			err = strictDecode(entry.Body, &config)
			read.key = config.SubjectKey
		case recordOp:
			var op connectors.Op
			err = strictDecode(entry.Body, &op)
			read.ops = append(read.ops, op)
			read.started = read.started || op.Kind == connectors.OpStart
		case recordSpend:
			var spend journalSpend
			err = strictDecode(entry.Body, &spend)
			if spend.Lineage == "" {
				err = errors.New("a spend without a lineage")
			}
			read.spends = append(read.spends, spend.Lineage)
		default:
			err = errors.New("an unknown record kind")
		}
		if err != nil {
			return journalContents{}, fmt.Errorf("%w: connector journal record %d: %v", ErrConfig, entry.Seq, err)
		}
	}
	return read, nil
}

func (s *Server) openTrustJournal() error {
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, connectorJournalDir), Name: trustJournalName,
		MaxBytes: int64(s.cfg.Access.ConnectorJournalMiB) * mib})
	if err != nil {
		return fmt.Errorf("%w: trust journal: %w", ErrConfig, err)
	}
	ops := make([]trust.Op, 0, len(entries))
	for _, entry := range entries {
		var op trust.Op
		if entry.Kind != recordOp || strictDecode(entry.Body, &op) != nil {
			journal.Close()
			return fmt.Errorf("%w: trust journal record %d", ErrConfig, entry.Seq)
		}
		ops = append(ops, op)
	}
	if err := s.sourceTrust.Restore(ops, trustRecorder{journal: journal}); err != nil {
		journal.Close()
		return fmt.Errorf("%w: trust journal: %w", ErrConfig, err)
	}
	s.trustJournal = journal
	return nil
}

func (s *Server) openConnectorJournal() (bool, error) {
	if err := s.openTrustJournal(); err != nil {
		return false, err
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, connectorJournalDir), Name: connectorJournalName,
		MaxBytes: int64(s.cfg.Access.ConnectorJournalMiB) * mib})
	if err != nil {
		return false, fmt.Errorf("%w: connector journal: %w", ErrConfig, err)
	}
	read, err := readJournal(entries)
	if err == nil && read.started && read.key != s.cfg.Access.ConnectorSubjectKey {
		err = fmt.Errorf("%w: connector_subject_key changed from %s after collections were recorded", ErrConfig, read.key)
	}
	if err == nil {
		if restoreErr := s.connectors.Restore(read.ops, connectorRecorder{journal: journal}); restoreErr != nil {
			err = fmt.Errorf("%w: connector journal: %w", ErrConfig, restoreErr)
		}
	}
	if err == nil && read.key != s.cfg.Access.ConnectorSubjectKey {
		err = journal.Append(recordConfig, journalConfig{SubjectKey: s.cfg.Access.ConnectorSubjectKey})
	}
	if err != nil {
		journal.Close()
		return false, err
	}
	s.connectorJournal = journal
	s.collector.restore(read.spends, journal)
	for _, running := range s.connectors.Running() {
		if err := s.connectors.Abandon(running.Workspace, running.ID, connectors.Restarted); err != nil {
			return false, fmt.Errorf("%w: connector journal: %w", ErrStart, err)
		}
	}
	return false, nil
}

func (c *collector) restore(spends []string, journal *appendjournal.Journal) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, lineage := range spends {
		c.used[lineage]++
	}
	c.journal = journal
}
