import { InternalMonths } from "../../../onboarding/setup/InternalMonths";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useService } from "../../../../service/context";
import type { AdminClient } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { loadRuns, type Reader, type Run } from "./runs-api";
import { carriedQuery, landingOf, monthHref, type DetailSection } from "./runs-model";
import { problemOf, type Problem } from "./runs-read";
import { c, sectionLabel } from "./runs-copy";
import { RunList } from "./RunList";
import { MonthPage } from "./MonthPage";
import { ChargeDetail } from "./ChargeDetail";
import { chargeOf } from "./explain-model";
import SourceEvidence, { evidenceItems } from "./SourceEvidence";
import "./screen.css";
import "./runs.css";
import "./workbench.css";

export const items = [
  "B08:list:months", "B08:list:older", "B08:month:header", "B08:month:stepper", "B08:month:rights", "B08:month:summary", "B08:month:customers", "B08:month:detail",
  "B08:month:blockers", "B08:action:record-approval", "B08:action:propose-close", "B08:action:approve-close", "B08:action:withdraw-close", "B08:state:closed-no-reopen",
  "B08:month:details", "B08:charge:top", "B08:charge:layers", "B08:charge:lines", "B08:charge:excluded", "B08:charge:fees", "B08:charge:not-charged", "B08:charge:evidence",
  "B08:charge:withheld", "B08:charge:bounds", "B08:state:loading", "B08:state:empty", "B08:state:missing", "B08:state:failed", "B08:state:denied", ...evidenceItems,
];

function readerOf(api: AdminClient): Reader {
  return { read: (path) => api.read(path) };
}

type ListPhase = { kind: "loading" } | { kind: "loaded"; runs: Run[]; next: string } | { kind: "problem"; problem: Problem };

