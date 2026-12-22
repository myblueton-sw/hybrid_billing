import type { ReactNode } from "react";
import type { Locale, Mode } from "../shared/types";
import type { ServiceSession } from "../service/context";
import type { PlanningScreen } from "../planning/registry";
import type { LiveScreens } from "./live-screens";
import type { Audience } from "../planning/routing";
import RemainingScreens from "./RemainingScreens";
import InterimPanel from "./InterimPanel";
import { interimFor } from "./interim-panels";
import { serviceQuery } from "./service-navigation";
import Onboarding from "../modules/onboarding/pages/onboarding/Screen";
import Connections from "../modules/onboarding/pages/connections/Screen";
import RetainedConnections from "../modules/onboarding/pages/retained-connections/Screen";
import CloudConnections from "../modules/onboarding/setup/CloudConnections";
import type { CloudRoute } from "../modules/onboarding/setup/route";
import EvidenceScreen from "../modules/sources/pages/evidence/Screen";
import EvidencePreservation from "../modules/sources/pages/evidence/Preservation";
import SourceData from "../modules/sources/pages/source-data/Screen";
import InputReview from "../modules/sources/pages/input-review/Screen";
import Reconciliation from "../modules/sources/pages/reconciliation/Screen";
import ReconcileService from "../modules/sources/pages/reconciliation-service/Screen";
import VMHistory from "../modules/sources/pages/vm-history/Screen";
import LiveImports from "../modules/sources/pages/live-imports/Screen";
import CandidateWorkbench from "../planning/CandidateWorkbench";
import Adjustments from "../modules/history/pages/credits-cases/Adjustments";
import CreditsCases from "../modules/history/pages/credits-cases/Screen";
import ClaimHistory from "../modules/calculation/pages/claim-history/Screen";
import ApprovalInbox from "../modules/issuance/pages/approval-inbox/Screen";
import ChargeCapture from "../modules/calculation/pages/charge-capture/Screen";
import BillingRuns from "../modules/calculation/pages/billing-runs/Screen";
import CustomerHub from "../modules/organizations/pages/customer-hub/Screen";
import Invoices from "../modules/issuance/pages/invoices/Live";
import Reports from "../modules/analytics/pages/reports/Live";
import Handoffs from "../modules/delivery/pages/handoffs/Live";
import Marketplace from "../modules/pricing/pages/marketplace/Screen";
import CommitmentBenefits from "../modules/pricing/pages/commitment-benefits/Screen";
import FxRounding from "../modules/pricing/pages/fx-rounding/Screen";
import FxRecords from "../modules/pricing/pages/fx-records/Screen";
import BillingSetup from "../modules/pricing/pages/billing-setup/Screen";
import SalesPricing from "../modules/pricing/pages/sales-pricing/Screen";
import AllocationPolicies from "../modules/pricing/pages/allocation-policies/Screen";
import InfrastructureCost from "../modules/pricing/pages/infrastructure-cost/Screen";
import CollectedSource from "../modules/sources/pages/collected-source-data/Screen";
import NormalizationService from "../modules/sources/pages/normalized-runs/Screen";
import SourceRoles from "../modules/onboarding/pages/onboarding/SourceRoles";
import Overview from "../modules/operations/pages/overview/Screen";
import Closing from "../modules/operations/pages/core-index-close/Screen";

type Props = {
  live: LiveScreens; screen: PlanningScreen; l: Locale; params: URLSearchParams; tab: string; audience: Audience; mode: Mode; scenario: string; scope: string;
  portal: boolean; objectId?: string; cloud?: CloudRoute; serviceSession: ServiceSession | null; onState: (state: string, items: string[]) => void; setDirty: (dirty: boolean) => void;
  canLeave: () => boolean;
};

