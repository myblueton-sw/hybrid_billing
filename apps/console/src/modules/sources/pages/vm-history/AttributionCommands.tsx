import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient } from "../../../../service/context";
import { useRead } from "../../../../shared/preservation/parts";
import { CommandPanel, NoticeReset } from "../../../../shared/preservation/CommandPanel";
import type { Attribution, Rights, Uses, VMReads } from "./api";
import { vc } from "./copy";
import { ac, type AKey } from "./attribution-copy";
import { billCommandOf, billDoneText, billFinal, billRefusalKey, recordIdFor, type BillStep } from "./attribution-model";
import { DayTable, NeedsAction, Notes, RangeForm, UsesTable, type Opened } from "./Attribution";
import { megajoulesOfMicro } from "./format";
import { failureOf } from "./model";
import { shortDigest, sourceTarget } from "./interval-model";
import { Pager } from "./Intervals";
import { Code, Num, Problem } from "./parts";
import { Button } from "../../../../shared/controls/Button";

type Props = { l: Locale; reads: VMReads; source: string; zone: string; rights: Rights; host: string; onChooseSource: () => void; onChanged?: () => void };
type Range = { host: string; first: string; last: string };
type Panel = Opened & { record?: string };

const focusId = (id: string) => { const e = document.getElementById(id); e?.focus(); e?.scrollIntoView({ block: "nearest" }); };

function Busy({ l, text }: { l: Locale; text: AKey }) {
  return <div className="vm-loading" role="status" aria-busy="true"><p>{ac(l, text)}</p><span className="vm-skeleton" aria-hidden="true" /></div>;
}

function factsOf(l: Locale, p: Panel, host: string): [string, ReactNode][] {
  const held = p.held ?? null;
  const code = (k: string, v: string) => <Code key={k} l={l} v={v} />;
  if (p.step === "record") {
    return [[ac(l, "recordId"), code("r", p.record ?? "")], [ac(l, "host"), code("h", host)], [ac(l, "day"), code("d", p.day?.day ?? "")], [ac(l, "zone"), code("z", p.day?.zone ?? "")]];
  }
  if (p.step === "take" && held) {
    return [[ac(l, "colRecord"), code("r", held.id)], [ac(l, "host"), code("h", host)], [ac(l, "day"), code("d", p.day?.day ?? "")],
      [ac(l, "colEnergy"), <Num key="e" l={l} v={held.energy ? megajoulesOfMicro(held.energy) : ""} />], [ac(l, "fingerprint"), <bdi key="f" dir="ltr" className="vm-code">{shortDigest(held.digest)}</bdi>]];
  }
  return [[ac(l, "colUseId"), code("u", p.use ?? "")], ...(held ? [[ac(l, "colRecord"), code("r", held.id)] as [string, ReactNode]] : [])];
}

function BillPanel({ l, reads, source, host, p, onDone, onClose }: { l: Locale; reads: VMReads; source: string; host: string; p: Panel; onDone: (text: string) => void; onClose: () => void }) {
  const api = useAdminClient();
  const step: BillStep = p.step;
  const fixed: Record<string, string> = step === "record" ? { record: p.record ?? "", host, day: p.day?.day ?? "" }
    : step === "take" ? { record: p.held?.id ?? "", digest: p.held?.digest ?? "" } : { use: p.use ?? "" };
  const action = ac(l, step === "record" ? "record" : step);
  return (
    <CommandPanel l={l} api={api} command={billCommandOf(step)} target={sourceTarget(source)} expected={async () => (await reads.usesPage(0, 1)).serverRevision} fixed={fixed}
      proposal={false} refusalTitle={ac(l, "refusedTitle")} action={action}
      describe={(err) => { const key = billRefusalKey(step, err); return key ? ac(l, key) : ""; }} final={(err) => billFinal(step, err)}
      facts={factsOf(l, p, host)} note={<p>{step === "record" && p.held ? ac(l, "recordAgainNote", { n: p.held.revision }) : ac(l, step === "record" ? "recordNote" : step === "take" ? "takeNote" : "releaseNote")}</p>}
      onClose={onClose} onDone={(out) => onDone(billDoneText(l, step, out, { record: fixed.record ?? "", use: fixed.use ?? "" }))} />
  );
}

