import type { Locale } from "../../../../shared/types";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import { moneyText } from "../../../calculation/pages/billing-runs/runs-model";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import type { ChargeFigure, ListRow, Money, NextAction } from "./hub-api";
import { accountsLine, nextHref, positive, statusShown } from "./hub-model";
import { approvalStatusLabel, partialText, useHubCopy } from "./hub-copy";

type Tone = "success" | "warning" | "danger" | "info" | "neutral";
const tones: Record<string, Tone> = {
  not_calculated: "warning", held: "danger", calculated: "info", in_review: "info", approved: "success", waived: "neutral", invoiced: "success",
  not_in_run: "neutral", no_bill_run: "neutral",
};

export const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

export function Amount({ amount, currency }: { amount: string; currency: string }) {
  return <bdi dir="ltr" className="o04-amount" title={`${amount} ${currency}`}>{moneyText(amount, currency, false)}</bdi>;
}

export function Change({ amount, currency }: { amount: string; currency: string }) {
  return <bdi dir="ltr" className="o04-amount" title={`${amount} ${currency}`}>{(positive(amount) ? "+" : "") + moneyText(amount, currency, false)}</bdi>;
}

export function Status({ l, status }: { l: Locale; status: string }) {
  const { statusLabel } = useHubCopy();
  if (!status) return <span className="o04-muted">—</span>;
  return <StatusBadge tone={tones[status] ?? "neutral"}>{statusLabel(l, status)}</StatusBadge>;
}

export function MoneyList({ money }: { money: readonly Money[] }) {
  return <span className="o04-lines">{money.map((m) => <Amount key={m.currency} amount={m.amount} currency={m.currency} />)}</span>;
}

type ChargeLike = { charge: ChargeFigure[] | null; waived: Money[]; partial: string[]; chargeAbsent: string };

export function ChargeCell({ l, row, withheld, quiet = false }: { l: Locale; row: ChargeLike; withheld: boolean; quiet?: boolean }) {
  const { raw, chargeAbsentText, t } = useHubCopy();
  if (withheld && !row.charge && !row.chargeAbsent) return <NotShown l={l} />;
  return (
    <span className="o04-lines">
      {row.charge && row.charge.filter((c) => c.amount).map((c) => <Amount key={c.currency} amount={c.amount} currency={c.currency} />)}
      {row.chargeAbsent && (quiet && row.chargeAbsent === "not_calculated"
        ? <span className="o04-unknown"><span aria-hidden="true">{t(l, "uncalculated")}</span><span className="sr-only">{chargeAbsentText(l, row.chargeAbsent)}</span></span>
        : quiet && statusShown(row.chargeAbsent)
        ? <span className="o04-muted" title={chargeAbsentText(l, row.chargeAbsent)}>—<span className="sr-only"> {chargeAbsentText(l, row.chargeAbsent)}</span></span>
        : <span className={row.chargeAbsent === "not_calculated" ? "o04-unknown" : "o04-muted"}>{chargeAbsentText(l, row.chargeAbsent)}</span>)}
      {row.waived.map((w) => (
        <span key={"w" + w.currency} className="o04-muted"><Fill text={raw(l, "waivedLine")} values={{ amount: <Amount amount={w.amount} currency={w.currency} /> }} /></span>
      ))}
      {row.partial.map((p) => <span key={"p" + p} className="o04-reason">{partialText(l, p)}</span>)}
    </span>
  );
}

export function ChangeCell({ l, row }: { l: Locale; row: { charge: ChargeFigure[] | null; changeAbsent: string } }) {
  const { changeAbsentText } = useHubCopy();
  const lines = (row.charge ?? []).filter((c) => c.change || c.changeAbsent);
  if (lines.length === 0) return <span className="o04-muted">{row.changeAbsent ? changeAbsentText(l, row.changeAbsent) : "—"}</span>;
  return (
    <span className="o04-lines">
      {lines.map((c) => c.change ? <Change key={c.currency} amount={c.change} currency={c.currency} /> : (
        <span key={c.currency} className="o04-muted"><Ltr v={c.currency} /> {changeAbsentText(l, c.changeAbsent)}</span>
      ))}
    </span>
  );
}

export function AccountsCell({ l, row }: { l: Locale; row: ListRow }) {
  const { t } = useHubCopy();
  const line = accountsLine(row.accounts);
  if (line.kind === "withheld") return <NotShown l={l} />;
  if (line.kind === "none") return <span className="o04-muted">{t(l, "noAccounts")}</span>;
  return (
    <span className="o04-lines">
      <span className="o04-nowrap">{t(l, "accountsOf", { charged: line.charged, total: line.total })}</span>
      {line.unknown > 0 && <span className="o04-unknown">{t(l, "accountsUnknown", { n: line.unknown })}</span>}
      {line.truncated && <span className="o04-muted">{t(l, "accountsMore")}</span>}
    </span>
  );
}

export function NextLink({ l, next, customer, query, period, button = false }: { l: Locale; next: NextAction | null; customer: string; query: URLSearchParams; period: string; button?: boolean }) {
  const { t, nextLabel } = useHubCopy();
  if (!next) return <span className="o04-muted">{t(l, "noNext")}</span>;
  const href = nextHref(next, customer, query);
  const label = nextLabel(l, next.code, next.period || period);
  if (!href) return <span className="o04-next">{label}</span>;
  return button ? <a href={href} className="button o04-next" data-variant="secondary">{label}</a> : <a href={href} className="o04-next">{label}</a>;
}

const approvalTones: Record<string, Tone> = { pending: "info", approved: "success", rejected: "danger" };

export function ApprovalBadge({ l, status }: { l: Locale; status: string }) {
  return <StatusBadge tone={approvalTones[status] ?? "neutral"}>{approvalStatusLabel(l, status)}</StatusBadge>;
}

export function NotShown({ l }: { l: Locale }) {
  const { t } = useHubCopy();
  return <span className="o04-unknown" title={t(l, "moneyWithheld")}><span aria-hidden="true">{t(l, "notShown")}</span><span className="sr-only">{t(l, "moneyWithheld")}</span></span>;
}
