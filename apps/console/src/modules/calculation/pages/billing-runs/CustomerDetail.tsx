import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { inboxHref } from "../charge-capture/model";
import type { Row, Run } from "./runs-api";
import { blockerAction, nextAction, type NextAction } from "./runs-model";
import { approvalLabel, blockerText, c, itemStateLabel, stageLabel } from "./runs-copy";
import { Amount, Fill, Id, Ltr, MarginTable, MoneyLines, RowBadge } from "./RunParts";
import { RecordApproval } from "./CloseActions";

type Ctx = { l: Locale; api: AdminClient; run: Run; lang: string; exact: boolean; onChanged: (message: string) => void };

const withLang = (path: string, lang: string, extra: Record<string, string> = {}) => {
  const q = new URLSearchParams(extra);
  if (lang) q.set("lang", lang);
  const s = q.toString();
  return `#${path}${s ? "?" + s : ""}`;
};

function ActionView({ ctx, row, action }: { ctx: Ctx; row: Row; action: NextAction }): ReactNode {
  const { l, api, run, lang, onChanged } = ctx;
  const charges = withLang("/billing-runs", lang, { view: "charges" });
  const pending = row.candidates.find((x) => x.approvalState === "pending" && x.approval)?.approval ?? "";
  switch (action.kind) {
    case "record_approval":
      return <RecordApproval l={l} api={api} cycle={run.cycle} contract={row.contract} approval={action.approval} onDone={onChanged} />;
    case "request_again":
      return <a href={charges}>{c.actRequestAgain(l)}</a>;
    case "review_rejection":
      return <a href={withLang("/approvals", lang, { view: "history" })}>{c.actReviewRejection(l)}</a>;
    case "recalculate":
      return <a href={charges}>{c.actRecalculate(l)}</a>;
    case "correct_after_close":
      return <a href={withLang("/invoices", lang)}>{c.actCorrect(l)}</a>;
    case "release_hold":
      return <a href={withLang("/closing", lang)}>{c.actRelease(l)}</a>;
    case "decide_approval":
      return <a href={pending ? inboxHref(pending, lang) : withLang("/approvals", lang, { view: "pending" })}>{c.actDecide(l)}</a>;
    case "calculate":
      return <a href={charges}>{c.actCalculate(l)}</a>;
    case "request_approval":
      return <a href={charges}>{c.actRequest(l)}</a>;
  }
  return <span className="b08r-muted">{c.noNext(l)}</span>;
}

export function BlockerList({ ctx, row, primary }: { ctx: Ctx; row: Row; primary: NextAction["kind"] }) {
  const { l } = ctx;
  if (row.blockers.length === 0 && !row.held) return null;
  return (
    <ul className="b08r-blockers">
      {row.held && <li><span><Fill text={c.heldBecause(l)} values={{ stage: stageLabel(l, row.held.stage), reason: <Ltr v={row.held.reason || "—"} /> }} /></span></li>}
      {row.blockers.map((code) => {
        const action = blockerAction(row, code);
        return (
          <li key={code}>
            <span>{blockerText(l, code)}</span>
            {action.kind !== "none" && action.kind !== primary && <span className="b08r-blocker-action"><ActionView ctx={ctx} row={row} action={action} /></span>}
          </li>
        );
      })}
    </ul>
  );
}

export function CustomerDetail({ ctx, row, title }: { ctx: Ctx; row: Row; title: string }) {
  const { l, run, exact } = ctx;
  const next = nextAction(row, run.status === "closed");
  return (
    <div className="b08r-detail-body">
      <header className="b08r-detail-head">
        <h3 id={`b08r-detail-${row.contract}`}>{title}</h3>
        <RowBadge l={l} status={row.status} />
      </header>
      <section aria-labelledby="b08r-next-title" className="b08r-next">
        <h4 id="b08r-next-title">{c.nextStep(l)}</h4>
        <BlockerList ctx={ctx} row={row} primary={next.kind} />
        <div className="b08r-next-action"><ActionView ctx={ctx} row={row} action={next} /></div>
      </section>
      <dl className="b08r-facts">
        <div><dt>{c.colCharge(l)}</dt><dd><MoneyLines l={l} money={row.charge} exact={exact} /></dd></div>
        <div><dt>{c.contract(l)}</dt><dd>{row.name || "—"} <Id v={row.contract} /></dd></div>
        <div><dt>{c.profile(l)}</dt><dd><Id v={row.profile} /></dd></div>
        <div><dt>{c.customerId(l)}</dt><dd><Id v={row.customer} /></dd></div>
      </dl>
      <h4>{c.costMarginHead(l)}</h4>
      <MarginTable l={l} margins={row.margin} exact={exact} />
      <h4>{c.calcHead(l)}</h4>
      {row.candidates.length === 0 ? <p className="b08r-muted">{c.noCalc(l)}</p> : (
        <ul className="b08r-calcs">
          {row.candidates.map((x) => (
            <li key={x.id}>
              <Id v={x.id} />
              <span><Amount amount={x.total} currency={x.currency} exact={exact} /></span>
              <span>{approvalLabel(l, x.approvalState)}{x.approval && <> · <Id v={x.approval} /></>}{x.rejected && <> · {c.rejectedToo(l)}</>}</span>
              {x.converted && <span className="b08r-muted"><Fill text={c.converted(l)} values={{ amount: <Ltr v={`${x.converted} ${x.convertedCurrency}`} />, snapshot: <Id v={x.snapshot} /> }} /></span>}
            </li>
          ))}
        </ul>
      )}
      <h4>{c.stepsHead(l)}</h4>
      <table className="b08r-steps-table">
        <thead><tr><th scope="col">{c.stepCol(l)}</th><th scope="col">{c.stateLabel(l)}</th></tr></thead>
        <tbody>
          {row.items.map((it) => (
            <tr key={it.stage}>
              <th scope="row">{stageLabel(l, it.stage)}</th>
              <td>{itemStateLabel(l, it.state)}{it.waiverPending && <> · {c.waiverWaiting(l)}</>}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <details className="b08r-evidence">
        <summary>{c.evidence(l)}</summary>
        <dl className="b08r-facts">
          {row.candidates.map((x) => <div key={x.id}><dt><Id v={x.id} /></dt><dd><Id v={x.digest} /></dd></div>)}
          <div><dt>{c.contract(l)}</dt><dd><Id v={row.contract} /></dd></div>
        </dl>
      </details>
    </div>
  );
}
