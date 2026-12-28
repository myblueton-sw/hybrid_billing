import { PeriodPicker } from "../../../../shared/controls/PeriodPicker";
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import type { ScreenProps, Locale } from "../../../../shared/types";
import { useLocation } from "../../../../shared/navigation";
import { useAdminClient, useOperatingMode } from "../../../../service/context";
import { shellCopy } from "../../../../app/shell-copy";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import { loadRuns } from "../../../calculation/pages/billing-runs/runs-api";
import { monthHref } from "../../../calculation/pages/billing-runs/runs-model";
import { problemOf, type Problem } from "../../../calculation/pages/billing-runs/runs-read";
import { pageOf } from "../../../history/pages/activity-history/api";
import { loadSummary, type Reader, type Summary } from "./summary-api";
import { anchorHref, anchorId, anchorOfView, askedPeriod, carried, homeQuery, periodHref, periodOptions, screenHref, type Anchor } from "./home-model";
import { useHomeCopy } from "./home-copy";
import { asOfText, BillRunBody, MoneyBody } from "./MoneyRun";
import { ActionList, DuesBody, RecentBody, type Recent } from "./WorkLists";
import "./focus.css";
import "./home.css";

export const items = [
  "U01:scope:period", "U01:scope:period-source", "U01:heading:settlement", "U01:nav:anchors", "U01:money:figures", "U01:money:change", "U01:money:counts",
  "U01:bill-run:stepper", "U01:bill-run:previous", "U01:bill-run:link", "U01:actions:list", "U01:actions:unavailable", "U01:actions:who", "U01:actions:see-all",
  "U01:due-dates:buckets", "U01:changes:recent", "U01:link:cost-explorer", "U01:anchor:legacy-keys", "U01:layout:mobile-order", "U01:state:loading",
  "U01:state:failed", "U01:state:denied", "U01:state:no-bill-run",
];

type Phase = { kind: "loading" } | { kind: "loaded"; summary: Summary } | { kind: "problem"; problem: Problem };

const narrowQuery = "(max-width: 767px)";
function useNarrow(): boolean {
  return useSyncExternalStore(
    (callback) => {
      if (typeof window === "undefined" || !window.matchMedia) return () => undefined;
      const list = window.matchMedia(narrowQuery);
      list.addEventListener("change", callback);
      return () => list.removeEventListener("change", callback);
    },
    () => (typeof window !== "undefined" && !!window.matchMedia ? window.matchMedia(narrowQuery).matches : false),
    () => false,
  );
}

export function sectionOrder(narrow: boolean, dues: boolean): Anchor[] {
  const order: Anchor[] = narrow ? ["actions", "money", "bill-run", "due-dates", "changes"] : ["money", "actions", "bill-run", "due-dates", "changes"];
  return dues ? order : order.filter((a) => a !== "due-dates");
}

export function Section({ l, anchor, children }: { l: Locale; anchor: Anchor; children: ReactNode }) {
  const { anchorLabel } = useHomeCopy();
  return (
    <section id={anchorId(anchor)} className="u01-section" aria-labelledby={anchorId(anchor) + "-title"} data-u01-section={anchor}>
      <h2 id={anchorId(anchor) + "-title"} tabIndex={-1}>{anchorLabel(l, anchor)}</h2>
      {children}
    </section>
  );
}

