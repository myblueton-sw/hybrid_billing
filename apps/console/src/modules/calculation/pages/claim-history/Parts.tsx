import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { ContractRef } from "./contract";
import { c } from "./copy";
import { formatMoney, formatQuantity } from "./model";

export const ltr = (s: string) => <bdi dir="ltr">{s}</bdi>;

export function Named({ name, id, sub }: { name: string; id: string; sub?: ReactNode }) {
  return (
    <div className="b10-named">
      <bdi className="b10-name" title={name || id}>{name || id}</bdi>
      {name && name !== id && <details className="b10-id"><summary>ID</summary><bdi dir="ltr">{id}</bdi></details>}
      {sub && <span className="b10-sub">{sub}</span>}
    </div>
  );
}

export function ContractCell({ l, contract, id }: { l: Locale; contract: ContractRef | undefined; id: string }) {
  if (!contract) return <Named name="" id={id} />;
  const customer = contract.buyerName || contract.buyer;
  return <Named name={contract.name} id={contract.id} sub={customer ? <><span className="b10-muted">{c.customer(l)}</span> <bdi>{customer}</bdi></> : undefined} />;
}

export function MoneyText({ l, amount, currency }: { l: Locale; amount: string; currency: string }) {
  if (!amount) return <span className="b10-muted">{c.notStated(l)}</span>;
  const m = formatMoney(amount, currency, l);
  return (
    <span className="b10-money">
      <bdi dir="ltr" className="b10-figure" title={m.exact}>{m.text}</bdi>
      {m.rounded && (
        <details className="b10-exact">
          <summary>{c.showExact(l)}</summary>
          <bdi dir="ltr">{m.exact}</bdi>
        </details>
      )}
    </span>
  );
}

export function QuantityText({ l, value }: { l: Locale; value: string }) {
  return value ? <bdi dir="ltr" className="b10-figure">{formatQuantity(value, l)}</bdi> : <span className="b10-muted">{c.notStated(l)}</span>;
}

export function Period({ l, from, to }: { l: Locale; from: string; to: string }) {
  return (
    <span className="b10-period">
      {ltr(from)} {c.until(l)} {to ? ltr(to) : c.openEnded(l)}
    </span>
  );
}

export function Word({ text, raw }: { text: string; raw: string }) {
  return text ? <span className="b10-word">{text}</span> : <bdi dir="ltr" className="b10-id">{raw}</bdi>;
}

export function Empty({ id, title, text, why, action }: { id: string; title: string; text: string; why?: string; action?: ReactNode }) {
  return (
    <section className="b10-blank" aria-labelledby={id} data-b10-empty={id}>
      <h3 id={id}>{title}</h3>
      <p>{text}</p>
      {why && <p className="b10-muted">{why}</p>}
      {action}
    </section>
  );
}

export function Section({ id, title, lead, count, children }: { id: string; title: string; lead?: string; count?: string; children: ReactNode }) {
  return (
    <section className="b10-section" aria-labelledby={id}>
      <div className="b10-section-head">
        <h2 id={id}>{title}</h2>
        {count && <p className="b10-muted b10-count">{count}</p>}
      </div>
      {lead && <p className="b10-lead">{lead}</p>}
      {children}
    </section>
  );
}

export function Failures({ items }: { items: string[] }) {
  if (!items.length) return null;
  return (
    <ul className="b10-failures" role="status">
      {items.map((x) => <li key={x}>{x}</li>)}
    </ul>
  );
}
