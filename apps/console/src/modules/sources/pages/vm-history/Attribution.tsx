import { useId, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import type { Attribution, AttributionDay, EnergyUse, HeldRecord, Rights, Uses } from "./api";
import { ac, type AKey } from "./attribution-copy";
import { vc } from "./copy";
import { rangeProblems, releasable, rowOf, type BillStep, type RangeProblem, type RowAction, type UseCell } from "./attribution-model";
import { megajoulesOfMicro } from "./format";
import { validAsset } from "./interval-model";
import { cols, PageLine, TextField } from "./Intervals";
import { Code, Num, Stamp, Worded } from "./parts";
import { blockerWords, useStateWords } from "./words";
import { Button } from "../../../../shared/controls/Button";

export type Opened = { key: string; step: BillStep; day?: AttributionDay; held?: HeldRecord | null; use?: string };
type Open = (o: Opened) => void;
type Button = (key: string) => (e: HTMLButtonElement | null) => void;

const mj = (l: Locale, micro: string) => <Num l={l} v={micro ? megajoulesOfMicro(micro) : ""} />;

export function Notes({ l }: { l: Locale }) {
  return (
    <div className="vm-notes" data-notes="">
      <p><StatusWord l={l} kind="note" />{ac(l, "chargeNote")}</p>
      <p><StatusWord l={l} kind="note" />{ac(l, "overlapNote")}</p>
    </div>
  );
}

export function RangeForm({ l, zone, host, first, last, onShow }: { l: Locale; zone: string; host: string; first: string; last: string; onShow: (host: string, first: string, last: string) => void }) {
  const [h, setH] = useState(host), [a, setA] = useState(first), [b, setB] = useState(last);
  const [errors, setErrors] = useState<RangeProblem>({});
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const found = rangeProblems(h.trim(), a.trim(), b.trim(), validAsset);
    setErrors(found);
    if (!found.host && !found.first && !found.last) onShow(h.trim(), a.trim(), b.trim());
  };
  const clear = (k: keyof RangeProblem, set: (v: string) => void) => (v: string) => { set(v); setErrors((x) => ({ ...x, [k]: undefined })); };
  return (
    <form className="vm-command-form" noValidate onSubmit={submit} data-form="attribution">
      <TextField l={l} label={ac(l, "host")} value={h} hint={ac(l, "hostHint")} error={errors.host ? ac(l, errors.host) : ""} set={clear("host", setH)} />
      <TextField l={l} label={ac(l, "first")} value={a} hint={ac(l, "dayHint", { zone })} error={errors.first ? ac(l, errors.first) : ""} set={clear("first", setA)} />
      <TextField l={l} label={ac(l, "last")} value={b} hint={ac(l, "dayHint", { zone })} error={errors.last ? ac(l, errors.last) : ""} set={clear("last", setB)} />
      <div className="live-buttons"><Button type="submit" className="vm-button">{ac(l, "showDays")}</Button></div>
    </form>
  );
}

function ActionButton({ l, label, action, opened, onOpen, button, k }: { l: Locale; label: string; action: NonNullable<RowAction>; opened: boolean; onOpen: () => void; button: Button; k: string }) {
  const reason = useId();
  const name = action.step === "record" ? (action.again ? "recordAgain" : "record") : action.step;
  return (
    <>
      <Button ref={button(k)} className="vm-button" data-step={action.step} aria-label={label} blocked={!!action.why}
        aria-describedby={action.why ? reason : undefined} aria-expanded={action.why ? undefined : opened} aria-controls={opened ? "vm-bill-command" : undefined}
        onClick={() => { if (!action.why) onOpen(); }}>
        {ac(l, name as AKey)}
      </Button>
      {action.why && <p id={reason} className="vm-secondary" data-why="">{ac(l, action.why)}</p>}
    </>
  );
}

function StateCell({ l, day, held }: { l: Locale; day: AttributionDay; held: HeldRecord | null }) {
  const blockers = day.blockers.length ? <ul className="vm-codes">{day.blockers.map((c) => <li key={c}><Worded l={l} words={blockerWords} code={c} /></li>)}</ul> : null;
  if (!held) return blockers ? <>{ac(l, "notRecorded")}{blockers}</> : <>{ac(l, "ready")}</>;
  if (day.record) return <>{ac(l, "recorded", { n: held.revision })}</>;
  return <>{ac(l, "frozen", { n: held.revision })}{blockers}</>;
}

