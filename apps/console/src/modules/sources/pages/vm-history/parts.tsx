import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Stamp, type Read } from "../../../../shared/preservation/parts";
import { AdminError } from "../../../../service/admin";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import type { Rights, SourceRow, Sources } from "./api";
import { copyStatus, vc, type Key } from "./copy";
import { currentHash, failureOf, hashWith, tabs, working, type Cell, type Failure, type Summary, type Tab } from "./model";
import { word, type Words } from "./words";

export { Stamp };

export function Code({ l, v }: { l: Locale; v: string }) {
  return v ? <bdi dir="ltr" className="vm-code">{v}</bdi> : <>{vc(l, "notStated")}</>;
}

export function Num({ l, v }: { l: Locale; v: string }) {
  return v ? <bdi dir="ltr">{v}</bdi> : <>{vc(l, "notStated")}</>;
}

export function Count({ l, n }: { l: Locale; n: number }) {
  return <>{n === 0 ? vc(l, "none") : n.toLocaleString("en-US")}</>;
}

export function End({ l, at }: { l: Locale; at: string }) {
  return at ? <Stamp l={l} at={at} /> : <>{vc(l, "stillInEffect")}</>;
}

export function Worded({ l, words, code, values }: { l: Locale; words: Words; code: string; values?: Record<string, string> }) {
  const text = word(l, words, code, values);
  if (text === null) return <Code l={l} v={code} />;
  return <span className="vm-worded">{text}{code && <span className="vm-code-line"><bdi dir="ltr" className="vm-code">{code}</bdi></span>}</span>;
}

