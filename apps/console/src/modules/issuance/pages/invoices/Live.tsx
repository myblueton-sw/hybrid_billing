import { useCallback, useEffect, useMemo, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useService } from "../../../../service/context";
import { SignedOut } from "../../../../shared/state-view/SignedOut";
import { draftReadClient } from "../approval-inbox/drafts/client";
import { useNarrowList } from "../../../../shared/narrow-list";
import { validId, type DraftReader, type Reader, type RunRead } from "./api";
import { listHref, runLinkOf, runStateOf } from "./model";
import { useInvoiceCopy } from "./copy";
import { ListView, type ListPhase } from "./List";
import { DetailPage, type DetailPhase } from "./Detail";
import { CorrectionsMonth, type MonthPhase } from "./CorrectionsMonth";
import "./invoices.css";

export const items = [
  "I01:page:rights", "I01:scope:month", "I01:scope:customer", "I01:scope:refresh", "I01:list:customer", "I01:list:review", "I01:list:total", "I01:list:run",
  "I01:list:charge", "I01:list:count", "I01:list:totals", "I01:list:stacked", "I01:detail:back", "I01:detail:facts", "I01:detail:charge", "I01:detail:run",
  "I01:detail:record", "I01:detail:corrections", "I01:corrections:chain", "I01:corrections:totals", "I01:corrections:credit", "I01:corrections:reissue", "I01:corrections:approve", "I01:corrections:withdraw", "I01:corrections:list", "I01:list:corrected", "I01:corrections:month", "I01:corrections:suggested", "I01:corrections:unlinked", "I01:detail:lines", "I01:detail:evidence", "I01:state:loading", "I01:state:empty", "I01:state:missing", "I01:state:failed", "I01:state:denied",
];

const runSummary = (run: RunRead | null) => (run ? (run.kind === "loaded" ? { status: run.run.status, rows: run.rows.length, partial: run.partial } : run.kind) : null);

export default function InvoicesLive({ locale: l, params, objectId, view = "", onState, onDirty }: {
  locale: Locale; params: URLSearchParams; objectId?: string; view?: string; onState: (s: string, i: string[]) => void; onDirty: (d: boolean) => void;
}) {
  const { t } = useInvoiceCopy();
  const service = useService();
  const session = service?.session;
  const api = useAdminClient();
  const reader = useMemo<Reader>(() => ({ read: (path) => api.read(path) }), [api]);
  const client = useMemo<DraftReader | null>(() => (session ? draftReadClient(session) : null), [session]);
  const narrow = useNarrowList();
  const [names, setNames] = useState<ReadonlyMap<string, string>>(new Map());
  useEffect(() => {
    let live = true;
    api.organizations({ kind: "hierarchy", limit: 1 }).then(
      (page) => { if (live) setNames(new Map(page.parties.filter((p) => p.name).map((p) => [p.id, p.name]))); },
      () => undefined,
    );
    return () => { live = false; };
  }, [api]);
  useEffect(() => onDirty(false), [onDirty]);
  const report = useCallback((state: Record<string, unknown>) => onState(JSON.stringify({ screen: "I01", read: "issuance_draft", narrow, ...state }), items), [onState, narrow]);
  const onList = useCallback((p: ListPhase, period: string, run: RunRead | null) => report({
    route: "list", status: p.kind === "problem" ? p.problem.kind : p.kind, period, count: p.kind === "loaded" ? p.docs.count : null,
    rows: p.kind === "loaded" ? p.docs.rows.filter((r) => r.period === period).map((r) => [r.draft, r.review_state, runStateOf(runLinkOf(run, r.contract))]) : [], run: runSummary(run),
  }), [report]);
  const onDetail = useCallback((p: DetailPhase, run: RunRead | null) => report({
    route: "detail", document: objectId ?? "", status: p.kind === "problem" ? p.problem.kind : p.kind,
    review: p.kind === "loaded" ? p.row.review_state : null, lines: p.kind === "loaded" ? p.inspection.count : null, run: p.kind === "loaded" ? runStateOf(runLinkOf(run, p.row.contract)) : null,
  }), [report, objectId]);
  const onMonth = useCallback((p: MonthPhase) => report({
    route: "corrections", status: p.docs.kind === "problem" ? p.docs.problem.kind : p.docs.kind, period: p.period, run: runSummary(p.run),
    corrections: p.corrections ? (p.corrections.kind === "loaded" ? { rows: p.corrections.list.corrections.length, chains: p.corrections.list.chains.length, partial: p.corrections.list.partial, more: p.corrections.more } : p.corrections.kind) : null,
  }), [report]);
  const detail = objectId !== undefined;
  const month = !detail && view === "corrections";
  return (
    <section className="i01-screen" data-layout="containers" data-i01-route={detail ? "detail" : month ? "corrections" : "list"} aria-label={t(l, "pageLabel")}>
      {!client ? <SignedOut l={l} /> : month ? (
        <CorrectionsMonth l={l} client={client} reader={reader} query={params} onPhase={onMonth} />
      ) : !detail ? (
        <ListView l={l} client={client} reader={reader} query={params} width={narrow ? "narrow" : "wide"} names={names} onPhase={onList} />
      ) : validId(objectId) ? (
        <DetailPage key={objectId} l={l} client={client} reader={reader} api={api} id={objectId} query={params} names={names} user={session?.user ?? ""} onPhase={onDetail} />
      ) : (
        <>
          <p className="i01-back"><a href={listHref(params)}>{t(l, "back")}</a></p>
          <section className="i01-block" role="alert" aria-labelledby="i01-missing-title">
            <h2 id="i01-missing-title">{t(l, "missingTitle")}</h2>
            <p>{t(l, "missingText")}</p>
          </section>
        </>
      )}
    </section>
  );
}
