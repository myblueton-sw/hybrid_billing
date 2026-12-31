import { operationsSuffix } from "../../../../shared/scope-query";
import { useEffect, useMemo, useRef, useState } from "react";
import { useAdminClient } from "../../../../service/context";
import type { AdminClient } from "../../../../service/admin";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { Field } from "../../../../shared/controls/Field";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import type { Locale } from "../../../../shared/types";
import { groups, loadEntry, loadPage, periodProblem, ReadRefused, tokenPattern, type Entry, type Filters, type HistoryPage, type Reader } from "./api";
import { c, groupLabel, tabLabel, views, type View } from "./copy";
import { Action, ActivityTable, Coverage, Empty, formatTime, ltr, ObjectCell, PathText, Person, Result, Time } from "./Parts";
import "./screen.css";

type Loaded = { page: HistoryPage; entries: Entry[]; next: string; stopped: boolean; more: "idle" | "loading" | "failed" };
type Phase =
  | { kind: "loading" }
  | { kind: "loaded"; data: Loaded; entry?: Entry | null }
  | { kind: "failed"; code: string }
  | { kind: "signed-out" }
  | { kind: "denied"; code: string };

const items = [
  "R02:filter:group",
  "R02:filter:actor",
  "R02:filter:period",
  "R02:control:time",
  "R02:data:entries",
  "R02:action:older",
  "R02:data:entry",
  "R02:data:coverage",
  "R02:state:async",
];

export function readerOf(api: AdminClient): Reader {
  return { read: (path) => api.read(path) };
}

export function filtersOf(params: URLSearchParams): Filters {
  const group = params.get("hist-group") ?? "";
  return {
    group: (groups as readonly string[]).includes(group) ? group : "",
    actor: params.get("hist-actor") ?? "",
    from: params.get("hist-from") ?? "",
    to: params.get("hist-to") ?? "",
  };
}

function hashWith(params: URLSearchParams, changes: Record<string, string>): string {
  const next = new URLSearchParams(params);
  for (const [k, v] of Object.entries(changes)) {
    if (v) next.set(k, v);
    else next.delete(k);
  }
  return `#/history?${next}`;
}

function failure(e: unknown): Phase {
  if (e instanceof ReadRefused) return e.failure === "unauthenticated" ? { kind: "signed-out" } : { kind: "denied", code: e.code };
  return { kind: "failed", code: (e as { code?: string })?.code || (e as Error)?.message || "unavailable" };
}

export function FilterBar({ l, filters, actors, utc, onChange }: { l: Locale; filters: Filters; actors: { id: string; name: string }[]; utc: boolean; onChange: (changes: Record<string, string>) => void }) {
  const problem = periodProblem(filters);
  const filtered = !!(filters.group || filters.actor || filters.from || filters.to);
  return (
    <div className="r02-filters" role="group" aria-label={c.filters(l)}>
      <Field l={l} id="r02-group" label={c.group(l)} className="r02-field">
        {(control) => (
          <select {...control} value={filters.group} onChange={(e) => onChange({ "hist-group": e.target.value })}>
            <option value="">{c.allGroups(l)}</option>
            {groups.map((g) => <option key={g} value={g}>{groupLabel(l, g)}</option>)}
          </select>
        )}
      </Field>
      {actors.length > 1 && (
        <Field l={l} id="r02-actor" label={c.person(l)} className="r02-field">
          {(control) => (
            <select {...control} value={filters.actor} onChange={(e) => onChange({ "hist-actor": e.target.value })}>
              <option value="">{c.allPeople(l)}</option>
              {actors.map((a) => <option key={a.id} value={a.id}>{a.name || a.id}</option>)}
            </select>
          )}
        </Field>
      )}
      <Field l={l} id="r02-from" label={c.from(l)} className="r02-field r02-date" error={problem === "from" ? c.badFrom(l) : undefined}>
        {(control) => <input {...control} type="date" value={filters.from} max={filters.to || undefined} onChange={(e) => onChange({ "hist-from": e.target.value })} />}
      </Field>
      <Field l={l} id="r02-to" label={c.to(l)} className="r02-field r02-date" error={problem === "to" ? c.badTo(l) : problem === "order" ? c.badOrder(l) : undefined}>
        {(control) => <input {...control} type="date" value={filters.to} min={filters.from || undefined} onChange={(e) => onChange({ "hist-to": e.target.value })} />}
      </Field>
      <fieldset className="r02-times">
        <legend>{c.times(l)}</legend>
        <label>
          <input type="radio" name="r02-time" checked={!utc} onChange={() => onChange({ "hist-time": "" })} /> {c.local(l)}
        </label>
        <label>
          <input type="radio" name="r02-time" checked={utc} onChange={() => onChange({ "hist-time": "utc" })} /> {c.utc(l)}
        </label>
      </fieldset>
      {filtered && <Button size="compact" onClick={() => onChange({ "hist-group": "", "hist-actor": "", "hist-from": "", "hist-to": "" })}>{c.clear(l)}</Button>}
    </div>
  );
}

