import { createPortal } from "react-dom";
import { dataNotesId } from "../shared/DataNote";
import { useEffect, useRef, useState } from "react";
import type { Locale } from "../shared/types";
import type { Session } from "../service/api";
import { c } from "../service/copy";
import { loadDemoSignIn } from "../service/demo-signin";
import { countedSteps, demoActionAvailable, demoLoadCall, demoLoadPollMs, type DemoLoadAnswer, type DemoLoadView } from "../service/demo-load";

type Fetch = typeof fetch;

export function demoStatusText(l: Locale, view: DemoLoadView | null, unreachable: boolean, loaded = false): string {
  if (unreachable) return c.demoUnreachable(l);
  if (!view) return "";
  if (view.state === "running") return c.demoRunning(l, countedSteps(view));
  if (view.state === "done") return loaded ? c.demoLoaded(l) : c.demoDone(l);
  if (view.state === "failed") return c.demoFailed(l);
  return "";
}

export function DemoDataView({ l, view, unreachable, busy, loaded = false, onStart, onReload }: {
  l: Locale; view: DemoLoadView | null; unreachable: boolean; busy: boolean; loaded?: boolean; onStart: () => void; onReload: () => void;
}) {
  const state = view?.state ?? "idle";
  const finished = state === "done" || state === "failed";
  const collapsed = loaded && state === "done" && !unreachable;
  return (
    <div className={collapsed ? "header-demo header-demo-loaded" : "header-demo"}>
      {!collapsed && <button type="button" className="header-control header-demo-start" disabled={busy || state === "running" || state === "done"} aria-describedby="header-demo-status" onClick={onStart}>
        {c.demoGenerate(l)}
      </button>}
      <p className="header-demo-status" id="header-demo-status" role="status">{demoStatusText(l, view, unreachable, collapsed)}</p>
      {state === "done" && !collapsed && <button type="button" className="header-control header-demo-reload" onClick={onReload}>{c.demoReload(l)}</button>}
      {finished && view && view.steps.length > 0 && (
        <details className="header-demo-steps">
          <summary>{c.demoSteps(l)}</summary>
          <ol>
            {view.steps.map((s, i) => <li key={i}><bdi dir="ltr">{s.status + " " + s.text}</bdi></li>)}
          </ol>
        </details>
      )}
    </div>
  );
}

export default function DemoData({ l, session, f, onDemoServer }: { l: Locale; session: Session; f?: Fetch; onDemoServer?: (demo: boolean) => void }) {
  const [available, setAvailable] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [view, setView] = useState<DemoLoadView | null>(null);
  const [unreachable, setUnreachable] = useState(false);
  const [busy, setBusy] = useState(false);
  const [tick, setTick] = useState(0);
  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    void loadDemoSignIn(f).then(async (demo) => {
      const matches = !!demo && demo.workspace === session.workspace;
      if (live.current) onDemoServer?.(matches);
      if (!live.current || !demo || !matches) return;
      const first = await demoLoadCall("GET", session.csrf, f);
      if (!live.current || !demoActionAvailable(demo, session.workspace, first)) return;
      setAvailable(true);
      setLoaded(first.kind === "view" && first.view.state === "done");
      apply(first);
    });
    return () => { live.current = false; };
  }, [session.workspace, session.csrf]);
  useEffect(() => {
    if (view?.state !== "running") return;
    const timer = setTimeout(() => { void demoLoadCall("GET", session.csrf, f).then((a) => { if (live.current) apply(a); }); }, demoLoadPollMs);
    return () => clearTimeout(timer);
  }, [view, tick, session.csrf]);
  function apply(a: DemoLoadAnswer) {
    if (a.kind === "view") {
      setUnreachable(false);
      setView(a.view);
    } else {
      setUnreachable(true);
      setTick((n) => n + 1);
    }
  }
  const [notes, setNotes] = useState<HTMLElement | null>(null);
  useEffect(() => {
    if (loaded) setNotes(document.getElementById(dataNotesId));
  }, [loaded]);
  if (!available) return null;
  const start = () => {
    setBusy(true);
    void demoLoadCall("POST", session.csrf, f).then((a) => {
      if (!live.current) return;
      setBusy(false);
      apply(a);
    });
  };
  const panel = <DemoDataView l={l} view={view} unreachable={unreachable} busy={busy} loaded={loaded} onStart={start} onReload={() => location.reload()} />;
  return loaded && view?.state === "done" && !unreachable && notes ? createPortal(panel, notes) : panel;
}
