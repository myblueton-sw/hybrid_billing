import { useNarrowList } from "../../../../shared/narrow-list";
import { lc } from "../../../../shared/list/list-copy";
import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { type Entry, type HistoryPage } from "./api";
import { actionLabel, c, collectionLabel, groupLabel, outcomeLabel } from "./copy";

const tags: Record<Locale, string> = { en: "en-US", ko: "ko-KR", ar: "ar-u-nu-latn" };

export function formatTime(l: Locale, at: string, utc: boolean): string {
  const d = new Date(at);
  if (!at || Number.isNaN(d.getTime())) return "";
  const text = new Intl.DateTimeFormat(tags[l], { dateStyle: "medium", timeStyle: "medium", timeZone: utc ? "UTC" : undefined }).format(d);
  return utc ? `${text} UTC` : text;
}

export const ltr = (s: string) => <bdi dir="ltr">{s}</bdi>;

export function Named({ name, id, sub }: { name: string; id: string; sub?: ReactNode }) {
  return (
    <span className="r02-named">
      <bdi className="r02-name" title={name || id}>{name || id}</bdi>
      {name && name !== id && <bdi dir="ltr" className="r02-id">{id}</bdi>}
      {sub && <span className="r02-sub">{sub}</span>}
    </span>
  );
}

export function Time({ l, at, utc }: { l: Locale; at: string; utc: boolean }) {
  if (!at) return <span className="r02-muted">—</span>;
  return (
    <time dateTime={at} title={formatTime(l, at, !utc)} className="r02-time">
      <bdi>{formatTime(l, at, utc)}</bdi>
    </time>
  );
}

export function Person({ l, entry }: { l: Locale; entry: Entry }) {
  if (!entry.actor) return <span className="r02-muted">—</span>;
  return <Named name={entry.actorName} id={entry.actor} sub={entry.actorName ? undefined : c.formerPerson(l)} />;
}

export function Action({ l, entry, href }: { l: Locale; entry: Entry; href?: string }) {
  const label = actionLabel(l, entry.command);
  const text = label ? <span className="r02-name">{label}</span> : <bdi dir="ltr" className="r02-code">{entry.command}</bdi>;
  return (
    <span className="r02-named">
      {href ? <a href={href} className="r02-open">{text}</a> : text}
      <span className="r02-sub">{groupLabel(l, entry.group)}</span>
    </span>
  );
}

export function ObjectCell({ l, entry }: { l: Locale; entry: Entry }) {
  if (!entry.target) return <span className="r02-muted">{c.noObject(l)}</span>;
  return <Named name={entry.targetName || collectionLabel(l, entry.target)} id={entry.target} />;
}

export function Result({ l, entry }: { l: Locale; entry: Entry }) {
  const label = outcomeLabel(l, entry.outcome);
  const refused = entry.outcome !== "completed" && entry.outcome !== "accepted";
  return (
    <span className="r02-named">
      <span className={refused ? "r02-strong" : undefined}>{label || <>{c.refused(l)}: <bdi dir="ltr" className="r02-code">{entry.outcome}</bdi></>}</span>
      {entry.replay && <span className="r02-sub">{c.replay(l)}</span>}
    </span>
  );
}

export function PathText({ l, path }: { l: Locale; path: string }) {
  if (!path) return <span>{c.direct(l)}</span>;
  return path === "console" ? <span>{c.console(l)}</span> : <span>{c.service(l)} {ltr(path)}</span>;
}

export function Empty({ id, title, text, action }: { id: string; title: string; text: string; action?: ReactNode }) {
  return (
    <section className="r02-blank" aria-labelledby={id} data-r02-empty={id}>
      <h3 id={id}>{title}</h3>
      <p>{text}</p>
      {action}
    </section>
  );
}

export function ActivityTable({ l, entries, utc, more, detailHref }: { l: Locale; entries: Entry[]; utc: boolean; more: boolean; detailHref: (e: Entry) => string }) {
  if (useNarrowList()) return <>
    <ul className="compact-records" aria-label={c.tableLabel(l)}>
      {entries.map(e=><li key={e.id}>
        <div><Action l={l} entry={e} href={detailHref(e)}/><Result l={l} entry={e}/></div>
        <details>
          <summary><Time l={l} at={e.at} utc={utc}/></summary>
          <dl>
            <dt>{c.person(l)}</dt><dd><Person l={l} entry={e}/></dd>
            <dt>{c.object(l)}</dt><dd><ObjectCell l={l} entry={e}/></dd>
          </dl>
        </details>
      </li>)}
    </ul>
    <p className="dt-count">{entries.length?lc.shown(l,entries.length,more):lc.noneShown(l)}</p>
  </>;
  const columns: Column<Entry>[] = [
    { key: "time", header: c.time(l), label: c.time(l), col: "r02-col-time", cell: (e) => <Time l={l} at={e.at} utc={utc} /> },
    { key: "person", header: c.person(l), label: c.person(l), col: "r02-col-person", cell: (e) => <Person l={l} entry={e} /> },
    { key: "action", header: c.action(l), label: c.action(l), rowHeader: true, col: "r02-col-action", cell: (e) => <Action l={l} entry={e} href={detailHref(e)} /> },
    { key: "object", header: c.object(l), label: c.object(l), col: "r02-col-object", cell: (e) => <ObjectCell l={l} entry={e} /> },
    { key: "result", header: c.result(l), label: c.result(l), cell: (e) => <Result l={l} entry={e} /> },
  ];
  return <DataTable id="r02-activity" l={l} label={c.tableLabel(l)} columns={columns} rows={entries} rowKey={(e) => e.id} count={{ shown: entries.length, more }} className="r02-table" />;
}

export function Coverage({ l, page }: { l: Locale; page: HistoryPage }) {
  return (
    <p className="r02-note" data-r02-coverage="kept">{c.coverage(l, page.retentionHours)}</p>
  );
}
