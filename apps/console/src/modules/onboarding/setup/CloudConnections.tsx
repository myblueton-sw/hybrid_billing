import { RecurringInvoices } from "../../../app/RecurringInvoices";
import { InvoiceAutomation } from "./InvoiceAutomation";
import { InternalMonths } from "./InternalMonths";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../shared/types";
import { AWSConnection } from "./AWSConnection";
import { useService, useAdminClient } from "../../../service/context";
import { Denied, SignedOut } from "../../../shared/state-view/SignedOut";
import { problemOf, setupClient, setupIdPattern, startRevision, type Change, type SetupClient, type StartMemo } from "./api";
import { cloudHref, detailRoute, hubPath, wizardRoute } from "./model";
import type { CloudRoute } from "./route";
import { t, type CopyKey } from "./screen-copy";
import { focusLater, LiveRegion, ProblemNote, useLive, type Say } from "./parts";
import { HubView, type ConnRead, type HubData } from "./Hub";
import { accessConfirmed, checkProblemOf, connectionClient, connStateOf, type CheckProblem, type ConnectionClient, type ConnState } from "./connections";
import type { CheckAction } from "./Connection";
import { DetailView } from "./Detail";
import { WizardView } from "./Wizard";
import { StartView } from "./Start";
import { useSave, useSetup } from "./use-setup";
import "./cloud.css";

export type OnState = (state: string, items: string[]) => void;

export const hubItems = ["S01:hub:table", "S01:hub:delivery", "S01:hub:notice", "S01:hub:empty", "S01:hub:loading", "S01:hub:error", "S01:hub:denied", "S01:hub:paging", "S01:hub:panel", "S01:hub:review"];
export const detailItems = ["S01:detail:summary", "S01:detail:connection", "S01:detail:check-now", "S01:detail:actions", "S01:detail:retire-confirm", "S01:detail:read-only", "S01:detail:recipe", "S01:detail:review"];
export const wizardItems = [
  "S01:wizard:w0-start",
  "S01:wizard:w1-payer",
  "S01:wizard:w2-resale",
  "S01:wizard:w3-who",
  "S01:wizard:w4-account",
  "S01:wizard:w5-kind",
  "S01:wizard:w6-scope",
  "S01:wizard:w7-basis",
  "S01:wizard:w8-destination",
  "S01:wizard:w9-kms",
  "S01:wizard:w10-recipe",
  "S01:wizard:w11-access",
  "S01:wizard:w11-check-now",
  "S01:wizard:w12-not-supported",
  "S01:wizard:w13-conflict",
  "S01:wizard:w14-cannot-show",
  "S01:wizard:step-list",
  "S01:wizard:sticky-bar",
  "S01:wizard:live-region",
  "S01:wizard:errors",
  "S01:wizard:review",
];

const origin = () => (typeof location === "undefined" ? "http://localhost/" : location.origin + location.pathname);
const go = (params: URLSearchParams, path: string, extra: Record<string, string> = {}) => {
  if (typeof location !== "undefined") location.hash = cloudHref(params, path, extra);
};

function useHub(client: SetupClient) {
  const [data, setData] = useState<HubData>({ status: "loading" });
  const [turn, setTurn] = useState(0);
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setData({ status: "loading" });
    client
      .list(0)
      .then((page) => {
        if (seq.current === mine) setData({ status: "ready", rows: page.rows, next: page.next, more: "idle" });
      })
      .catch((e: unknown) => {
        if (seq.current === mine) setData({ status: "error", problem: problemOf(e) });
      });
  }, [client, turn]);
  const more = useCallback(() => {
    if (data.status !== "ready" || data.next === null) return;
    const mine = seq.current;
    const at = data.next;
    setData({ ...data, more: "loading" });
    client
      .list(at)
      .then((page) => {
        if (seq.current === mine) setData((old) => (old.status === "ready" ? { status: "ready", rows: [...old.rows, ...page.rows.filter((r) => !old.rows.some((o) => o.id === r.id))], next: page.next, more: "idle" } : old));
      })
      .catch((e: unknown) => {
        if (seq.current === mine) setData((old) => (old.status === "ready" ? { ...old, more: problemOf(e) } : old));
      });
  }, [client, data]);
  return { data, more, retry: () => setTurn((n) => n + 1) };
}

export const pollEvery = 15000;
export const pollTimes = 120;

function useConnections(client: ConnectionClient, screen: string) {
  const [conns, setConns] = useState<ConnRead>({ status: "loading" });
  const seq = useRef(0);
  const load = useCallback(() => {
    const mine = ++seq.current;
    client
      .read()
      .then((data) => {
        if (seq.current === mine) setConns({ status: "ready", data });
      })
      .catch((e: unknown) => {
        if (seq.current === mine) setConns({ status: "error", problem: problemOf(e) });
      });
  }, [client]);
  useEffect(load, [load, screen]);
  return { conns, reload: load };
}

