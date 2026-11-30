package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

const (
	headerKey       = "X-Source-Key"
	headerSigned    = "X-Source-Signed"
	headerSignature = "X-Source-Signature"

	pushNoCertificate  = "client_certificate_required"
	pushStandIn        = "stand_in_refused"
	pushNotConnected   = "not_connected"
	pushMalformed      = "malformed_push"
	pushTooLarge       = "push_too_large"
	pushTenantMismatch = "tenant_mismatch"
	pushUnavailable    = "unavailable"
)

type pushBody struct {
	Envelopes []sourceenvelope.Envelope
}

type pushResult struct {
	Workspace  string `json:"workspace"`
	Connection string `json:"connection"`
	Stored     int    `json:"stored"`
	Duplicates int    `json:"duplicates"`
	Refused    int    `json:"refused"`
}

type pushError struct {
	Code string `json:"code"`
}

func (s *Server) SourceHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/sources/{workspace}/push", s.sourcePush)
	mux.HandleFunc("POST /api/v1/sources/{workspace}/files", s.sourceFilePush)
	return mux
}

func refusePush(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, "", pushError{Code: code})
}

func readPush(r *http.Request) (trust.Push, pushBody, string) {
	signed, err := time.Parse(time.RFC3339Nano, r.Header.Get(headerSigned))
	if err != nil {
		return trust.Push{}, pushBody{}, pushMalformed
	}
	signature, err := base64.StdEncoding.DecodeString(r.Header.Get(headerSignature))
	if err != nil {
		return trust.Push{}, pushBody{}, pushMalformed
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, trustBody+1))
	if err != nil {
		return trust.Push{}, pushBody{}, pushMalformed
	}
	if len(raw) > trustBody {
		return trust.Push{}, pushBody{}, pushTooLarge
	}
	var body pushBody
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || len(body.Envelopes) == 0 {
		return trust.Push{}, pushBody{}, pushMalformed
	}
	ids := make([]string, 0, len(body.Envelopes))
	for _, envelope := range body.Envelopes {
		if envelope.SourceEventID == "" || slices.Contains(ids, envelope.SourceEventID) {
			return trust.Push{}, pushBody{}, pushMalformed
		}
		ids = append(ids, envelope.SourceEventID)
	}
	return trust.Push{EventIDs: ids, KeyVersion: r.Header.Get(headerKey), Signed: signed, Body: raw, Signature: signature}, body, ""
}

func (s *Server) pushBinding(admission trust.Admission, body pushBody) (connectors.Binding, string) {
	bindings, err := s.connectors.BindingsOfTrust(admission.Workspace, admission.Connection)
	if err != nil {
		return connectors.Binding{}, pushUnavailable
	}
	code := pushTenantMismatch
	for _, candidate := range bindings {
		stated := candidate.Binding
		source := connectors.EnvelopeSource(stated.Provider, stated.SourceAccount)
		fits := true
		for _, envelope := range body.Envelopes {
			if envelope.Workspace != admission.Workspace || envelope.SourceID != source {
				fits = false
				break
			}
			start, startErr := time.Parse(time.RFC3339Nano, envelope.PeriodStart)
			end, endErr := time.Parse(time.RFC3339Nano, envelope.PeriodEnd)
			if startErr != nil || endErr != nil {
				return connectors.Binding{}, pushMalformed
			}
			var refusal connectors.Refusal
			err := s.connectors.FitsData(admission.Workspace, stated.Connection, envelope.Scope, start, end)
			if errors.As(err, &refusal) && refusal.Reason == connectors.ReasonOutsideRelationship {
				code = refusal.Reason
			}
			fits = fits && err == nil
		}
		if fits {
			return stated, ""
		}
	}
	return connectors.Binding{}, code
}

func (s *Server) pushPermitted(binding connectors.Binding) bool {
	permit, err := s.connectors.Permit(binding.Provider, endpointPush, connectors.FetchCosts, connectors.ProviderOriginal, binding.Condition)
	return err == nil && (permit.Answer == connectors.AnswerSimulated || permit.Answer == connectors.Allowed)
}

func pushRefusalStatus(err error) (int, string) {
	var refusal trust.Refusal
	switch {
	case errors.As(err, &refusal) && (refusal.Reason == trust.ReasonAlreadyAccepted || refusal.Reason == trust.ReasonDuplicate):
		return http.StatusConflict, refusal.Reason
	case errors.As(err, &refusal):
		return http.StatusForbidden, refusal.Reason
	case errors.Is(err, trust.ErrInvalid):
		return http.StatusBadRequest, pushMalformed
	case errors.Is(err, trust.ErrNotFound):
		return http.StatusForbidden, pushNotConnected
	}
	return http.StatusServiceUnavailable, pushUnavailable
}

func (s *Server) sourcePush(w http.ResponseWriter, r *http.Request) {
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
	push, body, problem := readPush(r)
	switch problem {
	case pushTooLarge:
		refusePush(w, http.StatusRequestEntityTooLarge, problem)
		return
	case pushMalformed:
		refusePush(w, http.StatusBadRequest, problem)
		return
	}
	in := Inbound{PathWorkspace: workspace, Endpoint: endpointPush, PeerFingerprint: fingerprint, Push: push}
	admission, err := verifier.admit(in)
	if err != nil {
		status, code := pushRefusalStatus(err)
		refusePush(w, status, code)
		return
	}
	binding, problem := s.pushBinding(admission, body)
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
	admitted, err := verifier.verify(admission, in)
	if err != nil {
		status, code := pushRefusalStatus(err)
		refusePush(w, status, code)
		return
	}
	result := pushResult{Workspace: admitted.Workspace, Connection: binding.Connection}
	source := connectors.EnvelopeSource(binding.Provider, binding.SourceAccount)
	for _, envelope := range body.Envelopes {
		sink := sourceenvelope.Connection{ID: binding.Connection, Workspace: admitted.Workspace, Source: source, Scopes: []string{envelope.Scope}}
		got, err := s.envelopes.Submit(sink, envelope)
		switch {
		case err == nil && got.Decision == sourceenvelope.DecisionStored:
			result.Stored++
		case err == nil:
			result.Duplicates++
		default:
			result.Refused++
		}
	}
	writeJSON(w, http.StatusOK, "", result)
}
