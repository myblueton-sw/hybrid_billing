import type { Locale } from "../../../../shared/types";
import InterimPanel from "../../../../app/InterimPanel";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import { basisLabel } from "../../../calculation/pages/billing-runs/runs-copy";
import { percentText } from "../../../calculation/pages/billing-runs/runs-model";
import type { AccountRow, Approval, ChargeMonth, Detail, StateNote } from "./hub-api";
import { approvalHref, chargeHref } from "./hub-model";
import { approvalKindLabel, chargedLabel, dataLabel, partialText, unavailableReason, useHubCopy } from "./hub-copy";
import { Amount, ApprovalBadge, Ltr, MoneyList, Status } from "./Parts";

function Rows<R>({ id, l, label, columns, rows, rowKey, narrow }: { id: string; l: Locale; label: string; columns: Column<R>[]; rows: readonly R[]; rowKey: (r: R) => string; narrow: boolean }) {
  if (!narrow) return <DataTable id={id} l={l} label={label} columns={columns} rows={rows} rowKey={rowKey} className="o04-table" />;
  const [head, ...rest] = columns;
  return (
    <ul id={id} className="o04-stack" aria-label={label}>
      {rows.map((r) => (
        <li key={rowKey(r)} className="o04-stack-item">
          <div className="o04-stack-head">{head.cell(r)}</div>
          <dl className="o04-stack-facts">
            {rest.map((c) => (
              <div key={c.key}>
                <dt>{c.label}</dt>
                <dd>{c.cell(r)}</dd>
              </div>
            ))}
          </dl>
        </li>
      ))}
    </ul>
  );
}

function Attribution({ l, row, period }: { l: Locale; row: AccountRow; period: string }) {
  const { t } = useHubCopy();
  return (
    <span className="o04-lines">
      {row.attribution.length === 0 && <span className="o04-muted">{t(l, "directLink")}</span>}
      {row.attribution.map((a, i) => (
        <span key={i}>{t(l, "attributionLine", { from: a.from || "—", until: a.until || t(l, "now"), via: a.via || "—" })}</span>
      ))}
      {!row.inPeriod && row.attribution.length > 0 && <span className="o04-muted">{t(l, "notInPeriod", { period })}</span>}
    </span>
  );
}

function DataCell({ l, row, withheld }: { l: Locale; row: AccountRow; withheld: boolean }) {
  const { t } = useHubCopy();
  if (withheld) return <span className="o04-unknown">{t(l, "dataWithheld")}</span>;
  if (row.data.length === 0) return <span className="o04-muted">—</span>;
  return (
    <span className="o04-lines">
      {row.data.map((d) => (
        <span key={d.period} className={d.state === "unknown" ? "o04-unknown" : d.state === "received" ? "" : "o04-muted"}><Ltr v={d.period} /> {dataLabel(l, d.state)}</span>
      ))}
    </span>
  );
}

export function AccountsTab({ l, detail, narrow = false }: { l: Locale; detail: Detail; narrow?: boolean }) {
  const { t, chargedReason } = useHubCopy();
  if (!detail.accounts) return <p className="o04-unknown">{t(l, "accountsWithheld")}</p>;
  const withheld = detail.omitted.includes("account_data");
  const columns: Column<AccountRow>[] = [
    { key: "account", header: t(l, "colAccount"), label: t(l, "colAccount"), rowHeader: true, col: "o04-c-account", cell: (r) => (
      <span className="o04-lines">
        {r.name && <span dir="auto">{r.name}</span>}
        <bdi dir="ltr" className={r.name ? "o04-id" : "o04-id-plain"}>{r.id}</bdi>
      </span>
    ) },
    { key: "provider", header: t(l, "colProvider"), label: t(l, "colProvider"), col: "o04-c-provider", cell: (r) => (r.provider ? <bdi dir="ltr" className="o04-id-plain">{r.provider}</bdi> : <span className="o04-muted">{t(l, "providerNotRecorded")}</span>) },
    { key: "attribution", header: t(l, "colAttribution"), label: t(l, "colAttribution"), col: "o04-c-attribution", cell: (r) => <Attribution l={l} row={r} period={detail.period} /> },
    { key: "data", header: t(l, "colData"), label: t(l, "colData"), col: "o04-c-data", cell: (r) => <DataCell l={l} row={r} withheld={withheld} /> },
    { key: "charged", header: t(l, "colCharged"), label: t(l, "colCharged"), col: "o04-c-charged", cell: (r) => (
      <span className="o04-lines">
        <strong className={r.charged === "unknown" ? "o04-unknown" : ""}>{chargedLabel(l, r.charged)}</strong>
        <span className="o04-muted">{chargedReason(l, r.reason)}</span>
      </span>
    ) },
  ];
  return (
    <div className="o04-tab-body">
      {detail.accounts.rows.length === 0 ? <p className="o04-muted">{t(l, "noAccountRows")}</p> : (
        <Rows id="o04-accounts" l={l} label={t(l, "colAccounts")} columns={columns} rows={detail.accounts.rows} rowKey={(r) => r.id} narrow={narrow} />
      )}
      {detail.accounts.truncated && <p className="o04-muted">{t(l, "accountsTruncated")}</p>}
      {detail.scan.stopped && <p className="o04-muted">{t(l, "scanStopped", { n: detail.scan.scanned })}</p>}
    </div>
  );
}

