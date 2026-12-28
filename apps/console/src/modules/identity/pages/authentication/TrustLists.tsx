import { LiveFilterForm } from "../../../../shared/controls/LiveFilterForm";
import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { AppliedFilters, type Chip } from "../../../../shared/list/ListParts";
import { lc } from "../../../../shared/list/list-copy";
import type { Locale } from "../../../../shared/types";
import { counted } from "../../../../shared/plural";
import type { AdminClient } from "../../../../service/admin";
import { sized } from "../../../../service/query-settings";
import { trustGroups, type ListedTrustChange, type TrustChangePage, type TrustFilter } from "../../../../service/trust-changes";
import { ListFailure, Paging, Reference, usePagedList, type PagedList, type PageSize } from "../access/paged";
import { qcopy } from "../service-accounts/query-copy";
import { p } from "./live-copy";
import { when } from "./live-model";
import { ty } from "./trust-copy";
import { tl } from "./trust-list-copy";
import {
  byStatePriority, filterParams, searchFits, trustAddress, evidenceLeftToDetail, filtered, listedBlocked, listedNext, noFilter, openPageSize, closedPageSize, sectionState, wholeOnOnePage, type ListFilter,
} from "./trust-list-model";
import { versionOf } from "./trust-model";
import { actor, ltr } from "./TrustChanges";
import { Button } from "../../../../shared/controls/Button";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";

