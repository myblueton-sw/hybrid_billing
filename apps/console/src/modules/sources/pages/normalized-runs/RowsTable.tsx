import { useRef } from "react";
import { Mono, PagedNav, ReadState, usePaged } from "../../../../shared/preservation/parts";
import type { Cell } from "./api";
import { nc } from "./copy";
import type { NormalizeContext } from "./Screen";

function CellValue({ l, cell }: { l: NormalizeContext["l"]; cell: Cell | undefined }) {
  if (!cell) return <>—</>;
  if (cell.state === "value") return <span className="nz-cell-value" data-cell="value"><Mono v={cell.text} /></span>;
  return <span className={"nz-cell-state nz-cell-" + cell.state} data-cell={cell.state}>{nc.cellState(l, cell.state)}</span>;
}

export function RowsTable({ ctx, id }: { ctx: NormalizeContext; id: string }) {
  const { l, reads } = ctx;
  const columns = useRef<string[]>([]);
  const list = usePaged(async (after, limit) => {
    const page = await reads.rows(id, after, limit);
    columns.current = [...new Set(page.rows.flatMap((r) => Object.keys(r.cells)))].sort();
    const next = page.rows.length === limit ? after + limit : null;
    return { page: { total: after + page.rows.length + (next === null ? 0 : 1), after, limit, next }, rows: page.rows };
  }, "rows:" + id);
  return (
    <section className="pv-section nz-rows" aria-labelledby="nz-rows-title">
      <h4 id="nz-rows-title">{nc.rowsTitle(l)}</h4>
      <p className="pv-note">{nc.rowsLead(l)}</p>
      <ReadState l={l} title={nc.rowsTitle(l)} read={list.read} onRetry={list.reload}>
        {(data) => data.rows.length === 0 ? <p className="pv-empty">{nc.noRuns(l)}</p> : (
          <>
            <div className="live-table pv-table-wrap">
              <table className="nz-grid">
                <caption className="visually-hidden">{nc.rowsTitle(l)}</caption>
                <thead><tr><th scope="col">{nc.colLocator(l)}</th>{columns.current.map((c) => <th scope="col" key={c}><Mono v={c} /></th>)}<th scope="col">{nc.lacking(l)}</th></tr></thead>
                <tbody>
                  {data.rows.map((r) => (
                    <tr key={r.chunk + ":" + r.position}>
                      <th scope="row"><Mono v={r.key} />{r.document && <span className="pv-sub"><Mono v={r.document} /></span>}</th>
                      {columns.current.map((c) => <td key={c}><CellValue l={l} cell={r.cells[c]} /></td>)}
                      <td>{r.lacking.length === 0 ? "—" : r.lacking.map((f) => <span key={f} className="nz-token"><Mono v={f} /> </span>)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <PagedNav l={l} title={nc.rowsTitle(l)} list={data} go={list.go} />
          </>
        )}
      </ReadState>
    </section>
  );
}
