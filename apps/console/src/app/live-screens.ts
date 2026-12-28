import type { PlanningScreen } from "../planning/registry";
import type { Audience } from "../planning/routing";
import { remainingIds } from "./remaining-screens";

export type LiveRoute = { objectId?: string; tab?: string; step?: string };

export function liveScreens(screen: PlanningScreen | null | undefined, audience: Audience, params: URLSearchParams, signedIn: boolean, route: LiveRoute) {
  const liveImports =
    screen?.id === "S03" &&
    audience === "admin" &&
    params.get("service") === "local";
  const liveInputReview = screen?.id === "S06" && signedIn && !!route.objectId;
  const liveReconcile = screen?.id === "S06" && signedIn && !route.objectId && params.get("service") !== "local";
  const liveMeters = screen?.id === "B02" && signedIn;
  const liveReconciliation =
    screen?.id === "S06" &&
    audience === "admin" &&
    params.get("service") === "local";
  const liveSourceData =
    screen?.id === "S04" &&
    audience === "admin" &&
    params.get("service") === "local";
  const liveEvidence =
    screen?.id === "S05" &&
    audience === "admin" &&
    params.get("service") === "local";
  const livePreservation = screen?.id === "S05" && signedIn && !liveEvidence;
  const liveConnections =
    screen?.id === "S01" &&
    audience === "admin" &&
    params.get("service") === "local";
  const liveOnboarding =
    screen?.id === "S02" &&
    audience === "admin" &&
    params.get("service") === "local";
  const liveNormalized =
    screen?.id === "S04" &&
    signedIn &&
    params.get("service") !== "local" &&
    params.get("source") !== "collected";
  const liveRoles =
    screen?.id === "S02" &&
    signedIn &&
    !liveOnboarding &&
    (params.get("view") ?? route.tab ?? route.step) === "permissions";
  const cloudOnboarding = screen?.id === "S02" && audience === "admin" && signedIn && !liveOnboarding && !liveRoles && params.get("service") !== "preview";
  const liveCollectedSource =
    screen?.id === "S04" &&
    audience === "admin" &&
    params.get("service") !== "local" &&
    !liveNormalized;
  const liveCredits = screen?.id === "B11" && audience === "admin";
  const liveClaims = screen?.id === "B10" && audience === "admin";
  const liveInbox = screen?.id === "B09" && audience === "admin";
  const liveBilling = screen?.id === "B08" && audience === "admin";
  const liveCustomers = screen?.id === "O04" && audience === "admin";
  const liveInvoices = screen?.id === "I01" && audience === "admin";
  const liveReports = screen?.id === "R01" && audience === "admin";
  const liveHandoffs = screen?.id === "I03" && audience === "admin";
  const liveMarketplace = screen?.id === "B07" && audience === "admin";
  const liveCommitments = screen?.id === "B06" && audience === "admin";
  const liveFx = screen?.id === "B05" && audience === "admin";
  const liveRates = screen?.id === "B04" && audience === "admin";
  const liveAllocation = screen?.id === "B03" && audience === "admin";
  const livePricing =
    (screen?.id === "B01" ||
      liveAllocation ||
      liveRates ||
      liveFx ||
      liveCommitments ||
      liveMarketplace) &&
    audience === "admin";
  const liveOverview = screen?.id === "U01" && audience === "admin";
  const liveIntake =
    screen?.id === "S03" &&
    !liveImports &&
    signedIn &&
    params.get("source") !== "receipts";
  const receiptInspection =
    screen?.id === "S03" && !liveImports && !liveIntake && audience === "admin";
  const connectionInspection =
    screen?.id === "S01" &&
    !liveConnections &&
    !route.objectId &&
    audience === "admin";
  const remaining = screen
    ? remainingIds.has(screen.id) && !liveImports && !liveMeters && !liveInvoices && !liveReports && !liveHandoffs
    : false;
  const liveReadWorkbench =
    livePricing || liveBilling || liveInbox || liveClaims || liveCredits;
  const liveService =
    remaining ||
    liveReadWorkbench ||
    liveCollectedSource ||
    liveOverview ||
    liveCustomers ||
    liveInvoices ||
    liveReports ||
    liveHandoffs ||
    liveImports ||
    liveInputReview ||
    liveReconcile ||
    liveMeters ||
    liveReconciliation ||
    liveSourceData ||
    liveEvidence ||
    livePreservation ||
    liveNormalized ||
    cloudOnboarding ||
    liveRoles ||
    liveConnections ||
    connectionInspection ||
    liveOnboarding;
  return { cloudOnboarding, liveImports, liveInputReview, liveReconcile, liveMeters, liveReconciliation, liveSourceData, liveEvidence, livePreservation, liveConnections, liveOnboarding, liveNormalized, liveRoles, liveCollectedSource, liveCredits, liveClaims, liveInbox, liveBilling, liveCustomers, liveInvoices, liveReports, liveHandoffs, liveMarketplace, liveCommitments, liveFx, liveRates, liveAllocation, livePricing, liveOverview, liveIntake, receiptInspection, connectionInspection, remaining, liveReadWorkbench, liveService };
}

export type LiveScreens = ReturnType<typeof liveScreens>;
