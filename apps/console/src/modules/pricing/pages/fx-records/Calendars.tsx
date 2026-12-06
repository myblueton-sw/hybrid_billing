import { useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { Calendar, FxReads } from "./api";
import { c } from "./command-copy";
import { CalendarActions, weekdayText } from "./Actions";
import { field } from "./command-copy";
import { f } from "./copy";
import { problemOf } from "./model";
import { Detail, Ltr, Table, useDetail, type Col } from "./parts";

export function CalendarsView({ l, reads, turn }: { l: Locale; reads: FxReads; turn: number }) {
  const [draft, setDraft] = useState("");
  const [open, setOpen] = useState<string | null>(null);
  const [n, setN] = useState(0);
  const [state, retry] = useDetail<Calendar>(open === null ? null : `${open}|${turn}|${n}`, () => reads.calendar(open!));
  const missing = state.status === "error" && problemOf(state.error) === "not_found";
  const cols: Col[] = [{ label: f.colRevisions(l), col: "count" }, { label: c.period(l), col: "date" }, { label: c.weekend(l), col: "state" }, { label: c.holidays(l) }, { label: field.label(l, "evidence") }, { label: f.colBy(l) }, { label: f.colState(l), col: "state" }];
  const done = () => { setN((x) => x + 1); retry(); };
  return (
    <>
      <p className="fx-note">{f.emptyView(l, "calendars")}</p>
      <form className="fx-lookup" onSubmit={(e) => { e.preventDefault(); const v = draft.trim(); if (v) setOpen(v); }}>
        <div className="service-field">
          <label htmlFor="fx-calendar-id">{c.calendarLookup(l)}</label>
          <div className="fx-lookup-row">
            <input id="fx-calendar-id" dir="ltr" className="pv-short" value={draft} autoComplete="off" spellCheck={false} aria-describedby="fx-calendar-hint" onChange={(e) => setDraft(e.target.value)} />
            <button type="submit" className="live-secondary" aria-disabled={!draft.trim() || undefined}>{c.open(l)}</button>
          </div>
          <p className="service-hint" id="fx-calendar-hint">{c.calendarHint(l)}</p>
        </div>
      </form>
      {open && (missing ? (
        <section className="fx-detail" aria-labelledby="fx-calendar-detail">
          <div className="fx-detail-head">
            <h3 id="fx-calendar-detail"><Ltr>{open}</Ltr></h3>
            <button type="button" className="live-secondary" onClick={() => setOpen(null)}>{f.close(l)}</button>
          </div>
          <p className="live-empty">{c.calendarEmpty(l)}</p>
          <CalendarActions id={open} calendar={null} onDone={done} />
        </section>
      ) : (
        <Detail l={l} id="fx-calendar-detail" title={<Ltr>{open}</Ltr>} state={state} onRetry={retry} onClose={() => setOpen(null)}>
          {(cal) => (
            <>
              <Table cols={cols}>
                {cal.revisions.map((r) => (
                  <tr key={r.revision}>
                    <th scope="row"><Ltr>{`r${r.revision}`}</Ltr></th>
                    <td data-label={c.period(l)}><Ltr>{`${r.from} – ${r.to}`}</Ltr></td>
                    <td data-label={c.weekend(l)}>{weekdayText(l, r.weekend) || "-"}</td>
                    <td data-label={c.holidays(l)}>{r.holidays.length ? <Ltr>{r.holidays.join(", ")}</Ltr> : f.none(l)}</td>
                    <td data-label={field.label(l, "evidence")}><Ltr>{r.evidence}</Ltr></td>
                    <td data-label={f.colBy(l)}><Ltr>{r.author}</Ltr> <span className="cell-secondary"><Ltr>{r.recordedAt}</Ltr></span></td>
                    <td data-label={f.colState(l)}>{f.state(l, r.state)}{r.approval && <> · {f.approvedBy(l, r.approval.approvers.join(", "))}</>}</td>
                  </tr>
                ))}
              </Table>
              <CalendarActions id={cal.id || open} calendar={cal} onDone={done} />
            </>
          )}
        </Detail>
      ))}
    </>
  );
}
