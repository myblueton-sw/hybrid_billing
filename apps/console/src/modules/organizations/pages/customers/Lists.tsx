import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { OrgParty, OrgProfile } from "../../../../service/admin";
import { o } from "../organizations/live-copy";
import { countOf } from "../organizations/live-model";
import { countText, MoreBar } from "../organizations/filters";
import type { Pager } from "../organizations/use-pages";
import { k } from "./copy";
import { Button } from "../../../../shared/controls/Button";

const ltr = (s: string) => <bdi dir="ltr">{s}</bdi>;

function NameCell({ name, id }: { name: string; id: string }) {
  return (
    <th scope="row" role="rowheader">
      <bdi>{name || id}</bdi>
      {name && name !== id && <span className="cell-secondary cell-id">{ltr(id)}</span>}
    </th>
  );
}

function nameIn(rows: OrgParty[], id: string): ReactNode {
  if (!id) return "";
  const found = rows.find((p) => p.id === id);
  return found && found.name && found.name !== id ? <><bdi>{found.name}</bdi> <span className="cell-secondary cell-id">{ltr(id)}</span></> : <span className="cell-id">{ltr(id)}</span>;
}

function pagerState<T>(l: Locale, pager: Pager<T>, loading: string): ReactNode {
  if (!pager.current || pager.status === "loading") return <p className="live-meta" role="status">{loading}</p>;
  if (pager.status === "error") {
    return (
      <div className="live-error" role="alert">
        <p>{k.readFailed(l)}</p>
        <Button type="button" onClick={pager.retry}>{o.tryAgain(l)}</Button>
      </div>
    );
  }
  return null;
}

function Count<T>({ l, pager }: { l: Locale; pager: Pager<T> }) {
  const text = countText(l, countOf(pager));
  return text ? <p className="live-meta">{text}</p> : null;
}

export function PartyList({ l, pager, parties }: { l: Locale; pager: Pager<OrgParty>; parties: OrgParty[] }) {
  const state = pagerState(l, pager, k.loadingParties(l));
  if (state) return state;
  if (pager.rows.length === 0) return <p className="live-empty">{k.noParties(l)}</p>;
  const known = [...parties, ...pager.rows];
  return (
    <>
      <Count l={l} pager={pager} />
      <div className="table-wrap">
        <table className="data-table row-list cust-table">
          <colgroup><col className="col-name" /><col className="col-state" /><col className="col-name" /><col className="col-state" /></colgroup>
          <thead><tr><th scope="col">{k.colName(l)}</th><th scope="col">{k.colKind(l)}</th><th scope="col">{k.colParent(l)}</th><th scope="col">{k.colState(l)}</th></tr></thead>
          <tbody>
            {pager.rows.map((p) => (
              <tr key={p.id}>
                <NameCell name={p.name} id={p.id} />
                <td data-label={k.colKind(l)}>{p.kind === "legal_entity" ? o.legalEntity(l) : o.internalUnit(l)}</td>
                <td data-label={k.colParent(l)}>{p.parent ? nameIn(known, p.parent) : k.none(l)}</td>
                <td data-label={k.colState(l)}>{k.stateWord(l, p.state)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <MoreBar l={l} next={pager.next} stopped={false} status={pager.status} count="" compact={false} onMore={pager.more} />
    </>
  );
}

export function ProfileList({ l, pager, parties }: { l: Locale; pager: Pager<OrgProfile>; parties: OrgParty[] }) {
  const state = pagerState(l, pager, k.loadingProfiles(l));
  if (state) return state;
  if (pager.rows.length === 0) return <p className="live-empty">{k.noProfiles(l)}</p>;
  return (
    <>
      <Count l={l} pager={pager} />
      <div className="table-wrap">
        <table className="data-table row-list cust-table">
          <colgroup><col className="col-name" /><col className="col-state" /><col className="col-name" /><col className="col-name" /><col className="col-name" /><col className="col-state" /><col className="col-state" /></colgroup>
          <thead>
            <tr>
              <th scope="col">{k.colName(l)}</th><th scope="col">{k.colPath(l)}</th><th scope="col">{o.issuer(l)}</th><th scope="col">{o.buyer(l)}</th>
              <th scope="col">{o.payer(l)}</th><th scope="col">{k.colCurrency(l)}</th><th scope="col">{k.colState(l)}</th>
            </tr>
          </thead>
          <tbody>
            {pager.rows.map((p) => (
              <tr key={p.id}>
                <NameCell name={p.name} id={p.id} />
                <td data-label={k.colPath(l)}>{p.path === "external_invoice" ? o.external(l) : p.path === "internal_chargeback" ? o.chargeback(l) : ltr(p.path)}</td>
                <td data-label={o.issuer(l)}>{nameIn(parties, p.issuer)}</td>
                <td data-label={o.buyer(l)}>{nameIn(parties, p.buyer)}</td>
                <td data-label={o.payer(l)}>{p.payer ? nameIn(parties, p.payer) : k.none(l)}</td>
                <td data-label={k.colCurrency(l)} className="cell-id">{ltr(p.currency)}</td>
                <td data-label={k.colState(l)}>{k.stateWord(l, p.state)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <MoreBar l={l} next={pager.next} stopped={false} status={pager.status} count="" compact={false} onMore={pager.more} />
    </>
  );
}