export default function ScreenBody({ live, screen, l, params, tab, audience, mode, scenario, scope, portal, objectId, cloud, serviceSession, onState, setDirty, canLeave }: Props): ReactNode {
  const { remaining, liveCredits, liveClaims, liveInbox, liveBilling, liveCustomers, liveInvoices, liveReports, liveHandoffs, liveMarketplace, liveCommitments, liveFx, liveRates, liveAllocation, livePricing, liveNormalized, liveRoles,
    liveCollectedSource, liveOnboarding, connectionInspection, liveConnections, livePreservation, liveEvidence, liveSourceData, liveReconcile, liveInputReview, liveReconciliation,
    liveImports, liveMeters } = live;
  const interim = audience === "admin" ? interimFor(screen.id, tab) : undefined;
  return interim ? (
    <InterimPanel l={l} entry={interim} query={serviceQuery(params, screen.id)} />
  ) : liveCredits && tab === "adjustments" ? (
    <Adjustments key={JSON.stringify([serviceSession?.session.workspace, serviceSession?.session.user, serviceSession?.session.role, serviceSession?.session.profile, scope, params.toString()])} l={l} params={params} onState={onState} onDirty={setDirty} />
  ) : liveMeters ? (
    <VMHistory key={`${serviceSession?.session.workspace}:${serviceSession?.session.user}`} locale={l} params={params} onState={onState} />
  ) : liveInvoices ? (
    <Invoices locale={l} params={params} objectId={objectId} view={tab} onState={onState} onDirty={setDirty} />
  ) : liveReports ? (
    <Reports locale={l} params={params} onState={onState} onDirty={setDirty} />
  ) : liveHandoffs ? (
    <Handoffs locale={l} params={params} objectId={objectId} tab={tab} onState={onState} onDirty={setDirty} />
  ) : remaining ? (
    <RemainingScreens
      screenId={screen.id}
      locale={l}
      params={params}
      view={tab}
      audience={audience}
      onState={onState}
      onDirty={setDirty}
    />
  ) : liveCredits ? (
    <CreditsCases
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
    />
  ) : liveClaims ? (
    <ClaimHistory
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
    />
  ) : liveInbox ? (
    <ApprovalInbox
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
    />
  ) : liveBilling && tab === "charges" && serviceSession ? (
    <ChargeCapture key={`${serviceSession.session.workspace}:${serviceSession.session.user}`} locale={l} params={params} onState={onState} onSignOut={serviceSession.signOut} />
  ) : liveBilling ? (
    <BillingRuns
      locale={l}
      objectId={objectId}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
    />
  ) : liveCustomers ? (
    <CustomerHub locale={l} params={params} objectId={objectId} onState={onState} onDirty={setDirty} />
  ) : liveMarketplace ? (
    <Marketplace
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
    />
  ) : liveCommitments ? (
    <CommitmentBenefits
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
      canDiscard={canLeave}
    />
  ) : liveFx && tab === "records" ? (
    <FxRecords key={`${serviceSession?.session.workspace}:${serviceSession?.session.user}`} locale={l} params={params} onState={onState} onSignOut={serviceSession?.signOut ?? (() => undefined)} />
  ) : liveFx ? (
    <FxRounding
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
      canDiscard={canLeave}
    />
  ) : liveRates && tab === "setup" && serviceSession ? (
    <BillingSetup key={`${serviceSession.session.workspace}:${serviceSession.session.user}`} locale={l} params={params} onState={onState} onSignOut={serviceSession.signOut} />
  ) : liveRates ? (
    <SalesPricing
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
      canDiscard={canLeave}
    />
  ) : liveAllocation ? (
    <AllocationPolicies
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
      canDiscard={canLeave}
    />
  ) : livePricing ? (
    <InfrastructureCost
      locale={l}
      params={params}
      view={tab}
      onState={onState}
      onDirty={setDirty}
      canDiscard={canLeave}
    />
  ) : liveNormalized && serviceSession ? (
    <NormalizationService
      locale={l}
      view={tab}
      params={params}
      session={serviceSession.session}
      onSignOut={serviceSession.signOut}
      onCollected={() => {
        const [path, query = ""] = location.hash.replace(/^#/, "").split("?");
        const q = new URLSearchParams(query);
        q.set("source", "collected");
        location.hash = path + "?" + q.toString();
      }}
    />
  ) : liveRoles && serviceSession ? (
    <SourceRoles
      locale={l}
      params={params}
      session={serviceSession.session}
      onSignOut={serviceSession.signOut}
    />
  ) : liveCollectedSource ? (
    <CollectedSource
      locale={l}
      view={tab}
      objectId={objectId}
      onState={onState}
    />
  ) : liveOnboarding ? (
    <Onboarding
      locale={l}
      stage={tab}
      expected={params.get("connection") ?? undefined}
      onState={onState}
    />
  ) : screen.id === "S01" && serviceSession && (connectionInspection || liveConnections) && (cloud || tab === "connections") ? (
    <CloudConnections
      l={l}
      route={cloud}
      params={params}
      onState={onState}
      existing={(merged) =>
        connectionInspection ? (
          <RetainedConnections locale={l} params={params} view={tab} onState={merged} />
        ) : (
          <Connections locale={l} objectId={objectId} onState={merged} />
        )
      }
    />
  ) : connectionInspection ? (
    <RetainedConnections
      locale={l}
      params={params}
      view={tab}
      onState={onState}
    />
  ) : liveConnections ? (
    <Connections
      locale={l}
      objectId={objectId}
      onState={onState}
    />
  ) : livePreservation && serviceSession ? (
    <EvidencePreservation
      locale={l}
      view={tab}
      params={params}
      session={serviceSession.session}
      onSignOut={serviceSession.signOut}
    />
  ) : liveEvidence ? (
    <EvidenceScreen
      locale={l}
      objectId={objectId}
      onState={onState}
    />
  ) : liveSourceData ? (
    <SourceData
      locale={l}
      onState={onState}
      objectId={objectId}
    />
  ) : liveReconcile ? (
    <ReconcileService key={`${serviceSession?.session.workspace}:${serviceSession?.session.user}`} locale={l} view={tab} params={params} onState={onState} onSignOut={serviceSession?.signOut} />
  ) : liveInputReview ? (
    <InputReview locale={l} objectId={objectId} onDirty={setDirty} />
  ) : liveReconciliation ? (
    <Reconciliation
      locale={l}
      onState={onState}
      objectId={objectId}
    />
  ) : liveImports ? (
    <LiveImports
      objectId={objectId}
      locale={l}
      onState={onState}
      onDirty={setDirty}
    />
  ) : screen.id === "U01" ? (
    <Overview
      view={tab}
      locale={l}
      mode={mode}
      profile="standard"
      extensionIds={[]}
      contributions={[]}
      onState={onState}
    />
  ) : screen.id === "U02" && scenario === "normal" ? (
    <Closing
      locale={l}
      mode={mode}
      profile="standard"
      extensionIds={[]}
      contributions={[]}
      onState={onState}
    />
  ) : (
    <CandidateWorkbench
      screen={screen}
      locale={l}
      mode={mode}
      tab={tab}
      objectId={objectId}
      canDiscard={canLeave}
      scope={scope}
      period={params.get("period") ?? "2026-10"}
      currency={params.get("ccy") ?? "USD"}
      organization={params.get("le") ?? "DEMO-ORG-01"}
      scenario={scenario}
      customer={portal}
      onDirty={setDirty}
      onState={onState}
    />
  );
}
