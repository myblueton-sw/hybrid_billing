package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

const (
	endpointFiles          = "sources.files"
	headerMetadata         = "X-Source-Metadata"
	maxFileMetadata        = 16 << 10
	pushCollectionRequired = "collection_required"
	pushProviderMismatch   = "provider_mismatch"
	pushDigestMismatch     = "file_digest_mismatch"
	pushFileRefused        = "file_refused"
	pushFileNotStored      = "file_not_stored"
)

type fileMetadata struct {
	PushID          string            `json:"push_id"`
	FileDigest      string            `json:"file_digest"`
	Provider        string            `json:"provider"`
	Scope           string            `json:"scope"`
	Period          string            `json:"period"`
	Document        string            `json:"document"`
	Revision        uint64            `json:"revision"`
	Sender          string            `json:"sender"`
	Recipient       string            `json:"recipient"`
	OriginalNumber  string            `json:"original_number"`
	StatedTotals    map[string]string `json:"stated_totals"`
	SourceVersion   string            `json:"source_version"`
	MappingTarget   string            `json:"mapping_target"`
	MappingRevision uint64            `json:"mapping_revision"`
	CostField       string            `json:"cost_field"`
	CurrencyField   string            `json:"currency_field"`
	KeyField        string            `json:"key_field"`
	Collection      string            `json:"collection"`
}

type filePushResult struct {
	Workspace  string `json:"workspace"`
	Connection string `json:"connection"`
	Artifact   string `json:"artifact"`
	State      string `json:"state"`
	Rows       string `json:"rows"`
}

func (m fileMetadata) fields() map[string]string {
	totals := ""
	for currency, amount := range m.StatedTotals {
		if totals != "" {
			totals += ","
		}
		totals += currency + "=" + amount
	}
	return map[string]string{"provider": m.Provider, "scope": m.Scope, "period": m.Period, "document": m.Document, "revision": strconv.FormatUint(m.Revision, 10),
		"sender": m.Sender, "recipient": m.Recipient, "original_number": m.OriginalNumber, "stated_totals": totals, "source_version": m.SourceVersion,
		"mapping_target": m.MappingTarget, "mapping_revision": strconv.FormatUint(m.MappingRevision, 10), "cost_field": m.CostField,
		"currency_field": m.CurrencyField, "key_field": m.KeyField, "collection": m.Collection}
}

func readFilePush(r *http.Request) (trust.Push, fileMetadata, string) {
	signed, err := time.Parse(time.RFC3339Nano, r.Header.Get(headerSigned))
	if err != nil {
		return trust.Push{}, fileMetadata{}, pushMalformed
	}
	signature, err := base64.StdEncoding.DecodeString(r.Header.Get(headerSignature))
	if err != nil {
		return trust.Push{}, fileMetadata{}, pushMalformed
	}
	raw, err := base64.StdEncoding.DecodeString(r.Header.Get(headerMetadata))
	if err != nil || len(raw) == 0 || len(raw) > maxFileMetadata {
		return trust.Push{}, fileMetadata{}, pushMalformed
	}
	var meta fileMetadata
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&meta) != nil || !validRequestID(meta.PushID) || len(meta.FileDigest) != 64 {
		return trust.Push{}, fileMetadata{}, pushMalformed
	}
	return trust.Push{EventIDs: []string{meta.PushID}, KeyVersion: r.Header.Get(headerKey), Signed: signed, Body: raw, Signature: signature}, meta, ""
}

func (s *Server) fileBinding(admission trust.Admission, meta fileMetadata) (connectors.Binding, string) {
	bindings, err := s.connectors.BindingsOfTrust(admission.Workspace, admission.Connection)
	if err != nil {
		return connectors.Binding{}, pushUnavailable
	}
	start, err := time.Parse(intakePeriod, meta.Period)
	if err != nil {
		return connectors.Binding{}, pushMalformed
	}
	code := pushTenantMismatch
	for _, candidate := range bindings {
		stated := candidate.Binding
		if stated.Provider != meta.Provider {
			code = pushProviderMismatch
			continue
		}
		err := s.connectors.FitsData(admission.Workspace, stated.Connection, meta.Scope, start, start.AddDate(0, 1, 0))
		var refusal connectors.Refusal
		if errors.As(err, &refusal) {
			code = refusal.Reason
		}
		if err == nil {
			return stated, ""
		}
	}
	return connectors.Binding{}, code
}

