import type { Locale } from "../../../../shared/types";
import type { Close, Line, Part, Records } from "./api";
import { categoryText, rc, verdictText } from "./copy";
import { Code, CodeLine, Money, Path, Stamp } from "./parts";

function Empty({ l }: { l: Locale }) {
  return <p className="rs-plain">{rc(l, "noRows")}</p>;
}

export function LinesTable({ l, records }: { l: Locale; records: Records<Line> }) {
  if (records.kind === "tombstone") return <p className="rs-plain">{rc(l, "recordsRemoved")}</p>;
  if (records.page.rows.length === 0) return <Empty l={l} />;
  return (
    <div className="live-table rs-table-wrap">
      <table className="rs-table" data-review-item="S06:recon:list:lines">
        <caption className="visually-hidden">{rc(l, "lines")}</caption>
        <thead><tr><th scope="col">{rc(l, "colLine")}</th><th scope="col">{rc(l, "colCategory")}</th><th scope="col" className="rs-num">{rc(l, "colAmount")}</th>
          <th scope="col">{rc(l, "colItem")}</th><th scope="col">{rc(l, "colEvidence")}</th><th scope="col">{rc(l, "colCheck")}</th></tr></thead>
        <tbody>{records.page.rows.map((x) => (
          <tr key={x.line}>
            <td data-label={rc(l, "colLine")}><Code v={x.line} /></td>
            <td data-label={rc(l, "colCategory")}>{categoryText(l, x.category)}</td>
            <td data-label={rc(l, "colAmount")} className="rs-num"><Money amount={x.amount} currency={x.currency} /></td>
            <td data-label={rc(l, "colItem")}><Code v={x.item} /></td>
            <td data-label={rc(l, "colEvidence")}><Path v={x.evidence} /></td>
            <td data-label={rc(l, "colCheck")}>{x.check ? <><span className="rs-line"><Money amount={x.check.amount} currency={x.check.currency} /></span><span className="rs-line"><Stamp l={l} at={x.check.at} /></span></> : rc(l, "notChecked")}</td>
          </tr>
        ))}</tbody>
      </table>
    </div>
  );
}

export function PartsTable({ l, records }: { l: Locale; records: Records<Part> }) {
  if (records.kind === "tombstone") return <p className="rs-plain">{rc(l, "recordsRemoved")}</p>;
  if (records.page.rows.length === 0) return <Empty l={l} />;
  return (
    <div className="live-table rs-table-wrap">
      <table className="rs-table" data-review-item="S06:recon:list:parts">
        <caption className="visually-hidden">{rc(l, "parts")}</caption>
        <thead><tr><th scope="col">{rc(l, "colPart")}</th><th scope="col">{rc(l, "colKind")}</th><th scope="col" className="rs-num">{rc(l, "colAmount")}</th><th scope="col">{rc(l, "colSource")}</th></tr></thead>
        <tbody>{records.page.rows.map((x) => (
          <tr key={x.part}>
            <td data-label={rc(l, "colPart")}><Code v={x.part} /></td>
            <td data-label={rc(l, "colKind")}><Code v={x.kind} /></td>
            <td data-label={rc(l, "colAmount")} className="rs-num"><Money amount={x.amount} currency={x.currency} /></td>
            <td data-label={rc(l, "colSource")}><CodeLine v={x.source} long /></td>
          </tr>
        ))}</tbody>
      </table>
    </div>
  );
}

export function ClosesTable({ l, records, currency }: { l: Locale; records: Records<Close>; currency: string }) {
  if (records.kind === "tombstone") return <p className="rs-plain">{rc(l, "recordsRemoved")}</p>;
  if (records.page.rows.length === 0) return <Empty l={l} />;
  return (
    <div className="live-table rs-table-wrap">
      <table className="rs-table" data-review-item="S06:recon:list:closes">
        <caption className="visually-hidden">{rc(l, "closes")}</caption>
        <thead><tr><th scope="col">{rc(l, "colClosed")}</th><th scope="col">{rc(l, "colVerdict")}</th><th scope="col" className="rs-num">{rc(l, "colLines")}</th>
          <th scope="col" className="rs-num">{rc(l, "explained")}</th><th scope="col" className="rs-num">{rc(l, "residual")}</th></tr></thead>
        <tbody>{records.page.rows.map((x, n) => (
          <tr key={n}>
            <td data-label={rc(l, "colClosed")} className="rs-nowrap"><Stamp l={l} at={x.at} /></td>
            <td data-label={rc(l, "colVerdict")}>{verdictText(l, x.verdict)} <Code v={x.verdict} /></td>
            <td data-label={rc(l, "colLines")} className="rs-num"><bdi dir="ltr">{x.lines}</bdi></td>
            <td data-label={rc(l, "explained")} className="rs-num"><Money amount={x.explained} currency={currency} /></td>
            <td data-label={rc(l, "residual")} className="rs-num"><Money amount={x.residual} currency={currency} /></td>
          </tr>
        ))}</tbody>
      </table>
    </div>
  );
}
