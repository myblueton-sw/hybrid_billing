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
import { ExplainLayers, ExplainLines, ExplainTop } from "./ExplainParts";
import { ExplainBounds, ExplainEvidence, ExplainExcluded, ExplainFees, ExplainNotCharged } from "./ExplainMore";
import "./explain.css";

type Phase = { kind: "loading" } | { kind: "loaded"; data: Explanation; items: Line[]; next: string } | { kind: "problem"; problem: Problem };

export function ExplanationBody({ l, data, items, next, exact, lang, more, moreFailed, onMore }: {
  l: Locale; data: Explanation; items: readonly Line[]; next: string; exact: boolean; lang: string; more: boolean; moreFailed: boolean; onMore: () => void;
}) {
  return (
    <div className="b08x-body">
      <ExplainTop l={l} data={data} exact={exact} />
      <ExplainBounds l={l} data={data} />
      <ExplainLayers l={l} data={data} />
      {data.withheld || !data.lines ? (
        <p className="b08x-withheld" role="note">{x(l, "withheld")}</p>
      ) : (
        <>
          <ExplainLines l={l} data={data} lines={data.lines} items={items} next={next} exact={exact} lang={lang} more={more} moreFailed={moreFailed} onMore={onMore} />
          <ExplainExcluded l={l} data={data} />
          <ExplainFees l={l} data={data} exact={exact} />
        </>
      )}
      <ExplainNotCharged l={l} data={data} lang={lang} />
      {!data.withheld && <ExplainEvidence l={l} data={data} />}
    </div>
  );
}

export function ChargeExplanation({ l, reader, period, contract, exact, lang, onLoaded }: {
  l: Locale; reader: Reader; period: string; contract: string; exact: boolean; lang: string; onLoaded?: (data: Explanation | null) => void;
}) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const seq = useRef(0);
  const loaded = useRef(onLoaded);
  loaded.current = onLoaded;
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setMore("idle");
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
    if (p.kind === "denied") return <Denied l={l} id="b08x-denied" target={x(l, "short")} error={p.error} onRecheck={() => setTurn((n) => n + 1)} />;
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
        <Button onClick={() => setTurn((n) => n + 1)}>{c.retry(l)}</Button>
        <TechnicalRef l={l} code={p.code} />
      </section>
    );
  }
  const onMore = () => {
    if (!phase.next || more === "busy") return;
    setMore("busy");
    const mine = seq.current;
    loadExplanation(reader, period, contract, phase.next).then(
      (page) => {
        if (mine !== seq.current) return;
        setPhase({ kind: "loaded", data: phase.data, items: appendLines(phase.items, page.lines?.items ?? []), next: page.lines?.next ?? "" });
        setMore("idle");
      },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  return <ExplanationBody l={l} data={phase.data} items={phase.items} next={phase.next} exact={exact} lang={lang} more={more === "busy"} moreFailed={more === "failed"} onMore={onMore} />;
}