export function EntryDetail({ l, entry, utc }: { l: Locale; entry: Entry; utc: boolean }) {
  return (
    <section className="r02-section" aria-labelledby="r02-entry-title">
      <h2 id="r02-entry-title"><Action l={l} entry={entry} /></h2>
      <dl className="r02-facts">
        <div><dt>{c.who(l)}</dt><dd><Person l={l} entry={entry} /></dd></div>
        <div><dt>{c.when(l)}</dt><dd><Time l={l} at={entry.at} utc={utc} /><span className="r02-sub">{formatTime(l, entry.at, !utc)}</span></dd></div>
        <div><dt>{c.object(l)}</dt><dd><ObjectCell l={l} entry={entry} /></dd></div>
        <div><dt>{c.result(l)}</dt><dd><Result l={l} entry={entry} /></dd></div>
        <div><dt>{c.path(l)}</dt><dd><PathText l={l} path={entry.path} /></dd></div>
      </dl>
      <details className="r02-technical">
        <summary>{c.technical(l)}</summary>
        <dl className="r02-facts">
          <div><dt>{c.command(l)}</dt><dd>{ltr(entry.command)}</dd></div>
        </dl>
      </details>
    </section>
  );
}

export function ActivityBody({ l, data, filters, utc, params, onChange, onOlder }: {
  l: Locale;
  data: Loaded;
  filters: Filters;
  utc: boolean;
  params: URLSearchParams;
  onChange: (changes: Record<string, string>) => void;
  onOlder: () => void;
}) {
  const filtered = !!(filters.group || filters.actor || filters.from || filters.to);
  const detailHref = (e: Entry) => hashWith(params, { view: "detail", "hist-entry": e.id });
  return (
    <>
      <details className="history-filter" open={filtered || utc || undefined}>
        <summary>{c.filters(l)}</summary>
        <FilterBar l={l} filters={filters} actors={data.page.actors} utc={utc} onChange={onChange} />
      </details>
      {periodProblem(filters) ? null : data.entries.length ? (
        <ActivityTable l={l} entries={data.entries} utc={utc} more={!!data.next} detailHref={detailHref} />
      ) : (
        <Empty id="r02-empty" title={c.emptyTitle(l)} text={filtered ? c.emptyFiltered(l) : c.emptyAll(l)} />
      )}
      {data.stopped && <p className="r02-note" role="status">{c.scanStopped(l, data.page.scanBudget)}</p>}
      {data.next && !periodProblem(filters) && (
        <div className="r02-more">
          <Button onClick={onOlder} busy={data.more === "loading"} busyLabel={c.loading(l)}>{data.stopped ? c.keepSearching(l) : c.older(l)}</Button>
          {data.more === "failed" && <p role="alert" className="r02-strong">{c.failedTitle(l)}</p>}
        </div>
      )}
    </>
  );
}

