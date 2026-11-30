package server

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"

	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

const (
	endpointPush      = "sources.push"
	verificationTrust = "trust_signed"
	verificationNone  = "not_connected"
)

var errNotConnected = errors.New("the workspace has no approved source connection")

type trustVerifier struct {
	registry *trust.Registry
}

func (v trustVerifier) admit(in Inbound) (trust.Admission, error) {
	return v.registry.Admit(trust.Presented{Fingerprint: in.PeerFingerprint, Workspace: in.PathWorkspace, Endpoint: in.Endpoint})
}

func (v trustVerifier) verify(admission trust.Admission, in Inbound) (Admitted, error) {
	if err := v.registry.Verify(admission, in.Push); err != nil {
		return Admitted{}, err
	}
	return Admitted{Workspace: admission.Workspace, Connection: admission.Connection, EventIDs: append([]string(nil), in.Push.EventIDs...)}, nil
}

func (v trustVerifier) Verify(in Inbound) (Admitted, error) {
	admission, err := v.admit(in)
	if err != nil {
		return Admitted{}, err
	}
	return v.verify(admission, in)
}

func (trustVerifier) Mode() string { return verificationTrust }

type closedVerifier struct{}

func (closedVerifier) Verify(Inbound) (Admitted, error) { return Admitted{}, errNotConnected }

func (closedVerifier) Mode() string { return verificationNone }

func (s *Server) verifierFor(workspace string) SourceVerifier {
	switch {
	case s.sourceTrust != nil && s.sourceTrust.Active(workspace):
		return trustVerifier{registry: s.sourceTrust}
	case s.cfg.Seed == SeedSample && workspace == SampleWorkspace && s.inbound != nil:
		return s.inbound
	}
	return closedVerifier{}
}

func peerFingerprint(state *tls.ConnectionState) (trust.Fingerprint, bool) {
	if state == nil || len(state.VerifiedChains) == 0 || len(state.VerifiedChains[0]) == 0 || len(state.PeerCertificates) == 0 {
		return trust.Fingerprint{}, false
	}
	leaf := state.VerifiedChains[0][0]
	if !leaf.Equal(state.PeerCertificates[0]) {
		return trust.Fingerprint{}, false
	}
	return trust.Fingerprint(sha256.Sum256(leaf.Raw)), true
}

func SourceTLSConfig(certificate, key, clientCA string) (*tls.Config, error) {
	pair, err := tls.LoadX509KeyPair(certificate, key)
	if err != nil {
		return nil, fmt.Errorf("%w: connector TLS certificate: %w", ErrConfig, err)
	}
	authorities, err := os.ReadFile(clientCA)
	if err != nil {
		return nil, fmt.Errorf("%w: connector client CA: %w", ErrConfig, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(authorities) {
		return nil, fmt.Errorf("%w: connector client CA holds no certificate", ErrConfig)
	}
	return &tls.Config{Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, MinVersion: tls.VersionTLS13}, nil
}
