import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import type { Reader } from "./runs-api";
import { loadExplanation, type Explanation, type Line } from "./explain-api";
import { appendLines } from "./explain-model";
import { problemOf, type Problem } from "./runs-read";
import { x } from "./explain-copy";
import { c } from "./runs-copy";
import { AccountCharges, ProductCharges } from "./AccountCharges";
import { ExplainLayers, ExplainLines, ExplainTop, ExplainTotals, linesStep } from "./ExplainParts";
import { ExplainBounds, ExplainEvidence, ExplainExcluded, ExplainFees, ExplainNotCharged } from "./ExplainMore";
import { ChargeReview } from "./ChargeReview";
import { ServiceCharges } from "./ServiceCharges";
import { serviceCharges } from "./service-charges";
import "./explain.css";

type InlineAdjustment = {beforeRetry?:()=>boolean;rates?:React.ReactNode;action?:React.ReactNode;totals?:React.ReactNode;after?:React.ReactNode;blocked?:boolean; expanded:boolean; toggle:()=>void; panel:React.ReactNode};
type Phase = { kind: "loading" } | { kind: "loaded"; data: Explanation; items: Line[]; next: string } | { kind: "problem"; problem: Problem };

function jump(id: string) {
  const target = document.getElementById(id);
  if (!target) return;
  if (target instanceof HTMLDetailsElement) target.open = true;
  target.scrollIntoView({ block: "start" });
  (target instanceof HTMLDetailsElement ? target.querySelector("summary") : target)?.focus();
}

function JumpLinks({ l, data }: { l: Locale; data: Explanation }) {
  const links: [string, string][] = [
    ...(data.withheld ? [] : [["b08x-excluded", x(l, "excludedHead")], ["b08x-fees", x(l, "feesHead")]] as [string, string][]),
    ["b08x-nc", x(l, "notChargedHead")],
    ...(data.withheld ? [] : [["b08x-evidence", x(l, "evidenceHead")]] as [string, string][]),
  ];
  return (
    <nav className="b08x-jump" aria-label={x(l, "jumpLabel")}>
      <ul>{links.map(([id, label]) => <li key={id}><a href={`#${id}`} onClick={(e) => { e.preventDefault(); jump(id); }}>{label}</a></li>)}</ul>
    </nav>
  );
}

export function ExplanationBody({ l, data, items, shown = linesStep, next, exact, lang, more, moreFailed, onMore, adjustment, variant = "page" }: {
  l: Locale; data: Explanation; items: readonly Line[]; shown?: number; next: string; exact: boolean; lang: string; more: boolean; moreFailed: boolean; onMore: () => void; adjustment?:InlineAdjustment; variant?: "page" | "pane";
}) {
  if (variant === "pane") {
    return (
      <div className="b08x-body b08x-pane">
        <ExplainTop l={l} data={data} exact={exact} />
        <ExplainBounds l={l} data={data} />
        <details className="audit-fold">
          <summary>{l==="ko"?"요율과 반올림 계산 과정":l==="ar"?"خطوات التسعير والتقريب":"Rate and rounding steps"}</summary>
          <ExplainLayers l={l} data={data} />
        </details>
        {data.withheld || !data.lines ? <p className="b08x-withheld" role="note">{x(l, "withheld")}</p> : <ExplainTotals l={l} data={data} lines={data.lines} exact={exact} />}
      </div>
    );
  }
  const providers = serviceCharges(data, items, next);
  return (
    <div className="b08x-body">
      <ExplainBounds l={l} data={data} />
      {data.withheld || !data.lines ? <p className="b08x-withheld" role="note">{x(l, "withheld")}</p> :
        <>
          {providers && <ServiceCharges blocked={adjustment?.blocked} monthly={!!adjustment} l={l} data={data} providers={providers} exact={exact} />}
        </>}
      {!providers && !data.withheld && data.lines && <ProductCharges l={l} data={data} items={items.slice(0, shown)} exact={exact} hasMore={!!next || shown < items.length} more={more} moreFailed={moreFailed} onMore={onMore} />}
      {adjustment?.totals}
      <div className={adjustment ? "ledger-controls" : undefined}>
        {adjustment?.rates}
        <ChargeReview adjustment={adjustment} exact={exact} key={JSON.stringify([data.period,data.top.contract,data.top.candidates.map(c => c.digest)])} l={l} data={data} />
        {adjustment?.action}
      </div>
      {adjustment?.panel}
      {adjustment?.after}
      {!data.withheld && data.lines ? (
          <details className="statement-accounts">
            <summary>{x(l, "accountAmounts")}</summary>
            <AccountCharges l={l} data={data} exact={exact} />
          </details>
      ) : null}
      <details className="b08x-calculation" open={data.withheld || !data.lines || (!adjustment && !data.top.candidates.length)}>
        <summary>{x(l, "calculationDetails")}</summary>
        <div className="b08x-body">
          <ExplainTop l={l} data={data} exact={exact} />
          {!data.withheld && data.lines && <ExplainLines l={l} data={data} lines={data.lines} items={items} shown={shown} next={next} exact={exact} lang={lang} more={more} moreFailed={moreFailed} onMore={onMore} />}
          <JumpLinks l={l} data={data} />
          <ExplainLayers l={l} data={data} />
          {!data.withheld && data.lines && <>
            <ExplainExcluded l={l} data={data} />
            <ExplainFees l={l} data={data} exact={exact} />
          </>}
          <ExplainNotCharged l={l} data={data} lang={lang} />
          {!data.withheld && <ExplainEvidence l={l} data={data} />}
        </div>
      </details>
    </div>
  );
}

