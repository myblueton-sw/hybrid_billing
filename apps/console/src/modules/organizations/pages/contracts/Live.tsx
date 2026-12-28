import { useNarrowList } from "../../../../shared/narrow-list";
import { useCallback, useEffect, useRef, useState } from "react";
import { diagnosticCopy } from "../../../../service/diagnostic-copy";
import type { Locale } from "../../../../shared/types";
import { AdminError, type OrgParty, type OrgProfile } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import type { ContractDetail, ContractRow, ContractsPage } from "../../../../service/contracts";
import type { Session } from "../../../../service/api";
import { c as sc, retryPhrase } from "../../../../service/copy";
import { useWide } from "../../../identity/pages/users/Live";
import { k } from "./live-copy";
import { activeFilters, countText, filtersOf, forget, legalEntities, merged, paths, periodOf, queryOf, setScope, settlements, states, validDay, type Filters } from "./live-model";
import { ScanRange } from "../../../../shared/list/ListParts";
import { Documents } from "./setup/Documents";
import { Detail, Settlement } from "./LiveDetail";
import { NotStarted } from "./LiveStart";
import { forgetTerms } from "./start-model";
import { day, ltr, nameOf } from "./live-format";
import { anchorOffset, armRestore, pageScroller, placeContext, savePlace, takePlace } from "../../../../shared/list-place";
import { closeObject, consumeReturn, openObject } from "../../../../shared/object-history";
import "../../../identity/pages/users/live.css";
import "./live.css";
import { Denied } from "../../../../shared/state-view/SignedOut";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";

type Props = {
  locale: Locale;
  view: string;
  params: URLSearchParams;
  session: Session;
  onSignOut: () => void;
  onView: (view: string, extra?: Record<string, string>) => void;
  onParams: (extra: Record<string, string | null>) => void;
};

export function failureText(l: Locale, e: unknown): { title: string; body: string } {
  const title = diagnosticCopy.load(l, "contracts");
  if (e instanceof AdminError) {
    if (e.failure === "limited") return { title, body: sc.limited(l, retryPhrase(l, e.retryAfter || 60)) };
    if (e.failure === "busy" || e.failure === "unavailable") return { title, body: diagnosticCopy.unavailable(l) };
  }
  return { title, body: "" };
}

