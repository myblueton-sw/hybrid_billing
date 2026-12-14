import { useCallback, useEffect, useMemo, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useService } from "../../../../service/context";
import { SignedOut } from "../../../../shared/state-view/SignedOut";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import { useNarrowList } from "../../../issuance/pages/invoices/narrow";
import { validId, type Reader } from "./api";
import { listHref } from "./model";
import { useHandoffCopy } from "./copy";
import { ListView, type Context, type ListPhase } from "./List";
import { FilePage, MissingFile, type FilePhase } from "./FileView";
import Handoffs from "./Screen";
import "./handoffs.css";

export const items = [
  "I03:page:rights", "I03:scope:month", "I03:scope:refresh", "I03:ready:list", "I03:ready:generate", "I03:ready:empty", "I03:files:list", "I03:files:confirm", "I03:files:download",
  "I03:files:orphaned", "I03:files:stacked", "I03:file:facts", "I03:file:files", "I03:file:evidence", "I03:reconciliation:rows", "I03:reconciliation:totals", "I03:outcomes:plain",
  "I03:state:loading", "I03:state:no-run", "I03:state:missing", "I03:state:failed", "I03:state:denied",
];

export type HandoffTab = "handoffs" | "files" | "outcomes" | "reconciliation" | "recognition";

export default function HandoffsLive({ locale: l, params, objectId, tab, onState, onDirty }: {
  locale: Locale; params: URLSearchParams; objectId?: string; tab: string; onState: (s: string, i: string[]) => void; onDirty: (d: boolean) => void;
}) {
  const { t, raw } = useHandoffCopy();
  const service = useService();
  const session = service?.session;
  const api = useAdminClient();
  const reader = useMemo<Reader>(() => ({ read: (path) => api.read(path) }), [api]);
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
  const revision = useCallback(() => api.retention().then((r) => r.revision), [api]);
  const report = useCallback((state: Record<string, unknown>) => onState(JSON.stringify({ screen: "I03", read: "exports", narrow, tab, ...state }), items), [onState, narrow, tab]);
  const onList = useCallback((p: ListPhase) => report({
    route: "list", status: p.kind === "problem" ? p.problem.kind : p.kind, period: p.kind === "loaded" ? p.period : "",
    ready: p.kind === "loaded" ? p.list.ready.map((r) => r.document) : [], ready_state: p.kind === "loaded" ? p.list.ready_state : null,
    files: p.kind === "loaded" ? p.list.exports.map((r) => [r.export, r.state, r.document_state, r.orphaned]) : [],
  }), [report]);
  const onFile = useCallback((p: FilePhase) => report({
    route: "file", export: objectId ?? "", status: p.kind === "problem" ? p.problem.kind : p.kind, state: p.kind === "loaded" ? p.detail.state : null,
    document_state: p.kind === "loaded" ? p.detail.document_state : null, rows: p.kind === "loaded" ? p.detail.lines.length : null,
  }), [report, objectId]);
  const detail = objectId !== undefined;
  const ctx: Context | null = session ? { l, api, csrf: session.csrf, user: session.user, names, revision, query: params } : null;
  const shown = (detail && tab === "handoffs" ? "files" : tab) as HandoffTab;
  const body = () => {
    if (!ctx) return <SignedOut l={l} />;
    if (shown === "recognition") return <Handoffs screenId="I03" locale={l} params={params} view="recognition" onState={onState} onDirty={onDirty} />;
    if (shown === "outcomes") return <section className="i03-block"><p className="i03-text">{t(l, "outcomesPlain")}</p></section>;
    if (!detail) {
      if (shown === "handoffs") return <ListView ctx={ctx} reader={reader} width={narrow ? "narrow" : "wide"} onPhase={onList} />;
      return <section className="i03-block" data-i03-select="true"><p className="i03-text"><Fill text={raw(l, "selectFile")} values={{ link: <a href={listHref(params)}>{t(l, "handoffsLink")}</a> }} /></p></section>;
    }
    if (!validId(objectId)) return <MissingFile l={l} query={params} />;
    return <FilePage key={objectId} ctx={ctx} reader={reader} id={objectId} tab={shown === "reconciliation" ? "reconciliation" : "files"} onPhase={onFile} />;
  };
  return (
    <section className="i03-screen" data-layout="containers" data-i03-route={detail ? "file" : "list"} data-i03-tab={shown} dir={l === "ar" ? "rtl" : "ltr"} aria-label={t(l, "pageLabel")}>
      {body()}
    </section>
  );
}