function ListPage({ l, reader, params, query, section, unknownObject, exact, onReview }: {
  l: Locale; reader: Reader; params: URLSearchParams; query: URLSearchParams; section: DetailSection | null; unknownObject: boolean; exact: boolean; onReview: (r: string) => void;
}) {
  const [phase, setPhase] = useState<ListPhase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const [evidence, setEvidence] = useState("");
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setMore("idle");
    loadRuns(reader).then(
      (page) => { if (mine === seq.current) setPhase({ kind: "loaded", runs: page.runs, next: page.next }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [reader, turn]);
  const newest = phase.kind === "loaded" ? phase.runs[0]?.period ?? "" : "";
  useEffect(() => {
    if (newest && (section || (!unknownObject && !params.has("months") && !params.has("view") && !params.has("period")))) {
      history.replaceState(history.state, "", monthHref(newest, params, { view: section }));
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    }
  }, [section, newest, params, unknownObject]);
  const report = useCallback((r: string) => setEvidence(r), []);
  useEffect(() => {
    onReview(JSON.stringify({ phase: "bill-run-list", status: phase.kind === "problem" ? phase.problem.kind : phase.kind, runs: phase.kind === "loaded" ? phase.runs.map((r) => [r.period, r.status]) : [],
      next: phase.kind === "loaded" ? phase.next : "", section, evidence: section ? evidence : null }));
  }, [onReview, phase, section, evidence]);
  const loadMore = () => {
    if (phase.kind !== "loaded" || !phase.next || more === "busy") return;
    setMore("busy");
    const mine = seq.current;
    loadRuns(reader, phase.next).then(
      (page) => {
        if (mine !== seq.current) return;
        const seen = new Set(phase.runs.map((r) => r.period));
        setPhase({ kind: "loaded", runs: [...phase.runs, ...page.runs.filter((r) => !seen.has(r.period))], next: page.next });
        setMore("idle");
      },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  return (
    <>
      {unknownObject && <p className="b08r-notice" role="status">{c.unknownObject(l)}</p>}
      {phase.kind === "loading" ? <StateView l={l} evidence={{ kind: "loading" }} note={c.loading(l)} /> : phase.kind === "problem" ? (
        phase.problem.kind === "signed-out" ? <SignedOut l={l} /> : phase.problem.kind === "denied" ? <Denied l={l} id="b08r-denied" target={c.listLabel(l)} error={phase.problem.error} onRecheck={() => setTurn((n) => n + 1)} /> : (
          <section className="b08r-failed" role="alert" aria-labelledby="b08r-failed-title">
            <h2 id="b08r-failed-title">{c.failedTitle(l)}</h2>
            <p>{c.failedText(l)}</p>
            <Button onClick={() => setTurn((n) => n + 1)}>{c.retry(l)}</Button>
            <TechnicalRef l={l} code={phase.problem.kind === "failed" ? phase.problem.code : ""} />
          </section>
        )
      ) : (
        <RunList l={l} runs={phase.runs} next={phase.next} query={query} exact={exact} more={more === "busy"} moreFailed={more === "failed"} onMore={loadMore} />
      )}
      {section && !newest && phase.kind !== "loading" && (
        <details className="b08r-month-details" open>
          <summary><span className="b08r-summary-title">{c.detailsHead(l)}: {sectionLabel(l, section)}</span></summary>
          <SourceEvidence locale={l} params={params} view={section} base="#/billing-runs" onReview={report} />
        </details>
      )}
    </>
  );
}

export default function Screen({ locale: l, params, view, objectId, onState, onDirty }: {
  locale: Locale;
  params: URLSearchParams;
  view: string;
  objectId?: string;
  onState: (s: string, i: string[]) => void;
  onDirty: (d: boolean) => void;
}) {
  const api = useAdminClient();
  const service = useService();
  const viewer = service?.session.user ?? "";
  const reader = useMemo(() => readerOf(api), [api]);
  const target = objectId;
  const landing = landingOf(target, view);
  const query = carriedQuery(params);
  const charge = landing.kind === "month" ? chargeOf(params) : "";
  const [exact, setExact] = useState(false);
  const [names, setNames] = useState<ReadonlyMap<string, string>>(new Map());
  useEffect(() => onDirty(false), [onDirty]);
  useEffect(() => {
    let live = true;
    api.organizations({ kind: "hierarchy", limit: 1 }).then(
      (page) => { if (live) setNames(new Map(page.parties.filter((p) => p.name).map((p) => [p.id, p.name]))); },
      () => undefined,
    );
    return () => { live = false; };
  }, [api]);
  const exactToggle = (
    <label className="b08r-exact">
      <input type="checkbox" checked={exact} onChange={(e) => setExact(e.target.checked)} aria-describedby={charge ? undefined : "b08r-exact-note"} />
      {c.exact(l)}
    </label>
  );
  const review = useCallback((r: string) => onState(JSON.stringify({ screen: "B08", exact, review: JSON.parse(r) }), items), [onState, exact]);
  return (
    <section className="b08r-screen" data-layout="containers" data-b08-route={landing.kind} aria-label={c.listLabel(l)}>
      {!charge && service && <InternalMonths l={l} history />}
      {landing.kind !== "month" && <div className="b08r-head"><p className="b08r-rights">{c.rights(l)}</p>{exactToggle}</div>}
      {landing.kind === "month" && charge ? (
        <ChargeDetail key={`${landing.period}|${charge}`} l={l} reader={reader} period={landing.period} contract={charge} query={query} exact={exact} names={names} onReview={review} tools={exactToggle} />
      ) : landing.kind === "month" ? (
        <MonthPage onDirty={onDirty} tools={exactToggle} key={JSON.stringify([service?.session.workspace,viewer,landing.period])} l={l} api={api} reader={reader} period={landing.period} params={params} query={query} section={landing.section} viewer={viewer} exact={exact} names={names} onReview={review} />
      ) : (
        <ListPage l={l} reader={reader} params={params} query={query} section={landing.section} unknownObject={landing.kind === "unknown-object"} exact={exact} onReview={review} />
      )}
      {landing.kind !== "month" && (
        <div className="b08r-notes">
          <p id="b08r-exact-note">{c.exactNote(l)}</p>
        </div>
      )}
    </section>
  );
}