export function ChargeExplanation({ l, reader, period, contract, exact, lang, onLoaded, adjustment, variant = "page" }: {
  l: Locale; reader: Reader; period: string; contract: string; exact: boolean; lang: string; onLoaded?: (data: Explanation | null) => void; adjustment?:InlineAdjustment; variant?: "page" | "pane";
}) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [shown, setShown] = useState(linesStep);
  const [turn, setTurn] = useState(0);
  const retry = () => {
    if (!adjustment?.beforeRetry || adjustment.beforeRetry()) setTurn(n => n + 1);
  };
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const seq = useRef(0);
  const loaded = useRef(onLoaded);
  loaded.current = onLoaded;
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setMore("idle");
    setShown(linesStep);
    loadExplanation(reader, period, contract).then(
      (data) => { if (mine === seq.current) { setPhase({ kind: "loaded", data, items: data.lines?.items ?? [], next: data.lines?.next ?? "" }); loaded.current?.(data); } },
      (error) => { if (mine === seq.current) { setPhase({ kind: "problem", problem: problemOf(error) }); loaded.current?.(null); } },
    );
    return () => { seq.current++; };
  }, [reader, period, contract, turn]);
  if (phase.kind === "loading") return <StateView l={l} evidence={{ kind: "loading" }} note={x(l, "loading")} />;
  if (phase.kind === "problem") {
    const p = phase.problem;
    if (p.kind === "signed-out") return <SignedOut l={l} />;
    if (p.kind === "denied") return <Denied l={l} id="b08x-denied" target={x(l, "short")} error={p.error} onRecheck={retry} />;
    if (p.kind === "missing") return (
      <section className="b08r-empty" aria-labelledby="b08x-missing-title">
        <h3 id="b08x-missing-title">{x(l, "missingTitle", { period })}</h3>
        <p>{x(l, "missingText")}</p>
      </section>
    );
    return (
      <section className="b08r-failed" role="alert" aria-labelledby="b08x-failed-title">
        <h3 id="b08x-failed-title">{x(l, "failedTitle")}</h3>
        <p>{x(l, "failedText")}</p>
        <Button onClick={retry}>{c.retry(l)}</Button>
        <TechnicalRef l={l} code={p.code} />
      </section>
    );
  }
  const onMore = () => {
    if (shown < phase.items.length) {
      setShown(shown + linesStep);
      return;
    }
    if (!phase.next || more === "busy") return;
    setMore("busy");
    const mine = seq.current;
    loadExplanation(reader, period, contract, phase.next).then(
      (page) => {
        if (mine !== seq.current) return;
        const items=appendLines(phase.items,page.lines?.items??[]);
        const next=page.lines?.next??"";
        setPhase({ kind: "loaded", data: phase.data, items, next });
        if(phase.data.lines && phase.data.top.candidates.length===1 && page.top.candidates.length===1 && phase.data.top.candidates[0].digest===page.top.candidates[0].digest && phase.data.top.candidates[0].id===page.top.candidates[0].id && page.period===period && page.top.contract===contract && page.top.customer===phase.data.top.customer)
          loaded.current?.({...phase.data,lines:{...phase.data.lines,items,next}});
        else loaded.current?.(null);
        setShown(shown + linesStep);
        setMore("idle");
      },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  return <ExplanationBody adjustment={adjustment} l={l} data={phase.data} items={phase.items} shown={shown} next={phase.next} exact={exact} lang={lang} more={more === "busy"} moreFailed={more === "failed"} onMore={onMore} variant={variant} />;
}
