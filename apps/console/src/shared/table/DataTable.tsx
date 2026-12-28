import { createPortal } from "react-dom";
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../types";
import { Button } from "../controls/Button";
import { Icon } from "../controls/Icon";
import { lc } from "../list/list-copy";
import {
  ariaSort, cellClass, colClass, headerKind, nextSort, readDensity, sortAllowed, sortRows, writeDensity,
  type CellKind, type Density, type Show, type SortState,
} from "./data-table-model";
import "../state-view/state-view.css";
import "./data-table.css";

export type Column<R> = {
  key: string;
  header: ReactNode;
  label?: string;
  kind?: CellKind;
  show?: Show;
  col?: string;
  rowHeader?: boolean;
  sticky?: boolean;
  headerClass?: string;
  cellClass?: (row: R) => string | undefined;
  compare?: (a: R, b: R) => number;
  cell: (row: R) => ReactNode;
};

export type DataTableProps<R> = {
  id: string;
  l: Locale;
  label: string;
  columns: Column<R>[];
  rows: readonly R[];
  rowKey: (row: R) => string;
  complete?: boolean;
  initialSort?: SortState;
  select?: { header: ReactNode; cell: (row: R) => ReactNode };
  rowClass?: (row: R) => string | undefined;
  isSelected?: (row: R) => boolean;
  loading?: boolean;
  skeletonRows?: number;
  densitySwitch?: boolean;
  densityHost?: HTMLElement | null;
  count?: { shown: number; more: boolean };
  bulk?: { count: number; actions: ReactNode };
  className?: string;
  data?: Record<`data-${string}`, string>;
};

const browserStore = () => (typeof localStorage === "undefined" ? undefined : localStorage);
const useClientLayout = typeof window === "undefined" ? useEffect : useLayoutEffect;

function SortHeader({ label, state, column, onSort }: { label: ReactNode; state: SortState; column: string; onSort: (key: string) => void }) {
  const sorted = ariaSort(state, column);
  return (
    <button type="button" className="dt-sort" data-sorted={sorted ?? "none"} onClick={() => onSort(column)}>
      <span className="dt-sort-label">{label}</span>
      {sorted && <Icon name="chevron-down" className="dt-sort-icon" />}
    </button>
  );
}

function Skeleton<R>({ columns, select, rows }: { columns: Column<R>[]; select: boolean; rows: number }) {
  return (
    <tbody role="rowgroup" className="dt-skeleton" aria-hidden="true">
      {Array.from({ length: rows }, (_, r) => (
        <tr key={r} role="row">
          {select && <td role="cell" className="dt-select"><span className="skeleton-bar" data-shape="box" /></td>}
          {columns.map((c) => (
            <td key={c.key} role="cell" className={cellClass(c.kind)} data-show={c.show === "always" ? undefined : c.show}>
              <span className="skeleton-bar" data-shape={c.kind === "num" || c.kind === "amount" ? "short" : c.kind === "id" ? "id" : "text"} />
            </td>
          ))}
        </tr>
      ))}
    </tbody>
  );
}

