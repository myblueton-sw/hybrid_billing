import { MarginRisk, useRiskReads } from "./MarginRisk";
import { useEffect, useRef } from "react";
import type { Locale } from "../../../../shared/types";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import { Button } from "../../../../shared/controls/Button";
import type { ApprovalRecord } from "./contract";
import { blockerText, unknown as notProvided } from "./copy";
import { bulkCandidate, changeOf, customerOf, fourEyesOf, waitingSince } from "./inbox-model";
import { ix, kindShort, refusalShort } from "./inbox-copy";
import { moneyText } from "../../../calculation/pages/billing-runs/runs-model";
import type { Picking } from "./Inbox";

function MissingSource({ l }: { l: Locale }) {
  return <span title={notProvided(l)} className="b09-missing">
    <span aria-hidden="true">{l === "ko" ? "미제공" : l === "ar" ? "غير متاح" : "Not provided"}</span>
    <span className="visually-hidden">{notProvided(l)}</span>
  </span>;
}

function Customer({ l, r, selected, select, compact }: { l: Locale; r: ApprovalRecord; selected: boolean; select: (id: string | null) => void; compact: boolean }) {
  const c = customerOf(r);
  const text = c.kind === "name" ? c.name : c.kind === "id" ? ix(l, "idMarked", { id: c.id }) : r.target.label;
  return (
    <span className="b09-customer">
      <Button variant="ghost" type="button" className={selected ? "selected" : ""} data-b09-record={r.id} aria-expanded={selected} title={text}
        onClick={() => select(selected ? null : r.id)}>
        <span className="b09-name" dir={c.kind === "name" ? "auto" : "ltr"}>{text}</span>
      </Button>
      {c.kind === "none" && <span className="b09-sub"><MissingSource l={l} /></span>}
      {compact && <span className="b09-sub">{kindShort(l, r.kind)}</span>}
      {r.origin === "sample" && <StatusBadge tone="neutral" className="b09-sample"><span title={ix(l, "sampleNote")}>{ix(l, "sample")}</span></StatusBadge>}
    </span>
  );
}

function ChangeCell({ l, r }: { l: Locale; r: ApprovalRecord }) {
  const c = changeOf(r);
  switch (c.kind) {
    case "not_applicable":
      return <span className="b09-meta">{ix(l, "notApplicable")}</span>;
    case "no_previous":
      return <span className="b09-meta" title={ix(l, "noPrevious")}>{ix(l, "noPrior")}</span>;
    case "other_currency":
      return <span className="b09-meta">{ix(l, "otherCurrency", { amount: `${c.amount} ${c.currency}` })}</span>;
    case "change":
      return (
        <span className="b09-change">
          <bdi dir="ltr" className="b09-amount">{(c.change.startsWith("-") ? "" : "+") + moneyText(c.change, c.currency, true)}</bdi>
          <span className="b09-meta">{ix(l, "vsPrevious", { amount: `${c.amount} ${c.currency}` })}</span>
        </span>
      );
  }
}

function Blockers({ l, r }: { l: Locale; r: ApprovalRecord }) {
  const list = r.evidence.blockers.filter((b) => b.code !== "current_checks_unverified");
  if (list.length === 0) return <span className="b09-meta">{ix(l, "noneRecorded")}</span>;
  return <span>{blockerText(l, list[0].code, list[0].text)}{list.length > 1 && <> <bdi dir="ltr">(+{list.length - 1})</bdi></>}</span>;
}

function HeaderCheck({ l, picking, eligible, locked }: { l: Locale; picking: Picking; eligible: readonly ApprovalRecord[]; locked: boolean }) {
  const box = useRef<HTMLInputElement>(null);
  const on = eligible.filter((r) => picking.picked.has(r.id)).length;
  const all = eligible.length > 0 && on === eligible.length;
  useEffect(() => { if (box.current) box.current.indeterminate = on > 0 && !all; }, [on, all]);
  if (eligible.length === 0) return <th scope="col" className="dt-select" />;
  return (
    <th scope="col" className="dt-select">
      <label className="b09-hit">
        <input type="checkbox" ref={box} checked={all} aria-disabled={locked || undefined}
          onChange={() => { if (!locked) picking.set(all ? new Set() : new Set(eligible.map((r) => r.id))); }} />
        <span className="visually-hidden">{ix(l, "selectAll", { n: eligible.length })}</span>
      </label>
    </th>
  );
}

