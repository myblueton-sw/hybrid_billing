import type { Locale } from "../../../../shared/types";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import { moneyText } from "../../../calculation/pages/billing-runs/runs-model";
import type { Summary } from "./api";
import { chargeHref, reviewOf, runStateOf, type Review, type RunLink, type RunState } from "./model";
import { useInvoiceCopy } from "./copy";

type Tone = "success" | "warning" | "danger" | "info" | "neutral";

const reviewTones: Record<Review, Tone> = {
  submission_unknown: "warning", submission_refused: "danger", waiting: "info", in_review: "info", approval_unknown: "warning", issued: "success", approved_unmatched: "warning", refused: "danger",
};
const runTones: Record<RunState, Tone> = {
  loading: "neutral", no_run: "neutral", unread: "warning", no_contract: "warning", not_in_run: "neutral", recorded: "success", open: "info", held: "danger", waived: "neutral", unknown: "warning",
};

export const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

export function Amount({ amount, currency }: { amount: string; currency: string }) {
  return <bdi dir="ltr" className="i01-amount" title={`${amount} ${currency}`}>{moneyText(amount, currency, false)}</bdi>;
}

export function ReviewBadge({ l, row }: { l: Locale; row: Pick<Summary, "submission_state" | "review_state" | "module_observation"> }) {
  const { reviewLabel } = useInvoiceCopy();
  const r = reviewOf(row);
  return <StatusBadge tone={reviewTones[r]}>{reviewLabel(l, r)}</StatusBadge>;
}

export function RunCell({ l, link, short = false }: { l: Locale; link: RunLink; short?: boolean }) {
  const { t, runLabel } = useInvoiceCopy();
  const s = runStateOf(link);
  if (s === "loading") return <span className="i01-muted">{runLabel(l, s)}</span>;
  if (short && s === "open") return <span title={runLabel(l, s)}><StatusBadge tone={runTones[s]}><span aria-hidden="true">{t(l, "openShort")}</span><span className="sr-only">{runLabel(l, s)}</span></StatusBadge></span>;
  return <StatusBadge tone={runTones[s]}>{runLabel(l, s)}</StatusBadge>;
}

export function ChargeLink({ l, row, query }: { l: Locale; row: Summary; query: URLSearchParams }) {
  const { t } = useInvoiceCopy();
  if (!row.contract) return <span className="i01-unknown">{t(l, "noCharge")}</span>;
  return (
    <span className="i01-lines">
      <a href={chargeHref(row.period, row.contract, query)}>{t(l, "chargeLink")}</a>
      <span className="i01-id"><Ltr v={row.contract} /></span>
    </span>
  );
}