export function DataTable<R>({
  id, l, label, columns, rows, rowKey, complete = false, initialSort = null, select, rowClass, isSelected, loading = false, skeletonRows = 5,
  densitySwitch = false, densityHost, count, bulk, className, data,
}: DataTableProps<R>) {
  const [sort, setSort] = useState<SortState>(initialSort);
  const [density, setDensity] = useState<Density>(() => (densitySwitch ? readDensity(browserStore(), id) : "standard"));
  const [overflow, setOverflow] = useState(false);
  const region = useRef<HTMLDivElement>(null);
  const table = useRef<HTMLTableElement>(null);
  useClientLayout(() => {
    const box = region.current, inner = table.current;
    if (!box || !inner || typeof ResizeObserver === "undefined") return;
    const measure = () => setOverflow(Math.max(inner.offsetWidth, box.scrollWidth) > box.clientWidth + 1);
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(box);
    watch.observe(inner);
    return () => watch.disconnect();
  }, []);
  const sortable = (c: Column<R>) => sortAllowed(complete, c.compare);
  const active = sort && columns.find((c) => c.key === sort.key && sortable(c)) ? sort : null;
  const shown = sortRows(rows, active ? columns.find((c) => c.key === active.key)?.compare : undefined, active);
  const choose = (next: Density) => {
    setDensity(next);
    writeDensity(browserStore(), id, next);
  };
  const skeleton = loading && rows.length === 0;
  const showAttr = (c: Column<R>) => (c.show && c.show !== "always" ? c.show : undefined);
  const densityControls = <div className="dt-density" role="group" aria-label={`${label}: ${lc.density(l)}`}>
              <span className="dt-density-label" aria-hidden="true">{lc.density(l)}</span>
              <Button size="compact" aria-pressed={density === "standard"} onClick={() => choose("standard")}>{lc.standard(l)}</Button>
              <Button size="compact" aria-pressed={density === "compact"} onClick={() => choose("compact")}>{lc.compact(l)}</Button>
            </div>;
  return (
    <div className={className ? `dt ${className}` : "dt"} data-density={density === "compact" ? "compact" : undefined} data-overflow={overflow ? "true" : "false"} {...data}>
      {(densitySwitch && densityHost) && createPortal(densityControls, densityHost)}
      {((densitySwitch && !densityHost) || (bulk && bulk.count > 0)) && (
        <div className="dt-tools">
          {bulk && bulk.count > 0 && (
            <div className="dt-bulk" role="region" aria-label={lc.bulk(l)}>
              <p className="dt-bulk-count" role="status">{lc.selectedCount(l, bulk.count)}</p>
              <div className="dt-bulk-actions">{bulk.actions}</div>
            </div>
          )}
          {densitySwitch && !densityHost && densityControls}
        </div>
      )}
      {overflow && <p className="dt-scroll-hint" id={`${id}-scroll`}>{lc.scrollHint(l)}</p>}
      <div className="table-wrap dt-scroll" ref={region} role={overflow ? "region" : undefined} aria-label={overflow ? label : undefined}
        aria-describedby={overflow ? `${id}-scroll` : undefined} tabIndex={overflow ? 0 : undefined}>
        <table ref={table} role="table" className="data-table dt-table" aria-label={label} aria-busy={skeleton || undefined} data-select={select ? "true" : undefined}>
          <colgroup>
            {select && <col className="col-select dt-col-select" />}
            {columns.map((c) => <col key={c.key} className={colClass(c.kind, c.col)} data-show={showAttr(c)} />)}
          </colgroup>
          <thead role="rowgroup">
            <tr role="row">
              {select?.header}
              {columns.map((c) => (
                <th key={c.key} scope="col" role="columnheader" className={cellClass(headerKind(c.kind), [c.headerClass, (c.sticky ?? c.rowHeader) ? "dt-sticky" : ""].filter(Boolean).join(" "))}
                  data-show={showAttr(c)} aria-sort={sortable(c) ? ariaSort(active, c.key) : undefined}>
                  {sortable(c) ? <SortHeader label={c.header} state={active} column={c.key} onSort={(key) => setSort((s) => nextSort(s, key))} /> : c.header}
                </th>
              ))}
            </tr>
          </thead>
          {skeleton ? <Skeleton columns={columns} select={!!select} rows={skeletonRows} /> : (
            <tbody role="rowgroup">
              {shown.map((r) => (
                <tr key={rowKey(r)} role="row" className={[rowClass?.(r), isSelected?.(r) ? "dt-selected" : ""].filter(Boolean).join(" ") || undefined}>
                  {select?.cell(r)}
                  {columns.map((c) => {
                    const cls = cellClass(c.kind, [c.cellClass?.(r), (c.sticky ?? c.rowHeader) ? "dt-sticky" : ""].filter(Boolean).join(" "));
                    const content = c.kind === "amount" ? <bdi dir="ltr" className="dt-ltr">{c.cell(r)}</bdi> : c.cell(r);
                    return c.rowHeader
                      ? <th key={c.key} scope="row" role="rowheader" data-label={c.label} className={cls} data-show={showAttr(c)}>{content}</th>
                      : <td key={c.key} role="cell" data-label={c.label} className={cls} data-show={showAttr(c)}>{content}</td>;
                  })}
                </tr>
              ))}
            </tbody>
          )}
        </table>
      </div>
      {count && <p className="dt-count">{count.shown === 0 ? lc.noneShown(l) : lc.shown(l, count.shown, count.more)}</p>}
    </div>
  );
}
