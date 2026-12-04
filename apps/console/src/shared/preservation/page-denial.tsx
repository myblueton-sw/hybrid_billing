import { createContext, useCallback, useContext, useEffect, useId, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../types";
import { Denied } from "../state-view/SignedOut";

type Entry = { error: unknown; retry: () => void };
type Frame = { report: (id: string, entry: Entry | null) => void; placed: boolean };

const PageDenial = createContext<Frame | null>(null);

export function useDenialReport(denied: unknown, retry: () => void): boolean {
  const frame = useContext(PageDenial);
  const report = frame?.report;
  const id = useId();
  const latest = useRef(retry);
  useEffect(() => {
    latest.current = retry;
  }, [retry]);
  const stable = useCallback(() => latest.current(), []);
  useEffect(() => {
    if (!report) return;
    report(id, { error: denied, retry: stable });
    return () => report(id, null);
  }, [report, id, denied, stable]);
  return !!frame?.placed;
}

export function placedDenial<E extends { error: unknown }>(entries: E[]): E | null {
  return entries.length > 0 && entries.every((e) => e.error) ? entries[0] : null;
}

export function PageDenialFrame({ l, target, wholePage = false, children }: { l: Locale; target: string; wholePage?: boolean; children: ReactNode }) {
  const [entries, setEntries] = useState<Record<string, Entry>>({});
  const report = useCallback((id: string, entry: Entry | null) => {
    setEntries((prev) => {
      if (entry) return prev[id]?.error === entry.error && prev[id]?.retry === entry.retry ? prev : { ...prev, [id]: entry };
      if (!(id in prev)) return prev;
      const next = { ...prev };
      delete next[id];
      return next;
    });
  }, []);
  const all = Object.values(entries);
  const first = placedDenial(all);
  const retry = () => all.forEach((e) => e.retry());
  return (
    <PageDenial.Provider value={{ report, placed: !!first }}>
      {first && <Denied l={l} target={target} error={first.error} onRecheck={retry} wholePage={wholePage} />}
      <div className="page-denial-content" hidden={!!first}>
        {children}
      </div>
    </PageDenial.Provider>
  );
}