export function HomeBody({ l, summary, query, recent, narrow, onJump, scope }: {
  l: Locale; summary: Summary; query: URLSearchParams; recent: Recent; narrow: boolean; scope?: ReactNode; onJump?: (a: Anchor) => void;
}) {
  const { h, anchorLabel } = useHomeCopy();
  const keep = carried(query);
  const order = sectionOrder(narrow, !!summary.dues);
  const body: Record<Anchor, ReactNode> = {
    money: <MoneyBody l={l} money={summary.money} period={summary.period} />,
    "bill-run": <BillRunBody l={l} run={summary.billRun} monthLink={monthHref(summary.period, keep)} closingLink={screenHref("U02", query)} />,
    actions: <ActionList l={l} actions={summary.actions} period={summary.period} query={query} seeAll={monthHref(summary.period, keep)} />,
    "due-dates": summary.dues ? <DuesBody l={l} dues={summary.dues} /> : null,
    changes: (
      <RecentBody l={l} recent={recent} allHref={screenHref("R02", query)} entryHref={(id) => screenHref("R02", query, { view: "detail", "hist-entry": id })} />
    ),
  };
  const section = (a: Anchor) => <Section key={a} l={l} anchor={a}>{body[a]}</Section>;
  const work: Anchor[] = ["bill-run", "actions", "due-dates"];
  return (
    <>
      <div className="u01-headline">
        <header className="u01-heading">
          <h2>{h.heading(l, { month: summary.period })}</h2>
          <p className="u01-muted">{asOfText(l, summary.asOf)}</p>
        </header>
        {scope}
        <details className="home-jump"><summary>{h.onThisPage(l)}</summary>
        <nav className="u01-anchors" aria-label={h.onThisPage(l)}>
          <ul>
            {order.map((a) => (
              <li key={a}>
                <a href={anchorHref(a, query)} onClick={(e) => { if (onJump) { e.preventDefault(); onJump(a); } }}>{anchorLabel(l, a)}</a>
              </li>
            ))}
          </ul>
        </nav></details>
      </div>
      {narrow ? <>{order.map(section)}</> : (
        <>
          {section("money")}
          <div className="u01-work" data-dues={summary.dues ? "true" : "false"}>{order.filter((a) => work.includes(a)).map(section)}</div>
          {section("changes")}
        </>
      )}
      <p className="u01-explorer">
        <Fill text={h.costExplorer(l)} values={{ link: <a href={screenHref("S04", query, { view: "overview" })}>{h.costExplorerLink(l)}</a> }} />
      </p>
    </>
  );
}

export function ScopeBar({ l, summary, periods, query, refresh }: { l: Locale; summary: Summary | null; periods: readonly string[]; query: URLSearchParams; refresh?: ReactNode }) {
  const { h, sourceLabel, scopeNote } = useHomeCopy();
  const mode = useOperatingMode();
  const asked = askedPeriod(query);
  const options = periodOptions(summary, periods);
  return (
    <div className="u01-scope" role="group" aria-label={h.scopeLabel(l)}>
      <div className="u01-field">
        <span>{h.month(l)}</span>
        <PeriodPicker l={l} label={h.month(l)} value={asked} periods={options} resolved={summary?.period}
          automatic={asked ? (l === "ko" ? "기본 월로 돌아가기" : l === "ar" ? "العودة إلى الشهر الافتراضي" : "Use default month") : h.defaultMonth(l, { period: summary?.period ?? "—" })}
          onChange={period => { location.hash = periodHref(query, period); }} />
      </div>
      {refresh && <div className="u01-refresh">{refresh}</div>}
      <details className="home-scope-info">
        <summary>{h.scopeLabel(l)}</summary>
      {summary && (
        <p className="u01-source">
          <Fill text={h.shownBecause(l, { period: "{period}", source: "{source}" })} values={{ period: <bdi dir="ltr">{summary.period}</bdi>, source: <strong>{sourceLabel(l, summary.source)}</strong> }} />
        </p>
      )}
      <p className="u01-muted u01-scope-note">{scopeNote(l)}</p>
      </details>
      {!mode.known && <p className="u01-muted u01-scope-note" role="note" data-u01-mode-notice="">{shellCopy.profileUnset(l)}</p>}
    </div>
  );
}