function UseText({ l, cell }: { l: Locale; cell: UseCell }) {
  switch (cell.kind) {
    case "notRecorded": return <>{ac(l, "notRecorded")}</>;
    case "none": return <>{ac(l, "useNone")}</>;
    case "waiting": return <>{ac(l, "useWaiting")}<span className="vm-code-line"><bdi dir="ltr" className="vm-code">use_pending</bdi></span></>;
    case "taken": return <Code l={l} v={cell.use} />;
    case "takenElsewhere": return <>{ac(l, "useTakenElsewhere")}</>;
    case "stale": return <>{ac(l, "useStale", { use: cell.use })}<span className="vm-code-line"><bdi dir="ltr" className="vm-code">energy_stale</bdi></span></>;
    case "unknown": return <>{ac(l, "useUnknown")}</>;
  }
}

export function Shares({ l, held }: { l: Locale; held: HeldRecord }) {
  return (
    <details className="vm-shares" data-shares={held.id}>
      <summary>{ac(l, "shares")}</summary>
      <p className="vm-secondary">{ac(l, "sharesLead", { id: held.id })}</p>
      {held.shares.length === 0 ? <p>{ac(l, "sharesNone")}</p> : (
        <table className="data-table">
          <caption className="visually-hidden">{ac(l, "shares")}</caption>
          {cols([50, 50])}
          <thead><tr><th scope="col">{ac(l, "colOrganisation")}</th><th scope="col" className="cell-num">{ac(l, "colShare")}</th></tr></thead>
          <tbody>{held.shares.map((s) => <tr key={s.organization}><td><Code l={l} v={s.organization} /></td><td className="cell-num">{mj(l, s.microjoules)}</td></tr>)}</tbody>
        </table>
      )}
    </details>
  );
}

export function DayTable({ l, zone, host, source, data, uses, rights, opened, onOpen, button, panel }: {
  l: Locale; zone: string; host: string; source: string; data: Attribution; uses: Uses | null; rights: Rights; opened: string; onOpen: Open; button: Button; panel: ReactNode;
}) {
  if (data.days.length === 0) return <p id="vm-days-count" tabIndex={-1} className="vm-empty">{ac(l, "daysNone")}</p>;
  const heads: [AKey, boolean?][] = [["colDay"], ["colRecord"], ["colState"], ["colEnergy", true], ["colIdle", true], ["colUnattributed", true], ["colUse"], ["colAction"]];
  return (
    <>
      <p id="vm-days-count" tabIndex={-1} className="vm-count" role="status">{ac(l, "daysShown", { n: data.days.length, first: data.days[0].day, last: data.days[data.days.length - 1].day })}</p>
      <div className="table-wrap">
        <table className="data-table row-list vm-days">
          <caption className="visually-hidden">{ac(l, "days")}</caption>
          {cols([10, 16, 18, 10, 8, 10, 14, 14])}
          <thead><tr>{heads.map(([k, n]) => <th key={k} scope="col" className={n ? "cell-num" : undefined}>{ac(l, k, { zone })}</th>)}</tr></thead>
          <tbody>{data.days.map((day) => {
            const row = rowOf(day, source, uses, rights);
            const held = row.held, key = "day:" + day.day;
            const label = (step: string) => ac(l, "rowLabel", { action: step, host, day: day.day });
            const cell = (k: AKey, body: ReactNode, num = false) => <td data-label={ac(l, k, { zone })} className={num ? "cell-num" : undefined}>{body}</td>;
            return (
              <tr key={day.day} data-day={day.day} aria-current={opened === key ? "true" : undefined}>
                <th scope="row" data-label={ac(l, "colDay", { zone })}><Code l={l} v={day.day} />
                  {day.zone && day.zone !== zone && <span className="vm-code-line">{ac(l, "zoneLine")} <bdi dir="ltr" className="vm-code">{day.zone}</bdi></span>}</th>
                {cell("colRecord", held ? <><Code l={l} v={held.id} /><Shares l={l} held={held} /></> : ac(l, "notRecorded"))}
                {cell("colState", <StateCell l={l} day={day} held={held} />)}
                {cell("colEnergy", held ? mj(l, held.energy) : ac(l, "notRecorded"), true)}
                {cell("colIdle", held ? mj(l, held.idle) : ac(l, "notRecorded"), true)}
                {cell("colUnattributed", held ? mj(l, held.unattributed) : ac(l, "notRecorded"), true)}
                {cell("colUse", <UseText l={l} cell={row.use} />)}
                {cell("colAction", row.action ? (
                  <ActionButton l={l} k={key} button={button} action={row.action} opened={opened === key}
                    label={label(ac(l, row.action.step === "record" ? (row.action.again ? "recordAgain" : "record") : row.action.step))}
                    onOpen={() => onOpen({ key, step: row.action!.step, day, held, use: row.action!.use })} />
                ) : ac(l, "noAction"))}
              </tr>
            );
          })}</tbody>
        </table>
      </div>
      {opened.startsWith("day:") && <div id="vm-bill-command" className="vm-command">{panel}</div>}
    </>
  );
}