export function DiffBody({ l, lang, context = "" }: { l: Locale; lang: string; context?: string }) {
  const href = (path: string, view = "") => `#/${path}?${new URLSearchParams({ ...(view ? { view } : {}), ...(lang ? { lang } : {}) })}${context}`;
  return (
    <section className="r02-section" aria-labelledby="r02-diff-title">
      <h2 id="r02-diff-title">{c.diffTitle(l)}</h2>
      <p className="r02-lead">{c.diffText(l)}</p>
      <ul className="r02-links">
        <li><a href={href("contracts")}>{c.linkContracts(l)}</a></li>
        <li><a href={href("rates", "setup")}>{c.linkPricing(l)}</a></li>
        <li><a href={href("approvals", "history")}>{c.linkApprovals(l)}</a></li>
        <li><a href={href("organizations", "history")}>{c.linkOrganizations(l)}</a></li>
        <li><a href={href("access", "grants")}>{c.linkAccess(l)}</a></li>
      </ul>
    </section>
  );
}

export function CoverageBody({ l, page }: { l: Locale; page: HistoryPage }) {
  return (
    <section className="r02-section" aria-labelledby="r02-cover-title">
      <h2 id="r02-cover-title">{c.evidenceTitle(l)}</h2>
      <ul className="r02-points">
        <li>{c.coversWorkspace(l)}</li>
        <li>{c.coversChanges(l)}</li>
        <li>{c.coversEarlierRefusals(l)}</li>
        <li>{c.coversWithheld(l)}</li>
        <li>{c.coversKept(l, page.retentionHours)}</li>
      </ul>
      <dl className="r02-facts">
        <div><dt>{c.readAt(l)}</dt><dd><Time l={l} at={page.now} utc={false} /></dd></div>
      </dl>
    </section>
  );
}

