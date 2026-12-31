import { operationsSuffix } from "../../../../shared/scope-query";
import { DiagnosticDetails } from "../../../../service/CommandDiagnostics";
import type { CommandDiagnostic } from "../../../../service/command-diagnostics";
import { diagnosticCopy } from "../../../../service/diagnostic-copy";
import { currentScope, withMoreDeliveries } from "./live-model";
import "../../../../service/command-diagnostics.css";
import { CommandDiagnostics, ErrorDiagnostics, useCommandDiagnostics } from "../../../../service/CommandDiagnostics";
import { Denied } from "../../../../shared/state-view/SignedOut";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import type { IntegrationsPage } from "../../../../service/integrations";
import type { Session } from "../../../../service/api";
import { c as sc, retryPhrase } from "../../../../service/copy";
import { k } from "./live-copy";
import { commandsAllowed, drop, forget, pruneRefusals, selectionOf, setScope, vanished, viewOf } from "./live-model";
import { Known, fsi, ltr, stamp } from "./live-format";
import type { Shared } from "./LiveCommand";
import { ClientsView } from "./LiveClients";
import { ModulesView } from "./LiveModules";
import { ChannelsView } from "./LiveChannels";
import { EventsView } from "./LiveEvents";
import { OwnPendingList } from "./LivePending";
import { forgetLost, heldRights, pruneLost, withheld } from "./live-rights";
import { r, rightList } from "./rights-copy";
import "../../../../shared/domain-screen-ui/work/screen.css";
import "../../../identity/pages/users/live.css";
import "../../console-stack.css";
import "./live.css";
import { Button, RefreshButton } from "../../../../shared/controls/Button";

type Props = {
  locale: Locale;
  view: string;
  params: URLSearchParams;
  session: Session;
  onSignOut: () => void;
};

function failureText(l: Locale, e: unknown): string {
  if (e instanceof AdminError) {
    if (e.failure === "limited") return sc.limited(l, retryPhrase(l, e.retryAfter || 60));
    if (e.failure === "busy" || e.failure === "unavailable") return r.notResponding(l);
  }
  return "";
}

const sections = { modules: "modules", channels: "channels", events: "events" } as const;