function useCheck(client: ConnectionClient, conns: ConnRead, reload: () => void, say: Say, l: Locale) {
  const [state, setState] = useState<{ busy: boolean; problem: CheckProblem | null }>({ busy: false, problem: null });
  const action = (id: string): CheckAction => ({
    ...state,
    onReload: () => {
      setState({ busy: false, problem: null });
      reload();
    },
    onCheck: () => {
      if (conns.status !== "ready" || state.busy) return;
      setState({ busy: true, problem: null });
      client
        .check(id, conns.data.revision)
        .then(() => {
          setState({ busy: false, problem: null });
          say(t(l, "conn.requested"));
          reload();
        })
        .catch((e: unknown) => setState({ busy: false, problem: checkProblemOf(e) }));
    },
  });
  return action;
}

function Pending({ l, problem, onRetry, back }: { l: Locale; problem: ReturnType<typeof problemOf> | null; onRetry: () => void; back: string }) {
  if (!problem)
    return (
      <p role="status" aria-busy="true">
        {t(l, "detail.loading")}
      </p>
    );
  if (problem === "signedOut") return <SignedOut l={l} />;
  if (problem === "denied") return <Denied l={l} id="cloud-denied" target={t(l, "hub.title")} onRecheck={onRetry} />;
  return (
    <>
      <ProblemNote l={l} problem={problem} onRetry={onRetry} onReload={onRetry} />
      <p className="cloud-back">
        <a href={back}>{t(l, "hub.back")}</a>
      </p>
    </>
  );
}

type ConnProps = { conns: ConnRead; check: (id: string) => CheckAction };

function DetailPanel({ l, id, params, client, say, onClose, onChanged, conns, check }: { l: Locale; id: string; params: URLSearchParams; client: SetupClient; say: Say; onClose: () => void; onChanged: () => void } & ConnProps) {
  const { loaded, reload, refresh } = useSetup(client, id);
  const { saving, run, clear } = useSave(client);
  const last = useRef<{ change: Change; revision: string } | null>(null);
  useEffect(() => {
    if (loaded.status === "ready") focusLater("cloud-detail-title");
  }, [id, loaded.status]);
  if (loaded.status !== "ready") return <Pending l={l} problem={loaded.status === "error" ? loaded.problem : null} onRetry={reload} back={cloudHref(params, hubPath)} />;
  const detail = loaded.detail;
  const retire = (change: Change, revision: string) => {
    last.current = { change, revision };
    void run(change, revision).then(async (done) => {
      if (!done) return;
      last.current = null;
      await refresh();
      onChanged();
      say(t(l, "retire.done"));
    });
  };
  return (
    <DetailView
      l={l}
      detail={detail}
      params={params}
      origin={origin()}
      panel
      saving={saving}
      say={say}
      connection={conns.status === "ready" ? conns.data.bySetup.get(id) : undefined}
      check={check}
      onClose={onClose}
      onReload={() => {
        clear();
        reload();
      }}
      onRetire={() => retire({ kind: "retire", id, seq: detail.seq }, detail.revision)}
      onRetry={() => last.current && retire(last.current.change, last.current.revision)}
    />
  );
}