export default function Screen({ locale: l, params, view: rawView, onState, onDirty }: {
  locale: Locale;
  params: URLSearchParams;
  view: string;
  onState: (s: string, i: string[]) => void;
  onDirty: (d: boolean) => void;
}) {
  const api = useAdminClient();
  const reader = useMemo(() => readerOf(api), [api]);
  const view: View = (views as readonly string[]).includes(rawView) ? (rawView as View) : "events";
  const filters = filtersOf(params);
  const utc = params.get("hist-time") === "utc";
  const lang = params.get("lang") ?? "";
  const entryParam = params.get("hist-entry") ?? "";
  const entryId = tokenPattern.test(entryParam) ? entryParam : "";
  const filterKey = JSON.stringify(filters);
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const seq = useRef(0);
  useEffect(() => onDirty(false), [onDirty]);
  useEffect(() => {
    const mine = ++seq.current;
    if (view === "diff") return;
    if (view === "events" && periodProblem(filters)) {
      setPhase((old) => (old.kind === "loaded" ? old : { kind: "loading" }));
      return;
    }
    setPhase({ kind: "loading" });
    const load =
      view === "detail" && entryId
        ? loadEntry(reader, entryId).then(({ page, entry }) => ({ data: { page, entries: [], next: "", stopped: false, more: "idle" as const }, entry: entry ?? null }))
        : loadPage(reader, view === "events" ? filters : { group: "", actor: "", from: "", to: "" }).then((page) => ({
            data: { page, entries: page.entries, next: page.next, stopped: page.scanStopped, more: "idle" as const },
            entry: undefined,
          }));
    load.then(
      (r) => { if (mine === seq.current) setPhase({ kind: "loaded", ...r }); },
      (e) => { if (mine === seq.current) setPhase(failure(e)); },
    );
    return () => { seq.current++; };
  }, [reader, turn, view, filterKey, entryId]);
  const older = () => {
    if (phase.kind !== "loaded" || !phase.data.next || phase.data.more === "loading") return;
    const base = phase;
    const mine = seq.current;
    setPhase({ ...base, data: { ...base.data, more: "loading" } });
    loadPage(reader, filters, base.data.next).then(
      (page) => {
        if (mine !== seq.current) return;
        setPhase({ ...base, data: { page: base.data.page, entries: [...base.data.entries, ...page.entries], next: page.next, stopped: page.scanStopped, more: "idle" } });
      },
      (e) => {
        if (mine !== seq.current) return;
        if (e instanceof ReadRefused) setPhase(failure(e));
        else setPhase({ ...base, data: { ...base.data, more: "failed" } });
      },
    );
  };
  const change = (changes: Record<string, string>) => {
    location.hash = hashWith(params, changes);
  };
  const review = JSON.stringify({
    phase: "history-read",
    view,
    status: view === "diff" ? "static" : phase.kind,
    filters,
    utc,
    entries: phase.kind === "loaded" ? phase.data.entries.length : 0,
    next: phase.kind === "loaded" ? phase.data.next : "",
    entry: entryId || null,
    error: phase.kind === "failed" || phase.kind === "denied" ? phase.code : null,
  });
  useEffect(() => onState(review, items), [review, onState]);
  const activity = hashWith(params, { view: "events", "hist-entry": "" });
  const state = view === "diff" ? "static" : phase.kind;
  return (
    <section className="r02-screen" data-layout="containers" data-r02-state={state} data-r02-view={view} aria-busy={state === "loading"} aria-label={tabLabel(l, view)} dir={l === "ar" ? "rtl" : "ltr"}>
      <div className="r02-head">
        <p className="r02-rights">{c.rights(l)}</p>
        {phase.kind === "loaded" && view !== "diff" && <RefreshButton size="compact" onClick={() => setTurn((n) => n + 1)}>{c.refresh(l)}</RefreshButton>}
      </div>
      {view === "diff" ? (
        <DiffBody l={l} lang={lang} context={operationsSuffix(params)} />
      ) : view === "detail" && !entryId ? (
        <Empty id="r02-pick" title={c.pickEntry(l)} text={c.pickEntryText(l)} action={<a href={activity}>{c.openActivity(l)}</a>} />
      ) : phase.kind === "loading" ? (
        <>
          {view === "events" && periodProblem(filters) && <FilterBar l={l} filters={filters} actors={[]} utc={utc} onChange={change} />}
          {!(view === "events" && periodProblem(filters)) && <StateView l={l} evidence={{ kind: "loading" }} note={c.loading(l)} />}
        </>
      ) : phase.kind === "signed-out" ? (
        <SignedOut l={l} />
      ) : phase.kind === "denied" ? (
        <Denied l={l} id="r02-denied" target={tabLabel(l, view)} onRecheck={() => setTurn((n) => n + 1)} />
      ) : phase.kind === "failed" ? (
        <section className="r02-failed" aria-labelledby="r02-failed-title" role="alert">
          <h2 id="r02-failed-title">{c.failedTitle(l)}</h2>
          <p>{c.failedText(l)}</p>
          <Button onClick={() => setTurn((n) => n + 1)}>{c.retry(l)}</Button>
          <TechnicalRef l={l} code={phase.code} />
        </section>
      ) : view === "detail" ? (
        phase.entry ? (
          <>
            <EntryDetail l={l} entry={phase.entry} utc={utc} />
            <a href={activity}>{c.openActivity(l)}</a>
          </>
        ) : (
          <Empty id="r02-gone" title={c.entryGone(l)} text={c.entryGoneText(l)} action={<a href={activity}>{c.openActivity(l)}</a>} />
        )
      ) : view === "evidence" ? (
        <CoverageBody l={l} page={phase.data.page} />
      ) : (
        <>
          <Coverage l={l} page={phase.data.page} />
          <ActivityBody l={l} data={phase.data} filters={filters} utc={utc} params={params} onChange={change} onOlder={older} />
        </>
      )}
    </section>
  );
}