export default function LiveIntegrations({ locale: l, view: rawView, params, session, onSignOut }: Props) {
  const source = useAdminClient();
  const { api, detail } = useCommandDiagnostics(source, JSON.stringify([session.workspace, session.user, session.csrf, rawView]), () => { setNotice(""); setNoticeDetail(null); setTerminalDetail(null); });
  setScope(session.workspace, session.user, session.csrf);
  const view = viewOf(rawView);
  const [page, setPage] = useState<IntegrationsPage | null>(null);
  const [status, setStatus] = useState<"loading" | "ready" | "error">("loading");
  const [loadError, setLoadError] = useState<unknown>(null);
  const [denied, setDenied] = useState(false);
  const loadDenied = useRef(false);
  const [signedOut, setSignedOut] = useState(false);
  const [lostAccess, setLostAccess] = useState(false);
  const [notice, setNotice] = useState("");
  const [readComplete, setReadComplete] = useState(false);
  const [noticeDetail, setNoticeDetail] = useState<CommandDiagnostic | null>(null);
  const [terminalDetail, setTerminalDetail] = useState<CommandDiagnostic | null>(null);
  const [busy, setBusy] = useState(false);
  const [, setTick] = useState(0);
  const seq = useRef(0);
  const moreSeq = useRef<{ epoch: number; of: Record<string, number> }>({ epoch: 0, of: {} });
  const [more, setMore] = useState<{ status: Record<string, "loading" | "failed">; loaded: boolean; reset: boolean }>({ status: {}, loaded: false, reset: false });
  const scrolled = useRef(false);
  const selection = selectionOf(params, page, view);
  const selectedId = selection.delivery ? "p02-delivery-" + selection.delivery : selection.proposal ? "p02-proposal-" + selection.proposal : selection.subscription && view === "channels" ? "p02-sub-" + selection.subscription : "";

  const load = useCallback(async (userRefresh = false): Promise<IntegrationsPage | null> => {
    const n = ++seq.current;
    setReadComplete(false);
    const generation = currentScope();
    setBusy(true);
    try {
      const got = await api.integrations();
      if (n !== seq.current || generation !== currentScope()) return null;
      pruneRefusals(got, session.user);
      pruneLost(got);
      moreSeq.current = { epoch: moreSeq.current.epoch + 1, of: {} };
      setMore((before) => ({ status: {}, loaded: false, reset: before.loaded }));
      setPage(got);
      setStatus("ready");
      setReadComplete(userRefresh);
      setLoadError(null);
      return got;
    } catch (e) {
      if (n !== seq.current || generation !== currentScope()) return null;
      if (e instanceof AdminError && e.failure === "denied") {
        loadDenied.current = true;
        setDenied(true);
      } else if (loadDenied.current) {
        loadDenied.current = false;
        setDenied(false);
      }
      if (e instanceof AdminError && e.failure === "unauthenticated") setSignedOut(true);
      setLoadError(e);
      setStatus("error");
      return null;
    } finally {
      if (n === seq.current && generation === currentScope()) setBusy(false);
    }
  }, [api, session.user]);

  const refresh = (fromError = false) => {
    if (fromError) document.querySelector<HTMLButtonElement>(".p02-reload")?.focus();
    void load(true);
  };

  useLayoutEffect(() => { void load(); return () => { seq.current++; }; }, [load]);
  useEffect(() => {
    if (!selectedId || scrolled.current) return;
    scrolled.current = true;
    document.getElementById(selectedId)?.scrollIntoView({ block: "center" });
  }, [selectedId]);

  useEffect(() => {
    if (denied && lostAccess) document.getElementById("p02-denied")?.focus();
  }, [denied, lostAccess]);

  const showNotice = (text: string, reference?: CommandDiagnostic) => {
    setNoticeDetail(reference ?? null);
    setNotice(text);
    requestAnimationFrame(() => document.getElementById("p02-notice")?.focus());
  };

  if (denied) {
    return (
      <div className="p02-live" data-layout="containers">
        <Denied l={l} id="p02-denied" target={screenLocal(l, screenTitles.P02)} wholePage error={loadError} onRecheck={() => load(true).then((ok) => { if (!ok) return; loadDenied.current = false; setDenied(false); })} />
        {lostAccess && <p className="p02-lost-access" role="status">{r.lastActionLost(l)}</p>}
      </div>
    );
  }
  if (signedOut) {
    return (
      <div className="p02-live" data-layout="containers">
        <div className="live-error" role="alert">
          <h2>{k.sessionEnded(l)}</h2>
          {loadError != null && <ErrorDiagnostics l={l} error={loadError} />}
          <CommandDiagnostics l={l} detail={terminalDetail ?? detail} />
          <Button type="button" onClick={() => { forget(); forgetLost(); onSignOut(); }}>{k.signInAgain(l)}</Button>
        </div>
      </div>
    );
  }

  const moreDeliveries = async (subscription: string) => {
    const after = page?.events.deliveries_next?.[subscription] ?? "";
    if (!page || !after || more.status[subscription] === "loading") return;
    const epoch = moreSeq.current.epoch;
    const n = (moreSeq.current.of[subscription] = (moreSeq.current.of[subscription] ?? 0) + 1);
    const generation = currentScope();
    const current = () => epoch === moreSeq.current.epoch && n === moreSeq.current.of[subscription] && generation === currentScope();
    const mark = (status: "loading" | "failed" | "idle", loaded: boolean) => setMore((before) => {
      const next = { ...before.status };
      if (status === "idle") delete next[subscription];
      else next[subscription] = status;
      return { status: next, loaded: before.loaded || loaded, reset: false };
    });
    mark("loading", false);
    try {
      const answer = await api.integrationDeliveries(subscription, after);
      if (!current()) return;
      setPage((p) => (p ? withMoreDeliveries(p, subscription, answer.rows, answer.next) : p));
      mark("idle", true);
    } catch (e) {
      if (!current()) return;
      if (e instanceof AdminError && (e.failure === "denied" || e.failure === "unauthenticated")) { mark("idle", false); void load(); return; }
      mark("failed", false);
    }
  };
  const configured = page?.state === "configured";
  const shared: Shared | null = page && configured
    ? {
        l, page, api, me: session.user, selection, canCommand: commandsAllowed(page) && status !== "error",
        onDone: (text: string) => { showNotice(text); void load(); },
        onNotice: showNotice,
        onReload: load,
        onSignedOut: (reference?: CommandDiagnostic) => { setTerminalDetail(reference ?? null); setSignedOut(true); },
        onLostAccess: (reference?: CommandDiagnostic) => { setTerminalDetail(reference ?? null); setLostAccess(true); },
        deliveries: { status: (subscription) => more.status[subscription] ?? "idle", reset: more.reset, loaded: more.loaded, load: (subscription) => { void moreDeliveries(subscription); } },
      }
    : null;
  const hidden = shared ? withheld(shared.page, view) : false;
  const held = page ? heldRights(page) : [];
  const sectionKey = view === "clients" ? "" : sections[view as keyof typeof sections];
  const sectionState = shared && sectionKey ? shared.page[sectionKey].state : "configured";
  const gone = shared ? vanished(shared.page, view) : [];
  const failure = failureText(l, loadError);

  return (
    <div className="p02-live" data-layout="containers" data-live={view} aria-busy={busy || undefined}>
      <p className="visually-hidden p02-read-status" role="status" aria-live="polite">{readComplete ? sc.dataReloaded(l) : ""}</p>
        <CommandDiagnostics l={l} detail={terminalDetail ?? detail} />
      <div className="p02-scope">
        <dl className="p02-scope-facts">
          <div><dt>{k.workspace(l)}</dt><dd>{page ? <Known l={l} value={session.workspace} /> : "—"}</dd></div>
          <div><dt className="visually-hidden">{k.revision(l)}</dt><dd><details className="audit-fold"><summary>{k.revision(l)}</summary>{page ? <Known l={l} value={page.revision} /> : "—"}</details></dd></div>
          <div><dt>{k.now(l)}</dt><dd>{page ? fsi(stamp(l, page.now)) : "—"}</dd></div>
        </dl>
        <RefreshButton type="button" className="p02-reload" onClick={() => refresh()}>{k.reload(l)}</RefreshButton>
      </div>
      <details className="task-guide p02-statement">
        <summary>{k.statementLead(l)}</summary>
        <p>{k.statement(l)}</p>
      </details>
      {page && configured && (
        page.rights === null ? (
          <p className="p02-rights" id="p02-rights" data-rights="unknown">{r.rightsUnknown(l)}</p>
        ) : held.length === 0 ? (
          <p className="p02-rights" id="p02-rights" data-rights="none"><strong>{r.rightsNoneLead(l)}</strong> {r.rightsNoneRest(l)}</p>
        ) : (
          <p className="p02-rights" id="p02-rights" data-rights={held.join(" ")}><strong>{r.rightsLead(l)}</strong> {rightList(l, held)}.</p>
        )
      )}
      {notice && <div id="p02-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p>{noticeDetail && <DiagnosticDetails l={l} detail={noticeDetail} />}</div>}
      {status === "error" && (
        <div className="live-error p02-failure" role="alert">
          <h2>{r.loadFailed(l)}</h2>
          {failure && <p>{failure}</p>}
          {loadError != null && <ErrorDiagnostics l={l} error={loadError} />}
          <Button type="button" onClick={() => refresh(true)}>{sc.tryAgain(l)}</Button>
        </div>
      )}
      {status === "error" && page && <p id="p02-stale" className="live-note-rule" role="status">{diagnosticCopy.stale(l)}</p>}
      <div className="live-toolbar"><h2 id="p02-view-title" tabIndex={-1}>{k.viewTitle(l, view)}</h2></div>
      {status === "loading" && !page && <p className="live-meta" role="status">{k.loading(l)}</p>}
      {page && page.state === "not_configured" && (
        <section className="live-note-rule p02-empty-site"><h2>{k.notConfigured(l)}</h2></section>
      )}
      {page && !configured && page.state !== "not_configured" && (
        <section className="live-note-rule p02-empty-site"><p>{k.stateUnknown(l, page.state)}</p></section>
      )}
      {shared && hidden && (
        <div className="p02-withheld-area" data-state="not_permitted">
          <p className="p02-area-withheld">{r.withheld(l, view)}</p>
          <OwnPendingList {...shared} view={view} />
        </div>
      )}
      {shared && !hidden && (
        <>
          <p className="live-note-rule p02-lead">
            {view === "modules" ? k.modulesLead(l) : view === "channels" ? k.channelsLead(l) : view === "events" ? k.eventsLead(l) : k.clientsLead(l)}
          </p>
          {!shared.canCommand && <p className="live-note-rule p02-readonly" role="status">{status === "error" ? r.readOnlyAfterFailure(l) : k.readOnly(l)}</p>}
          {gone.length > 0 && (
            <div className="p02-vanished" role="status">
              {gone.map((g) => (
                <div key={g.command + g.target} className="live-note-rule">
                  <p>
                    {g.command === "integrations.letter_approve_redeliver" || g.command === "integrations.letter_approve_dismiss"
                      ? k.vanishedLetter(l) + (g.command === "integrations.letter_approve_redeliver" ? " " + k.vanishedHint(l, g.context.event ?? "") : "")
                      : k.vanishedOther(l)}{" "}
                    {ltr(g.target)}
                  </p>
                  <Button type="button" onClick={() => { drop(g.command, g.target); setTick((x) => x + 1); }}>{k.dismissNotice(l)}</Button>
                </div>
              ))}
            </div>
          )}
          {sectionState !== "configured" && sectionState !== "not_configured" && (
            <p className="live-empty">{k.unknown(l)} ({ltr(sectionState)})</p>
          )}
          {view === "clients" ? (
            <ClientsView {...shared} context={operationsSuffix(params)} />
          ) : view === "modules" ? (
            sectionState === "configured" ? <ModulesView {...shared} /> : sectionState === "not_configured" ? <p className="live-empty">{k.sectionEmpty(l, "modules")}</p> : null
          ) : view === "channels" ? (
            <ChannelsView {...shared} section={sectionState} />
          ) : sectionState === "configured" ? (
            <EventsView {...shared} />
          ) : sectionState === "not_configured" ? (
            <p className="live-empty">{k.sectionEmpty(l, "events")}</p>
          ) : null}
        </>
      )}
    </div>
  );
}
