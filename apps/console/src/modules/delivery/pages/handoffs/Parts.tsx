import type { Locale } from "../../../../shared/types";
import { Amount } from "../../../../shared/amount/Amount";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import type { DocumentState, ExportState } from "./api";
import { documentTone, stateTone } from "./model";
import { useHandoffCopy } from "./copy";

export const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

const zero = /^-?0+(\.0+)?$/;

export function Money({ l, amount, currency }: { l: Locale; amount: string; currency: string }) {
  const { t } = useHandoffCopy();
  return (
    <span className="i03-money">
      <Amount l={l} input={zero.test(amount)
        ? { meaning: "sales-final", currency, exactPermitted: false, value: { kind: "verified-zero", display: amount, basis: t(l, "zeroBasis") } }
        : { meaning: "sales-final", currency, exactPermitted: false, value: { kind: "decimal", display: amount, rounded: false } }} />
    </span>
  );
}

export function StateBadge({ l, state }: { l: Locale; state: ExportState }) {
  const { stateLabel } = useHandoffCopy();
  return <StatusBadge tone={stateTone[state]}>{stateLabel(l, state)}</StatusBadge>;
}

export function DocumentBadge({ l, state }: { l: Locale; state: DocumentState }) {
  const { documentLabel } = useHandoffCopy();
  const tone = documentTone[state];
  if (!tone) return <span className="i03-muted">{documentLabel(l, state)}</span>;
  return <span className="i03-doc-state" data-state={state}><StatusBadge tone={tone}>{documentLabel(l, state)}</StatusBadge></span>;
}

export function Digest({ v }: { v: string }) {
  return <code className="i03-digest" title={v}><bdi dir="ltr">{v.slice(0, 12)}…</bdi></code>;
}
