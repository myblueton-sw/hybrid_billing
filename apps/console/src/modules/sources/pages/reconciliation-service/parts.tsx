import { Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Stamp, type Read } from "../../../../shared/preservation/parts";
import { Denied } from "../../../../shared/state-view/SignedOut";
import type { Rights } from "./api";
import { rc, type Key } from "./copy";
import { failureDetail, readFailureOf, type ReadFailure } from "./model";
import { Button } from "../../../../shared/controls/Button";

export { Stamp };

export function Code({ v, long = false }: { v: string; long?: boolean }) {
  return v ? <bdi dir="ltr" className={long ? "rs-code rs-code-long" : "rs-code"}>{v}</bdi> : <>—</>;
}

export function Marked({ text, codes }: { text: string; codes: string[] }) {
  const known = [...new Set(codes.filter(Boolean))].sort((a, b) => b.length - a.length);
  if (known.length === 0) return <>{text}</>;
  const pattern = new RegExp("(" + known.map((c) => c.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|") + ")");
  return <>{text.split(pattern).map((part, n) => (n % 2 ? <Code key={n} v={part} /> : part))}</>;
}

export function CodeLine({ v, long = false }: { v: string; long?: boolean }) {
  return <span className="rs-code-line"><Code v={v} long={long} /></span>;
}

export function Path({ v }: { v: string }) {
  const parts = v.split(":");
  return <bdi dir="ltr" className="rs-code rs-path">{parts.map((p, n) => <Fragment key={n}><span>{p}{n < parts.length - 1 ? ":" : ""}</span>{n < parts.length - 1 && <wbr />}</Fragment>)}</bdi>;
}

export function Joined({ items }: { items: ReactNode[] }) {
  return <>{items.map((x, n) => <Fragment key={n}><span className="rs-pair">{x}</span>{n < items.length - 1 ? " · " : ""}</Fragment>)}</>;
}

export function Money({ amount, currency }: { amount: string; currency: string }) {
  return <bdi dir="ltr" className="rs-money">{amount} {currency}</bdi>;
}

export function Facts({ rows, id }: { rows: [string, ReactNode][]; id?: string }) {
  return (
    <dl className="rs-facts" id={id}>
      {rows.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}
    </dl>
  );
}

export function Reason({ text, code, id }: { text: string; code: string; id?: string }) {
  return <li id={id}><span className="rs-reason-text">{text}</span><CodeLine v={code} /></li>;
}

const failureKey: Record<Exclude<ReadFailure, "permission">, "session" | "notFound" | "notClosed" | "failed"> = {
  session: "session", notFound: "notFound", notClosed: "notClosed", failed: "failed",
};

export function ReadProblem({ l, error, onRetry, item }: { l: Locale; error: unknown; onRetry?: () => void; item?: string }) {
  const kind = readFailureOf(error);
  const { code, request } = failureDetail(error);
  const retry = kind === "failed" && onRetry;
  if (kind === "permission") return <Denied l={l} id={item ? item.replace(/[^A-Za-z0-9-]/g, "-") : "denied"} target={rc(l, "screenName")} error={error} />;
  if (kind === "notClosed") return <p className="rs-plain" role="status" data-state={kind} data-review-item={item ?? "S06:recon:state:not-closed"}>{rc(l, "notClosed")}</p>;
  return (
    <div className="rs-state" role="alert" data-state={kind} data-review-item={item ?? "S06:recon:state:" + (kind === "notFound" ? "not-found" : kind)}>
      <p>{rc(l, failureKey[kind])}</p>
      {kind === "failed" && (code || request) && <Facts rows={[...(code ? [[rc(l, "code"), <Code key="c" v={code} />] as [string, ReactNode]] : []), ...(request ? [[rc(l, "request"), <Code key="r" v={request} />] as [string, ReactNode]] : [])]} />}
      {retry && <Button className="rs-button" data-review-item="S06:recon:state:retry" onClick={onRetry}>{rc(l, "retry")}</Button>}
    </div>
  );
}

export function Loading({ l }: { l: Locale }) {
  return <p className="rs-loading" role="status" data-review-item="S06:recon:state:loading">{rc(l, "loading")}</p>;
}

export function RightsBlock({ l, rights }: { l: Locale; rights: Rights | null }) {
  if (!rights) return <p className="rs-rights-unknown" data-review-item="S06:recon:field:rights">{rc(l, "rightsUnknown")}</p>;
  const rows: [Key, boolean][] = [["canRun", rights.run], ["canExplain", rights.explain], ["canApprove", rights.approve]];
  const held = rows.filter(([, h]) => h), lacking = rows.filter(([, h]) => !h);
  const group = (key: Key, items: [Key, boolean][], name: string) => (
    <div className="rs-rights-group" data-held={name}>
      <h4 className="rs-group-title">{rc(l, key)}</h4>
      <ul>{items.map(([k]) => <li key={k}>{rc(l, k)}</li>)}</ul>
    </div>
  );
  return (
    <section className="rs-rights" aria-labelledby="rs-rights-title" data-review-item="S06:recon:field:rights">
      <h3 id="rs-rights-title">{rc(l, "rightsTitle")}</h3>
      {held.length > 0 && group("youCan", held, "yes")}
      {lacking.length > 0 && group("youCannot", lacking, "no")}
    </section>
  );
}

export function ReadBody<T>({ l, read, onRetry, children }: { l: Locale; read: Read<T>; onRetry: () => void; children: (data: T) => ReactNode }) {
  if (read.state === "loading") return <Loading l={l} />;
  if (read.state === "error") return <ReadProblem l={l} error={read.error} onRetry={onRetry} />;
  return <>{children(read.data)}</>;
}

