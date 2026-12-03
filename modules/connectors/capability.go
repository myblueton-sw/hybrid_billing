package connectors

func keyOf(c Capability) capKey {
	return capKey{c.Provider, c.Version, c.Operation, c.Kind, c.Condition}
}

func (r *Registry) refusal(stated Capability) error {
	if r.back {
		return Refusal{Reason: ReasonClockBack}
	}
	evidence := stated.Evidence
	switch {
	case stated.State == Verified && !r.config.AllowVerified:
		return Refusal{Reason: ReasonVerificationDisabled}
	case stated.State == Unsupported:
		return nil
	case stated.State == Simulated && r.config.Simulators[stated.Provider] == "":
		return Refusal{Reason: ReasonUnregistered}
	case stated.State == Simulated && evidence.Reference != r.config.Simulators[stated.Provider]:
		return Refusal{Reason: ReasonDigestMismatch}
	case stated.State == Simulated && evidence.Verifier != verifierOf(stated.Provider), stated.State != Simulated && simulatorVerifier(evidence.Verifier):
		return Refusal{Reason: ReasonVerifierMismatch}
	case evidence.CheckedAt.After(r.last):
		return Refusal{Reason: ReasonCheckedLater}
	case !evidence.ValidUntil.After(r.last):
		return Refusal{Reason: ReasonEvidenceExpired}
	case evidence.ValidUntil.Sub(evidence.CheckedAt) > r.config.Validity:
		return Refusal{Reason: ReasonValidityExceeded}
	}
	return nil
}

func (r *Registry) doDeclare(stated Capability) (uint64, error) {
	if !r.enter() || !stated.valid() {
		return 0, ErrInvalid
	}
	stated.Evidence = stated.Evidence.normal()
	if err := r.refusal(stated); err != nil {
		return 0, err
	}
	held := r.capabilities[keyOf(stated)]
	switch {
	case held == nil && len(r.capabilities) >= r.limits.Capabilities:
		return 0, ErrLimit
	case held == nil:
		r.capabilities[keyOf(stated)] = &capability{stated: stated, revision: 1, at: r.last}
		return 1, nil
	case held.stated != stated:
		held.stated, held.at = stated, r.last
		held.revision++
	}
	return held.revision, nil
}

func (r *Registry) permit(key capKey) Permission {
	held := r.capabilities[key]
	if held == nil {
		return Permission{Answer: Unknown}
	}
	answer := map[Support]Answer{Simulated: AnswerSimulated, Limited: AnswerLimited, Unsupported: AnswerUnsupported}[held.stated.State]
	switch {
	case held.stated.State == Verified && r.config.AllowVerified:
		answer = Allowed
	case held.stated.State == Verified:
		answer = Unknown
	}
	if held.stated.State != Unsupported && !r.last.Before(held.stated.Evidence.ValidUntil) {
		answer = Expired
	}
	return Permission{Answer: answer, Reason: held.stated.Reason, Alternative: held.stated.Alternative, Revision: held.revision}
}

func (r *Registry) Permit(provider, version string, operation Operation, kind Kind, condition Condition) (Permission, error) {
	defer r.leave()
	if !r.enter() || !validID(provider) || !validID(version) || !paired(operation, kind) || !condition.valid() {
		return Permission{}, ErrInvalid
	}
	return r.permit(capKey{provider, version, operation, kind, condition}), nil
}

func (c *collection) key() capKey {
	return capKey{c.provider, c.spec.Version, c.spec.Operation, c.spec.Kind, c.condition}
}

func (r *Registry) permitted(c *collection) bool {
	answer := r.permit(c.key())
	if answer.Revision != c.capability {
		return false
	}
	switch answer.Answer {
	case Allowed:
		return c.about.Mode == ModeProvider
	case AnswerSimulated:
		digest, registered := r.config.Simulators[c.provider]
		return c.about.Mode == ModeSynthetic && registered && digest == c.evidence
	}
	return false
}
