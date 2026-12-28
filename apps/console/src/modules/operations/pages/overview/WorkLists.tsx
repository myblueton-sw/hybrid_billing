import { useOperatingMode } from "../../../../service/context";
import type { Locale } from "../../../../shared/types";
import { Amount, Fill, when } from "../../../calculation/pages/billing-runs/RunParts";
import { groupLabel } from "../../../history/pages/activity-history/copy";
import type { Entry } from "../../../history/pages/activity-history/api";
import type { Action, Bucket, Dues } from "./summary-api";
import { dueBucketNames } from "./summary-api";
import { lineOf, rankActions, targetHref } from "./home-model";
import { reasonLabel, rightLabel, useHomeCopy } from "./home-copy";

const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

function Who({ l, action }: { l: Locale; action: Action }) {
  const { h } = useHomeCopy();
  if (action.kind === "approvals_waiting") return null;
  if (action.act.length === 0) return <span className="u01-who">{h.nobodyYet(l)}</span>;
  const names = action.act.map((a) => rightLabel(l, a.right, a.kind) || a.right);
  return <span className="u01-who">{h.whoCanAct(l, { list: names.join(l === "ar" ? "، " : ", ") })}</span>;
}

export function ActionItem({ l, action, period, query }: { l: Locale; action: Action; period: string; query: URLSearchParams }) {
  const { h, notApplicableLabel, actionCount, actionNoun, actionNone } = useHomeCopy();
  const line = lineOf(action);
  const href = targetHref(action.target, query);
  const link = (text: string) => (href ? <a href={href}>{text}</a> : <span>{text}</span>);
  if (line.kind === "unavailable") {
    return (
      <li className="u01-action u01-action-compact" data-state="unavailable" data-kind={action.kind}>
        <span className="u01-action-title">{link(actionNoun(l, action.kind))}{" — "}<span className="u01-reason-inline">{reasonLabel(l, line.reason)}</span></span>
        <Who l={l} action={action} />
      </li>
    );
  }
  if (line.kind === "not_applicable") {
    return (
      <li className="u01-action" data-state="not_applicable" data-kind={action.kind}>
        <span className="u01-action-title">{link(actionNoun(l, action.kind))}</span>
        <span className="u01-reason">{notApplicableLabel(l, line.reason, period)}</span>
      </li>
    );
  }
  if (line.kind === "deadline") {
    const title = line.past ? h.deadlinePassed(l, { date: when(line.at) }) : line.days === 1 ? h.deadlineOneDay(l) : actionCount(l, action.kind, line.days);
    return (
      <li className="u01-action" data-state="ok" data-kind={action.kind} data-urgent={line.past ? "true" : undefined}>
        <strong className="u01-action-title">{link(title)}</strong>
        {!line.past && <span className="u01-reason">{h.dueOn(l, { date: when(line.at) })}</span>}
        <Who l={l} action={action} />
      </li>
    );
  }
  if (line.kind === "none") {
    return (
      <li className="u01-action" data-state="ok" data-kind={action.kind} data-count="0">
        <span className="u01-action-title">{actionNone(l, action.kind)}</span>
      </li>
    );
  }
  return (
    <li className="u01-action" data-state="ok" data-kind={action.kind}>
      <strong className="u01-action-title">{link(actionCount(l, action.kind, line.n))}</strong>
      <Who l={l} action={action} />
    </li>
  );
}

export function ActionList({ l, actions, period, query, seeAll }: { l: Locale; actions: readonly Action[]; period: string; query: URLSearchParams; seeAll: string }) {
  const {profile}=useOperatingMode();
  const { h } = useHomeCopy();
  const { counted, uncounted } = rankActions(actions);
  const clear = counted.filter(a => lineOf(a).kind==="none");
  const pending = counted.filter(a => lineOf(a).kind!=="none");
  const item = (a: Action) => <ActionItem key={a.kind} l={l} action={a} period={period} query={query} />;
  return (
    <>
      {actions.length === 0 ? <p>{h.noActions(l)}</p> : pending.length > 0 && <ol className="u01-actions">{pending.map(item)}</ol>}
      {clear.length>0 && <details className="u01-uncounted" open={!pending.length}>
        <summary>{l==="ko"?"대기 건이 없는 업무":l==="ar"?"مهام بلا طلبات معلقة":"Tasks with no pending items"} ({clear.length})</summary>
        <ul className="u01-actions">{clear.map(item)}</ul>
      </details>}
      {uncounted.length > 0 && (
        <details className="u01-uncounted">
          <summary>{h.notCounted(l)}</summary>
          <ul className="u01-actions">{uncounted.map(item)}</ul>
        </details>
      )}
      <p><a href={seeAll}>{profile!=="msp"?h.openRun(l,{period}):l==="ko"?"고객별 청구 현황 보기":l==="ar"?"عرض الفوترة حسب العميل":"View billing by customer"}</a></p>
    </>
  );
}
function BucketCell({ l, b, currency }: { l: Locale; b: Bucket; currency: string }) {
  const { h } = useHomeCopy();
  if (b.count === 0) return <span className="u01-muted">{h.none(l)}</span>;
  return (
    <span className="u01-lines">
      <Amount amount={b.amount} currency={currency} exact={false} />
      <span className="u01-muted">{h.documents(l, { n: b.count })}</span>
      {b.staleCount > 0 && <span className="u01-muted">{h.stale(l, { n: b.staleCount })}</span>}
    </span>
  );
}

