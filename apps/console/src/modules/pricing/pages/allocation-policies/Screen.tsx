import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useService } from "../../../../service/context";
import type { AdminClient } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { loadPoolAt, loadPools, type Loaded, type PoolSummary, type Reader } from "./api";
import { readRevision } from "./Actions";
import { carriedQuery, landingOf, poolHref, problemOf, tabOf, type Problem, type Tab } from "./model";
import { c, tabText } from "./copy";
import { PoolList } from "./PoolList";
import { PoolDetail } from "./PoolDetail";
import "./screen.css";

export const items = [
  "B03:page:rights", "B03:list:pools", "B03:list:approval", "B03:list:runs", "B03:list:chargebacks", "B03:list:more", "B03:detail:header", "B03:detail:chosen-run",
  "B03:detail:conservation", "B03:detail:unbalanced", "B03:detail:by-bearer", "B03:detail:status", "B03:detail:version", "B03:detail:steps", "B03:detail:versions",
  "B03:detail:runs", "B03:detail:run-facts", "B03:detail:settlements", "B03:detail:shares", "B03:detail:totals", "B03:detail:uses", "B03:detail:review",
  "B03:detail:differences", "B03:detail:publication", "B03:action:approve", "B03:action:review", "B03:action:publish", "B03:action:settle-approve", "B03:action:withdraw",
  "B03:money:precision", "B03:state:loading", "B03:state:empty", "B03:state:missing", "B03:state:failed", "B03:state:denied", "B03:state:signed-out",
];

type Phase<T> = { kind: "loading" } | { kind: "loaded"; data: T } | { kind: "problem"; problem: Problem };

function ProblemView({ l, problem, onRetry, id }: { l: Locale; problem: Problem; onRetry: () => void; id: string }) {
  if (problem.kind === "signed-out") return <SignedOut l={l} />;
  if (problem.kind === "denied") return <Denied l={l} id={`${id}-denied`} target={c.listTitle(l)} error={problem.error} onRecheck={onRetry} />;
  if (problem.kind === "missing") {
    return (
      <section className="b03-panel b03-empty" role="alert" aria-labelledby={`${id}-missing`} data-b03-state="missing">
        <h2 id={`${id}-missing`}>{c.missingTitle(l)}</h2>
        <p className="b03-text">{c.missingText(l)}</p>
      </section>
    );
  }
  return (
    <section className="b03-panel b03-empty" role="alert" aria-labelledby={`${id}-failed`} data-b03-state="failed">
      <h2 id={`${id}-failed`}>{c.failedTitle(l)}</h2>
      <p className="b03-text">{c.failedText(l)}</p>
      <Button onClick={onRetry}>{c.retry(l)}</Button>
      <TechnicalRef l={l} code={problem.code} />
    </section>
  );
}

