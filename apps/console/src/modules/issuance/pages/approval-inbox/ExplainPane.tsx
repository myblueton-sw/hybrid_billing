import { useEffect, useMemo, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient } from "../../../../service/context";
import { loadRun, type Reader } from "../../../calculation/pages/billing-runs/runs-api";
import { chargeHref } from "../../../calculation/pages/billing-runs/explain-model";
import { ChargeExplanation } from "../../../calculation/pages/billing-runs/ChargeExplanation";
import type { ApprovalRecord } from "./contract";
import { fourEyesOf } from "./inbox-model";
import { ix, refusalText } from "./inbox-copy";
import { blockerText } from "./copy";

const pageLimit = 5;

export async function findContract(reader: Reader, period: string, request: string): Promise<string> {
  let after = "";
  for (let i = 0; i < pageLimit; i++) {
    const page = await loadRun(reader, period, after);
    const row = page.rows.find((r) => r.candidates.some((c) => c.approval === request));
    if (row) return row.contract;
    if (!page.next) return "";
    after = page.next;
  }
  return "";
}

export function FourEyesLine({ l, record, actor, capability }: { l: Locale; record: ApprovalRecord; actor: string; capability: boolean }) {
  const f = fourEyesOf(record, actor, capability);
  if (record.kind === "final_erp_amount" && !f.can && f.reason === "not_supported") {
    return <p className="b09-four-eyes">{ix(l, "fourEyes", { author: record.author?.label ?? ix(l, "nobody"), requester: record.requester?.label ?? ix(l, "nobody") })} {ix(l, "finalCheck")}</p>;
  }
  return (
    <p className="b09-four-eyes" data-b09-four-eyes={f.can ? "can" : f.reason}>
      {ix(l, "fourEyes", { author: record.author?.label ?? ix(l, "nobody"), requester: record.requester?.label ?? ix(l, "nobody") })}{" "}
      <strong>{f.can ? ix(l, "canApprove") : refusalText(l, f.reason)}</strong>
      {f.can && <span className="b09-meta"> {ix(l, "finalCheck")}</span>}
    </p>
  );
}

export function blockerSummary(record: ApprovalRecord) {
  const list = record.evidence.blockers.filter((b) => b.code !== "current_checks_unverified");
  return { first: list[0], more: Math.max(0, list.length - 1) };
}

export function BlockerLine({ l, record }: { l: Locale; record: ApprovalRecord }) {
  const { first, more } = blockerSummary(record);
  return (
    <p className="b09-blocker-line" data-b09-blockers={first ? "some" : "none"}>
      <span className="b09-meta">{ix(l, "colBlockers")}:</span>{" "}
      {first ? <>{blockerText(l, first.code, first.text)}{more > 0 && <> <bdi dir="ltr">(+{more})</bdi></>}</> : ix(l, "noBlockers")}
    </p>
  );
}

type Found = { kind: "finding" } | { kind: "found"; contract: string } | { kind: "none" } | { kind: "failed" };

export function ExplainPane({ l, record, wide, lang }: { l: Locale; record: ApprovalRecord; wide: boolean; lang: string }) {
  const api = useAdminClient();
  const reader = useMemo<Reader>(() => ({ read: (path) => api.read(path) }), [api]);
  const period = record.target.period ?? "";
  const [found, setFound] = useState<Found>({ kind: "finding" });
  useEffect(() => {
    if (!period || record.kind !== "billing_result") return;
    let live = true;
    setFound({ kind: "finding" });
    findContract(reader, period, record.id).then(
      (contract) => { if (live) setFound(contract ? { kind: "found", contract } : { kind: "none" }); },
      () => { if (live) setFound({ kind: "failed" }); },
    );
    return () => { live = false; };
  }, [reader, period, record.id, record.kind]);
  if (record.kind !== "billing_result") return null;
  if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(period)) return <p className="b09-meta">{ix(l, "noPeriod")}</p>;
  if (found.kind === "finding") return <p className="b09-meta" role="status">{ix(l, "finding")}</p>;
  if (found.kind === "none") return <p className="b09-meta">{ix(l, "notInRun", { period })}</p>;
  if (found.kind === "failed") return <p className="b09-meta" role="alert">{ix(l, "findFailed", { period })}</p>;
  const href = chargeHref(period, found.contract, new URLSearchParams(lang ? { lang } : {}));
  if (!wide) return <p className="b09-explain-link"><a href={href}>{ix(l, "explainLink")}</a></p>;
  return (
    <section className="b09-explain" aria-labelledby="b09-explain-head">
      <h3 id="b09-explain-head">{ix(l, "explainHead")}</h3>
      <ChargeExplanation l={l} reader={reader} period={period} contract={found.contract} exact={false} lang={lang} variant="pane" />
      <p className="b09-explain-link"><a href={href}>{ix(l, "explainLink")}</a></p>
    </section>
  );
}
