package server

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/financialrequestauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/protectedauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/termsauthority"
)

const (
	replayLimit        = "80000"
	replayRequestUser  = "sample-requester"
	replayReviewUser   = "sample-invoice-reviewer"
	replayReviewLogin  = "invoice-reviewer@example.invalid"
	replayVerifyUser   = "sample-verifier"
	replayRequestLogin = "requester@example.invalid"
	replayVerifyLogin  = "verifier@example.invalid"

	demoReason         = "demo user grants"
	demoGrantValidity  = 24 * time.Hour
	demoChargeCurrency = "USD"
	demoChargeLimit    = "50000"
)

var errDemoGrant = errors.New("demo grant refused")

type demoCapability struct {
	domain     string
	capability string
	recipient  string
	proposer   string
	approver   string
}

var demoCapabilities = []demoCapability{
	{"input_authority", inputauthority.Confirm, SampleAdmin2, AdminLogin, Admin3Login},
	{"input_authority", inputauthority.Inspect, SampleAdmin, Admin2Login, Admin3Login},
	{"input_authority", inputauthority.Inspect, SampleAdmin2, AdminLogin, Admin3Login},
	{"input_authority", inputauthority.Inspect, SampleAdmin3, AdminLogin, Admin2Login},
	{"pricing_authority", pricingauthority.Inspect, SampleAdmin, Admin2Login, Admin3Login},
	{"pricing_authority", pricingauthority.Propose, SampleAdmin, Admin2Login, Admin3Login},
	{"pricing_authority", pricingauthority.Use, SampleAdmin, Admin2Login, Admin3Login},
	{"pricing_authority", pricingauthority.Inspect, SampleAdmin2, AdminLogin, Admin3Login},
	{"pricing_authority", pricingauthority.Propose, SampleAdmin2, AdminLogin, Admin3Login},
	{"pricing_authority", pricingauthority.Use, SampleAdmin2, AdminLogin, Admin3Login},
	{"pricing_authority", pricingauthority.Inspect, SampleAdmin3, AdminLogin, Admin2Login},
	{"pricing_authority", pricingauthority.Approve, SampleAdmin3, AdminLogin, Admin2Login},
	{"financial_request_permission", financialrequestauthority.Request, SampleAdmin3, AdminLogin, Admin2Login},
	{"issuance_draft_authority", draftauthority.Inspect, SampleAdmin, Admin2Login, Admin3Login},
	{"issuance_draft_authority", draftauthority.Inspect, SampleAdmin2, AdminLogin, Admin3Login},
	{"issuance_draft_authority", draftauthority.Inspect, SampleAdmin3, AdminLogin, Admin2Login},
}

type demoChargeApprover struct {
	recipient string
	proposer  string
	approver  string
	suffix    string
}

var demoChargeApprovers = []demoChargeApprover{
	{SampleAdmin, Admin2Login, Admin3Login, ""},
	{SampleAdmin2, AdminLogin, Admin3Login, "-2"},
}

func (s *Server) replayAccess() bool {
	return s.demoSignIn() && s.cfg.replay != nil
}

func (s *Server) issuanceDemo() bool  { return s.cfg.DemoIssuance && s.demoSignIn() }
func (s *Server) issuanceRoles() bool { return s.issuanceDemo() || s.replayAccess() }

func (s *Server) issuanceGrantDuration() time.Duration {
	if s.replayAccess() {
		return 48 * time.Hour
	}
	return demoGrantValidity
}

func (s *Server) issuanceWindow(now time.Time) map[string]string {
	return map[string]string{"not_before": now.Format(time.RFC3339Nano), "not_after": now.Add(s.issuanceGrantDuration()).Format(time.RFC3339Nano)}
}