export default function Screen({ locale: l, onState }: ScreenProps & { view?: string }) {
  const { h } = useHomeCopy();
  const hash = useLocation();
  const query = useMemo(() => homeQuery(hash), [hash]);
  const asked = askedPeriod(query);
  const jumpTo = anchorOfView(query.get("view"));
  const api = useAdminClient();
  const reader = useMemo<Reader>(() => ({ read: (path) => api.read(path) }), [api]);
  const narrow = useNarrow();
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [periods, setPeriods] = useState<string[]>([]);
  const [recent, setRecent] = useState<Recent>({ kind: "loading" });
  const seq = useRef(0);
  const jumped = useRef("");
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setRecent({ kind: "loading" });
    loadSummary(reader, asked).then(
      (summary) => { if (mine === seq.current) setPhase({ kind: "loaded", summary }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    reader.read("/history?limit=5").then(
      (body) => {
        if (mine !== seq.current) return;
        try {
          setRecent({ kind: "loaded", entries: pageOf(body).entries.slice(0, 5) });
        } catch {
          setRecent({ kind: "failed" });
        }
      },
      (error) => { if (mine === seq.current) setRecent({ kind: problemOf(error).kind === "denied" ? "denied" : "failed" }); },
    );
    loadRuns(reader).then(
      (page) => { if (mine === seq.current) setPeriods(page.runs.map((r) => r.period)); },
      () => undefined,
    );
    return () => { seq.current++; };
  }, [reader, asked, turn]);
  const jump = useCallback((a: Anchor, replace = true) => {
    const section = document.getElementById(anchorId(a));
    if (!section) return;
    section.scrollIntoView({ block: "start" });
    document.getElementById(anchorId(a) + "-title")?.focus({ preventScroll: true });
    if (replace) history.replaceState(history.state, "", anchorHref(a, new URLSearchParams(location.hash.split("?")[1] ?? "")));
  }, []);
  const loaded = phase.kind === "loaded";
  useEffect(() => {
    const key = `${jumpTo}:${asked}:${turn}`;
    if (!loaded || !jumpTo || jumped.current === key) return;
    jumped.current = key;
    requestAnimationFrame(() => jump(jumpTo, false));
  }, [loaded, jumpTo, asked, turn, jump]);
  useEffect(() => {
    const s = phase.kind === "loaded" ? phase.summary : null;
    onState(JSON.stringify({
      screen: "U01", read: "settlement.summary", status: phase.kind === "problem" ? phase.problem.kind : phase.kind, period: s?.period ?? null, source: s?.source ?? null,
      asOf: s?.asOf ?? null, actions: s ? s.actions.map((a) => [a.kind, a.state, a.count]) : [], dues: s ? (s.dues?.state ?? "omitted") : null,
      recent: recent.kind, view: query.get("view"), anchor: jumpTo, narrow,
    }), items);
  }, [onState, phase, recent, query, jumpTo, narrow]);
  const summary = phase.kind === "loaded" ? phase.summary : null;
  const problem = phase.kind === "problem" ? phase.problem : null;
  if (problem?.kind === "denied") {
    return (
      <section className="u01-home" data-layout="containers" aria-label={h.pageLabel(l)}>
        <Denied l={l} id="u01-denied" target={h.summaryLabel(l)} error={problem.error} onRecheck={() => setTurn((n) => n + 1)} wholePage />
      </section>
    );
  }
  const scope = (
      <div className="u01-top">
        <ScopeBar l={l} summary={summary} periods={periods} query={query} refresh={<RefreshButton onClick={() => setTurn((n) => n + 1)} busy={phase.kind === "loading"}>{h.refresh(l)}</RefreshButton>} />
      </div>
  );
  return (
    <section className="u01-home" data-layout="containers" data-u01-state={phase.kind} aria-label={h.pageLabel(l)}>
      {!summary && scope}
      {phase.kind === "loading" && <StateView l={l} evidence={{ kind: "loading" }} note={h.loading(l)} />}
      {problem?.kind === "signed-out" && <SignedOut l={l} />}
      {problem && problem.kind !== "signed-out" && (
        <section className="u01-failed" role="alert" aria-labelledby="u01-failed-title">
          <h2 id="u01-failed-title">{h.failedTitle(l)}</h2>
          <p>{h.failedText(l)}</p>
          <Button onClick={() => setTurn((n) => n + 1)}>{h.retry(l)}</Button>
          <TechnicalRef l={l} code={problem.kind === "failed" ? problem.code : "unsupported_command"} />
        </section>
      )}
      {summary && <HomeBody l={l} summary={summary} query={query} recent={recent} narrow={narrow} onJump={jump} scope={scope} />}
    </section>
  );
}