function ListPage({ l, reader, query, tab, viewer, unknown, onReview }: { l: Locale; reader: Reader; query: URLSearchParams; tab: Tab; viewer: string; unknown: boolean; onReview: (r: object) => void }) {
  const [phase, setPhase] = useState<Phase<{ pools: PoolSummary[]; next: string }>>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setMore("idle");
    loadPools(reader).then(
      (page) => { if (mine === seq.current) setPhase({ kind: "loaded", data: page }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [reader, turn]);
  useEffect(() => {
    onReview({ phase: "list", status: phase.kind === "problem" ? phase.problem.kind : phase.kind, pools: phase.kind === "loaded" ? phase.data.pools.map((p) => [p.id, p.latest.version, p.latest.approval, p.chargebacks.length]) : [], next: phase.kind === "loaded" ? phase.data.next : "" });
  }, [onReview, phase]);
  const loadMore = () => {
    if (phase.kind !== "loaded" || !phase.data.next || more === "busy") return;
    setMore("busy");
    const mine = seq.current;
    loadPools(reader, phase.data.next).then(
      (page) => {
        if (mine !== seq.current) return;
        const seen = new Set(phase.data.pools.map((p) => p.id));
        setPhase({ kind: "loaded", data: { pools: [...phase.data.pools, ...page.pools.filter((p) => !seen.has(p.id))], next: page.next } });
        setMore("idle");
      },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  return (
    <>
      {unknown && <p className="b03-notice" role="status">{c.unknownLink(l)}</p>}
      {phase.kind === "loading" ? <div data-b03-state="loading"><StateView l={l} evidence={{ kind: "loading" }} note={c.loading(l)} /></div> : phase.kind === "problem" ? (
        <ProblemView l={l} id="b03-list" problem={phase.problem} onRetry={() => setTurn((n) => n + 1)} />
      ) : (
        <PoolList l={l} pools={phase.data.pools} next={phase.data.next} query={query} viewer={viewer} more={more === "busy"} moreFailed={more === "failed"} onMore={loadMore} chooseFor={tab === "policies" ? "" : tabText(l, tab)} />
      )}
    </>
  );
}

function DetailPage({ l, api, reader, id, version, run, query, tab, viewer, onReview }: {
  l: Locale; api: AdminClient; reader: Reader; id: string; version: number; run: string; query: URLSearchParams; tab: Tab; viewer: string; onReview: (r: object) => void;
}) {
  const [phase, setPhase] = useState<Phase<Loaded>>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [notice, setNotice] = useState("");
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    loadPoolAt(reader, readRevision(api), id, version, run).then(
      (loaded) => { if (mine === seq.current) setPhase({ kind: "loaded", data: loaded }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [reader, api, id, version, run, turn]);
  useEffect(() => {
    const d = phase.kind === "loaded" ? phase.data.detail : null;
    onReview({ phase: "detail", pool: id, version: d?.version.version ?? version, run: d?.run?.id ?? run, tab, status: phase.kind === "problem" ? phase.problem.kind : phase.kind, approval: d?.version.approval ?? null, state: d?.run?.state ?? null, balanced: d?.run?.conservation?.balanced ?? null });
  }, [onReview, phase, id, version, run, tab]);
  const changed = useCallback((message: string) => { setNotice(message); setTurn((n) => n + 1); }, []);
  const reload = useCallback(() => { setNotice(""); setPhase({ kind: "loading" }); setTurn((n) => n + 1); }, []);
  return (
    <>
      <p className="b03-back"><a href={poolHref(query)}>{c.back(l)}</a></p>
      <p className="sr-only" role="status" aria-live="polite">{notice}</p>
      {notice && <p className="b03-notice" aria-hidden="true">{notice}</p>}
      {phase.kind === "loading" ? <div data-b03-state="loading"><StateView l={l} evidence={{ kind: "loading" }} note={c.loadingPool(l)} /></div> : phase.kind === "problem" ? (
        <ProblemView l={l} id="b03-detail" problem={phase.problem} onRetry={() => setTurn((n) => n + 1)} />
      ) : (
        <PoolDetail key={phase.data.revision} l={l} api={api} detail={phase.data.detail} revision={phase.data.revision} chosen={phase.data.chosen} query={query} tab={tab} viewer={viewer} onChanged={changed} onReload={reload} />
      )}
    </>
  );
}

export default function Screen({ locale: l, params, view, onState, onDirty }: {
  locale: Locale;
  params: URLSearchParams;
  view: string;
  onState: (s: string, items: string[]) => void;
  onDirty: (dirty: boolean) => void;
  canDiscard?: () => boolean;
}) {
  const api = useAdminClient();
  const service = useService();
  const viewer = service?.session.user ?? "";
  const reader = useMemo<Reader>(() => ({ read: (path) => api.read(path) }), [api]);
  const landing = landingOf(params);
  const query = carriedQuery(params);
  const tab = tabOf(view);
  useEffect(() => onDirty(false), [onDirty]);
  const review = useCallback((r: object) => onState(JSON.stringify({ screen: "B03", source: "shared-pools", review: r }), items), [onState]);
  return (
    <section className="b03-screen" data-layout="containers" data-copy={l === "en" ? undefined : "draft"} data-b03-route={landing.kind} aria-label={c.listTitle(l)}>
      <div className="b03-head">
        <details><summary>{l==="ko"?"작업 범위와 권한":l==="ar"?"المهام والصلاحيات":"Tasks and permissions"}</summary><p className="b03-rights">{c.rights(l)} <span className="b03-muted">{c.rightsSource(l)}</span></p></details>
      </div>
      {landing.kind === "pool" ? (
        <DetailPage key={`${landing.id}|${landing.version}|${landing.run}`} l={l} api={api} reader={reader} id={landing.id} version={landing.version} run={landing.run} query={query} tab={tab} viewer={viewer} onReview={review} />
      ) : (
        <ListPage l={l} reader={reader} query={query} tab={tab} viewer={viewer} unknown={landing.kind === "unknown"} onReview={review} />
      )}
    </section>
  );
}
