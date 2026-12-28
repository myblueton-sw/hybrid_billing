package server

import (
	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const syntheticDocumentConnection = "synthetic-document-erp"
const syntheticDocumentProduct = "document-product"
const syntheticDocumentTax = "document-tax"

func (s *Server) seedDocumentERP() error {
	c, err := s.chargeProducer.candidates.read(s.Workspace(), "sample-charge-01")
	if err != nil {
		return err
	}
	numbers, err := decimal.NewProfile(candidateProfile())
	if err != nil {
		return err
	}
	r, err := erpledger.NewRegistry(numbers, erpledger.Limits{Workspaces: 2, Connections: 10, Mappings: 1000, Anchors: 100, Submissions: 100, Lines: 100, Documents: 100, Rows: 100, Observations: s.cfg.Access.ERPObservations, Links: 100, Surveys: 100}, s.clock)
	if err != nil {
		return err
	}
	actor := erpledger.Actor{ID: "synthetic-document-author", Kind: erpledger.KindHuman}
	connection := syntheticDocumentConnection
	_, err = r.Connect(s.Workspace(), erpledger.Connection{ID: connection, Entity: c.Envelope.Input.Normalized.Document.IssuerLegalEntityID, System: "synthetic-erp", Transport: erpledger.TransportAPI, Capabilities: []string{erpledger.CommandPrepare, erpledger.CommandMapping}, Currency: "USD", Scale: 2, Interval: time.Hour, Owner: actor.ID}, actor)
	if err != nil {
		return err
	}
	for _, mapping := range []erpledger.Mapping{{Connection: connection, Kind: "customer", Platform: c.Envelope.Input.Customer, External: "synthetic-customer"}, {Connection: connection, Kind: "product", Platform: syntheticDocumentProduct, External: "synthetic-product"}, {Connection: connection, Kind: "tax", Platform: syntheticDocumentTax, External: "synthetic-tax"}} {
		if _, err = r.Map(s.Workspace(), mapping, actor); err != nil {
			return err
		}
	}
	_, err = r.Survey(s.Workspace(), erpledger.Survey{Connection: connection, Customer: c.Envelope.Input.Customer, Period: "2026-10", Outcome: erpledger.SurveyComplete, Evidence: "synthetic-survey"}, actor)
	if err != nil {
		return err
	}
	if s.issuanceDemo() {
		s.demoLoad.setupERP = func(started time.Time) error {
			period := demoload.FirstMonthAfter(started).Format("2006-01")
			now := s.clock()
			for _, target := range replayRecipients {
				customer := target.customer
				name := "synthetic-" + strings.TrimPrefix(customer, "demo-")
				if customer != c.Envelope.Input.Customer {
					if _, err := r.Map(s.Workspace(), erpledger.Mapping{Connection: connection, Kind: "customer", Platform: customer, External: name}, actor); err != nil {
						return err
					}
				}
				if _, err := r.Survey(s.Workspace(), erpledger.Survey{Connection: connection, Customer: customer, Period: period, Outcome: erpledger.SurveyComplete, Evidence: name + "-survey"}, actor); err != nil {
					return err
				}
				if err := s.seedContractIssue(now, started, "demo-"+customer, customer, target.contract); err != nil {
					return err
				}
				if customer == "demo-fintech" && target.contract == "demo-contract-fintech" {
					first := demoload.FirstMonthAfter(started)
					next := demoload.FirstMonthAfter(first).Format("2006-01")
					if _, err := r.Survey(s.Workspace(), erpledger.Survey{Connection: connection, Customer: customer, Period: next, Outcome: erpledger.SurveyComplete, Evidence: name + "-survey-" + next}, actor); err != nil {
						return err
					}
					if err := s.seedContractIssue(now, first, "demo-"+customer+"-"+next, customer, target.contract); err != nil {
						return err
					}
				}
			}
			return nil
		}
	}
	if s.cfg.replay != nil {
		s.demoLoad.setupERP = func(started time.Time) error {
			data, _, err := s.cfg.replay.Project(started)
			if err != nil {
				return err
			}
			for _, file := range data.Files {
				customer := file.Account.Customer
				name := "synthetic-" + strings.TrimPrefix(customer, "demo-")
				if customer != c.Envelope.Input.Customer {
					if _, err := r.Map(s.Workspace(), erpledger.Mapping{Connection: connection, Kind: "customer", Platform: customer, External: name}, actor); err != nil {
						return err
					}
				}
				if _, err := r.Survey(s.Workspace(), erpledger.Survey{Connection: connection, Customer: customer, Period: file.Label(), Outcome: erpledger.SurveyComplete, Evidence: name + "-survey"}, actor); err != nil {
					return err
				}
			}
			return nil
		}
	}
	s.documentERP, err = newFinancialERP(s, r)
	return err
}