function WizardRoute({ l, id, params, client, live, say, conns, check, pollNote }: { l: Locale; id: string; params: URLSearchParams; client: SetupClient; live: string; say: Say; pollNote: CopyKey | null } & ConnProps) {
  const { loaded, reload, refresh } = useSetup(client, id);
  const { saving, run, clear } = useSave(client);
  const [whoDone, setWhoDone] = useState(() => params.get("step") === "account");
  const last = useRef<{ change: Change; revision: string; after: () => void } | null>(null);
  if (loaded.status !== "ready") return <Pending l={l} problem={loaded.status === "error" ? loaded.problem : null} onRetry={reload} back={cloudHref(params, hubPath)} />;
  const detail = loaded.detail;
  if (detail.valuesMasked)
    return (
      <div className="cloud-wizard">
        <DetailView
          l={l}
          detail={detail}
          params={params}
          origin={origin()}
          panel={false}
          saving={saving}
          say={say}
          connection={conns.status === "ready" ? conns.data.bySetup.get(id) : undefined}
          check={check}
          onClose={() => go(params, hubPath)}
          onRetire={() => undefined}
          onReload={reload}
        />
        <LiveRegion message={live} />
      </div>
    );
  const save = (change: Change, after: () => void, revision = detail.revision) => {
    last.current = { change, revision, after };
    void run(change, revision).then(async (done) => {
      if (!done) return;
      last.current = null;
      await refresh();
      say(t(l, "wiz.saved"));
      after();
    });
  };
  return (
    <WizardView
      l={l}
      detail={detail}
      params={params}
      requested={params.get("step")}
      whoDone={whoDone}
      origin={origin()}
      saving={saving}
      live={live}
      say={say}
      connection={conns.status === "ready" ? conns.data.bySetup.get(id) : undefined}
      check={check}
      pollNote={pollNote}
      actions={{
        onAnswer: (question, option) =>
          detail.evaluation?.path.some((step) => step.question === question && step.answer === option && !step.implicit)
            ? go(params, wizardRoute(id))
            : save({ kind: "answer", id, seq: detail.seq, answer: { question, option } }, () => go(params, wizardRoute(id))),
        onRegister: conns.status === "ready" && !conns.data.bySetup.has(id) && detail.state === "open" && !detail.cloudRemoved
          ? () => save({ kind: "register", id, seq: detail.seq }, () => go(params, detailRoute(id)))
          : undefined,
        onAccount: (digits) => save({ kind: "answer", id, seq: detail.seq, answer: { values: { aws_account_id: digits } } }, () => go(params, wizardRoute(id))),
        onMine: () => {
          setWhoDone(true);
          go(params, wizardRoute(id), { step: "account" });
        },
        onExit: (exit) => save({ kind: "exit", id, seq: detail.seq, exit }, () => go(params, wizardRoute(id))),
        onRetire: () => save({ kind: "retire", id, seq: detail.seq }, () => go(params, detailRoute(id))),
        onReload: () => {
          clear();
          reload();
        },
        onRetry: () => {
          if (last.current) save(last.current.change, last.current.after, last.current.revision);
        },
      }}
    />
  );
}

function StartRoute({ l, params, client, live }: { l: Locale; params: URLSearchParams; client: SetupClient; live: string }) {
  const { saving, run } = useSave(client);
  const [revisionProblem, setRevisionProblem] = useState<ReturnType<typeof problemOf> | null>(null);
  const memo = useRef<StartMemo["current"]>(null);
  const start = async (label: string) => {
    let revision: string;
    try {
      revision = await startRevision(client, label, memo);
      setRevisionProblem(null);
    } catch (e) {
      setRevisionProblem(problemOf(e));
      return;
    }
    const fields = await run({ kind: "start", cloud: "aws", label }, revision);
    if (!fields) return;
    memo.current = null;
    if (setupIdPattern.test(fields.setup ?? "")) go(params, wizardRoute(fields.setup));
  };
  return <StartView l={l} params={params} saving={revisionProblem ? { busy: false, problem: revisionProblem } : saving} live={live} onStart={(label) => void start(label)} />;
}

export type Journey = { scheduledOverview?: boolean; panel: import("../../../app/ConnectionJourney").ConnectionPanel; addHref?: string };
type CloudProps = { journey?: Journey; l: Locale; route: CloudRoute | undefined; params: URLSearchParams; onState: OnState; existing: (onState: OnState) => ReactNode };

export default function CloudConnections(props: CloudProps) {
  const service = useService();
  if (props.route || !service) return <DemoConnections {...props}/>;
  if (props.journey && !service.ownerCosts) {
    return <>
      <DemoConnections {...props}/>
      {props.journey.panel === "invoices" && <InvoiceTools l={props.l} session={service.session}/>}
    </>;
  }
  return <>
    {service.ownerCosts ? <AWSConnection csrf={service.session.csrf} l={props.l} onState={props.onState}/> : <DemoConnections {...props}/>}
    {!service.ownerCosts && <RecurringInvoices key={service.session.workspace+":"+service.session.user+":msp"} csrf={service.session.csrf} l={props.l}/>}
    <InvoiceAutomation key={service.session.workspace+":"+service.session.user} l={props.l} user={service.session.user}/>
  </>;
}

function InvoiceTools({ l, session }: { l: Locale; session: { csrf: string; user: string } }) {
  const [recurring, setRecurring] = useState<boolean>();
  const [automation, setAutomation] = useState<boolean>();
  return (
    <div className="connection-invoices">
      <RecurringInvoices csrf={session.csrf} l={l} onAvailable={setRecurring}/>
      <InvoiceAutomation l={l} user={session.user} onAvailable={setAutomation}/>
      {!recurring && !automation && <p role="status">{t(l, recurring === false && automation === false ? "journey.unavailable" : "journey.loading")}</p>}
    </div>
  );
}

