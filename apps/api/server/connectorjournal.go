package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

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
	recordSpendReset     = "spend_reset"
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
	resets  []bool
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
		case recordSpend, recordSpendReset:
			var spend journalSpend
			err = strictDecode(entry.Body, &spend)
			if spend.Lineage == "" {
				err = errors.New("a spend without a lineage")
			}
			read.spends = append(read.spends, spend.Lineage)
			read.resets = append(read.resets, entry.Kind == recordSpendReset)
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
	s.vmShares.add(0, vmConnectorUse(read.ops, read.spends))
	s.collector.restore(read.spends, read.resets, journal)
	for _, running := range s.connectors.Running() {
		if err := s.settleAtStart(running); err != nil {
			return false, fmt.Errorf("%w: connector journal: %w", ErrStart, err)
		}
	}
	return false, nil
}

func (s *Server) settleAtStart(running connectors.Running) error {
	view, err := s.connectors.Collection(running.Workspace, running.ID)
	switch {
	case err != nil:
		return err
	case view.Spec.Operation == connectors.FetchVMHistory && view.State == connectors.Interrupted:
		return nil
	case view.Spec.Operation == connectors.FetchVMHistory && view.State == connectors.Collecting:
		return s.connectors.AccessLost(running.Workspace, running.ID, view.Interruption+1, connectors.ProcessRestarted)
	}
	return s.connectors.Abandon(running.Workspace, running.ID, connectors.Restarted)
}

func (c *collector) restore(spends []string, resets []bool, journal *appendjournal.Journal) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for index, lineage := range spends {
		if resets[index] {
			delete(c.used, lineage)
			continue
		}
		c.used[lineage]++
	}
	c.journal = journal
}

func (c *collector) forget(lineages []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, lineage := range lineages {
		if _, known := c.used[lineage]; !known {
			continue
		}
		if c.journal != nil {
			if err := c.journal.Append(recordSpendReset, journalSpend{Lineage: lineage}); err != nil {
				return err
			}
		}
		delete(c.used, lineage)
	}
	return nil
}

func (c *collector) workspaces() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	seen := map[string]bool{}
	found := []string{}
	for lineage := range c.used {
		workspace, _, _ := strings.Cut(lineage, "|")
		if !seen[workspace] {
			seen[workspace] = true
			found = append(found, workspace)
		}
	}
	sort.Strings(found)
	return found
}

func (s *Server) collectionReferenced(workspace, id string) bool {
	return strings.HasPrefix(id, vmDayPrefix) || s.chargeProducer != nil && s.chargeProducer.intake.References(workspace, id)
}

func (s *Server) evictCollections() int {
	retention := time.Duration(s.cfg.Access.ConnectorRetentionDays) * 24 * time.Hour
	evicted, err := s.connectors.Evict(retention, s.collectionReferenced)
	if err != nil {
		s.log.Warn("connector_eviction_failed", "error", err.Error())
		return evicted
	}
	emptied := []string{}
	for _, workspace := range s.collector.workspaces() {
		for _, about := range s.connectors.Emptied(workspace) {
			emptied = append(emptied, lineageOf(about))
		}
	}
	if err := s.collector.forget(emptied); err != nil {
		s.log.Warn("connector_budget_reset_failed", "error", err.Error())
	}
	if evicted > 0 {
		s.log.Info("connector_collections_evicted", "count", evicted)
	}
	return evicted
}
