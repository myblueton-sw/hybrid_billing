package server

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/passwords"
)

const (
	ActivationFile  = "activation.txt"
	SampleWorkspace = "sample-workspace"
	EmptyWorkspace  = "workspace"
	SampleAdmin     = "sample-admin"
	SampleAdmin2    = "sample-admin-2"
	SampleAdmin3    = "sample-admin-3"
	AdminLogin      = "admin@example.invalid"
	Admin2Login     = "admin2@example.invalid"
	Admin3Login     = "admin3@example.invalid"
	SampleMember    = "sample-member"
	MemberLogin     = "member@example.invalid"
	EmptyAdmin      = "admin"
	PasswordLink    = "local-password"
)

type step struct {
	name string
	run  func() (bool, error)
}

func (s *Server) AddStep(name string, run func() (bool, error)) {
	s.seed = append(s.seed, step{name: name, run: run})
}

func (s *Server) Workspace() string {
	if s.cfg.Seed == SeedSample {
		return SampleWorkspace
	}
	return EmptyWorkspace
}

func AdminTriple() identity.Triple { return LoginTriple(AdminLogin) }

func checkData(dir string) error {
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return os.MkdirAll(dir, 0o700)
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink != 0 || !info.IsDir():
		return ErrConfig
	case runtime.GOOS != "windows" && (info.Mode().Perm()&0o077 != 0 || !owned(info)):
		return ErrConfig
	}
	return nil
}

func writeExclusive(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	return errors.Join(werr, f.Close())
}