export function Facts({ rows }: { rows: [string, ReactNode][] }) {
  return <dl className="vm-facts">{rows.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>;
}

export function Loading({ l, list }: { l: Locale; list: Key }) {
  return (
    <div className="vm-loading" role="status" aria-busy="true">
      <p>{vc(l, "loading", { list: vc(l, list) })}</p>
      <span className="vm-skeleton" aria-hidden="true" /><span className="vm-skeleton" aria-hidden="true" />
    </div>
  );
}

export function Problem({ l, error, kind: given, thing, onRetry, onChooseSource }: {
  l: Locale; error?: unknown; kind?: Failure; thing: Key; onRetry?: () => void; onChooseSource?: () => void;
}) {
  const kind = given ?? failureOf(error);
  const code = error instanceof AdminError ? error.code : "", request = error instanceof AdminError ? error.request : "";
  const text = kind === "permission" ? vc(l, "denied") : kind === "session" ? vc(l, "session") : kind === "notFound" ? vc(l, "notFound", { thing: vc(l, thing) })
    : kind === "rejected" ? vc(l, "rejected", { code: code || "invalid_request" }) : vc(l, "unavailable");
  const facts: [string, ReactNode][] = [...(code && kind !== "rejected" ? [[vc(l, "code"), <Code key="c" l={l} v={code} />] as [string, ReactNode]] : []),
    ...(request ? [[vc(l, "request"), <Code key="r" l={l} v={request} />] as [string, ReactNode]] : [])];
  return (
    <div className="vm-state" role="alert" data-state={kind}>
      <p>{text}</p>
      {facts.length > 0 && <Facts rows={facts} />}
      {kind === "notFound" && onChooseSource && <button type="button" className="live-secondary vm-button" onClick={onChooseSource}>{vc(l, "chooseSource")}</button>}
      {kind === "unavailable" && onRetry && <button type="button" className="live-secondary vm-button" onClick={onRetry}>{vc(l, "retry")}</button>}
    </div>
  );
}

export function ReadBody<T>({ l, read, list, thing, onRetry, onChooseSource, children }: {
  l: Locale; read: Read<T>; list: Key; thing: Key; onRetry: () => void; onChooseSource?: () => void; children: (data: T) => ReactNode;
}) {
  if (read.state === "loading") return <Loading l={l} list={list} />;
  if (read.state === "error") return <Problem l={l} error={read.error} thing={thing} onRetry={onRetry} onChooseSource={onChooseSource} />;
  return <>{children(read.data)}</>;
}

export function Header({ l, sources, source, onSource }: { l: Locale; sources: Sources; source: SourceRow; onSource: (name: string) => void }) {
  return (
    <div className="vm-header">
      <div className="vm-title">
        <h2 id="vm-title">{vc(l, "title")}</h2>
        {source.synthetic && <span className="vm-tag" data-synthetic="">{vc(l, "syntheticTag")}</span>}
      </div>
      <div className="vm-source-bar">
        {sources.sources.length > 1 ? (
          <label className="vm-field">
            <span>{vc(l, "sourceLabel")}</span>
            <select value={source.name} onChange={(e) => onSource(e.target.value)}>
              {sources.sources.map((s) => <option key={s.name} value={s.name}>{s.name}</option>)}
            </select>
          </label>
        ) : <p>{vc(l, "source")} <Code l={l} v={source.name} /></p>}
        <p data-zone="">{vc(l, "zone")} <Code l={l} v={sources.billingZone} />
          {sources.billingZoneNext && <span className="vm-secondary" data-zone-next=""> · {vc(l, "zoneNext")} <Stamp l={l} at={sources.billingZoneNext.from} />: <Code l={l} v={sources.billingZoneNext.zone} /></span>}
        </p>
      </div>
    </div>
  );
}

export function RightsLine({ l, rights }: { l: Locale; rights: Rights }) {
  return (
    <p className="vm-rights" data-rights={[rights.approve ? "approve" : "", rights.record ? "record" : ""].filter(Boolean).join(" ")}>
      {vc(l, "rightsView")}{rights.approve && <> {vc(l, "rightsApprove")}</>}{rights.record && <> {vc(l, "rightsRecord")}</>}
    </p>
  );
}

const cells: [keyof Summary, Key, Tab][] = [["windows", "windowsAtRisk", "collection"], ["proposals", "proposals", "intervals"], ["waiting", "waiting", "attribution"], ["stale", "stale", "attribution"]];

function CellValue({ l, cell }: { l: Locale; cell: Cell }) {
  if (cell.kind === "count") return <span className="kpi-value"><Count l={l} n={cell.n} /></span>;
  return <><span className="kpi-value">{vc(l, "notAvailable")}</span><span className="vm-secondary">{vc(l, cell.reason, { n: cell.n ?? 0 })}</span></>;
}

export function SummaryStrip({ l, summary }: { l: Locale; summary: Summary }) {
  return (
    <section className="vm-summary" aria-labelledby="vm-summary-title">
      <h3 id="vm-summary-title" className="visually-hidden">{vc(l, "summary")}</h3>
      <div className="kpi-strip">
        {cells.map(([key, label, tab]) => (
          <a key={key} className="vm-kpi" data-cell={key} href={hashWith(currentHash(), { view: tab })}>
            <span className="kpi-label">{vc(l, label)}</span>
            <CellValue l={l} cell={summary[key]} />
          </a>
        ))}
      </div>
    </section>
  );
}

export function TabBar({ l, current }: { l: Locale; current: Tab }) {
  return (
    <nav className="tab-list vm-tabs" aria-label={vc(l, "tabs")}>
      {tabs.map((t) => (
        <button key={t} type="button" data-label={vc(l, t)} data-tab={t} data-working={working.includes(t) ? "" : undefined} aria-current={t === current ? "page" : undefined}
          onClick={() => { location.hash = hashWith(currentHash(), { view: t, asset: "" }); }}>
          {vc(l, t)}
        </button>
      ))}
    </nav>
  );
}

export function LaterTab({ l, tab, lead }: { l: Locale; tab: Tab; lead: Key }) {
  return (
    <section className="vm-panel" aria-labelledby="vm-later-title" data-later={tab}>
      <h2 id="vm-later-title">{vc(l, tab)}</h2>
      <p className="vm-lead">{vc(l, lead)}</p>
      <p><StatusWord l={l} kind="note" />{vc(l, "later")}</p>
    </section>
  );
}

export function Shell({ l, children }: { l: Locale; children: ReactNode }) {
  return <div className="vm-service" dir={l === "ar" ? "rtl" : "ltr"} lang={l} data-copy={copyStatus[l]}>{children}</div>;
}
