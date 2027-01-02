package server

import (
	"errors"
	"net/http"
	"runtime/debug"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

func mutatingMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

func (s *Server) requestID() string {
	return encode(random(16))
}

func (s *Server) Handler() http.Handler {
	if s.cfg.AWSCostAccount != "" {
		return s.ownerHandler()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/approval-review", s.readApprovals)
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/collections/{id}", s.readCollection)
	mux.HandleFunc("GET /api/v1/collection-subjects", s.readCollectionSubject)
	mux.HandleFunc("GET /api/v1/intake/subjects", s.readIntakeSubject)
	mux.HandleFunc("GET /api/v1/normalization/runs", s.readNormalizationRuns)
	mux.HandleFunc("GET /api/v1/normalization/runs/{id}", s.readNormalizationRun)
	mux.HandleFunc("GET /api/v1/normalization/runs/{id}/rows", s.readNormalizationRows)
	mux.HandleFunc("GET /api/v1/normalization/effective", s.readNormalizationEffective)
	mux.HandleFunc("GET /api/v1/normalization/adoptions", s.readNormalizationAdoption)
	mux.HandleFunc("GET /api/v1/normalization/source-roles", s.readSourceRoles)
	mux.HandleFunc("GET /api/v1/normalization/targets/{target}/fields", s.readTargetFields)
	mux.HandleFunc("GET /api/v1/onboarding/setups", s.readSetups)
	mux.HandleFunc("GET /api/v1/onboarding/setups/{id}", s.readSetup)
	mux.HandleFunc("GET /api/v1/onboarding/connections", s.readFocusConns)
	mux.HandleFunc("GET /api/v1/onboarding/connections/{id}", s.readFocusConn)
	mux.HandleFunc("GET /api/v1/reconciliation/runs", s.readReconciliationRuns)
	mux.HandleFunc("GET /api/v1/reconciliation/runs/{id}", s.readReconciliationRun)
	mux.HandleFunc("GET /api/v1/reconciliation/runs/{id}/parts", s.readReconciliationParts)
	mux.HandleFunc("GET /api/v1/reconciliation/runs/{id}/lines", s.readReconciliationLines)
	mux.HandleFunc("GET /api/v1/reconciliation/runs/{id}/closes", s.readReconciliationCloses)
	mux.HandleFunc("GET /api/v1/reconciliation/documents", s.readReconciliationDocument)
	mux.HandleFunc("GET /api/v1/reconciliation/profile", s.readReconciliationProfile)
	mux.HandleFunc("GET /api/v1/intake/refusals", s.readIntakeRefusals)
	mux.HandleFunc("GET /api/v1/intake/artifacts", s.readIntakeArtifacts)
	mux.HandleFunc("GET /api/v1/intake/proposals", s.readIntakeProposals)
	mux.HandleFunc("GET /api/v1/intake/artifacts/{id}", s.readIntakeArtifact)
	mux.HandleFunc("GET /api/v1/intake/artifacts/{id}/safe-view", s.readIntakeSafeView)
	mux.HandleFunc("GET /api/v1/intake/artifacts/{id}/verification-sheet", s.readVerificationSheet)
	mux.HandleFunc("GET /api/v1/intake/artifacts/{id}/original", s.downloadIntakeOriginal)
	mux.HandleFunc("GET /api/v1/intake/manifests/{number}", s.readIntakeManifest)
	mux.HandleFunc("GET /api/v1/internal-months", s.internalMonths)
	mux.HandleFunc("POST /api/v1/internal-months", s.internalMonths)
	mux.HandleFunc("POST /api/v1/intake/uploads", s.uploadSource)
	mux.HandleFunc("POST /api/v1/intake/artifacts/{id}/reattach", s.reattachOriginal)
	mux.HandleFunc("GET /api/v1/openapi.json", s.openapi)
	mux.HandleFunc("GET /api/v1/session", s.current)
	mux.HandleFunc("POST /api/v1/commands/{command}", s.command)
	mux.HandleFunc("GET /api/v1/identity/users", s.listUsers)
	mux.HandleFunc("GET /api/v1/identity/users/count", s.countUsers)
	mux.HandleFunc("GET /api/v1/identity/bulk-revocations", s.listBulk)
	mux.HandleFunc("GET /api/v1/identity/bulk-revocations/{id}", s.readBulk)
	mux.HandleFunc("GET /api/v1/identity/bulk-revocations/{id}/items", s.readBulkItems)
	mux.HandleFunc("GET /api/v1/identity/bulk-revocations/{id}/targets", s.readBulkTargets)
	mux.HandleFunc("GET /api/v1/target-lists", s.listOwnTargetLists)
	mux.HandleFunc("GET /api/v1/target-lists/{id}", s.readTargetList)
	mux.HandleFunc("GET /api/v1/target-lists/{id}/targets", s.readTargetListTargets)
	mux.HandleFunc("GET /api/v1/identity/links/{ref}", s.collect)
	mux.HandleFunc("GET /api/v1/identity/policy", s.listPolicy)
	mux.HandleFunc("GET /api/v1/identity/policy/changes", s.queryTrustChanges)
	mux.HandleFunc("GET /api/v1/identity/policy/changes/{id}", s.readTrustChange)
	mux.HandleFunc("GET /api/v1/identity/access", s.listAccess)
	mux.HandleFunc("GET /api/v1/identity/access/preview", s.previewAccess)
	mux.HandleFunc("GET /api/v1/identity/access/permissions", s.queryPermissions)
	mux.HandleFunc("GET /api/v1/identity/access/subjects", s.queryAccessSubjects)
	mux.HandleFunc("GET /api/v1/identity/access/requests", s.queryAccessRequests)
	mux.HandleFunc("GET /api/v1/identity/access/revocations", s.queryAccessRevocations)
	mux.HandleFunc("GET /api/v1/identity/access/permissions/grant/{id}", s.readPermission(sourceGrant))
	mux.HandleFunc("GET /api/v1/identity/access/permissions/delegation/{id}", s.readPermission(sourceDelegation))
	mux.HandleFunc("GET /api/v1/identity/services", s.queryServiceAccounts)
	mux.HandleFunc("GET /api/v1/identity/services/{id}", s.readServiceAccount)
	mux.HandleFunc("GET /api/v1/identity/services/{id}/declarations", s.queryServiceDeclarations)
	mux.HandleFunc("GET /api/v1/identity/service-credentials/{id}", s.readServiceCredential)
	mux.HandleFunc("GET /api/v1/identity/service-owners/{id}", s.readServiceOwner)
	mux.HandleFunc("GET /api/v1/identity/service-organizations/{id}", s.readServiceOrganization)
	mux.HandleFunc("GET /api/v1/identity/service-audiences/{id}/scopes/{scope}", s.readServiceScope)
	mux.HandleFunc("GET /api/v1/identity/service-credentials", s.queryServiceCredentials)
	mux.HandleFunc("GET /api/v1/identity/service-owners", s.queryServiceOwners)
	mux.HandleFunc("GET /api/v1/identity/service-organizations", s.queryServiceOrganizations)
	mux.HandleFunc("GET /api/v1/identity/service-audiences/{id}", s.readServiceAudience)
	mux.HandleFunc("GET /api/v1/identity/service-audiences", s.queryServiceAudiences)
	mux.HandleFunc("GET /api/v1/identity/service-audiences/{id}/scopes", s.queryServiceScopes)
	mux.HandleFunc("GET /api/v1/me", s.readSelf)
	mux.HandleFunc("GET /api/v1/me/sessions", s.querySessions)
	mux.HandleFunc("GET /api/v1/me/sessions/{handle}", s.readSessionDetail)
	mux.HandleFunc("GET /api/v1/me/sessions/operations", s.listSessionOperations)
	mux.HandleFunc("GET /api/v1/me/sessions/operations/{operation}", s.readSessionOperation)
	mux.HandleFunc("GET /api/v1/me/sessions/operations/{operation}/items", s.readSessionOperationItems)
	mux.HandleFunc("GET /api/v1/me/access-history", s.readHistory)
	mux.HandleFunc("GET /api/v1/organizations", s.listOrganizations)
	mux.HandleFunc("GET /api/v1/organizations/plans", s.listPlans)
	mux.HandleFunc("GET /api/v1/organizations/plans/closed", s.listClosedPlans)
	mux.HandleFunc("GET /api/v1/organizations/plans/members", s.listPlanMembers)
	mux.HandleFunc("GET /api/v1/organizations/targets", s.listTargets)
	mux.HandleFunc("GET /api/v1/organizations/tree", s.listTree)
	mux.HandleFunc("GET /api/v1/organizations/parties", s.listParties)
	mux.HandleFunc("GET /api/v1/organizations/billing-profiles", s.listProfiles)
	mux.HandleFunc("GET /api/v1/organizations/view-group-drafts", s.listDrafts)
	mux.HandleFunc("GET /api/v1/organizations/view-group-drafts/{id}/members", s.listDraftMembers)
	mux.HandleFunc("GET /api/v1/contracts", s.listContracts)
	mux.HandleFunc("GET /api/v1/portal/cases/access", s.portalCases)
	mux.HandleFunc("GET /api/v1/portal/cases", s.portalCases)
	mux.HandleFunc("POST /api/v1/portal/cases", s.portalCases)
	mux.HandleFunc("GET /api/v1/portal/invoices", s.portalInvoices)
	mux.HandleFunc("POST /api/v1/portal/invoice-csv", s.portalCSV)
	s.fxRoutes(mux)
	s.formulaRoutes(mux)
	mux.HandleFunc("GET /api/v1/input-reviews", s.readInputReviews)
	mux.HandleFunc("GET /api/v1/charge-candidates", s.readChargeCandidates)
	mux.HandleFunc("GET /api/v1/charge-candidates/{id}", s.readChargeCandidates)
	mux.HandleFunc("GET /api/v1/financial-charges/{id}/preview", s.readChargePreview)
	s.pricingRoutes(mux)
	s.claimsRoutes(mux)
	mux.HandleFunc("GET /api/v1/history", s.readCommandHistory)
	s.closingRoutes(mux)
	s.billRunRoutes(mux)
	s.settlementRoutes(mux)
	s.costPoolRoutes(mux)
	s.exportRoutes(mux)
	s.sharedPoolRoutes(mux)
	s.correctionRoutes(mux)
	s.adjustmentRoutes(mux)
	s.billRunExplainRoutes(mux)
	s.reportRoutes(mux)
	s.customerRoutes(mux)
	mux.HandleFunc("GET /api/v1/contracts/{id}", s.readContract)
	mux.HandleFunc("GET /api/v1/contracts/{id}/proposals", s.readContractProposals)
	mux.HandleFunc("GET /api/v1/contracts/{id}/policy", s.readContractPolicy)
	mux.HandleFunc("GET /api/v1/installation", s.readInstallation)
	mux.HandleFunc("GET /api/v1/installation/proposals", s.listInstallProposals)
	mux.HandleFunc("GET /api/v1/licenses", s.readLicense)
	mux.HandleFunc("GET /api/v1/licenses/keys/{key}", s.readLicenseTrust)
	mux.HandleFunc("GET /api/v1/licenses/key-changes/{number}", s.readLicenseTrust)
	mux.HandleFunc("GET /api/v1/integrations", s.readIntegrations)
	mux.HandleFunc("GET /api/v1/integrations/proposals", s.listPluginProposals)
	mux.HandleFunc("GET /api/v1/integrations/subscription-history", s.listSubscriptionHistory)
	mux.HandleFunc("GET /api/v1/integrations/deliveries", s.listDeliveries)
	mux.HandleFunc("GET /api/v1/jobs/{id}", s.readJob)
	mux.HandleFunc("GET /api/v1/recovery", s.readRecovery)
	mux.HandleFunc("GET /api/v1/recovery/proposals", s.listRecoveryProposals)
	mux.HandleFunc("GET /api/v1/recovery/locks", s.listRecoveryLocks)
	mux.HandleFunc("GET /api/v1/recovery/rows", s.listRecoveryRows)
	mux.HandleFunc("GET /api/v1/retention", s.readRetention)
	mux.HandleFunc("GET /api/v1/retention/proposals", s.listRetentionProposals)
	mux.HandleFunc("GET /api/v1/retention/holds", s.listRetentionHolds)
	mux.HandleFunc("GET /api/v1/retention/owners", s.listRetentionOwners)
	mux.HandleFunc("GET /api/v1/retention/runs", s.listRetentionRuns)
	mux.HandleFunc("GET /api/v1/retention/tombstones", s.listRetentionTombstones)
	mux.HandleFunc("GET /api/v1/retention/artifacts", s.listRetentionArtifacts)
	mux.HandleFunc("GET /api/v1/retention/references", s.listRetentionReferences)
	mux.HandleFunc("GET /api/v1/retention/run-artifacts", s.listRetentionRunArtifacts)
	mux.HandleFunc("GET /api/v1/retention/hold-outcomes", s.listRetentionHoldOutcomes)
	mux.HandleFunc("GET /api/v1/release-evidence", s.readEvidence)
	mux.HandleFunc("GET /api/v1/release-evidence/requirements", s.listEvidenceRequirements)
	mux.HandleFunc("GET /api/v1/release-evidence/proposals", s.listEvidenceProposals)
	mux.HandleFunc("GET /api/v1/release-evidence/results", s.listEvidenceResults)
	mux.HandleFunc("GET /api/v1/release-evidence/builds", s.listEvidenceBuilds)
	mux.HandleFunc("GET /api/v1/release-evidence/profiles", s.listEvidenceProfiles)
	mux.HandleFunc("GET /api/v1/release-evidence/replacements", s.listEvidenceReplacements)
	mux.HandleFunc("GET /api/v1/release-evidence/hardware", s.listEvidenceHardware)
	mux.HandleFunc("GET /api/v1/release-evidence/paths", s.listEvidencePaths)
	mux.HandleFunc("GET /api/v1/preservation/bundles", s.listPreservedBundles)
	mux.HandleFunc("GET /api/v1/preservation/bundles/{id}", s.readPreservedBundle)
	mux.HandleFunc("GET /api/v1/preservation/bundles/{id}/items", s.listPreservedItems)
	mux.HandleFunc("GET /api/v1/preservation/bundles/{id}/items/{artifact}/download", s.downloadPreservedItem)
	mux.HandleFunc("GET /api/v1/preservation/current", s.readPreservedCurrent)
	mux.HandleFunc("GET /api/v1/preservation/exposed", s.listPreservedExposed)
	mux.HandleFunc("GET /api/v1/preservation/gaps", s.listPreservedGaps)
	mux.HandleFunc("GET /api/v1/preservation/holds", s.listPreservedHolds)
	mux.HandleFunc("GET /api/v1/preservation/proposals", s.listPreservationProposals)
	mux.HandleFunc("GET /api/v1/preservation/stores", s.listPreservedStores)
	mux.HandleFunc("GET /api/v1/vmhistory/sources", s.readVMSources)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/assets", s.readVMAssets)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/assets/{id}", s.readVMAsset)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/assets/{id}/usage", s.readVMUsage)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/assets/{id}/aggregates", s.readVMAggregates)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/proposals", s.readVMProposals)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/hosts/{id}/attribution", s.readVMAttribution)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/checkpoints", s.readVMCheckpoints)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/statements", s.readVMStatements)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/statements/draft", s.readVMEnergyDraft)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/quantity-statements", s.readVMQuantityStatements)
	mux.HandleFunc("GET /api/v1/vmhistory/sources/{source}/quantity-statements/draft", s.readVMQuantityDraft)
	mux.HandleFunc("GET /api/v1/vmhistory/uses", s.readVMUses)
	mux.HandleFunc("GET /api/v1/vmhistory/profile", s.readVMProfile)
	mux.HandleFunc("GET /api/v1/vmhistory/capacity", s.readVMCapacity)
	mux.HandleFunc("POST /api/v1/me/password", s.changePassword)
	mux.HandleFunc("POST /api/v1/me/sessions/end", s.endSelfSessions)
	mux.HandleFunc("POST /api/v1/me/sessions/selections", s.prepareSessionSelection)
	mux.HandleFunc("GET /api/v1/me/sessions/selections/{reference}", s.previewSessionSelection)
	mux.HandleFunc("POST /api/v1/me/reauthenticate", s.reauthenticate)
	for path, raw := range s.cfg.Readers {
		target, _ := readerTarget(raw)
		mux.HandleFunc("GET "+path, s.reader(target))
	}
	for path, answer := range s.nativeReaders() {
		if _, proxied := s.cfg.Readers[path]; !proxied && s.cfg.Seed == SeedSample {
			mux.HandleFunc("GET "+path, s.nativeRead(answer))
		}
	}
	mux.HandleFunc("GET /api/v1/auth/csrf", s.presession)
	mux.HandleFunc("GET /api/v1/auth/demo", s.readDemoSignIn)
	mux.HandleFunc("GET /api/v1/demo/load", s.readDemoLoad)
	mux.HandleFunc("POST /api/v1/demo/load", s.startDemoLoad)
	if s.demoSignIn() {
		mux.HandleFunc("GET /api/v1/demo/focus-schedule", s.focusSchedule)
		mux.HandleFunc("GET /api/v1/demo/focus-schedule/costs", s.focusSchedule)
		mux.HandleFunc("POST /api/v1/demo/focus-schedule/query", s.focusSchedule)
		mux.HandleFunc("POST /api/v1/demo/focus-schedule/scenario", s.focusSchedule)
		mux.HandleFunc("POST /api/v1/demo/focus-schedule", s.focusSchedule)
		mux.HandleFunc("GET /api/v1/demo/focus-schedule/query", s.demoPortfolio)
		mux.HandleFunc("GET /api/v1/demo/portfolio", s.demoPortfolio)
		mux.HandleFunc("POST /api/v1/demo/portfolio", s.demoPortfolio)
		mux.HandleFunc("GET /api/v1/demo/focus-cycle", s.demoCollection)
		mux.HandleFunc("POST /api/v1/demo/focus-cycle", s.demoCollection)
		mux.HandleFunc("GET /api/v1/demo/focus-month/{period}", s.demoCollection)
		mux.HandleFunc("GET /api/v1/demo/focus-month/{period}/{provider}", s.demoCollection)
		mux.HandleFunc("GET /api/v1/demo/focus", s.demoCollection)
		mux.HandleFunc("GET /api/v1/demo/focus/{provider}", s.demoCollection)
		mux.HandleFunc("POST /api/v1/demo/focus", s.demoCollection)
	}
	if s.cfg.Seed == SeedNone {
		mux.HandleFunc("GET /api/v1/focus-schedule", s.focusSchedule)
		mux.HandleFunc("GET /api/v1/focus-schedule/costs", s.focusSchedule)
		mux.HandleFunc("POST /api/v1/focus-schedule/query", s.focusSchedule)
		mux.HandleFunc("POST /api/v1/focus-schedule/scenario", s.focusSchedule)
		mux.HandleFunc("POST /api/v1/focus-schedule", s.focusSchedule)
	}
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/signup", s.signup)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.HandleFunc("POST /api/v1/auth/link", s.peek)
	mux.HandleFunc("POST /api/v1/auth/redeem", s.redeem)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		failCode(w, commands.UnsupportedCommand, r.Header.Get("X-Request-Id"))
	})
	return s.guard(mux)
}

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := s.requestID()
		if s.checkpoint != nil && s.checkpoint.failed.Load() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		r.Header.Set("X-Request-Id", request)
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.Error("handler panic", "request", request, "stack", string(debug.Stack()))
				failCode(w, commands.InternalError, request)
			}
		}()
		if !s.allowedHost(r.Host) {
			fail(w, http.StatusMisdirectedRequest, CodeMisdirected, request)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			fail(w, http.StatusForbidden, CodeOrigin, request)
			return
		}
		if mutatingMethod(r.Method) && !s.origins[r.Header.Get("Origin")] {
			fail(w, http.StatusForbidden, CodeOrigin, request)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

func tooLarge(err error) bool {
	var limit *http.MaxBytesError
	return errors.As(err, &limit)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]string{"status": "ok"})
}

type sessionBody struct {
	User      string `json:"user"`
	Workspace string `json:"workspace"`
	Role      string `json:"role"`
	Login     string `json:"login"`
	CSRF      string `json:"csrf_token"`

	Profile *string `json:"workspace_profile"`
}

func (s *Server) current(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	if r.Header.Get(clientHeader) != ConsoleClient {
		fail(w, http.StatusForbidden, CodeOrigin, request)
		return
	}
	found, ok := s.sessionFromCookie(r)
	if !ok {
		s.domain.RLock()
		if s.signupOpen() && Loopback(r.RemoteAddr) {
			w.Header().Set("X-HB-Local-Signup", "open")
		}
		s.domain.RUnlock()
		failCode(w, commands.Unauthenticated, request)
		return
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return
	}
	writeJSON(w, http.StatusOK, request, sessionBody{User: answer.User(), Workspace: answer.Workspace(), Role: string(answer.Role()), Login: found.login, CSRF: found.csrf, Profile: s.workspaceProfile(answer.Workspace())})
}
