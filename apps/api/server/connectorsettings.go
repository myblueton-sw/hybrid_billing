package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
	"github.com/myblueton-sw/hybrid_billing/modules/vcentersim"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	connectorPartBytes = 16 << 30
	connectorPartRows  = 100_000_000
	envelopeWorkspaces = 1000
	envelopeSources    = 1000
	envelopeCount      = 10_000_000
	envelopeCorrected  = 1_000_000
	trustWorkspaces    = 1000
	trustConnections   = 100
	trustRetired       = 100000
	trustEndpoints     = 4
	trustKeys          = 4
	trustDestinations  = 100
	trustEvents        = 100000
	trustItems         = 1000
	trustQuarantine    = 10000
	trustAllowlist     = 4
	trustRedirects     = 3
	trustBody          = 16 << 20
)

var (
	simulatorDigest = sourcesim.Fixture
	vcenterDigest   = vcentersim.Fixture
)

var connectorSettings = []AccessSetting{
	{"connector_calls_per_minute", "connector-calls-per-minute", "calls per provider and workspace", 60, 1, 6000, func(s *AccessSettings) *int { return &s.ConnectorCallsPerMinute }},
	{"connector_concurrency", "connector-concurrency", "concurrent calls per provider and workspace", 2, 1, 64, func(s *AccessSettings) *int { return &s.ConnectorConcurrency }},
	{"connector_collection_call_budget", "connector-collection-call-budget", "calls per collection lineage", 10000, 10, 1000000, func(s *AccessSettings) *int { return &s.ConnectorCallBudget }},
	{"connector_max_wait_seconds", "connector-max-wait-seconds", "seconds", 900, 1, 86400, func(s *AccessSettings) *int { return &s.ConnectorMaxWaitSeconds }},
	{"connector_evidence_validity_days", "connector-evidence-validity-days", "days", 90, 1, 3650, func(s *AccessSettings) *int { return &s.ConnectorEvidenceDays }},
	{"connector_validate_attempts", "connector-validate-attempts", "attempts per configuration hash per day", 3, connectors.MinValidateAttempts, connectors.MaxValidateAttempts, func(s *AccessSettings) *int { return &s.ConnectorValidateAttempts }},
	{"connector_capabilities", "connector-capabilities", "capabilities", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.ConnectorCapabilities }},
	{"connector_collections", "connector-collections", "collections per workspace", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.ConnectorCollections }},
	{"connector_parts", "connector-parts", "parts per collection", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.ConnectorParts }},
	{"connector_pages", "connector-pages", "pages per collection", 100000, 1, 10000000, func(s *AccessSettings) *int { return &s.ConnectorPages }},
	{"connector_push_skew_seconds", "connector-push-skew-seconds", "seconds", 300, 1, 3600, func(s *AccessSettings) *int { return &s.ConnectorPushSkewSeconds }},
	{"connector_key_life_days", "connector-key-life-days", "days", 365, 1, 3650, func(s *AccessSettings) *int { return &s.ConnectorKeyLifeDays }},
	{"connector_count_stale", "connector-count-stale", "0 or 1", 0, 0, 1, func(s *AccessSettings) *int { return &s.ConnectorCountStale }},
	{"connector_collection_retention_days", "connector-collection-retention-days", "days", 3650, 30, 36500, func(s *AccessSettings) *int { return &s.ConnectorRetentionDays }},
	{"connector_count_withdrawn", "connector-count-withdrawn", "0 or 1", 0, 0, 1, func(s *AccessSettings) *int { return &s.ConnectorCountWithdrawn }},
	{"connector_journal_max_mib", "connector-journal-max-mib", "MiB", 256, 1, 4096, func(s *AccessSettings) *int { return &s.ConnectorJournalMiB }},
}

func ConnectorSettingList() []AccessSetting {
	return append([]AccessSetting(nil), connectorSettings...)
}

func (s AccessSettings) connectorLimits() connectors.Limits {
	return connectors.Limits{Capabilities: s.ConnectorCapabilities, Collections: s.ConnectorCollections, Parts: s.ConnectorParts, Pages: s.ConnectorPages,
		MaxBytes: connectorPartBytes, MaxRows: connectorPartRows, MaxWait: time.Duration(s.ConnectorMaxWaitSeconds) * time.Second}
}

func (s AccessSettings) connectorConfig() connectors.Config {
	return connectors.Config{Simulators: map[string]string{sourcesim.Provider: simulatorDigest(), vcentersim.Provider: vcenterDigest()}, AllowVerified: false,
		Validity: time.Duration(s.ConnectorEvidenceDays) * 24 * time.Hour, SubjectKey: connectors.SubjectKey(s.ConnectorSubjectKey), ValidateAttempts: s.ConnectorValidateAttempts,
		CountStale: s.ConnectorCountStale == 1, CountWithdrawn: s.ConnectorCountWithdrawn == 1}
}

func (s AccessSettings) collectorLimits() collectorLimits {
	return collectorLimits{perMinute: s.ConnectorCallsPerMinute, concurrency: s.ConnectorConcurrency, budget: s.ConnectorCallBudget,
		maxWait: time.Duration(s.ConnectorMaxWaitSeconds) * time.Second}
}

func (s AccessSettings) trustLimits() trust.Limits {
	return trust.Limits{Workspaces: trustWorkspaces, Connections: trustConnections, Retired: trustRetired, Endpoints: trustEndpoints, Keys: trustKeys,
		Destinations: trustDestinations, Events: trustEvents, Items: trustItems, Quarantine: trustQuarantine, Allowlist: trustAllowlist, Redirects: trustRedirects,
		Body: trustBody, Skew: time.Duration(s.ConnectorPushSkewSeconds) * time.Second, KeyLife: time.Duration(s.ConnectorKeyLifeDays) * 24 * time.Hour}
}

func envelopeProfile() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "connector-envelope", Revision: "1", InputIntegerDigits: 18, InputScale: 9, ResultIntegerDigits: 18, ResultScale: 9, IntermediateDigits: 40}
}

func (s *Server) buildConnectors(settings AccessSettings) error {
	var err error
	if s.sourceTrust, err = trust.NewRegistry(settings.trustLimits(), s.clock); err != nil {
		return err
	}
	config := settings.connectorConfig()
	config.Trust = s.sourceTrust
	if s.connectors, err = connectors.NewRegistry(settings.connectorLimits(), s.clock, config); err != nil {
		return err
	}
	profile, err := decimal.NewProfile(envelopeProfile())
	if err != nil {
		return err
	}
	limits := sourceenvelope.Limits{Workspaces: envelopeWorkspaces, Sources: envelopeSources, Envelopes: envelopeCount, Corrections: envelopeCorrected}
	if s.envelopes, err = sourceenvelope.NewStore(sourceenvelope.Config{Profile: profile, Now: s.clock}, limits); err != nil {
		return err
	}
	simulator, err := sourcesim.New(sourcesim.FaultPlan{})
	if err != nil {
		return err
	}
	s.collector = newCollector(s, settings.collectorLimits(), map[string]connectors.Adapter{sourcesim.Provider: simulator})
	reader, err := vcentersim.New(vcentersim.FaultPlan{}, s.clock)
	if err != nil {
		return err
	}
	s.vmCollector = &vmCollector{s: s, reader: reader}
	return nil
}

const (
	ConnectorKeySource     = string(connectors.KeySource)
	ConnectorKeyConnection = string(connectors.KeyConnection)
)