export default function LiveContracts({ locale: l, view, params, session, onSignOut, onParams }: Props) {
  const api = useAdminClient();
  setScope(session.workspace, session.user, session.csrf);
  const wide = useWide();
  const [page, setPage] = useState<ContractsPage | null>(null);
  const [status, setStatus] = useState<"loading" | "ready" | "error">("loading");
  const [loadError, setLoadError] = useState<unknown>(null);
  const [detail, setDetail] = useState<ContractDetail | "missing" | null>(null);
  const [detailError, setDetailError] = useState<unknown>(null);
  const [detailPending, setDetailPending] = useState(false);
  const [parties, setParties] = useState<OrgParty[]>([]);
  const [profiles, setProfiles] = useState<OrgProfile[]>([]);
  const [denied, setDenied] = useState(false);
  const denials = useRef({ list: false, detail: false, action: false });
  const [signedOut, setSignedOut] = useState(false);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [paging, setPaging] = useState<"idle" | "more" | "failed">("idle");
  const [loadedWith, setLoadedWith] = useState<Filters | null>(null);
  const seq = useRef(0);
  const detailSeq = useRef(0);
  const selectedId = params.get("contract") ?? "";
  const on = params.get("on") ?? "";
  const onValid = !on || validDay(on);
  const period = periodOf(params);
  const filters = filtersOf(params);

  const deny = (source: "list" | "detail" | "action", on: boolean) => {
    denials.current[source] = on;
    const d = denials.current;
    setDenied(d.list || d.detail || d.action);
  };
  const fail = (e: unknown, source: "list" | "detail" | "action") => {
    const refused = e instanceof AdminError && e.failure === "denied";
    if (refused || source !== "action") deny(source, refused);
    if (e instanceof AdminError && e.failure === "unauthenticated") setSignedOut(true);
  };

  const load = useCallback(async () => {
    if (!onValid) return;
    const n = ++seq.current;
    const asked = filters;
    setBusy(true);
    setPaging("idle");
    try {
      const got = await api.contracts(queryOf(on, asked));
      if (n !== seq.current) return;
      setPage(got);
      setLoadedWith(asked);
      setStatus("ready");
      setLoadError(null);
      deny("list", false);
    } catch (e) {
      if (n !== seq.current) return;
      fail(e, "list");
      setLoadError(e);
      setStatus("error");
    } finally {
      if (n === seq.current) setBusy(false);
    }
  }, [api, on, onValid, filters.state, filters.settlement, filters.path, filters.buyer]); // eslint-disable-line react-hooks/exhaustive-deps

  const loadMore = async () => {
    if (!page?.next || !loadedWith || paging === "more" || busy) return;
    const n = seq.current;
    setPaging("more");
    try {
      const got = await api.contracts({ ...queryOf(page.on, loadedWith), after: page.next });
      if (n !== seq.current) return;
      setPage((prev) => (prev ? merged(prev, got) : got));
      setPaging("idle");
    } catch (e) {
      if (n !== seq.current) return;
      if (e instanceof AdminError && e.failure === "conflict") {
        setNotice(k.listChanged(l));
        void load();
        return;
      }
      fail(e, "action");
      setPaging("failed");
    }
  };

  const shownId = useRef("");
  const loadDetail = useCallback(async () => {
    const n = ++detailSeq.current;
    if (shownId.current !== selectedId) {
      setDetail(null);
      setDetailError(null);
      setNotice("");
      shownId.current = selectedId;
    }
    if (!selectedId) { setDetailPending(false); deny("detail", false); return; }
    setDetailPending(true);
    try {
      const got = period.problem ? await api.contract(selectedId) : await api.contract(selectedId, period.from, period.until);
      if (n !== detailSeq.current) return;
      setDetail(got);
      setDetailError(null);
      setDetailPending(false);
      deny("detail", false);
    } catch (e) {
      if (n !== detailSeq.current) return;
      fail(e, "detail");
      setDetailError(e);
      setDetailPending(false);
    }
  }, [api, selectedId, period.from, period.until, period.problem]);

  useEffect(() => { void load(); }, [load]);
  useEffect(() => { void loadDetail(); }, [loadDetail]);
  useEffect(() => {
    let live = true;
    api.organizations({ limit: 1 }).then((p) => { if (live) { setParties(p.parties); setProfiles(p.profiles); } }, () => undefined);
    return () => { live = false; };
  }, [api]);

  const listKey = ["on", "state", "settlement", "path", "buyer"].map((k) => `${k}=${params.get(k) ?? ""}`).join("&");
  const where = placeContext(session, "O03", "", listKey);
  const restoring = useRef<ReturnType<typeof armRestore> | null>(null);
  const [placeNote, setPlaceNote] = useState("");
  useEffect(() => {
    if (selectedId || !consumeReturn("O03")) return;
    restoring.current?.dispose();
    restoring.current = armRestore(window);
    return () => restoring.current?.dispose();
  }, [selectedId]);
  useEffect(() => {
    const armed = restoring.current;
    if (!armed || selectedId || !page) return;
    restoring.current = null;
    const place = takePlace(where);
    if (!place) { armed.dispose(); return; }
    const find = (id: string) => document.querySelector<HTMLElement>(`[data-place="${CSS.escape(id)}"]`);
    const outcome = armed.run(place, pageScroller(), find, true);
    if (outcome === "restored") find(place.anchor)?.querySelector<HTMLElement>("button.live-open, button.o03-item")?.focus({ preventScroll: true });
    else if (outcome === "gone") { document.getElementById("o03-view-title")?.focus({ preventScroll: true }); setPlaceNote(""); setTimeout(() => setPlaceNote(k.placeGone(l)), 50); }
  });

  const reloadAll = async () => {
    deny("action", false);
    await Promise.all([load(), loadDetail()]);
  };

  if (denied && !signedOut && loadError instanceof AdminError && loadError.failure === "denied" &&
    view === "documents" && params.get("part") === "changes" && on && onValid &&
    /^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/.test(selectedId)) {
    return <div className="o03-live live-users" data-layout="containers">
      <Documents key={selectedId + "/" + on} l={l} session={session} contract={selectedId} on={on} parties={[]}
        part="changes" changesOnly onPart={() => undefined} onSignedOut={() => setSignedOut(true)} />
    </div>;
  }
  if (denied) {
    return (
      <div className="o03-live live-users" data-layout="containers">
        <Denied l={l} id="o03-denied" target={screenLocal(l, screenTitles.O03)} wholePage error={loadError} onRecheck={() => void reloadAll()} />
      </div>
    );
  }
  if (signedOut) {
    return (
      <div className="o03-live" data-layout="containers">
        <div className="live-error" role="alert">
          <h2>{k.sessionEnded(l)}</h2>
          <Button type="button" onClick={() => { forget(); forgetTerms(); onSignOut(); }}>{k.signInAgain(l)}</Button>
        </div>
      </div>
    );
  }

  const rows = page?.contracts ?? [];
  const shown = rows;
  const total = page ? countText(page) : null;
  const selected = rows.find((r) => r.id === selectedId);
  const split = wide && !!selectedId;
  const stepped = !wide && !!selectedId;
  const impactKnown = page ? Object.values(page.impact).every((v) => v === "not_computed") : true;
  const select = (id: string) => {
    if (!selectedId) {
      const row = document.querySelector<HTMLElement>(`[data-place="${CSS.escape(id)}"]`);
      if (row) savePlace(where, { anchor: id, offset: anchorOffset(pageScroller(), row), pages: 1 });
    }
    openObject("O03", { contract: id, from: null, until: null });
  };
  const close = () => closeObject("O03", { contract: null, from: null, until: null });

  const list = (
    <div className="live-list o03-list" aria-busy={busy || undefined}>
      {page && total && <p className="live-counter">{k.matching(l, total.n, total.exact)}{page.next ? " · " + k.shownOf(l, rows.length) : ""}</p>}
      {status === "loading" && !page && <p className="live-meta" role="status">{k.loading(l)}</p>}
      {page && rows.length === 0 && !page.next && activeFilters(filters) === 0 && <p className="live-empty">{k.emptyAll(l)}</p>}
      {page && rows.length === 0 && !page.next && activeFilters(filters) > 0 && (
        <p className="live-empty">
          {k.emptyFiltered(l)}{" "}
          <Button type="button" onClick={() => onParams({ state: null, settlement: null, path: null, buyer: null })}>{k.clearFilters(l)}</Button>
        </p>
      )}
      {shown.length > 0 && (split ? <Rail l={l} rows={shown} parties={parties} selected={selectedId} onSelect={select} /> : <Table l={l} rows={shown} parties={parties} on={page?.on ?? ""} showDate={!onValid || page?.on !== (on || page?.today)} selected={selectedId} onSelect={select} />)}
      {page?.next && (
        <div className="o03-more">
          {page.scan_stopped && <ScanRange l={l} checked={page.scan_budget} />}
          {paging === "failed" && <p role="alert">{k.moreFailed(l)}</p>}
          <Button type="button" className="o03-more-button" blocked={paging === "more" || busy} onClick={() => void loadMore()}>
            {paging === "more" ? k.loadingMore(l) : paging === "failed" ? k.tryAgain(l) : page.scan_stopped ? k.continueSearching(l) : k.showMore(l)}
          </Button>
        </div>
      )}
      {split && <Button type="button" className="o03-show-all" onClick={close}>{k.showAll(l)}</Button>}
    </div>
  );

  return (
    <div className="o03-live" data-layout="containers" data-live={view}>
      <div className="o03-scope">
        <OnField l={l} value={on || page?.today || ""} valid={onValid} onChange={(v) => onParams({ on: v || null })} />
        {!stepped && (<FilterPanel l={l} filters={filters} rows={rows} buyers={page?.buyers ?? null} parties={parties} onParams={onParams} />)}
        <RefreshButton type="button" className="o03-reload" onClick={() => void reloadAll()}>{k.reload(l)}</RefreshButton>
        <details className="audit-fold">
          <summary>{l==="ko"?"계약 조회 기준":l==="ar"?"نطاق عرض العقود":"Contract view scope"}</summary>
          <p>{k.today(l)} · {page ? day(l, page.today) : "—"}</p>
          <p>{k.revision(l)} · {page ? ltr(page.revision) : "—"}</p>
          <p className="live-note-rule o03-impact-note"><strong>{k.impactLead(l)}</strong> {impactKnown ? k.impactBody(l) : k.impactUnknown(l)}</p>
        </details>
      </div>
      {notice && <div id="o03-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p></div>}
      {status === "error" && (
        <div className="live-error o03-failure" role="alert">
          <h2>{failureText(l, loadError).title}</h2>
          {failureText(l, loadError).body && <p>{failureText(l, loadError).body}</p>}
          {page && <p>{diagnosticCopy.kept(l)}</p>}
          <Button type="button" onClick={() => void load()}>{sc.tryAgain(l)}</Button>
        </div>
      )}
      <p className="visually-hidden" role="status">{placeNote}</p>
      <div className="o03-list-heading"><h2 id="o03-view-title" className="visually-hidden" tabIndex={-1}>{k.viewTitle(l, view)}</h2></div>
      <div className="live-users o03-open" data-wide={split ? "true" : "false"}>
        {!stepped && list}
        {selectedId && (
          <aside className="live-panel o03-panel" aria-busy={busy || undefined} aria-labelledby="o03-contract-title">
            {stepped && <button type="button" className="service-button-link live-back" onClick={close}>{k.back(l)}</button>}
            {detail === "missing" || (page && !selected && !detail && !detailError && !detailPending) ? (
              <div className="live-note-rule" role="status">
                <p>{k.notFound(l)}</p>
                <Button type="button" onClick={close}>{k.showAll(l)}</Button>
              </div>
            ) : detailError && !detail ? (
              <div className="live-error" role="alert">
                <h2>{failureText(l, detailError).title}</h2>
                <Button type="button" onClick={() => void loadDetail()}>{sc.tryAgain(l)}</Button>
              </div>
            ) : detail && detail.contract.id === selectedId ? (
              <>
              {detailError != null && <div className="live-error o03-detail-kept" role="alert" id="o03-detail-stale"><h2>{failureText(l, detailError).title}</h2><p>{diagnosticCopy.kept(l)}</p><Button type="button" onClick={() => void loadDetail()}>{sc.tryAgain(l)}</Button></div>}
              <Detail
                key={selectedId}
                l={l} view={view} detail={detail} stale={detailError != null} parties={parties} api={api} session={session} params={params} period={period}
                setupOn={on || page?.on || ""} onParams={onParams} onReload={reloadAll}
                onDone={(text) => { setNotice(text); void reloadAll(); requestAnimationFrame(() => document.getElementById("o03-notice")?.focus()); }}
                onDenied={() => deny("action", true)} onSignedOut={() => setSignedOut(true)}
              />
              </>
            ) : (
              <p className="live-meta" role="status">{k.loading(l)}</p>
            )}
          </aside>
        )}
      </div>
      <NotStarted l={l} api={api} session={session} today={page?.today ?? ""} parties={parties} profiles={profiles} pending={params.get("pending") ?? ""}
        onParams={onParams} onOpen={(id) => openObject("O03", { contract: id, from: null, until: null, pending: null })} onSignedOut={() => setSignedOut(true)} />
    </div>
  );
}

function OnField({ l, value, valid, onChange }: { l: Locale; value: string; valid: boolean; onChange: (v: string) => void }) {
  const [draft, setDraft] = useState(value);
  useEffect(() => setDraft(value), [value]);
  const bad = draft !== "" && !validDay(draft);
  return (
    <div className="service-field o03-on">
      <label htmlFor="o03-on">{k.stateOn(l)}</label>
      <p className="service-hint visually-hidden" id="o03-on-hint">{k.stateOnHint(l)}</p>
      {(bad || !valid) && <p className="service-field-error" id="o03-on-error">{k.onInvalid(l)}</p>}
      <input
        id="o03-on" title={k.stateOnHint(l)} type="date" className="o03-date" value={draft} aria-invalid={bad || !valid || undefined}
        aria-describedby={["o03-on-hint", bad || !valid ? "o03-on-error" : ""].filter(Boolean).join(" ")}
        onChange={(e) => { setDraft(e.target.value); if (e.target.value === "" || validDay(e.target.value)) onChange(e.target.value); }}
      />
    </div>
  );
}

function FilterPanel({ l, filters, rows, buyers: listed, parties, onParams }: {
  l: Locale; filters: Filters; rows: ContractRow[]; buyers: string[] | null; parties: OrgParty[]; onParams: (extra: Record<string, string | null>) => void;
}) {
  const n = activeFilters(filters);
  const buyers = legalEntities(rows, filters.buyer ? [...(listed ?? []), filters.buyer] : listed);
  const fields: {key: keyof Filters; label: string; values: string[]; text: (v: string) => string}[] = [
    {key: "state", label: k.contractState(l), values: states, text: v => k.state(l, v)},
    {key: "settlement", label: k.finalSettlement(l), values: settlements, text: v => k.settlement(l, v)},
    {key: "path", label: k.colPath(l), values: paths, text: v => k.path(l, v)},
    {key: "buyer", label: k.colBuyer(l), values: buyers, text: v => nameOf(v, parties)},
  ];
  const toggle = useRef<HTMLElement>(null);
  return (
    <div className="o03-filter-tools">
      <details className="o03-filter-fold">
        <summary ref={toggle}>{k.filters(l, n)}</summary>
        <div className="o03-filters">
          {fields.map(({key, label, values, text}) => (
            <div key={key} className="service-field">
              <label htmlFor={`o03-f-${key}`}>{label}</label>
              <select id={`o03-f-${key}`} className="live-select o03-filter" value={filters[key]}
                onChange={e => onParams({ [key]: e.target.value || null })}>
                <option value="">{k.any(l)}</option>
                {values.map(v => <option key={v} value={v}>{text(v)}</option>)}
              </select>
            </div>
          ))}
        </div>
      </details>
      {n > 0 && <div className="o03-applied">
        {fields.filter(({key}) => filters[key]).map(({key, label, text}) => {
          const value = text(filters[key]);
          return <button type="button" key={key} title={label + " · " + value}
            aria-label={[k.clearFilters(l), label, value].join(" · ")}
            onClick={() => { toggle.current?.focus(); onParams({[key]: null}); }}>
            <bdi>{value}</bdi><span aria-hidden="true">×</span>
          </button>;
        })}
        <button type="button" className="o03-reset" onClick={() => {
          toggle.current?.focus();
          onParams({ state: null, settlement: null, path: null, buyer: null });
        }}>{k.clearFilters(l)}</button>
      </div>}
    </div>
  );
}

function Rail({ l, rows, parties, selected, onSelect }: { l: Locale; rows: ContractRow[]; parties: OrgParty[]; selected: string; onSelect: (id: string) => void }) {
  return (
    <ul className="o03-rail">
      {rows.map((r) => (
        <li key={r.id}>
          <button type="button" className="o03-item" aria-current={r.id === selected || undefined} onClick={() => onSelect(r.id)}>
            <span className="o03-item-name"><bdi>{r.name || r.id}</bdi></span>
            <span className="o03-item-line">
              <span className="visually-hidden">{k.contractState(l)}: </span><StatusBadge className="o03-tag">{k.state(l, r.state)}</StatusBadge>{" "}
              <span className="visually-hidden">{k.finalSettlement(l)}: </span><Settlement l={l} value={r.settlement} />
            </span>
            <span className="o03-item-line live-quiet"><bdi>{nameOf(r.buyer, parties)}</bdi>{r.open_gaps === null ? " · " + k.colGaps(l) + ": " + k.unknown(l) : r.open_gaps > 0 ? " · " + k.colGaps(l) + ": " + r.open_gaps : ""}</span>
          </button>
        </li>
      ))}
    </ul>
  );
}

function Table({ l, rows, parties, on, showDate, selected, onSelect }: {
  showDate: boolean;
  l: Locale; rows: ContractRow[]; parties: OrgParty[]; on: string; selected: string; onSelect: (id: string) => void;
}) {
  if (useNarrowList()) return <ul className="compact-records">
    {rows.map(r=><li key={r.id} data-place={r.id} aria-current={r.id===selected || undefined}>
      <div>
        <button type="button" className="live-open" title={r.id} onClick={()=>onSelect(r.id)}><bdi>{r.name || r.id}</bdi></button>
        <StatusBadge className="o03-tag">{k.state(l,r.state)}</StatusBadge>
      </div>
      <span>{k.colGaps(l)} · {r.open_gaps===null?k.unknown(l):r.open_gaps===0?k.none(l):r.open_gaps}</span>
      <details>
        <summary>{k.colBuyer(l)} · <bdi>{nameOf(r.buyer,parties)||k.notRecorded(l)}</bdi></summary>
        <dl>
          <dt>{k.colContract(l)}</dt><dd>{ltr(r.id)}</dd>
          <dt>{k.colStateOnLabel(l)}</dt><dd>{day(l,on)}</dd>
          <dt>{k.colPayer(l)}</dt><dd>{nameOf(r.payer,parties)||k.notRecorded(l)}</dd>
          <dt>{k.colPath(l)}</dt><dd>{k.path(l,r.path)}</dd>
          <dt>{k.colPeriod(l)}</dt><dd>{r.start?day(l,r.start):k.notRecorded(l)} – {r.end?day(l,r.end):k.noEnd(l)}</dd>
          <dt>{k.colSettlement(l)}</dt><dd><Settlement l={l} value={r.settlement}/></dd>
        </dl>
      </details>
    </li>)}
  </ul>;
  return (
    <div className="live-table">
      <table className="o03-table">
        <colgroup>
          <col className="o03-c19" /><col className="o03-c12" /><col className="o03-c11" /><col className="o03-c13" />
          <col className="o03-c15" /><col className="o03-c11" /><col className="o03-c13" /><col className="o03-c6" />
        </colgroup>
        <thead>
          <tr>
            <th scope="col">{k.colContract(l)}</th><th scope="col">{k.colBuyer(l)}</th><th scope="col">{k.colPayer(l)}</th><th scope="col">{k.colPath(l)}</th>
            <th scope="col">{k.colPeriod(l)}</th><th scope="col">{k.contractState(l)} {showDate && <span className="o03-nowrap">{"\u2068" + day(l, on) + "\u2069"}</span>}</th><th scope="col">{k.colSettlement(l)}</th><th scope="col">{k.colGaps(l)}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id} data-place={r.id} className={r.id === selected ? "live-selected" : undefined} aria-current={r.id === selected || undefined}>
              <td>
                <button type="button" className="live-open" title={r.id} onClick={() => onSelect(r.id)}><bdi>{r.name || r.id}</bdi></button>
                <span className="visually-hidden">{ltr(r.id)}</span>
              </td>
              <td data-label={k.colBuyer(l)}><bdi>{nameOf(r.buyer, parties) || k.notRecorded(l)}</bdi></td>
              <td data-label={k.colPayer(l)}><bdi>{nameOf(r.payer, parties) || k.notRecorded(l)}</bdi></td>
              <td data-label={k.colPath(l)}>{k.path(l, r.path)}</td>
              <td data-label={k.colPeriod(l)}>
                {r.start ? <Dated text={k.since(l, "\u0000")} at={day(l, r.start)} /> : k.notRecorded(l)}
                <span className="live-sub">{r.end ? <Dated text={k.until(l, "\u0000")} at={day(l, r.end)} /> : k.noEnd(l)}</span>
              </td>
              <td data-label={k.colStateOn(l, day(l, on))}><StatusBadge className="o03-tag">{k.state(l, r.state)}</StatusBadge></td>
              <td data-label={k.colSettlement(l)}><Settlement l={l} value={r.settlement} /></td>
              <td data-label={k.colGaps(l)} className="o03-num">{r.open_gaps === null ? k.unknown(l) : r.open_gaps === 0 ? k.none(l) : r.open_gaps}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Dated({ text, at }: { text: string; at: string }) {
  const [before, after = ""] = text.split("\u0000");
  return <>{before}<span className="o03-nowrap">{at}</span>{after}</>;
}