func (s *Server) Start() error {
	if err := s.prepareData(); err != nil {
		return err
	}
	if err := s.openDemoCheckpoint(); err != nil {
		return err
	}
	s.deriveDemoFocusDirs()
	if err := s.checkFocusDirs(); err != nil {
		return err
	}
	if err := s.setClockBase(); err != nil {
		return err
	}
	link := filepath.Join(s.cfg.Data, ActivationFile)
	if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	secret := random(tokenBytes)
	verifier := verifierOf(secret)
	now := s.clock()
	s.bootWorkspace, s.bootUser = s.Workspace(), EmptyAdmin
	steps := []step{{"intake-journal", s.openIntakeJournal}, {"normalize-journal", s.openNormalizeJournal}, {"reconcile-journal", s.openReconcileJournal}, {"vmhistory-journal", s.openVMHistoryJournal}, {"energyuse-journal", s.openEnergyUseJournal}, {"fx-journal", s.openFXJournal}, {"formula-journal", s.openFormulaJournal}, {"pricing-journal", s.openPricingJournal}, {"claims-journal", s.openClaimsJournal}, {"closing-journal", s.openClosingJournal}, {"costpool-journal", s.openCostPoolJournal}, {"sharedpool-journal", s.openSharedPoolJournal}, {"corrections-journal", s.openCorrectionJournal}, {"adjustments-journal", s.openAdjustmentJournal}, {"exports-journal", s.openExportsJournal}, {"role-journal", s.openRoleJournal}, {"setup-journal", s.openSetupJournal}, {"focusconn-journal", s.openFocusConnJournal}, {"installation-workspace", func() (bool, error) {
		return true, s.admin.SetInstallationWorkspace(s.Workspace())
	}}, {"organizations-workspace", func() (bool, error) {
		return true, s.orgWorkspace()
	}}, {"arm-bootstrap", func() (bool, error) {
		return true, s.identity.Installation().ArmBootstrap(verifier, identity.Validity{NotBefore: now, NotAfter: now.Add(time.Hour)}, s.Workspace())
	}}}
	var lines []string
	if s.cfg.Seed == SeedSample {
		s.bootUser = SampleAdmin
		steps = append(steps, step{"bootstrap-admin", func() (bool, error) {
			s.dir.add(SampleAdmin, AdminLogin, AdminLogin)
			return true, s.identity.Boundary().Bootstrap(verifier, SampleAdmin, AdminTriple(), AdminLogin)
		}}, step{"second-admin", func() (bool, error) { return true, s.seedAdmin(SampleAdmin2, Admin2Login, "sample-invite", now) }},
			step{"third-admin", func() (bool, error) { return true, s.seedAdmin(SampleAdmin3, Admin3Login, "sample-invite-3", now) }},
			step{"sample-member", func() (bool, error) { return true, s.seedMember(now) }},
			step{"reader-grants", func() (bool, error) { return true, s.seedReaderGrants(now, SampleAdmin, SampleAdmin2) }},
			step{"organizations", func() (bool, error) { return true, s.seedOrganizations() }},
			step{"organizations-journal", s.openOrgJournal},
			step{"contracts", func() (bool, error) { return true, s.openContractJournal(true) }},
			step{"charge-candidates", func() (bool, error) {
				return true, run(func() error { return s.seedChargeCandidates(now) }, func() error { return s.seedIntakeExtraction(now) })
			}},
			step{"synthetic-document-erp", func() (bool, error) { return true, s.seedDocumentERP() }},
			step{"input-review", func() (bool, error) {
				return true, run(s.seedInputReview, func() error { return s.seedReconcileSample(now) })
			}},
			step{"installation", func() (bool, error) { return true, s.seedInstallation(now) }},
			step{"installation-grants", func() (bool, error) { return true, s.seedInstallationGrants(now) }},
			step{"trust-grants", func() (bool, error) { return true, s.seedTrustGrants(now) }},
			step{"bulk-grants", func() (bool, error) { return true, s.seedBulkGrants(now) }},
			step{"integration-grants", func() (bool, error) {
				return true, run(func() error { return s.seedIntegrationGrants(now) }, func() error { return s.seedConnectorGrants(now) }, func() error { return s.seedIntakeGrants(now) }, func() error { return s.seedNormalizeGrants(now) }, func() error { return s.seedReconcileGrants(now) }, func() error { return s.seedContractGrants(now) }, func() error { return s.seedVMHistoryGrants(now) }, func() error { return s.seedFormulaGrants(now) }, func() error { return s.seedFXGrants(now) }, func() error { return s.seedClosingGrants(now) }, s.seedSourceRoles)
			}},
			step{"integrations", func() (bool, error) { return true, s.seedIntegrations(now) }},
			step{"recovery", func() (bool, error) { return true, s.seedRecovery(now) }},
			step{"retention", func() (bool, error) { return true, s.seedRetention(now) }},
			step{"approval-requests", func() (bool, error) { return true, s.seedApprovals(now) }},
			step{"release-evidence", func() (bool, error) { return true, s.seedEvidence(now) }},
			step{"replay-reviewers", func() (bool, error) {
				if !s.issuanceRoles() {
					return false, nil
				}
				if err := s.seedAdmin(replayRequestUser, replayRequestLogin, "sample-invite-request", now); err != nil {
					return false, err
				}
				if err := s.seedAdmin(replayVerifyUser, replayVerifyLogin, "sample-invite-verify", now); err != nil {
					return false, err
				}
				return true, s.seedActiveUser(replayReviewUser, replayReviewLogin, "sample-invite-reviewer", identity.Member, now)
			}},
			step{"demo-grants", func() (bool, error) { return false, s.seedDemoGrants(now) }},
			step{"demo-vm-history", func() (bool, error) { return false, s.seedVMHistory(now) }},
			step{"demo-passwords", func() (bool, error) { return false, s.seedDemoPasswords() }},
			step{"password-links", func() (bool, error) {
				var err error
				lines, err = s.seedLinks(now)
				return true, err
			}})
		steps = append(steps, s.seed...)
	} else {
		steps = append(steps, step{"organizations-journal", s.openOrgJournal}, step{"contracts", func() (bool, error) { return false, s.openContractJournal(false) }})
	}
	s.startedAt = now
	steps = append(steps, step{"evidence-restrictions", func() (bool, error) {
		return false, syncPluginRestrictions(s.plugins, s.integ.plugins, s.preserve.registry)
	}})
	steps = append(steps, step{"decision-ledger", s.openLedger}, step{"access-history", s.openHistory}, step{"connector-journal", s.openConnectorJournal}, step{"trust-replay", s.replayTrust}, step{"role-sweep", func() (bool, error) { return s.sweepRoles(), nil }})
	for _, st := range steps {
		if err := s.Change(st.name, st.run); err != nil {
			s.releaseIntakeJournal()
			s.releaseNormalizeJournal()
			s.releaseReconcileJournal()
			s.releaseEnergyUseJournal()
			s.releaseFXJournal()
			s.releaseVMHistoryJournal()
			s.releaseRoleJournal()
			s.releaseSetupJournal()
			s.releaseFocusConnJournal()
			s.releaseContractJournal()
			s.releaseOrgJournal()
			s.releaseFormulaJournal()
			s.releasePricingJournal()
			s.releaseClaimsJournal()
			s.releaseClosingJournal()
			s.releaseCostPoolJournal()
			s.releaseSharedPoolJournal()
			s.releaseCorrectionJournal()
			if s.adjustments != nil {
				s.adjustments.journal.Close()
				s.adjustments = nil
			}
			s.releaseExportsJournal()
			return err
		}
	}
	if s.cfg.Seed == SeedNone {
		s.boot = activation{verifier: verifier, expires: now.Add(time.Hour), live: true, file: link}
		if !s.cfg.LocalSignup {
			activationPath := "/activate"
			if s.cfg.AWSCostAccount != "" {
				activationPath += "?owner=1&lang=ko"
			}
			lines = []string{s.cfg.Origins[0] + activationPath + "#" + encode(secret)}
		}
	}
	if !s.cfg.LocalSignup {
		if err := writeExclusive(link, []byte(strings.Join(lines, "\n")+"\n")); err != nil {
			return err
		}
		s.log.Info("activation links written", "file", link)
	}
	if len(s.cfg.Readers) > 0 {
		if err := s.writeReaderSecret(); err != nil {
			return err
		}
	} else if err := os.Remove(filepath.Join(s.cfg.Data, ReaderSecretFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := s.openLicense(); err != nil {
		return err
	}
	if err := s.finishDemoStart(); err != nil {
		return err
	}
	if s.issuanceDemo() && s.demoLoad.view().State == demoLoadDone {
		if err := s.demoLoad.setupERP(s.demoLoad.started); err != nil {
			return err
		}
	}
	if s.replayAccess() {
		if err := s.seedRetailIssue(now); err != nil {
			return err
		}
	}
	if s.demoSignIn() && s.cfg.AWSCostAccount == "" {
		s.simulation = openSimulation(s.cfg.Data)
		if s.cfg.Seed == SeedSample && s.cfg.SchedulePython != "" {
			s.simulation.inputs = s.sampleInputs
			s.simulation.pollInputs = func() ([]scheduledInput, error) { return s.readSampleInputs(schedulePoll) }
			s.simulation.background = !s.manual && s.simulation.failure == nil

		}
		if !s.manual && s.simulation.failure == nil {
			s.workers.Add(1)
			go func() {
				defer s.workers.Done()
				every(time.Second, s.stop, nil, func() {
					if s.checkpoint == nil || !s.checkpoint.failed.Load() {
						s.simulation.tick(s.clock())
					}
				})
			}()
		}
	}
	if s.cfg.InvoiceEvidenceDir != "" {
		if err := checkData(s.cfg.InvoiceEvidenceDir); err != nil {
			return err
		}
		if _, err := s.openTaxFreeze(filepath.Join(s.cfg.Data, "invoice-tax"), s.resolveInvoiceEvidence); err != nil {
			return err
		}
	}
	if err := s.startRecurring(); err != nil {
		return err
	}
	if s.cfg.DemoOdooMonth != "" {
		if err := s.startDemoOdoo(); err != nil {
			return err
		}
	}
	if s.cfg.InvoiceScheduler {
		s.startInvoiceScheduler()
	}
	s.startSchedule()
	s.runWorker()
	return nil
}

func run(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) seedAdmin(user, login, invitation string, now time.Time) error {
	return s.seedActiveUser(user, login, invitation, identity.Administrator, now)
}

func (s *Server) seedActiveUser(user, login, invitation string, role identity.Role, now time.Time) error {
	ws, b := s.Workspace(), s.identity.Boundary()
	first, second, invite := verifierOf(random(tokenBytes)), verifierOf(random(tokenBytes)), verifierOf(random(tokenBytes))
	defer s.endProbe(first)
	defer s.endProbe(second)
	return run(
		func() error {
			return s.identity.Installation().CreateUser(identity.Operator{Reference: "seed", Reason: "sample data"}, user, LoginTriple(login), login)
		},
		func() error { return b.OpenSession(AdminTriple(), first, time.Minute, time.Minute) },
		func() error {
			return s.identity.Workspace().Invite(first, ws, invitation, role, invite, identity.Validity{NotBefore: now, NotAfter: now.Add(time.Hour)}, user)
		},
		func() error { return b.OpenSession(LoginTriple(login), second, time.Minute, time.Minute) },
		func() error { return s.identity.Workspace().Accept(ws, invitation, invite, second) },
		func() error { s.dir.add(user, login, login); return nil },
	)
}

func (s *Server) seedMember(now time.Time) error {
	members := replayRecipients[:1]
	if s.replayAccess() && s.cfg.PortalPublication == "@sample" {
		members = replayRecipients
	}
	for _, member := range members {
		if err := s.seedPortalMember(member.user, member.login, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) seedPortalMember(user, login string, now time.Time) error {
	b := s.identity.Boundary()
	admin := verifierOf(random(tokenBytes))
	defer s.endProbe(admin)
	return run(
		func() error {
			return s.identity.Installation().CreateUser(identity.Operator{Reference: "seed", Reason: "sample data"}, user, LoginTriple(login), login)
		},
		func() error { s.dir.add(user, login, login); return nil },
		func() error { return b.OpenSession(AdminTriple(), admin, time.Minute, time.Minute) },
		func() error { return s.inviteUser(admin, login, user, identity.Member, now, time.Time{}) },
	)
}

func (s *Server) seedLinks(now time.Time) ([]string, error) {
	lines := []string{}
	issue := func(login string) func() error {
		return func() error {
			token, err := s.recordLink(login, passwords.PurposeSet, now)
			lines = append(lines, login+" "+s.cfg.Origins[0]+"/activate#"+token)
			return err
		}
	}
	if s.demoSignIn() && (s.issuanceDemo() || s.cfg.PortalPublication == "@sample" || s.cfg.PortalPublication == sampleReissues) {
		return lines, nil
	}
	logins := []string{MemberLogin}
	if !s.demoSignIn() {
		logins = append(demoLogins(), MemberLogin)
	}
	steps := []func() error{}
	for _, login := range logins {
		steps = append(steps, issue(login))
	}
	return lines, run(steps...)
}

func (s *Server) seedReaderGrants(now time.Time, users ...string) error {
	terms := gate.Terms{Action: gate.View, Kind: ReaderKind, Fields: []string{ReaderField}, Period: gate.AnyPeriod(),
		Scope: gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(readerValidity)}
	steps := []func() error{func() error {
		return s.admin.AddGrant(gate.Grant{ID: "reader-console", ClientID: ConsoleClient, Terms: terms, Validity: validity})
	}}
	for _, user := range users {
		steps = append(steps, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "reader-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedInstallationGrants(now time.Time) error {
	return run(func() error { return s.grantInstallation(SampleAdmin, now) }, func() error { return s.grantInstallation(SampleAdmin2, now) },
		func() error { return s.grantInstallation(SampleAdmin3, now) }, func() error { return s.grantPreservation(SampleAdmin, now) },
		func() error { return s.grantPreservation(SampleAdmin2, now) })
}

var trustRights = []gate.Action{gate.TrustPropose, gate.TrustValidate, gate.TrustApprove, gate.TrustActivate}

var trustGrantUntil = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)

func (s *Server) seedTrustGrants(now time.Time) error {
	return run(func() error { return s.grantTrust(SampleAdmin, now) }, func() error { return s.grantTrust(SampleAdmin2, now) },
		func() error { return s.grantTrust(SampleAdmin3, now) })
}

func (s *Server) grantTrust(user string, now time.Time) error {
	if s.faulty("trust-grant") {
		return errPartial
	}
	validity := gate.Validity{NotBefore: now, NotAfter: trustGrantUntil}
	steps := []func() error{}
	for _, right := range trustRights {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(),
			Scope: gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "trust-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "trust-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedBulkGrants(now time.Time) error {
	return run(func() error { return s.grantBulk(SampleAdmin, now) }, func() error { return s.grantBulk(SampleAdmin2, now) },
		func() error { return s.grantJobs(SampleAdmin, now) }, func() error { return s.grantJobs(SampleAdmin2, now) })
}

func (s *Server) grantBulk(user string, now time.Time) error {
	if s.faulty("bulk-grant") {
		return errPartial
	}
	terms := gate.Terms{Action: gate.RevokeAccessInBulk, Kind: gate.InstallationKind, Period: gate.AnyPeriod(),
		Scope: gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	return run(func() error {
		if err := s.admin.AddGrant(gate.Grant{ID: "bulk-right-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
			return err
		}
		return nil
	}, func() error {
		return s.admin.AddGrant(gate.Grant{ID: "bulk-right-" + user, SubjectID: user, Terms: terms, Validity: validity})
	})
}

func (s *Server) grantInstallation(user string, now time.Time) error {
	if s.faulty("grant") {
		return errPartial
	}
	terms := gate.Terms{Action: gate.AdministerInstallation, Kind: gate.InstallationKind, Period: gate.AnyPeriod(),
		Scope: gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	err := run(func() error {
		if err := s.admin.AddGrant(gate.Grant{ID: "installation-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
			return err
		}
		return nil
	}, func() error {
		return s.admin.AddGrant(gate.Grant{ID: "installation-" + user, SubjectID: user, Terms: terms, Validity: validity})
	})
	if err == nil {
		s.dir.grant(user, now.Add(installationGrants))
	}
	return err
}
