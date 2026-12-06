package claims

func (r *Registry) WithdrawEligibility(workspace, contract string, number int, author string) (EligibilityView, error) {
	if !validID(workspace) || !validID(contract) || !validID(author) || number < 1 || number > 1000 {
		return EligibilityView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || number > len(s.contracts[contract]) {
		return EligibilityView{}, ErrNotFound
	}
	rev := s.contracts[contract][number-1]
	switch {
	case author != rev.author:
		return EligibilityView{}, ErrRejected
	case rev.withdrawnBy != "":
		return viewEligibility(contract, rev), nil
	case rev.approver != "":
		return EligibilityView{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpEligibilityWithdrawal, At: now, Workspace: workspace, Actor: author, Contract: contract, Number: number}); err != nil {
		return EligibilityView{}, err
	}
	rev.withdrawnBy, rev.withdrawnAt = author, now
	return viewEligibility(contract, rev), nil
}
