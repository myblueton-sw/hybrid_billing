package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"runtime/debug"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/plugins"
)

const (
	engineSchema           = "hb_evidence_engine_v1"
	pluginRestrictedReason = "plugin_vulnerable"
)

var errEngineUnknown = errors.New("the running build carries no build information")

type engineSetting struct {
	Key, Value string
}

type engineValue struct {
	Schema   string
	Path     string
	Version  string
	Go       string
	Settings []engineSetting
}

func engineDescriptor() ([]byte, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil, errEngineUnknown
	}
	value := engineValue{Schema: engineSchema, Path: info.Main.Path, Version: info.Main.Version, Go: info.GoVersion, Settings: []engineSetting{}}
	for _, setting := range info.Settings {
		value.Settings = append(value.Settings, engineSetting{setting.Key, setting.Value})
	}
	return json.Marshal(value)
}

type chargeRater struct {
	version    string
	digest     string
	chunk      int
	candidates *chargeCandidates
}

func newChargeRater(chunk int) (chargeRater, []byte, error) {
	descriptor, err := engineDescriptor()
	if err != nil {
		return chargeRater{}, nil, err
	}
	if chunk < 1 {
		return chargeRater{}, nil, errCandidateInvalid
	}
	digest := evidencelink.Digest(descriptor)
	return chargeRater{version: "build-" + digest[:32], digest: digest, chunk: chunk}, descriptor, nil
}

func (c chargeRater) Engine() (string, string) { return c.version, c.digest }

func (c chargeRater) Plan(result []byte) (evidencelink.Plan, error) {
	var envelope chargeEnvelope
	if err := json.Unmarshal(result, &envelope); err != nil {
		return evidencelink.Plan{}, err
	}
	plan := evidencelink.Plan{ChunkRows: c.chunk}
	origin := envelope.Input.Normalized
	if origin.WindowFrom == "" && origin.WindowTo == "" {
		return plan, nil
	}
	from, e1 := time.Parse(time.RFC3339Nano, origin.WindowFrom)
	to, e2 := time.Parse(time.RFC3339Nano, origin.WindowTo)
	if e1 != nil || e2 != nil {
		return evidencelink.Plan{}, errCandidateInvalid
	}
	plan.Window = &normalize.Window{From: from, To: to}
	return plan, nil
}

func (c chargeRater) Rate(result []byte, rows []normalize.OutRow, bound evidencelink.Bound) ([]byte, error) {
	var envelope chargeEnvelope
	if err := json.Unmarshal(result, &envelope); err != nil {
		return nil, err
	}
	labelled := envelope.Schema == chargeFormulaSchema || len(envelope.Input.Formulas) > 0 || envelope.Schema == chargeFXSchema || envelope.Input.FX != nil || envelope.Schema == chargeBillingSchema || candidateSchema(envelope.Input) == chargeBillingSchema
	if (envelope.Input.FX == nil) != (envelope.FXResult == nil) || labelled && envelope.Schema != candidateSchema(envelope.Input) {
		return nil, errCandidateInvalid
	}
	profile, err := evidencelink.EncodeProfile(envelope.Input.Profile)
	if err != nil || !bytes.Equal(profile, bound.Profile) {
		return nil, evidencelink.ErrProfileDiffer
	}
	pricing := envelope.Input.Normalized.Pricing
	if pricing == nil || !reflect.DeepEqual(pricing.Proposal.Spec.Policy, envelope.Input.Policy) || !reflect.DeepEqual(pricing.Proposal.Spec.Profile, envelope.Input.Profile) {
		return nil, evidencelink.ErrPolicyDiffer
	}
	rule, err := financialEvidenceBytes("rule", *pricing)
	if err != nil || !bytes.Equal(rule, bound.Rule) {
		return nil, evidencelink.ErrPolicyDiffer
	}
	origin := envelope.Input.Normalized.Rows
	if len(origin) != len(rows) {
		return nil, evidencelink.ErrRowsDiffer
	}
	for index, row := range rows {
		digest, err := normalizedDigest(row)
		if err != nil {
			return nil, err
		}
		held := origin[index]
		if held.Key != row.Key || held.Chunk != row.Chunk || held.Position != row.Position || held.Digest != digest {
			return nil, evidencelink.ErrRowsDiffer
		}
	}
	var formulas candidateFormulas
	if c.candidates != nil {
		formulas = c.candidates.formulas
	}
	rated, err := rateCandidateInput(envelope.Input, formulas)
	if err != nil {
		return nil, err
	}
	var converted *fxCaptureResult
	if envelope.Input.FX != nil {
		if c.candidates == nil || c.candidates.fx == nil {
			return nil, errCandidateInvalid
		}
		if converted, err = c.candidates.fx.recorded(envelope.Input, rated); err != nil {
			return nil, err
		}
	}
	return json.Marshal(chargeEnvelope{Schema: envelope.Schema, Input: envelope.Input, Result: rated, FXResult: converted})
}

type evidenceRestrictions interface {
	Restrict(kind evidence.Kind, version, reason string) error
}

type pluginEvidenceBridge struct {
	plugins  *plugins.Registry
	evidence evidenceRestrictions
}

func restrictPluginVersion(e evidenceRestrictions, plugin, version string) error {
	key, err := evidencelink.ModuleVersion(plugin, version)
	if err != nil {
		return err
	}
	return e.Restrict(evidence.Module, key, pluginRestrictedReason)
}

func (b pluginEvidenceBridge) MarkVulnerable(plugin, version, reason string, actor plugins.Actor) (plugins.Mark, error) {
	if err := restrictPluginVersion(b.evidence, plugin, version); err != nil {
		return plugins.Mark{}, err
	}
	return b.plugins.MarkVulnerable(plugin, version, reason, actor)
}

func (b pluginEvidenceBridge) ConfirmMark(target plugins.Target, actor plugins.Actor) (plugins.Mark, error) {
	if target.Kind == plugins.MarkVulnerable {
		if err := restrictPluginVersion(b.evidence, target.Plugin, target.Version); err != nil {
			return plugins.Mark{}, err
		}
	}
	return b.plugins.ConfirmMark(target, actor)
}

func syncPluginRestrictions(registry *plugins.Registry, records []*pluginRecord, e evidenceRestrictions) error {
	for _, record := range records {
		for _, number := range record.versions {
			view, err := registry.Version(record.id, number)
			if err != nil {
				return err
			}
			if view.Vulnerable == nil {
				continue
			}
			if err := restrictPluginVersion(e, record.id, number); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b pluginEvidenceBridge) Isolated(workspace string) bool {
	view, err := b.plugins.Workspace(workspace)
	return err == nil && view.Verification
}
