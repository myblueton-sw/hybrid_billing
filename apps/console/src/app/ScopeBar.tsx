import type { Locale } from "../shared/types";
import { local } from "../planning/copy";

export const scopeBarCopy = {
  label: ["조회 범위", "Scope", "النطاق"] as [string, string, string],
  period: ["기간", "Period", "الفترة"] as [string, string, string],
  organization: ["조직", "Organization", "المؤسسة"] as [string, string, string],
  currency: ["통화", "Currency", "العملة"] as [string, string, string],
  asOf: ["합성 기준시각", "Synthetic as-of", "وقت مرجعي تجريبي"] as [string, string, string],
};

export default function ScopeBar({ l, period, organization, organizations, currency, currencies, asOf, onChange }: {
  l: Locale;
  period: string;
  organization?: string;
  organizations: readonly string[];
  currency?: string;
  currencies: readonly string[];
  asOf: string;
  onChange: (changes: Record<string, string>) => void;
}) {
  return (
    <div className="scope-bar planning-controls" role="group" aria-label={local(l, scopeBarCopy.label)}>
      <label>
        {local(l, scopeBarCopy.period)}
        <input type="month" value={period} onChange={(e) => onChange({ period: e.target.value })} />
      </label>
      {organization !== undefined && organizations.length > 1 && (
        <label>
          {local(l, scopeBarCopy.organization)}
          <select value={organization} onChange={(e) => onChange({ le: e.target.value })}>
            {organizations.map((o) => <option key={o}>{o}</option>)}
          </select>
        </label>
      )}
      {currency !== undefined && (
        <label>
          {local(l, scopeBarCopy.currency)}
          <select value={currency} onChange={(e) => onChange({ ccy: e.target.value })}>
            {currencies.map((c) => <option key={c}>{c}</option>)}
          </select>
        </label>
      )}
      <span>
        {local(l, scopeBarCopy.asOf)} <bdi>{asOf}</bdi>
      </span>
    </div>
  );
}