export function AttributionTab({ l, reads, source, zone, rights, host, onChooseSource, onChanged }: Props) {
  const [range, setRange] = useState<Range | null>(null);
  const [after, setAfter] = useState(0);
  const [generation, setGeneration] = useState(0);
  const days = useRead<Attribution | null>(() => (range ? reads.attribution(source, range.host, range.first, range.last) : Promise.resolve(null)),
    `attr:${source}:${range ? range.host + ":" + range.first + ":" + range.last : ""}:${generation}`);
  const joined = useRead<Uses>(() => reads.usesPage(0, 100), `uses-join:${generation}`);
  const uses = useRead<Uses>(() => reads.usesPage(after), `uses:${after}:${generation}`);
  const knownUses = useRef<Uses | null>(null);
  if (uses.read.state === "ready") knownUses.current = uses.read.data;
  const [opened, setOpened] = useState<Panel | null>(null);
  const [notice, setNotice] = useState("");
  const buttons = useRef<Record<string, HTMLButtonElement | null>>({});
  const moved = useRef<"" | "days" | "uses" | "notice">("");

  useEffect(() => {
    if (moved.current === "notice" && notice) { moved.current = ""; focusId("vm-bill-notice"); }
  }, [notice]);
  useEffect(() => {
    if (moved.current === "days" && days.read.state !== "loading") { moved.current = ""; focusId(days.read.state === "ready" ? "vm-days-count" : "vm-days-title"); }
    if (moved.current === "uses" && uses.read.state === "ready") { moved.current = ""; focusId("vm-uses-count"); }
  }, [days.read.state, uses.read.state]);

  const done = (text: string) => {
    setOpened(null);
    moved.current = "notice";
    setNotice(text);
    setGeneration((n) => n + 1);
    onChanged?.();
  };
  const close = () => { const key = opened?.key ?? ""; setOpened(null); requestAnimationFrame(() => buttons.current[key]?.focus()); };
  const open = (o: Opened) => (opened?.key === o.key ? close() : setOpened({ ...o, record: o.step === "record" ? recordIdFor(o.day?.day ?? "") : undefined }));
  const button = (key: string) => (e: HTMLButtonElement | null) => { buttons.current[key] = e; };
  const shownHost = range?.host ?? "";
  const panel = opened && <BillPanel key={opened.key + (opened.record ?? "")} l={l} reads={reads} source={source} host={shownHost} p={opened} onDone={done} onClose={close} />;
  const joinUses = joined.read.state === "ready" ? joined.read.data : null;
  const page = knownUses.current;
  const daysError = days.read.state === "error" ? days.read.error : null;

  return (
    <NoticeReset.Provider value={() => setNotice("")}>
      <section className="vm-panel" aria-labelledby="vm-attribution-title" data-panel="attribution" data-item="B02:vm:attribution">
        <h2 id="vm-attribution-title">{vc(l, "attribution")}</h2>
        <p className="vm-lead">{vc(l, "leadAttribution")}</p>
        <Notes l={l} />
        {notice && <p id="vm-bill-notice" tabIndex={-1} className="live-note-rule vm-notice" role="status">{notice}</p>}
        <section className="vm-block" aria-labelledby="vm-days-title">
          <h3 id="vm-days-title" tabIndex={-1}>{ac(l, "days")}</h3>
          <RangeForm l={l} zone={zone} host={host} first="" last="" onShow={(h, a, b) => { moved.current = "days"; setOpened(null); setRange({ host: h, first: a, last: b }); }} />
          {!range ? <p className="vm-secondary">{ac(l, "chooseHost")}</p>
            : days.read.state === "loading" ? <Busy l={l} text="loadingDays" />
            : daysError ? (failureOf(daysError) === "rejected"
              ? <p className="service-field-error" role="alert">{ac(l, "vmRefused")}</p>
              : <Problem l={l} error={daysError} thing="thingAsset" onRetry={days.reload} onChooseSource={onChooseSource} />)
            : days.read.state === "ready" && days.read.data && (
              <DayTable l={l} zone={zone} host={shownHost} source={source} data={days.read.data} uses={joinUses} rights={rights} opened={opened?.key ?? ""} onOpen={open} button={button} panel={panel} />
            )}
        </section>
        <section className="vm-block" aria-labelledby="vm-uses-title">
          <h3 id="vm-uses-title">{ac(l, "uses")}</h3>
          {uses.read.state === "loading" && !page ? <Busy l={l} text="loadingUses" />
            : uses.read.state === "error" ? <div role="alert" className="vm-state"><p>{ac(l, "usesUnavailable")}</p><Button className="vm-button" onClick={uses.reload}>{vc(l, "retry")}</Button></div>
            : page && (
              <>
                <UsesTable l={l} data={page} rights={rights} opened={opened?.key ?? ""} onOpen={open} button={button} panel={panel} />
                <Pager l={l} after={page.after} count={page.uses.length} total={page.usesTotal} busy={uses.read.state === "loading"} onTurn={(to) => { moved.current = "uses"; setOpened(null); setAfter(to); }} />
              </>
            )}
        </section>
        <section className="vm-block" aria-labelledby="vm-needs-title">
          <h3 id="vm-needs-title">{ac(l, "needs")}</h3>
          {joinUses ? <NeedsAction l={l} source={source} uses={joinUses} />
            : joined.read.state === "error" ? <p>{ac(l, "usesUnavailable")}</p> : <Busy l={l} text="loadingUses" />}
        </section>
      </section>
    </NoticeReset.Provider>
  );
}