func (s *Server) seedDemoGrants(now time.Time) error {
	if s.cfg.Seed != SeedSample || !s.cfg.DemoGrants {
		return nil
	}
	times := map[string]string{"not_before": now.Format(time.RFC3339Nano), "not_after": now.Add(demoGrantValidity).Format(time.RFC3339Nano)}
	ceilings := map[string]string{}
	for _, c := range demoCapabilities {
		key := c.domain + "/" + c.capability
		if _, ok := ceilings[key]; ok {
			continue
		}
		fields := demoFields(times, c)
		if c.domain == "issuance_draft_authority" {
			fields = demoFields(s.issuanceWindow(now), c)
		}
		approver := Admin2Login
		if s.replayAccess() && c.domain == "input_authority" || s.issuanceDemo() && (c.domain == "input_authority" || c.domain == "pricing_authority" && c.capability != pricingauthority.Approve) {
			approver = Admin3Login
		}
		grant, err := s.demoTwoPerson(AdminLogin, approver, c.domain, "approve", "demo-console-"+c.capability, fields)
		if err != nil {
			return err
		}
		ceilings[key] = grant
	}
	for _, c := range demoCapabilities {
		fields := demoFields(times, c)
		if c.domain == "issuance_draft_authority" {
			fields = demoFields(s.issuanceWindow(now), c)
		}
		fields["recipient"], fields["ceiling"] = c.recipient, ceilings[c.domain+"/"+c.capability]
		if _, err := s.demoTwoPerson(c.proposer, c.approver, c.domain, "approve", "demo-"+c.capability+"-"+c.recipient, fields); err != nil {
			return err
		}
	}
	policy := map[string]string{"policy_revision": "2", "approvals": "1", "validity_hours": "24", "required": "attribution,input,mapping,result,rule"}
	if s.replayAccess() {
		policy["validity_hours"] = "48"
	}
	if _, err := s.demoTwoPerson(AdminLogin, Admin2Login, "financial_policy", "confirm", "demo-charge-policy", policy); err != nil {
		return err
	}
	for _, a := range demoChargeApprovers {
		decision := map[string]string{"recipient": a.recipient, "not_before": times["not_before"], "not_after": times["not_after"]}
		if _, err := s.demoTwoPerson(a.proposer, a.approver, "financial_permission", "approve", "demo-charge-decision"+a.suffix, decision); err != nil {
			return err
		}
		limit := map[string]string{"recipient": a.recipient, "currency": demoChargeCurrency, "limit": demoChargeLimit, "from": now.UTC().Format(time.DateOnly), "to": now.UTC().Add(demoGrantValidity).Format(time.DateOnly)}
		if s.replayAccess() && a.recipient == SampleAdmin {
			limit["limit"] = replayLimit
			limit["to"] = now.UTC().Add(s.issuanceGrantDuration()).Format(time.DateOnly)
		}
		if _, err := s.demoTwoPerson(a.proposer, a.approver, "financial_authority", "confirm", "demo-charge-limit"+a.suffix, limit); err != nil {
			return err
		}
	}
	if s.issuanceRoles() {
		if err := s.seedReplayERPGrants(now, ceilings); err != nil {
			return err
		}
	}
	s.log.Info("demo grants active for sample users", "hours", int(demoGrantValidity/time.Hour))
	return nil
}

func demoFields(times map[string]string, c demoCapability) map[string]string {
	fields := map[string]string{"not_before": times["not_before"], "not_after": times["not_after"]}
	if c.domain != "financial_request_permission" {
		fields["capability"] = c.capability
	}
	return fields
}

func (s *Server) demoTwoPerson(proposer, approver, domain, decide, id string, fields map[string]string) (string, error) {
	propose := "propose"
	if _, ok := fields["ceiling"]; ok {
		propose = "propose_human"
	} else if _, ok := fields["capability"]; ok || domain == "financial_request_permission" || domain == "erp_final_request_permission" {
		propose = "propose_console"
	}
	proposed, err := s.demoRun(proposer, domain+"."+propose, id, fields)
	if err != nil {
		return "", err
	}
	decided, err := s.demoRun(approver, domain+"."+decide, id, map[string]string{"digest": proposed["digest"]})
	if err != nil {
		return "", err
	}
	if decided["state"] != inputauthority.Applied && decided["state"] != approvals.StateConfirmed {
		return "", fmt.Errorf("%w: %s %s %s", errDemoGrant, domain, id, decided["state"])
	}
	return decided["grant"], nil
}

func (s *Server) demoRun(login, command, target string, fields map[string]string) (map[string]string, error) {
	if s.cfg.Seed != SeedSample || !s.cfg.DemoGrants {
		return nil, errDemoGrant
	}
	_, _, verifier, err := s.openSession(LoginTriple(login), s.Workspace(), true)
	if err != nil {
		return nil, err
	}
	defer s.rollbackOpened(verifier, true)
	answer, err := s.identity.Boundary().Access(verifier, s.Workspace())
	if err != nil {
		return nil, err
	}
	values := []commands.Value{}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		values = append(values, commands.Value{Name: name, Value: fields[name]})
	}
	call := commands.Call{Answer: gate.Answer(answer), Client: ConsoleClient, Request: "demo-" + target, Command: command, Target: target, Key: "demo-" + command + "-" + target,
		Expected: s.Revision(), Rationale: demoReason, Fields: values}
	result := s.execute(command, call, verifier)
	if result.Err != nil {
		return nil, fmt.Errorf("%w: %s %s %s", errDemoGrant, command, target, result.Err.Code)
	}
	out := maps.Clone(result.Fields)
	if out == nil {
		out = map[string]string{}
	}
	out["state"] = result.State
	return out, nil
}