export function UsesTable({ l, data, rights, opened, onOpen, button, panel }: { l: Locale; data: Uses; rights: Rights; opened: string; onOpen: Open; button: Button; panel: ReactNode }) {
  if (data.uses.length === 0) return <p id="vm-uses-count" tabIndex={-1} className="vm-empty">{ac(l, "usesNone")}</p>;
  const heads: [AKey, boolean?][] = [["colUseId"], ["host"], ["colPeriod"], ["colEnergy", true], ["colRecord"], ["colState"], ["colTakenAt"], ["colAction"]];
  return (
    <>
      <PageLine l={l} id="vm-uses-count" after={data.after} count={data.uses.length} total={data.usesTotal} />
      <div className="table-wrap">
        <table className="data-table row-list vm-uses">
          <caption className="visually-hidden">{ac(l, "uses")}</caption>
          {cols([12, 12, 18, 10, 14, 10, 10, 14])}
          <thead><tr>{heads.map(([k, n]) => <th key={k} scope="col" className={n ? "cell-num" : undefined}>{ac(l, k)}</th>)}</tr></thead>
          <tbody>{data.uses.map((u: EnergyUse) => {
            const key = "use:" + u.id;
            const action: RowAction = releasable(u) ? { step: "release", use: u.id, why: rights.record ? null : "whyRight" } : null;
            return (
              <tr key={u.id} data-use={u.id}>
                <th scope="row" data-label={ac(l, "colUseId")}><Code l={l} v={u.id} /></th>
                <td data-label={ac(l, "host")}><Code l={l} v={u.host} /></td>
                <td data-label={ac(l, "colPeriod")}>{u.from ? <><Stamp l={l} at={u.from} /> – {u.to ? <Stamp l={l} at={u.to} /> : vc(l, "stillInEffect")}</> : vc(l, "notStated")}</td>
                <td data-label={ac(l, "colEnergy")} className="cell-num">{mj(l, u.microjoules)}</td>
                <td data-label={ac(l, "colRecord")}><Code l={l} v={u.record} /></td>
                <td data-label={ac(l, "colState")}><Worded l={l} words={useStateWords} code={u.state} /></td>
                <td data-label={ac(l, "colTakenAt")}>{u.taken ? <Stamp l={l} at={u.taken} /> : vc(l, "notStated")}<span className="vm-code-line">{ac(l, "colTakenBy")}: <Code l={l} v={u.actor} /></span></td>
                <td data-label={ac(l, "colAction")}>{action ? (
                  <ActionButton l={l} k={key} button={button} action={action} opened={opened === key} label={ac(l, "useLabel", { action: ac(l, "release"), use: u.id })}
                    onOpen={() => onOpen({ key, step: "release", use: u.id })} />
                ) : ac(l, "noAction")}</td>
              </tr>
            );
          })}</tbody>
        </table>
      </div>
      {opened.startsWith("use:") && <div id="vm-bill-command" className="vm-command">{panel}</div>}
    </>
  );
}

export function NeedsAction({ l, source, uses }: { l: Locale; source: string; uses: Uses }) {
  const mine = uses.unreconciled.filter((u) => u.source === source);
  const partial = uses.total > uses.unreconciled.length;
  return (
    <>
      {mine.length === 0 && !partial ? <p className="vm-empty">{ac(l, "needsNone")}</p> : (
        <ul className="vm-needs">{mine.map((u) => (
          <li key={u.standing + u.record + u.use} data-standing={u.standing}>
            <StatusWord l={l} kind="action" />
            {u.standing === "use_pending" ? ac(l, "needsWaiting", { record: u.record }) : u.standing === "energy_stale" ? ac(l, "needsStale", { use: u.use, record: u.record }) : <Code l={l} v={u.standing} />}
          </li>
        ))}</ul>
      )}
      {partial && <p className="vm-secondary">{ac(l, "needsPartial", { n: uses.unreconciled.length })}</p>}
    </>
  );
}
