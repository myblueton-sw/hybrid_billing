import { useEffect, useMemo, useRef, useState } from "react";
import { useAdminClient } from "../../../../service/context";
import type { AdminClient } from "../../../../service/admin";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { Field } from "../../../../shared/controls/Field";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import type { Locale } from "../../../../shared/types";
import { todayUTC } from "../../../organizations/pages/organizations/live-model";
import { loadTrace, ReadRefused, views, type Reader, type Trace, type View } from "./api";
import { c, tabLabel } from "./copy";
import { customersOf, visibleContracts } from "./model";
import { Empty } from "./Parts";
import { TracePanel } from "./Panels";
import "./screen.css";

type Phase = { kind: "loading" } | { kind: "loaded"; trace: Trace } | { kind: "failed"; code: string } | { kind: "signed-out" } | { kind: "denied"; code: string };

const items = ["B10:scope:customer", "B10:data:scope", "B10:data:applied", "B10:data:sources", "B10:data:reversals", "B10:data:externals", "B10:data:holds", "B10:state:async"];

export function readerOf(api: AdminClient): Reader {
  return {
    read: (path) => api.read(path),
    contracts: (query) => api.contracts(query),
    parties: async () => (await api.organizations({ kind: "hierarchy", limit: 1 })).parties.map((p) => ({ id: p.id, name: p.name })),
  };
}

export function TraceBody({ l, trace, view, customer, lang, onCustomer }: { l: Locale; trace: Trace; view: View; customer: string; lang: string; onCustomer: (id: string) => void }) {
  const customers = customersOf(trace);
  const active = customers.some((x) => x.id === customer) ? customer : "";
  const contracts = visibleContracts(trace, active);
  if (trace.contracts.length === 0) {
    return <Empty id="b10-no-contracts" title={c.noContractsTitle(l)} text={c.noContractsText(l)} action={<a href={`#/contracts${lang ? `?lang=${lang}` : ""}`}>{c.openContracts(l)}</a>} />;
  }
  return (
    <>
      {customers.length > 1 && (
        <div className="b10-scope" role="group" aria-label={c.customer(l)}>
          <Field l={l} id="b10-customer" label={c.customer(l)} className="b10-scope-field">
            {(control) => (
              <select {...control} value={active} onChange={(e) => onCustomer(e.target.value)}>
                <option value="">{c.allCustomers(l)}</option>
                {customers.map((x) => <option key={x.id} value={x.id}>{x.name ? `${x.name} (${x.id})` : x.id}</option>)}
              </select>
            )}
          </Field>
          <p className="b10-muted b10-asof">{c.asOf(l)} <bdi dir="ltr">{trace.today}</bdi></p>
        </div>
      )}
      {trace.contractsMore && <p className="b10-muted">{c.contractsCapped(l)}</p>}
      <TracePanel view={view} l={l} trace={trace} contracts={contracts} lang={lang} />
    </>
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
  const view: View = (views as readonly string[]).includes(rawView) ? (rawView as View) : "ledger";
  const customer = params.get("claim-customer") ?? "";
  const lang = params.get("lang") ?? "";
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const seq = useRef(0);
  useEffect(() => onDirty(false), [onDirty]);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    loadTrace(reader, todayUTC(new Date())).then(
      (trace) => { if (mine === seq.current) setPhase({ kind: "loaded", trace }); },
      (e) => {
        if (mine !== seq.current) return;
        if (e instanceof ReadRefused) setPhase(e.failure === "unauthenticated" ? { kind: "signed-out" } : { kind: "denied", code: e.code });
        else setPhase({ kind: "failed", code: (e as { code?: string })?.code || (e as Error)?.message || "unavailable" });
      },
    );
    return () => { seq.current++; };
  }, [reader, turn]);
  const review = JSON.stringify({
    phase: "claims-reads",
    view,
    status: phase.kind,
    customer,
    contracts: phase.kind === "loaded" ? phase.trace.contracts.map((x) => x.contract.id) : [],
    error: phase.kind === "failed" || phase.kind === "denied" ? phase.code : null,
  });
  useEffect(() => onState(review, items), [review, onState]);
  const setCustomer = (id: string) => {
    const next = new URLSearchParams(params);
    if (id) next.set("claim-customer", id);
    else next.delete("claim-customer");
    location.hash = `#/claims?${next}`;
  };
  return (
    <section className="b10-screen" data-layout="containers" data-b10-state={phase.kind} data-b10-view={view} aria-busy={phase.kind === "loading"} aria-label={tabLabel(l, view)}>
      <div className="b10-head">
        <p className="b10-rights">{c.rights(l)}</p>
        {phase.kind === "loaded" && <RefreshButton size="compact" onClick={() => setTurn((n) => n + 1)}>{c.refresh(l)}</RefreshButton>}
      </div>
      {phase.kind === "loading" ? (
        <StateView l={l} evidence={{ kind: "loading" }} note={c.loading(l)} />
      ) : phase.kind === "signed-out" ? (
        <SignedOut l={l} />
      ) : phase.kind === "denied" ? (
        <Denied l={l} id="b10-denied" target={tabLabel(l, view)} onRecheck={() => setTurn((n) => n + 1)} />
      ) : phase.kind === "failed" ? (
        <section className="b10-failed" aria-labelledby="b10-failed-title" role="alert">
          <h2 id="b10-failed-title">{c.failedTitle(l)}</h2>
          <p>{c.failedText(l)}</p>
          <Button onClick={() => setTurn((n) => n + 1)}>{c.retry(l)}</Button>
          <TechnicalRef l={l} code={phase.code} />
        </section>
      ) : (
        <TraceBody l={l} trace={phase.trace} view={view} customer={customer} lang={lang} onCustomer={setCustomer} />
      )}
    </section>
  );
}