function MonthCharge({ l, m }: { l: Locale; m: ChargeMonth }) {
  const { raw, chargeAbsentText } = useHubCopy();
  return (
    <span className="o04-lines">
      {m.charge.filter((c) => c.amount).map((c) => <Amount key={c.currency} amount={c.amount} currency={c.currency} />)}
      {m.absent && <span className={m.absent === "not_calculated" ? "o04-unknown" : "o04-muted"}>{chargeAbsentText(l, m.absent)}</span>}
      {m.waived.map((w) => <span key={"w" + w.currency} className="o04-muted"><Fill text={raw(l, "waivedLine")} values={{ amount: <Amount amount={w.amount} currency={w.currency} /> }} /></span>)}
      {m.partial.map((p) => <span key={"p" + p} className="o04-reason">{partialText(l, p)}</span>)}
    </span>
  );
}

function MonthMargin({ l, m }: { l: Locale; m: ChargeMonth }) {
  const { t } = useHubCopy();
  if (m.margin.length === 0) return <span className="o04-muted">—</span>;
  return (
    <span className="o04-lines">
      {m.margin.map((x) => (
        <span key={x.currency + x.basis} className="o04-lines">
          {x.absent ? <span className="o04-muted">{t(l, "marginDifferent")}</span> : (
            <>
              <span><span className="o04-muted">{t(l, "costOf", { basis: basisLabel(l, x.basis) })} </span><Amount amount={x.cost} currency={x.currency} /></span>
              <span><span className="o04-muted">{t(l, "margin")} </span><Amount amount={x.margin} currency={x.currency} />{x.percent ? <> · <Ltr v={percentText(x.percent)} /></> : null}</span>
            </>
          )}
        </span>
      ))}
    </span>
  );
}

export function ChargesTab({ l, detail, query, names, narrow = false }: { l: Locale; detail: Detail; query: URLSearchParams; names: ReadonlyMap<string, string>; narrow?: boolean }) {
  const { t } = useHubCopy();
  if (!detail.charges) return <p className="o04-unknown">{t(l, "chargesWithheld")}</p>;
  const columns: Column<ChargeMonth>[] = [
    { key: "month", header: t(l, "colMonth"), label: t(l, "colMonth"), rowHeader: true, col: "o04-c-month", cell: (m) => (
      <span className="o04-lines"><Ltr v={m.period} />{m.closed && <span className="o04-muted">{t(l, "closedTag")}</span>}</span>
    ) },
    { key: "status", header: t(l, "colStatus"), label: t(l, "colStatus"), col: "o04-c-status", cell: (m) => <Status l={l} status={m.status} /> },
    { key: "charge", header: t(l, "charge"), label: t(l, "charge"), kind: "amount", col: "o04-c-money", cell: (m) => <MonthCharge l={l} m={m} /> },
    { key: "margin", header: t(l, "colCostMargin"), label: t(l, "colCostMargin"), kind: "amount", col: "o04-c-money", cell: (m) => <MonthMargin l={l} m={m} /> },
    { key: "explain", header: t(l, "colExplain"), label: t(l, "colExplain"), col: "o04-c-explain", cell: (m) => (
      m.contracts.length === 0 ? <span className="o04-muted">—</span> : (
        <span className="o04-lines">
          {m.contracts.map((c) => <a key={c} href={chargeHref(m.period, c, query)}>{t(l, "explain", { contract: names.get(c) || c })}</a>)}
        </span>
      )
    ) },
  ];
  return (
    <div className="o04-tab-body">
      {detail.charges.rows.length === 0 ? <p className="o04-muted">{t(l, "noCharges")}</p> : (
        <Rows id="o04-charges" l={l} label={t(l, "charge")} columns={columns} rows={detail.charges.rows} rowKey={(m) => m.period} narrow={narrow} />
      )}
      {detail.charges.truncated && <p className="o04-muted">{t(l, "chargesTruncated")}</p>}
    </div>
  );
}

export function ApprovalsTab({ l, detail, query, narrow = false }: { l: Locale; detail: Detail; query: URLSearchParams; narrow?: boolean }) {
  const { t } = useHubCopy();
  if (!detail.approvals) return <p className="o04-unknown">{t(l, "approvalsWithheld")}</p>;
  const columns: Column<Approval>[] = [
    { key: "request", header: t(l, "colRequest"), label: t(l, "colRequest"), rowHeader: true, col: "o04-c-request", cell: (a) => <a href={approvalHref(a.id, a.status, query)} title={t(l, "openApproval")}><bdi dir="ltr" className="o04-id-plain">{a.id}</bdi></a> },
    { key: "kind", header: t(l, "colKind"), label: t(l, "colKind"), col: "o04-c-kind", cell: (a) => approvalKindLabel(l, a.kind) },
    { key: "status", header: t(l, "colApprovalStatus"), label: t(l, "colApprovalStatus"), col: "o04-c-status", cell: (a) => <ApprovalBadge l={l} status={a.status} /> },
    { key: "amount", header: t(l, "colAmount"), label: t(l, "colAmount"), kind: "amount", col: "o04-c-money", cell: (a) => (a.amount.length ? <MoneyList money={a.amount} /> : <span className="o04-muted">—</span>) },
  ];
  return (
    <div className="o04-tab-body">
      <p className="o04-muted o04-text">{t(l, "approvalsScope")}</p>
      {detail.approvals.length === 0 ? <p className="o04-muted">{t(l, "noApprovals")}</p> : (
        <Rows id="o04-approvals" l={l} label={t(l, "approvalsScope")} columns={columns} rows={detail.approvals} rowKey={(a) => a.id} narrow={narrow} />
      )}
    </div>
  );
}

export function InterimTab({ l, which, state, query }: { l: Locale; which: "invoices" | "inquiries"; state: StateNote; query: URLSearchParams }) {
  const { t, interimTabs } = useHubCopy();
  return (
    <div className="o04-tab-body">
      <InterimPanel l={l} entry={interimTabs[which]} query={query} />
      <p className="o04-muted o04-text">{t(l, "reasonLine", { reason: unavailableReason(l, state.reason) })}</p>
    </div>
  );
}