function DemoConnections({ l, route, params, onState, existing, journey }: CloudProps) {
  const api = useAdminClient();
  const client = useMemo(() => setupClient(api), [api]);
  const [live, say] = useLive();
  const [opened, setOpened] = useState(false);
  useEffect(() => {
    if (journey?.panel === "settlement") setOpened(true);
    if (journey && journey.panel !== "sources") onState(JSON.stringify({panel:journey.panel}), [...hubItems, "S01:action:next"]);
  }, [journey?.panel, onState]);
  const merged = useCallback<OnState>((state, items) => onState(state, [...hubItems, ...items]), [onState]);
  const kind = route?.kind ?? "hub";
  useEffect(() => {
    if (kind === "wizard" || kind === "new") onState(JSON.stringify({ cloud: kind }), wizardItems);
    if (kind === "detail") onState(JSON.stringify({ cloud: kind }), [...hubItems, ...detailItems]);
  }, [kind, onState]);
  const hub = useHub(client);
  const connClient = useMemo(() => connectionClient(api), [api]);
  const { conns, reload } = useConnections(connClient, route?.kind === "detail" ? route.id : kind);
  const [pollRound, setPollRound] = useState(0);
  const [pollStopped, setPollStopped] = useState(false);
  const recheck = useCallback(() => {
    setPollStopped(false);
    setPollRound((n) => n + 1);
    reload();
  }, [reload]);
  const check = useCheck(connClient, conns, recheck, say, l);
  useEffect(() => {
    if (!pollRound) return;
    const timer = setTimeout(reload, 1200);
    return () => clearTimeout(timer);
  }, [pollRound, reload]);
  const watched = (route?.kind === "wizard" || route?.kind === "detail") && conns.status === "ready" ? conns.data.bySetup.get(route.id) : undefined;
  const waiting = !!watched && watched.readerConfigured && !watched.stopped && connStateOf(watched) === "waitingAccess";
  useEffect(() => {
    if (!waiting) return;
    let polls = 0;
    const timer = setInterval(() => {
      if (++polls > pollTimes) {
        clearInterval(timer);
        setPollStopped(true);
      } else reload();
    }, pollEvery);
    return () => clearInterval(timer);
  }, [waiting, reload, pollRound]);
  const before = useRef<ConnState | null>(null);
  const now = watched ? connStateOf(watched) : null;
  useEffect(() => {
    if (accessConfirmed(before.current, now)) say(t(l, "access.confirmed"));
    before.current = now;
  }, [now, say, l]);
  const selected = route?.kind === "detail" ? route.id : null;
  const lastSelected = useRef<string | null>(null);
  useEffect(() => {
    if (selected) lastSelected.current = selected;
    else if (lastSelected.current) {
      focusLater(`cloud-row-${lastSelected.current}`);
      lastSelected.current = null;
    }
  }, [selected]);
  if (route?.kind === "wizard") return <WizardRoute l={l} id={route.id} params={params} client={client} live={live} say={say} conns={conns} check={check} pollNote={waiting && pollStopped ? "conn.pollStopped" : null} />;
  if (route?.kind === "new") return <StartRoute l={l} params={params} client={client} live={live} />;
  const close = () => go(params, hubPath);
  const inspect = params.has("view") || params.has("connection");
  const sources = !journey && !selected && (
    <details className="section-rule cloud-rest" data-layout="containers" open={inspect || undefined}>
      <summary>{t(l, "conn.sources")}</summary>
      {existing(merged)}
    </details>
  );
  return (
    <div className="cloud-area">
      {journey?.panel === "sources" && existing(merged)}
      {inspect && sources}
      {(!journey || journey.panel === "list") && <div className="cloud-split" data-panel={selected ? "open" : undefined}>
        <HubView
          scheduledOverview={journey?.scheduledOverview} addHref={journey?.addHref}
          l={l}
          data={hub.data}
          conns={conns}
          params={params}
          selected={selected}
          onMore={hub.more}
          onRetry={() => {
            hub.retry();
            reload();
          }}
        />
        {selected && (
          <aside
            className="cloud-panel"
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                e.preventDefault();
                e.stopPropagation();
                close();
              }
            }}
          >
            <DetailPanel key={selected} l={l} id={selected} params={params} client={client} say={say} onClose={close} onChanged={hub.retry} conns={conns} check={check} />
          </aside>
        )}
      </div>}
      <LiveRegion message={live} />
      {journey && (opened || journey.panel === "settlement") &&
        <div hidden={journey.panel !== "settlement"}><InternalMonths l={l} focused/></div>}
      {!journey && !selected && <InternalMonths l={l} />}
      {!inspect && sources}
    </div>
  );
}
