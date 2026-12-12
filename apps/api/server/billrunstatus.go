package server

const (
	billRunHeld          = "held"
	billRunWaived        = "waived"
	billRunInvoiced      = "invoiced"
	billRunApproved      = "approved"
	billRunInReview      = "in_review"
	billRunCalculated    = "calculated"
	billRunNotCalculated = "not_calculated"

	billRunNoRun  = "no_bill_run"
	billRunOpen   = "open"
	billRunClosed = "closed"

	billRunApprovalApproved = "approved"
	billRunApprovalPending  = "pending"
	billRunApprovalNone     = "none"

	blockerApprovalRejected  = "approval_rejected"
	blockerChangedAfterCalc  = "changed_after_calculation"
	blockerNoCustomers       = "no_customers_in_scope"
	blockerChangedAfterClose = "changed_after_close"
	blockerLateAfterClose    = "late_usage_after_close"
	blockerApprovalStale     = "approval_stale"
	blockerApprovalNotRecord = "closing_approval_not_recorded"
)

var billRunRowStatuses = []string{billRunNotCalculated, billRunHeld, billRunCalculated, billRunInReview, billRunApproved, billRunWaived, billRunInvoiced}

var billRunRank = map[string]int{billRunNotCalculated: 0, billRunHeld: 0, billRunCalculated: 1, billRunInReview: 2, billRunApproved: 3, billRunWaived: 3, billRunInvoiced: 3}

var billRunRunByRank = []string{billRunOpen, billRunCalculated, billRunInReview, billRunApproved}

type billRunHeldRead struct {
	Stage  string `json:"stage"`
	Reason string `json:"reason"`
}

type billRunApprovalFact struct {
	state    string
	rejected bool
	stale    bool
}

type billRunFacts struct {
	held        *billRunHeldRead
	waived      bool
	approveOpen bool
	invoiced    bool
	current     []billRunApprovalFact
	stale       bool
}

func billRunRowStatus(f billRunFacts) (string, []string) {
	blockers := []string{}
	approved, review, rejected, stale := len(f.current) > 0, len(f.current) > 0, false, false
	for _, c := range f.current {
		if c.state != billRunApprovalApproved {
			approved = false
		}
		if c.state == billRunApprovalNone {
			review = false
			rejected = rejected || c.rejected
			stale = stale || c.stale
		}
	}
	if rejected {
		blockers = append(blockers, blockerApprovalRejected)
	}
	if stale {
		blockers = append(blockers, blockerApprovalStale)
	}
	if len(f.current) == 0 && f.stale {
		blockers = append(blockers, blockerChangedAfterCalc)
	}
	switch {
	case f.held != nil:
		return billRunHeld, blockers
	case f.waived:
		return billRunWaived, blockers
	case f.invoiced:
		return billRunInvoiced, blockers
	case approved:
		if f.approveOpen {
			blockers = append(blockers, blockerApprovalNotRecord)
		}
		return billRunApproved, blockers
	case review:
		return billRunInReview, blockers
	case len(f.current) > 0:
		return billRunCalculated, blockers
	}
	return billRunNotCalculated, blockers
}

func billRunRunStatus(cycle, closed bool, rows []string) string {
	switch {
	case !cycle:
		return billRunNoRun
	case closed:
		return billRunClosed
	case len(rows) == 0:
		return billRunOpen
	}
	lowest := len(billRunRunByRank) - 1
	for _, row := range rows {
		lowest = min(lowest, billRunRank[row])
	}
	return billRunRunByRank[lowest]
}