func (s *Server) seedReplayERPGrants(now time.Time, ceilings map[string]string) error {
	times := map[string]string{"not_before": now.Format(time.RFC3339Nano), "not_after": now.Add(12 * time.Hour).Format(time.RFC3339Nano)}
	issuance := []demoCapability{
		{"issuance_protected_authority", protectedauthority.Inspect, SampleAdmin, Admin2Login, Admin3Login},
		{"issuance_protected_authority", protectedauthority.Inspect, SampleAdmin2, AdminLogin, Admin3Login},
		{"issuance_protected_authority", protectedauthority.Inspect, SampleAdmin3, AdminLogin, Admin2Login},
		{"issuance_protected_authority", protectedauthority.RegisterChannel, SampleAdmin3, AdminLogin, Admin2Login},
		{"issuance_protected_authority", protectedauthority.AdmitChannel, SampleAdmin, Admin2Login, Admin3Login},
		{"issuance_term_authority", termsauthority.Inspect, SampleAdmin, Admin2Login, Admin3Login},
		{"issuance_term_authority", termsauthority.Inspect, SampleAdmin2, AdminLogin, Admin3Login},
		{"issuance_term_authority", termsauthority.RecordTerm, SampleAdmin2, AdminLogin, Admin3Login},
		{"issuance_term_authority", termsauthority.ApproveTerm, SampleAdmin, Admin2Login, Admin3Login},
		{"issuance_term_authority", termsauthority.BindTerm, SampleAdmin2, AdminLogin, Admin3Login},
		{"issuance_term_authority", termsauthority.ApproveBinding, SampleAdmin, Admin2Login, Admin3Login},
		{"issuance_draft_authority", draftauthority.Submit, SampleAdmin2, AdminLogin, Admin3Login},
		{"issuance_draft_authority", draftauthority.Approve, SampleAdmin, Admin2Login, Admin3Login},
	}
	if s.issuanceRoles() {
		issuance = append(issuance,
			demoCapability{"issuance_draft_authority", draftauthority.Inspect, replayReviewUser, AdminLogin, Admin2Login},
			demoCapability{"issuance_draft_authority", draftauthority.Approve, replayReviewUser, AdminLogin, Admin2Login},
			demoCapability{"issuance_protected_authority", protectedauthority.Inspect, replayRequestUser, AdminLogin, Admin2Login},
			demoCapability{"issuance_protected_authority", protectedauthority.RequestChange, replayRequestUser, AdminLogin, Admin2Login},
			demoCapability{"issuance_protected_authority", protectedauthority.Inspect, replayVerifyUser, AdminLogin, Admin2Login},
			demoCapability{"issuance_protected_authority", protectedauthority.VerifyChange, replayVerifyUser, AdminLogin, Admin2Login},
			demoCapability{"issuance_protected_authority", protectedauthority.ApproveChange, SampleAdmin2, AdminLogin, Admin3Login})
	}
	for _, c := range issuance {
		id := "replay-" + c.domain + "-" + c.capability + "-" + c.recipient
		fields := demoFields(s.issuanceWindow(now), c)
		key := c.domain + "/" + c.capability
		grant := ceilings[key]
		if grant == "" {
			var err error
			grant, err = s.demoTwoPerson(c.proposer, c.approver, c.domain, "approve", id+"-console", fields)
			if err != nil {
				return err
			}
			if s.issuanceRoles() {
				ceilings[key] = grant
			}
		}
		fields["recipient"], fields["ceiling"] = c.recipient, grant
		if _, err := s.demoTwoPerson(c.proposer, c.approver, c.domain, "approve", id+"-human", fields); err != nil {
			return err
		}
	}
	for _, domain := range []string{"document_authority", "result_authority"} {
		action := "prepare"
		if domain == "result_authority" {
			action = "apply"
		}
		for _, capability := range []string{"propose", action, "inspect", "confirm"} {
			id := "demo-" + domain + "-" + capability
			fields := maps.Clone(times)
			fields["capability"] = capability
			proposer := AdminLogin
			if s.replayAccess() || s.issuanceDemo() && !(domain == "document_authority" && capability == "confirm") {
				proposer = Admin3Login
			}
			grant, err := s.demoTwoPerson(proposer, Admin2Login, domain, "approve", id+"-console", fields)
			if err != nil {
				return err
			}
			if s.issuanceDemo() && domain == "document_authority" && capability == "inspect" {
				fields["ceiling"], fields["recipient"] = grant, SampleAdmin
				if _, err := s.demoTwoPerson(Admin2Login, Admin3Login, domain, "approve", id+"-"+SampleAdmin, fields); err != nil {
					return err
				}
			}
			for _, recipient := range []string{SampleAdmin2, SampleAdmin3} {
				if capability != "inspect" && (recipient == SampleAdmin3) != (capability == "confirm") {
					continue
				}
				other := Admin3Login
				if recipient == SampleAdmin3 {
					other = Admin2Login
				}
				fields["ceiling"], fields["recipient"] = grant, recipient
				if _, err := s.demoTwoPerson(AdminLogin, other, domain, "approve", id+"-"+recipient, fields); err != nil {
					return err
				}
			}
		}
	}
	policy := map[string]string{"policy_revision": "2", "approvals": "1", "validity_hours": "24", "required": "input,result"}
	if s.replayAccess() {
		policy["validity_hours"] = "48"
	}
	if _, err := s.demoTwoPerson(AdminLogin, Admin2Login, "erp_final_policy", "confirm", "demo-final-policy", policy); err != nil {
		return err
	}
	grant, err := s.demoTwoPerson(AdminLogin, Admin2Login, "erp_final_request_permission", "approve", "demo-final-console", times)
	if err != nil {
		return err
	}
	requester := maps.Clone(times)
	requester["recipient"], requester["ceiling"] = SampleAdmin3, grant
	if _, err = s.demoTwoPerson(AdminLogin, Admin2Login, "erp_final_request_permission", "approve", "demo-final-requester", requester); err != nil {
		return err
	}
	times["recipient"] = SampleAdmin
	if _, err = s.demoTwoPerson(Admin2Login, Admin3Login, "erp_final_permission", "approve", "demo-final-approval", times); err != nil {
		return err
	}
	limit := map[string]string{"recipient": SampleAdmin, "currency": "USD", "limit": "1200", "from": now.UTC().Format(time.DateOnly), "to": now.UTC().Add(demoGrantValidity).Format(time.DateOnly)}
	if s.issuanceDemo() {
		limit["limit"] = demoChargeLimit
	}
	if s.replayAccess() {
		limit["limit"] = replayLimit
		limit["to"] = now.UTC().Add(s.issuanceGrantDuration()).Format(time.DateOnly)
	}
	_, err = s.demoTwoPerson(Admin2Login, Admin3Login, "erp_final_authority", "confirm", "demo-final-limit", limit)
	return err
}

func (s *Server) seedRetailIssue(now time.Time) error {
	start := s.demoLoad.started
	if start.IsZero() {
		start = now
	}
	return s.seedContractIssue(now, start, "replay-retail", "demo-retail", "demo-contract-retail")
}

func (s *Server) seedContractIssue(now, start time.Time, id, customer, contract string) error {
	period := demoload.FirstMonthAfter(start)
	month, err := gate.NewMonth(period.Year(), int(period.Month()))
	if err != nil {
		return err
	}
	terms := gate.Terms{Action: gate.Issue, Kind: draftauthority.ResourceKind, Period: gate.Months(month, month+1), Scope: gate.Scope{WorkspaceID: SampleWorkspace, Customer: gate.One(customer), LegalEntity: gate.One("sample-le-seller"), Contract: gate.One(contract)}}
	valid := gate.Validity{NotBefore: now, NotAfter: now.Add(demoGrantValidity)}
	if err := s.admin.AddGrant(gate.Grant{ID: id + "-issue-console", ClientID: ConsoleClient, Terms: terms, Validity: valid}); err != nil {
		return err
	}
	return s.admin.AddGrant(gate.Grant{ID: id + "-issue-operator", SubjectID: SampleAdmin, Terms: terms, Validity: valid})
}