export function ChangeRows({ l, rows, title, selected, reduced, onOpen }: {
  l: Locale; rows: ListedTrustChange[]; title: string; selected: string; reduced: boolean; onOpen: (id: string, number: number) => void;
}) {
  return (
    <div className="security-table-scroll m02-table-wrap">
      <table className={"m02-table" + (reduced ? " m02-reduced" : "")} role="table">
        <caption className="visually-hidden">{ty.caption(l, title)}</caption>
        {!reduced && <colgroup><col className="m02-c1" /><col className="m02-c2" /><col className="m02-c3" /><col className="m02-c4" /><col className="m02-c5" /></colgroup>}
        <thead role="rowgroup" className={reduced ? "visually-hidden" : undefined}>
          <tr role="row">
            <th scope="col" role="columnheader">{ty.colChange(l)}</th>
            {!reduced && <><th scope="col" role="columnheader">{ty.colState(l)}</th><th scope="col" role="columnheader">{ty.proposedBy(l)}</th><th scope="col" role="columnheader">{ty.colBased(l)}</th><th scope="col" role="columnheader">{ty.colNext(l)}</th></>}
          </tr>
        </thead>
        <tbody role="rowgroup">
          {rows.map((c) => {
            const strong = c.state === "activation_unknown" || (c.state === "draft" && listedBlocked(c));
            const state = <span className={"m02-state-word" + (strong ? " live-strong" : "")}>{ty.state(l, c.state)}</span>;
            const opener = (
              <>
                <button type="button" className="m02-open" data-change={c.id} onClick={() => onOpen(c.id, c.number)}>{ty.change(l, c.number)}</button>
                {selected === c.id && <span aria-hidden="true"><StatusBadge className="m02-tag">{ty.selected(l)}</StatusBadge></span>}
                {c.earlier_run && <><br /><span className="m02-sub">{ty.earlierRun(l, when(l, c.run_started_at))}</span></>}
              </>
            );
            return (
              <tr key={c.id} role="row" data-state={c.state} aria-current={selected === c.id ? "true" : undefined}>
                {reduced ? (
                  <td role="cell">{opener}<br />{state}<br /><span className="m02-sub">{listedNext(l, c)}</span></td>
                ) : (
                  <>
                    <td role="cell">{opener}</td>
                    <td role="cell" data-label={ty.colState(l)}>{state}</td>
                    <td role="cell" data-label={ty.proposedBy(l)}>{c.proposer ? actor(c.proposer) : <span className="live-quiet">{ty.notRecorded(l)}</span>}</td>
                    <td role="cell" data-label={ty.colBased(l)}>{ltr(versionOf(c.old_epoch))}<br /><span className="m02-sub">{ty.policyNumber(l, c.old_policy)}</span></td>
                    <td role="cell" data-label={ty.colNext(l)}>{listedNext(l, c)}</td>
                  </>
                )}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function Section({ l, group, list, filter, selected, reduced, onOpen, onSignOut, onRefresh, size }: {
  l: Locale; group: "open" | "closed"; list: PagedList<TrustChangePage>; filter: ListFilter; selected: string; reduced: boolean; onOpen: (id: string, number: number) => void; onSignOut: () => void;
  onRefresh: () => void; size: PageSize;
}) {
  const open = group === "open";
  const page = list.read.state === "ready" ? list.read.page : null;
  const whole = !!page && wholeOnOnePage(page, list.first);
  const rows = page ? (open && whole ? byStatePriority(page.rows) : page.rows) : [];
  const title = open ? ty.open(l) : ty.closed(l);
  return (
    <section className="m02-list-section" data-group={group} aria-labelledby={"m02-" + group + "-list"}>
      <h3 id={"m02-" + group + "-list"} data-count={page ? page.count.value : undefined}>{page ? counted(l, Number(page.count.value), open ? ty.openCount() : ty.closedCount()) : title}</h3>
      {list.read.state === "loading" && <p role="status" className="live-meta">{p.loading(l)}</p>}
      <ListFailure l={l} title={open ? tl.openFailed(l) : tl.closedFailed(l)} list={list} onSignOut={onSignOut} onRefresh={onRefresh} />
      {page && <Reference l={l} page={page} list={list} />}
      {page && open && !whole && <p className="live-meta m02-order-note">{tl.spansPages(l)}</p>}
      {page && open && evidenceLeftToDetail(rows) && <p className="live-note m02-evidence-note">{tl.evidenceOnOpen(l)}</p>}
      {page && (rows.length === 0
        ? <p className="live-empty">{filtered(filter) ? (open ? tl.noOpenMatch(l) : tl.noClosedMatch(l)) : (open ? ty.noOpen(l) : ty.noClosed(l))}</p>
        : <ChangeRows l={l} rows={rows} title={title} selected={selected} reduced={reduced} onOpen={onOpen} />)}
      {(!whole || rows.length > 0) && <Paging l={l} label={title} list={list} size={size} />}
    </section>
  );
}

function PagedSection({ l, api, group, state, filter, generation, pageLimit, selected, reduced, onOpen, onSignOut, onRefresh, wanted, after, onAddress }: {
  l: Locale; api: AdminClient; group: "open" | "closed"; state: TrustFilter; filter: ListFilter; generation: number; pageLimit: number | null; selected: string; reduced: boolean;
  onOpen: (id: string, number: number) => void; onSignOut: () => void; onRefresh: () => void; wanted: number; after: string; onAddress: Change;
}) {
  const cursor = group === "open" ? "tc_oa" : "tc_ca";
  const list = usePagedList((from) => api.trustChanges({ state, ...sized(wanted, pageLimit), ...(filter.q ? { q: filter.q } : {}), ...(from ? { after: from } : {}) }),
    group + "/" + state + "/" + filter.q + "/" + String(pageLimit) + "/" + wanted, generation, { after, go: (next) => onAddress({ [cursor]: next || null }, true) });
  return <Section l={l} group={group} list={list} filter={filter} selected={selected} reduced={reduced} onOpen={onOpen} onSignOut={onSignOut} onRefresh={onRefresh}
    size={{ id: "m02-size-" + group, requested: wanted, limit: pageLimit, onChange: (n) => onAddress({ [group === "open" ? "tc_ol" : "tc_cl"]: n === (group === "open" ? openPageSize : closedPageSize) ? null : String(n), [cursor]: null }, true) }} />;
}

const filterFocus = () => {
  const toggle = document.querySelector<HTMLElement>(".m02-filters .list-filters-toggle");
  return toggle && toggle.offsetParent ? toggle : document.getElementById("m02-filters-title");
};

export function chipsOf(l: Locale, filter: ListFilter): Chip[] {
  return [
    ...(filter.q ? [{ key: "q", label: tl.searchLabel(l), value: filter.q, mono: true }] : []),
    ...(filter.state ? [{ key: "state", label: qcopy(l, "state"), value: ty.state(l, filter.state) }] : []),
  ];
}

function Filters({ l, applied, onApply }: { l: Locale; applied: ListFilter; onApply: (next: ListFilter) => void }) {
  const [draft, setDraft] = useState(applied);
  const [open, setOpen] = useState(false);
  useEffect(() => setDraft(applied), [applied]);
  const submit = (event: FormEvent) => { event.preventDefault(); onApply({ q: draft.q.trim(), state: draft.state }); };
  const reset = () => { setDraft(noFilter); onApply(noFilter); };
  return (
    <section className="m02-filters list-filters" data-open={open ? "true" : "false"} aria-labelledby="m02-filters-title">
      <h3 id="m02-filters-title" className="list-filters-title" tabIndex={-1}>{tl.filters(l)}</h3>
      <Button type="button" className="list-filters-toggle" aria-expanded={open} aria-controls="m02-filter-form" onClick={() => setOpen(!open)}>
        {lc.toggle(l, chipsOf(l, applied).length)}
      </Button>
      <LiveFilterForm id="m02-filter-form" className="list-filter-form" onSubmit={submit} noValidate>
        <div className="list-filter-grid">
          <div className="service-field">
            <label htmlFor="m02-filter-q">{tl.searchLabel(l)}</label>
            <input id="m02-filter-q" name="change-id" dir="ltr" value={draft.q} aria-describedby="m02-filter-q-hint" autoComplete="off" spellCheck={false}
              onChange={(e) => { if (searchFits(e.target.value)) setDraft({ ...draft, q: e.target.value }); }} />
            <p className="service-hint" id="m02-filter-q-hint">{tl.searchHint(l)}</p>
          </div>
          <div className="service-field">
            <label htmlFor="m02-filter-state">{qcopy(l, "state")}</label>
            <select id="m02-filter-state" name="state" className="live-select" value={draft.state} onChange={(e) => setDraft({ ...draft, state: e.target.value as ListFilter["state"] })}>
              <option value="">{qcopy(l, "all")}</option>
              {[...trustGroups.open, ...trustGroups.closed].map((s) => <option key={s} value={s}>{ty.state(l, s)}</option>)}
            </select>
          </div>
        </div>
        <div className="live-buttons m02-filter-buttons">
          <Button data-reset="" type="button" onClick={reset}>{qcopy(l, "reset")}</Button>
        </div>
      </LiveFilterForm>
    </section>
  );
}

type Change = (extra: Record<string, string | null>, push?: boolean) => void;

export function TrustLists({ l, api, generation, pageLimit, selected, reduced, onOpen, onSignOut, onRefresh, params, onParams }: {
  l: Locale; api: AdminClient; generation: number; pageLimit: number | null; selected: string; reduced: boolean; onOpen: (id: string, number: number) => void; onSignOut: () => void;
  onRefresh: () => void; params: URLSearchParams; onParams: Change;
}) {
  const address = trustAddress(params);
  const filter = useMemo<ListFilter>(() => ({ q: address.filter.q, state: address.filter.state }), [address.filter.q, address.filter.state]);
  const [applied, setApplied] = useState(0);
  const open = sectionState(filter, "open");
  const closed = sectionState(filter, "closed");
  const apply = (next: ListFilter) => { onParams(filterParams(next), true); setApplied((n) => n + 1); };
  const seen = useRef(generation);
  useEffect(() => {
    if (seen.current === generation) return;
    seen.current = generation;
    onParams({ tc_oa: null, tc_ca: null });
  }, [generation]); // eslint-disable-line react-hooks/exhaustive-deps
  const shared = { l, api, filter, generation: generation * 1000 + applied, pageLimit, selected, reduced, onOpen, onSignOut, onRefresh, onAddress: onParams };
  return (
    <div className="m02-lists">
      <Filters l={l} applied={filter} onApply={apply} />
      <AppliedFilters l={l} id="m02-applied" chips={chipsOf(l, filter)} onRemove={(key) => apply({ ...filter, [key]: "" })} onClear={() => apply(noFilter)}
        fallback={filterFocus} />
      {open && <PagedSection key="open" group="open" state={open} wanted={address.open} after={address.openAfter} {...shared} />}
      {closed && <PagedSection key="closed" group="closed" state={closed} wanted={address.closed} after={address.closedAfter} {...shared} />}
    </div>
  );
}