const rangeOf: Record<string, string> = { "1_30": "1–30", "31_60": "31–60", "61_90": "61–90", "91_plus": "91+" };

export function DuesBody({ l, dues }: { l: Locale; dues: Dues }) {
  const { h } = useHomeCopy();
  if (dues.state === "unavailable") {
    return (
      <p>
        <strong>{h.notYet(l)}</strong> <span className="u01-reason">{reasonLabel(l, dues.reason)}</span>
      </p>
    );
  }
  return (
    <>
      <p className="u01-muted">
        {h.dueScope(l)}
        {dues.evaluatedAt && <> {h.dueEvaluated(l, { time: when(dues.evaluatedAt) })}</>}
      </p>
      {dues.currencies.length === 0 ? (
        <p className="u01-unknown-line">{h.dueNone(l)}</p>
      ) : (
        <div className="table-wrap u01-dues-wrap" role="region" aria-label={h.colOverdue(l)} tabIndex={0}>
          <table className="u01-dues">
            <thead>
              <tr>
                <th scope="col">{h.colCurrency(l)}</th>
                <th scope="col">{h.colNotDue(l)}</th>
                <th scope="col">{h.colDueToday(l)}</th>
                <th scope="col">{h.colOverdue(l)}</th>
                <th scope="col">{h.colUnknown(l)}</th>
              </tr>
            </thead>
            <tbody>
              {dues.currencies.map((d) => (
                <tr key={d.currency}>
                  <th scope="row"><Ltr v={d.currency} /></th>
                  <td data-label={h.colNotDue(l)}><BucketCell l={l} b={d.notDue} currency={d.currency} /></td>
                  <td data-label={h.colDueToday(l)}><BucketCell l={l} b={d.dueToday} currency={d.currency} /></td>
                  <td data-label={h.colOverdue(l)}>
                    <BucketCell l={l} b={d.overdue} currency={d.currency} />
                    {d.overdue.count > 0 && (
                      <span className="u01-lines u01-muted">
                        {dueBucketNames.filter((n) => d.buckets[n]?.count).map((n) => (
                          <span key={n}><Fill text={h.bucket(l, { range: "{range}", amount: "{amount}" })} values={{ range: <Ltr v={rangeOf[n]} />, amount: <Amount amount={d.buckets[n].amount} currency={d.currency} exact={false} /> }} /></span>
                        ))}
                      </span>
                    )}
                  </td>
                  <td data-label={h.colUnknown(l)}><BucketCell l={l} b={d.unknown} currency={d.currency} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p className="u01-muted">{h.unknownNote(l)}</p>
    </>
  );
}

export type Recent = { kind: "loading" } | { kind: "loaded"; entries: Entry[] } | { kind: "denied" } | { kind: "failed" };

export function RecentBody({ l, recent, entryHref, allHref }: { l: Locale; recent: Recent; entryHref: (id: string) => string; allHref: string }) {
  const { h, actionLabel } = useHomeCopy();
  if (recent.kind === "loading") return <p className="u01-muted" role="status">{h.changesLoading(l)}</p>;
  if (recent.kind === "denied") return <p>{h.changesDenied(l)}</p>;
  if (recent.kind === "failed") return <p role="alert">{h.changesFailed(l)}</p>;
  return (
    <>
      {recent.entries.length === 0 ? (
        <p>{h.changesEmpty(l)}</p>
      ) : (
        <ol className="u01-changes">
          {recent.entries.map((e) => (
            <li key={e.id}>
              <a href={entryHref(e.id)}>{actionLabel(l, e.command) || h.changeIn(l, { group: groupLabel(l, e.group) })}</a>
              <span className="u01-muted">
                {groupLabel(l, e.group)}
                {e.targetName ? <> · <bdi>{e.targetName}</bdi></> : null}
              </span>
              <span className="u01-muted">
                <Ltr v={when(e.at)} /> · <Fill text={h.by(l, { name: "{name}" })} values={{ name: <bdi>{e.actorName || e.actor || h.unknownPerson(l)}</bdi> }} />
              </span>
            </li>
          ))}
        </ol>
      )}
      <p><a href={allHref}>{h.seeHistory(l)}</a></p>
    </>
  );
}
