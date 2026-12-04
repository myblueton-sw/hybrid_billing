import { useCallback, useEffect, useId, useRef, useState, type ReactNode, type RefObject } from "react";
import type { Locale } from "../types";
import { AdminError } from "../../service/admin";
import { ListPager, ListSummary } from "../list/ListParts";
import { Denied } from "../state-view/SignedOut";
import { useDenialReport } from "./page-denial";
import type { Instance, Listed } from "./api";
import { pc } from "./copy";
import { lossReasonOf, nextAfter, pageSize, previousAfter, verificationOf } from "./model";

export function Pair({ a, b }: { a: string; b: string }) {
  return <bdi dir="ltr" className="pv-pair-values"><Mono v={a} /> · <Mono v={b} /></bdi>;
}

export function Mono({ v }: { v: string }) {
  return v ? <bdi dir="ltr" className="live-mono pv-id">{v}</bdi> : <>—</>;
}

const tags: Record<Locale, string> = { en: "en-US", ko: "ko-KR", ar: "ar-u-nu-latn" };

export function Stamp({ l, at }: { l: Locale; at: string }) {
  if (!at) return <>—</>;
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return <Mono v={at} />;
  const text = new Intl.DateTimeFormat(tags[l], { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" }).format(d) + " UTC";
  return <time dateTime={at} title={at} className="pv-stamp">{text}</time>;
}

export type Read<T> = { state: "loading" } | { state: "error"; error: unknown } | { state: "ready"; data: T };

export function useRead<T>(fetch: () => Promise<T>, key: string): { read: Read<T>; reload: () => void } {
  const [n, setN] = useState(0);
  const [result, setResult] = useState<{ key: string; n: number; read: Read<T> } | null>(null);
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    fetch().then(
      (data) => { if (mine === seq.current) setResult({ key, n, read: { state: "ready", data } }); },
      (error: unknown) => { if (mine === seq.current) setResult({ key, n, read: { state: "error", error } }); },
    );
  }, [key, n]); // eslint-disable-line react-hooks/exhaustive-deps
  const reload = useCallback(() => setN((x) => x + 1), []);
  const read: Read<T> = result && result.key === key && result.n === n ? result.read : { state: "loading" };
  return { read, reload };
}

export function failureText(l: Locale, e: unknown): string {
  if (e instanceof AdminError && e.failure === "denied") return pc.deniedRead(l);
  if (e instanceof AdminError && e.failure === "unauthenticated") return pc.refusal(l, "unauthenticated");
  if (e instanceof AdminError && (e.failure === "busy" || e.failure === "unavailable")) return pc.refusal(l, "busy");
  return pc.readFailed(l);
}

export function ReadState<T>({ l, title, read, onRetry, children }: { l: Locale; title: string; read: Read<T>; onRetry: () => void; children: (data: T) => ReactNode }) {
  const id = "denied" + useId().replace(/[^A-Za-z0-9]/g, "");
  const denied = read.state === "error" && read.error instanceof AdminError && read.error.failure === "denied" ? read.error : null;
  const placed = useDenialReport(denied, onRetry);
  if (denied) return placed ? null : <Denied l={l} id={id} target={title} headingLevel={4} error={denied} onRecheck={onRetry} />;
  if (read.state === "loading") return <p className="live-meta pv-loading" role="status">{pc.loading(l)}</p>;
  if (read.state === "error") {
    return (
      <div className="live-error pv-failure" role="alert">
        <h4>{title}</h4>
        <p>{failureText(l, read.error)}</p>
        <button type="button" className="live-secondary" onClick={onRetry}>{pc.retry(l)}</button>
      </div>
    );
  }
  return <>{children(read.data)}</>;
}

export function usePaged<T>(fetch: (after: number, limit: number) => Promise<Listed<T>>, key: string) {
  const [at, setAt] = useState({ key, after: 0 });
  const after = at.key === key ? at.after : 0;
  const summary = useRef<HTMLDivElement>(null);
  const moved = useRef(false);
  const got = useRead(async (): Promise<Stamped<T>> => ({ ...(await fetch(after, pageSize)), readAt: new Date().toISOString() }), key + "\u0000" + after);
  useEffect(() => {
    if (got.read.state !== "loading" && moved.current) { moved.current = false; summary.current?.focus(); }
  }, [got.read]);
  const go = (n: number) => { moved.current = true; setAt({ key, after: n }); };
  return { ...got, after, summary, go };
}

export type Stamped<T> = Listed<T> & { readAt: string };

export function PagedSummary<T>({ l, list, summary }: { l: Locale; list: Stamped<T>; summary?: RefObject<HTMLDivElement | null> }) {
  return <ListSummary l={l} count={String(list.page.total)} exact reference={<Stamp l={l} at={list.readAt} />} summaryRef={summary} />;
}

export function PagedNav<T>({ l, title, list, go }: { l: Locale; title: string; list: Listed<T>; go: (after: number) => void }) {
  const next = nextAfter(list.page);
  const previous = previousAfter(list.page);
  return (
    <ListPager l={l} title={title} first={list.page.after === 0} hasNext={next !== null} rows={list.rows.length}
      onFirst={() => go(0)} onPrevious={() => go(previous ?? 0)} onNext={() => { if (next !== null) go(next); }} />
  );
}

export function Copies({ l, instances }: { l: Locale; instances: Instance[] }) {
  if (instances.length === 0) return <>{pc.none(l)}</>;
  return (
    <ul className="pv-copies">
      {instances.map((i, n) => {
        const v = verificationOf(i);
        const loss = lossReasonOf(i.loss_reason);
        return (
          <li key={n} data-verification={v}>
            <span className="pv-copy-store">{i.custody === "product" ? pc.storeKind(l, "product", i.store_kind) : i.store_kind ? pc.storeKind(l, i.store_kind, "") : pc.unknown(l)}{i.store && i.custody !== "product" ? <> <Mono v={i.store} /></> : null}</span>
            <span className={v === "declared" ? "pv-copy-check live-strong" : "pv-copy-check"}>{pc.verification(l, v)}</span>
            {i.verified_until && <span className="pv-copy-sub">{pc.verifiedUntil(l)}: <Stamp l={l} at={i.verified_until} /></span>}
            {i.lost && <span className="pv-copy-sub live-strong">{pc.lostCopy(l)}{loss ? ": " + pc.loss(l, loss) : ""}</span>}
          </li>
        );
      })}
    </ul>
  );
}

export function Yes({ l, v }: { l: Locale; v: boolean }) {
  return <>{v ? pc.yes(l) : pc.no(l)}</>;
}

export function ConfirmButtons({ l, destructive: removes, closed, busy, action, onSend, onBack, onClose }: { l: Locale; destructive: boolean; closed: boolean; busy: boolean; action: string; onSend: () => void; onBack: () => void; onClose: () => void }) {
  const send = !closed && <button type="button" className={removes ? "live-secondary pv-send" : "live-primary pv-send"} data-destructive={removes || undefined} disabled={busy} onClick={onSend}>{busy ? pc.sending(l) : action}</button>;
  const back = <button type="button" className="live-secondary" disabled={busy} onClick={onBack}>{pc.back(l)}</button>;
  const cancel = <button type="button" className="service-button-link" disabled={busy} onClick={onClose}>{pc.cancel(l)}</button>;
  return removes ? <div className="live-buttons pv-destructive-buttons">{back}{cancel}{send}</div> : <div className="live-buttons">{send}{back}{cancel}</div>;
}