function CheckCell({ l, r, picking, actor, capability, locked }: { l: Locale; r: ApprovalRecord; picking: Picking; actor: string; capability: boolean; locked: boolean }) {
  const f = fourEyesOf(r, actor, capability);
  if (!bulkCandidate(r) || !f.can) {
    const reason = f.can ? "not_supported" : f.reason;
    const shown = reason === "author" || reason === "requester";
    return (
      <td role="cell" className="dt-select b09-check">
        {shown ? <span className="b09-own">{refusalShort(l, reason)}</span> : <span aria-hidden="true">—</span>}
        {!shown && <span className="visually-hidden">{ix(l, "notBulkReason")}</span>}
      </td>
    );
  }
  const checked = picking.picked.has(r.id);
  const name = customerOf(r);
  return (
    <td role="cell" className="dt-select b09-check">
      <label className="b09-hit">
        <input type="checkbox" checked={checked} aria-disabled={locked || undefined} data-b09-pick={r.id}
          onChange={() => {
            if (locked) return;
            const next = new Set(picking.picked);
            if (checked) next.delete(r.id); else next.add(r.id);
            picking.set(next);
          }} />
        <span className="visually-hidden">{ix(l, "selectRow", { name: name.kind === "name" ? name.name : name.kind === "id" ? name.id : r.id, period: r.target.period ?? "" })}</span>
      </label>
    </td>
  );
}

export function RequestTable({ l, records, selected, select, actor, capability, picking, eligible, locked, compact = false }: {
  l: Locale; records: readonly ApprovalRecord[]; selected: ApprovalRecord | undefined; select: (id: string | null) => void; actor: string; capability: boolean;
  picking?: Picking; eligible: readonly ApprovalRecord[]; locked: boolean; compact?: boolean;
}) {
  const months = useRiskReads(records);
  const all: Column<ApprovalRecord>[] = [
    { key: "customer", header: ix(l, "colCustomer"), label: ix(l, "colCustomer"), rowHeader: true, col: "b09-c-customer", cell: (r) => <Customer l={l} r={r} selected={selected?.id === r.id} select={select} compact={compact} /> },
    { key: "period", header: ix(l, "colPeriod"), label: ix(l, "colPeriod"), kind: "date", col: "b09-c-period", cell: (r) => (r.target.period ? <bdi dir="ltr">{r.target.period}</bdi> : <span className="b09-meta"><MissingSource l={l} /></span>) },
    { key: "kind", header: ix(l, "colKind"), label: ix(l, "colKind"), cell: (r) => kindShort(l, r.kind) },
    { key: "amount", header: ix(l, "colAmount"), label: ix(l, "colAmount"), kind: "num", col: "b09-c-amount", cell: (r) => (
      r.amounts.length === 0 ? <span className="b09-meta">{notProvided(l)}</span> : (
        <span className="b09-lines">{r.amounts.map((a) => <span key={a.currency + a.basis}>{a.candidate === null ? notProvided(l) : <bdi dir="ltr" className="b09-amount" title={`${a.candidate} ${a.currency}`}>{moneyText(a.candidate, a.currency, false)}</bdi>}</span>)}<MarginRisk l={l} r={r} months={months}/></span>
      )
    ) },
    { key: "change", header: ix(l, "colChange"), label: ix(l, "colChange"), col: "b09-c-change", cell: (r) => <ChangeCell l={l} r={r} /> },
    { key: "people", col: "b09-c-people", header: ix(l, "colPeople"), label: ix(l, "colPeople"), show: "wide", cell: (r) => (
      <span className="b09-lines b09-people">
        <span><span className="b09-meta">{l==="ko"?"작성":l==="ar"?"الكاتب":"Author"}</span> <bdi>{r.author?.label ?? ix(l,"nobody")}</bdi></span>
        <span><span className="b09-meta">{l==="ko"?"요청":l==="ar"?"مقدّم الطلب":"Requester"}</span> <bdi>{r.requester?.label ?? ix(l,"nobody")}</bdi></span>
      </span>
    ) },
    { key: "waiting", header: ix(l, "colWaiting"), label: ix(l, "colWaiting"), kind: "date", show: "wide", cell: (r) => <bdi dir="ltr">{waitingSince(r.updated_at)}</bdi> },
    { key: "blockers", header: ix(l, "colBlockers"), label: ix(l, "colBlockers"), col: "b09-c-blockers", cellClass: () => "b09-col-blockers", cell: (r) => <Blockers l={l} r={r} /> },
  ];
  const columns = compact ? all.filter((c) => ["customer", "period", "amount", "change"].includes(c.key)) : all;
  return (
    <DataTable id="b09-requests" l={l} label={ix(l, "colCustomer")} columns={columns} rows={records} rowKey={(r) => r.id} isSelected={(r) => r.id === selected?.id} className={compact ? "b09-requests b09-compact" : "b09-requests"}
      select={picking ? {
        header: <HeaderCheck l={l} picking={picking} eligible={eligible} locked={locked} />,
        cell: (r) => <CheckCell l={l} r={r} picking={picking} actor={actor} capability={capability} locked={locked} />,
      } : undefined} />
  );
}