func (s *Server) sourceFilePush(w http.ResponseWriter, r *http.Request) {
	workspace := r.PathValue("workspace")
	fingerprint, ok := peerFingerprint(r.TLS)
	if !ok {
		refusePush(w, http.StatusUnauthorized, pushNoCertificate)
		return
	}
	verifier, trusted := s.verifierFor(workspace).(trustVerifier)
	if !trusted {
		code := pushNotConnected
		if workspace == SampleWorkspace && s.cfg.Seed == SeedSample {
			code = pushStandIn
		}
		refusePush(w, http.StatusForbidden, code)
		return
	}
	push, meta, problem := readFilePush(r)
	if problem != "" {
		refusePush(w, http.StatusBadRequest, problem)
		return
	}
	p := s.chargeProducer
	if p == nil {
		refusePush(w, http.StatusServiceUnavailable, pushUnavailable)
		return
	}
	if r.ContentLength > p.files.Limit() {
		refusePush(w, http.StatusRequestEntityTooLarge, pushTooLarge)
		return
	}
	in := Inbound{PathWorkspace: workspace, Endpoint: endpointFiles, PeerFingerprint: fingerprint, Push: push}
	admission, err := verifier.admit(in)
	if err != nil {
		status, code := pushRefusalStatus(err)
		refusePush(w, status, code)
		return
	}
	if meta.Collection == "" {
		refusePush(w, http.StatusUnprocessableEntity, pushCollectionRequired)
		return
	}
	binding, problem := s.fileBinding(admission, meta)
	switch {
	case problem == pushMalformed:
		refusePush(w, http.StatusBadRequest, problem)
		return
	case problem != "":
		refusePush(w, http.StatusForbidden, problem)
		return
	case !s.pushPermitted(binding):
		refusePush(w, http.StatusForbidden, collectNotPermit)
		return
	}
	fields := meta.fields()
	expect, ok := s.mappingExpect(func(name string) string { return fields[name] })
	if !ok {
		refusePush(w, http.StatusUnprocessableEntity, pushMalformed)
		return
	}
	admitted, err := verifier.verify(admission, in)
	if err != nil {
		status, code := pushRefusalStatus(err)
		refusePush(w, status, code)
		return
	}
	held, err := p.checkFile(admitted.Workspace, meta.PushID, r.Body, expect)
	var refusal sourceRefusal
	switch {
	case asRefusal(err, &refusal):
		refusePush(w, http.StatusUnprocessableEntity, pushFileRefused)
		return
	case err != nil:
		refusePush(w, http.StatusServiceUnavailable, pushUnavailable)
		return
	}
	defer held.Wipe()
	if held.Result().Digest != meta.FileDigest {
		refusePush(w, http.StatusUnprocessableEntity, pushDigestMismatch)
		return
	}
	s.domain.Lock()
	if s.checkpoint != nil && (s.checkpoint.failed.Load() || s.demoLoad.view().State == demoLoadRunning) {
		s.domain.Unlock()
		refusePush(w, http.StatusServiceUnavailable, pushUnavailable)
		return
	}
	stored, err := s.storeChecked(admitted.Workspace, intake.Actor{ID: admission.Connection, Kind: intake.Connection}, fields, held)
	if err == nil {
		s.counter++
	}
	s.domain.Unlock()
	if err != nil {
		s.log.Warn("source_file_push_refused", "workspace", admitted.Workspace, "connection", admission.Connection, "push", meta.PushID)
		refusePush(w, http.StatusUnprocessableEntity, pushFileNotStored)
		return
	}
	s.log.Info("source_file_pushed", "workspace", admitted.Workspace, "connection", admission.Connection, "artifact", stored["artifact"], "state", stored["state"])
	writeJSON(w, http.StatusOK, "", filePushResult{Workspace: admitted.Workspace, Connection: binding.Connection, Artifact: stored["artifact"], State: stored["state"], Rows: stored["rows"]})
}
