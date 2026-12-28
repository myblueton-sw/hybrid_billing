import { useMemo, useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { Session } from "../../../../service/api";
import { useAdminClient } from "../../../../service/context";
import { preservationReads, type BundleRow, type GapRow, type PreservationReads } from "../../../../shared/preservation/api";
import { pc } from "../../../../shared/preservation/copy";
import { CommandPanel, NoticeReset, useNotice } from "../../../../shared/preservation/CommandPanel";
import { Mono, PagedNav, PagedSummary, ReadState, Stamp, usePaged, useRead } from "../../../../shared/preservation/parts";
import { evidenceRoles, recordableGapReasons, restrictKinds, sectionOf, storeVerification, target } from "../../../../shared/preservation/model";
import { BundlePanel } from "./PreservationBundle";
import { PageDenialFrame } from "../../../../shared/preservation/page-denial";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import { SourceOriginals } from "./SourceOriginals";
import type { AdminClient, Outcome } from "../../../../service/admin";
import { DataNote } from "../../../../shared/DataNote";
import "../../../../shared/domain-screen-ui/work/screen.css";
import "../../../identity/pages/users/live.css";
import "../../../../shared/list/list-pattern.css";
import "../../../../shared/preservation/preservation.css";
import "../../containers.css";
import { Button } from "../../../../shared/controls/Button";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";

type Props = { locale: Locale; view: string; params: URLSearchParams; session: Session; onSignOut: () => void };

export type Context = { l: Locale; api: AdminClient; reads: PreservationReads; session: Session; onSignOut: () => void; onDone: (text: string) => void; generation: number };

export default function Preservation({ locale: l, view, params, session, onSignOut }: Props) {
  const api = useAdminClient();
  const reads = useMemo(() => preservationReads(api), [api]);
  const [selected, setSelected] = useState(() => params.get("bundle") ?? "");
  const [notice, setNotice, clearNotice] = useNotice();
  const [generation, setGeneration] = useState(0);
  const onDone = (text: string) => {
    setNotice(text);
    setGeneration((n) => n + 1);
    requestAnimationFrame(() => document.getElementById("pv-notice")?.focus());
  };
  const ctx: Context = { l, api, reads, session, onSignOut, onDone, generation };
  const section = sectionOf(view);
  return (
    <NoticeReset.Provider value={clearNotice}>
      <div className="remaining-security pv-live src-containers" data-layout="containers" data-section={section} dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
      <PageDenialFrame l={l} target={screenLocal(l, screenTitles.S05)} wholePage>
      <div className="live-toolbar"><h2 id="pv-title" tabIndex={-1}>{pc.title(l)}</h2></div>
      <p className="pv-lead">{pc.lead(l)}</p>
      <DataNote className="pv-note">{pc.memoryNote(l)}</DataNote>
      {notice && <div id="pv-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p></div>}
      {section === "bundles" && <Bundles ctx={ctx} selected={selected} onSelect={setSelected} />}
      {section === "originals" && <SourceOriginals ctx={ctx} />}
      {section === "gaps" && <><Gaps ctx={ctx} /><Restrict ctx={ctx} /></>}
      {section === "stores" && <Stores ctx={ctx} />}
      </PageDenialFrame>
      </div>
    </NoticeReset.Provider>
  );
}

function Bundles({ ctx, selected, onSelect }: { ctx: Context; selected: string; onSelect: (id: string) => void }) {
  const { l, reads, generation } = ctx;
  const list = usePaged(reads.bundles, "bundles" + generation);
  return (
    <div className={selected ? "pv-split pv-split-open" : "pv-split"}>
      <section className="pv-section pv-list" aria-labelledby="pv-bundles">
        <h3 id="pv-bundles">{pc.bundles(l)}</h3>
        <ReadState l={l} title={pc.bundles(l)} read={list.read} onRetry={list.reload}>
          {(data) => data.page.total === 0 ? <p className="pv-empty">{pc.noBundles(l)}</p> : (
            <>
              <PagedSummary l={l} list={data} summary={list.summary} />
              <div className="live-table pv-table-wrap">
                <table className="pv-table">
                  <caption className="visually-hidden">{pc.bundles(l)}</caption>
                  <thead><tr>
                    <th scope="col">{pc.colBundle(l)}</th><th scope="col">{pc.colCustomer(l)}</th><th scope="col">{pc.colPeriod(l)}</th>
                    <th scope="col">{pc.colVerdict(l)}</th><th scope="col">{pc.colRetained(l)}</th><th scope="col" className="pv-num">{pc.colHolds(l)}</th>
                  </tr></thead>
                  <tbody>
                    {data.rows.map((b) => <BundleLine key={b.bundle_id} l={l} b={b} current={b.bundle_id === selected} onSelect={onSelect} />)}
                  </tbody>
                </table>
              </div>
              <PagedNav l={l} title={pc.bundles(l)} list={data} go={list.go} />
            </>
          )}
        </ReadState>
      </section>
      {selected && <BundlePanel ctx={ctx} id={selected} onClose={() => { onSelect(""); requestAnimationFrame(() => document.getElementById("pv-bundles")?.focus()); }} />}
    </div>
  );
}

function BundleLine({ l, b, current, onSelect }: { l: Locale; b: BundleRow; current: boolean; onSelect: (id: string) => void }) {
  return (
    <tr aria-current={current || undefined} className={current ? "live-selected" : undefined}>
      <td className="pv-first">
        <Button className="pv-open" aria-label={pc.openBundle(l, [b.customer,b.period,b.bundle_id.slice(-8)].join(" · "))} onClick={() => onSelect(b.bundle_id)}>{l==="ko"?"증빙 보기":l==="ar"?"عرض الأدلة":"View evidence"} · <bdi dir="ltr">{b.bundle_id.slice(-8)}</bdi></Button>
        {current && <StatusBadge className="list-tag-badge">{pc.selected(l)}</StatusBadge>}
        <span className="pv-sub">{pc.bundleState(l, b.state)}{b.current ? " · " + pc.factCurrent(l) : ""}</span>
      </td>
      <td data-label={pc.colCustomer(l)}><Mono v={b.customer} /></td>
      <td data-label={pc.colPeriod(l)}><Mono v={b.period} /></td>
      <td data-label={pc.colVerdict(l)}><span className="live-strong">{pc.verdict(l, b.verdict)}</span><span className="pv-sub">{pc.rerun(l, b.rerun)}</span></td>
      <td data-label={pc.colRetained(l)}><Stamp l={l} at={b.retained_until} /></td>
      <td data-label={pc.colHolds(l)} className="pv-num">{b.holds}</td>
    </tr>
  );
}

function Gaps({ ctx }: { ctx: Context }) {
  const { l, api, reads, generation, onDone, onSignOut } = ctx;
  const list = usePaged(reads.gaps, "gaps" + generation);
  const [open, setOpen] = useState("");
  const done = (what: string) => (out: Outcome) => { setOpen(""); onDone(out.state === "proposed" ? pc.proposed(l, out.fields.proposal ?? "") : pc.done(l, what)); };
  const roleOptions = evidenceRoles.map((r) => ({ value: r, label: pc.role(l, r) }));
  return (
    <section className="pv-section" aria-labelledby="pv-gaps">
      <div className="pv-head">
        <h3 id="pv-gaps">{pc.gaps(l)}</h3>
        <Button aria-expanded={open === "record"} onClick={() => setOpen(open === "record" ? "" : "record")}>{pc.recordGap(l)}</Button>
      </div>
      <p className="pv-note">{pc.gapNote(l)}</p>
      {open === "record" && (
        <CommandPanel l={l} api={api} command="preservation.record_gap" target={target.gaps} action={pc.recordGap(l)} onClose={() => setOpen("")} onSignedOut={onSignOut} onDone={done(pc.recordGap(l))}
          fields={[
            { name: "customer", label: pc.field.customer(l), kind: "id" },
            { name: "period", label: pc.field.period(l), kind: "id", hint: pc.field.periodHint(l) },
            { name: "role", label: pc.field.role(l), kind: "select", options: roleOptions },
            { name: "reason", label: pc.field.gapReason(l), kind: "select", options: recordableGapReasons.map((r) => ({ value: r, label: pc.gapReason(l, r) })) },
            { name: "owner", label: pc.field.owner(l), kind: "id" },
            { name: "path", label: pc.field.path(l), kind: "id" },
          ]} />
      )}
      <ReadState l={l} title={pc.gaps(l)} read={list.read} onRetry={list.reload}>
        {(data) => data.page.total === 0 ? <p className="pv-empty">{pc.noGaps(l)}</p> : (
          <>
            <PagedSummary l={l} list={data} summary={list.summary} />
            <div className="live-table pv-table-wrap">
              <table className="pv-table">
                <caption className="visually-hidden">{pc.gaps(l)}</caption>
                <thead><tr>
                  <th scope="col">{pc.colGap(l)}</th><th scope="col">{pc.colCustomer(l)}</th><th scope="col">{pc.colRole(l)}</th><th scope="col">{pc.colReason(l)}</th>
                  <th scope="col">{pc.colOwner(l)}</th><th scope="col">{pc.colAction(l)}</th>
                </tr></thead>
                <tbody>
                  {data.rows.map((g) => <GapLine key={g.gap_id} ctx={ctx} g={g} open={open === g.gap_id} onOpen={() => setOpen(open === g.gap_id ? "" : g.gap_id)} onDone={done(pc.closeGap(l))} onClose={() => setOpen("")} />)}
                </tbody>
              </table>
            </div>
            <PagedNav l={l} title={pc.gaps(l)} list={data} go={list.go} />
          </>
        )}
      </ReadState>
    </section>
  );
}

function GapLine({ ctx, g, open, onOpen, onDone, onClose }: { ctx: Context; g: GapRow; open: boolean; onOpen: () => void; onDone: (out: Outcome) => void; onClose: () => void }) {
  const { l, api, onSignOut } = ctx;
  return (
    <>
      <tr>
        <td className="pv-first"><Mono v={g.gap_id} /><span className="pv-sub">{pc.gapState(l, g.state)}</span></td>
        <td data-label={pc.colCustomer(l)}><Mono v={g.customer} /><span className="pv-sub"><Mono v={g.period} /></span></td>
        <td data-label={pc.colRole(l)}>{pc.role(l, g.role)}</td>
        <td data-label={pc.colReason(l)}>{pc.gapReason(l, g.reason)}{g.closed_with && <span className="pv-sub"><Mono v={g.closed_with} /></span>}</td>
        <td data-label={pc.colOwner(l)}><Mono v={g.owner} /><span className="pv-sub"><Mono v={g.path} /></span></td>
        <td data-label={pc.colAction(l)}>
          {g.state === "open" ? <Button aria-expanded={open} onClick={onOpen}>{pc.closeGap(l)}</Button> : "—"}
        </td>
      </tr>
      {open && (
        <tr className="pv-follow"><td colSpan={6}>
          <CommandPanel l={l} api={api} command="preservation.close_gap" target={target.gap(g.gap_id)} action={pc.closeGap(l)} onClose={onClose} onSignedOut={onSignOut} onDone={onDone}
            facts={[[pc.colGap(l), <Mono v={g.gap_id} />], [pc.colRole(l), pc.role(l, g.role)]]}
            fields={[{ name: "artifact", label: pc.field.closeArtifact(l), kind: "id", hint: pc.field.closeHint(l) }]} />
        </td></tr>
      )}
    </>
  );
}

function Restrict({ ctx }: { ctx: Context }) {
  const { l, api, onDone, onSignOut } = ctx;
  const [open, setOpen] = useState(false);
  return (
    <section className="pv-section" aria-labelledby="pv-restrict">
      <div className="pv-head">
        <h3 id="pv-restrict">{pc.restrict(l)}</h3>
        <Button aria-expanded={open} onClick={() => setOpen(!open)}>{pc.restrict(l)}</Button>
      </div>
      <p className="pv-note">{pc.restrictNote(l)}</p>
      {open && (
        <CommandPanel l={l} api={api} command="preservation.restrict" target={target.versions} action={pc.restrict(l)} onClose={() => setOpen(false)} onSignedOut={onSignOut}
          onDone={() => { setOpen(false); onDone(pc.done(l, pc.restrict(l))); }}
          fields={[
            { name: "kind", label: pc.field.kind(l), kind: "select", options: restrictKinds.map((k) => ({ value: k, label: pc.role(l, k) })) },
            { name: "version", label: pc.field.version(l), kind: "text" },
            { name: "plugin", label: pc.field.plugin(l), kind: "id", required: false },
            { name: "reason", label: pc.field.restrictReason(l), kind: "id" },
          ]} />
      )}
    </section>
  );
}

function Stores({ ctx }: { ctx: Context }) {
  const { l, reads, generation } = ctx;
  const got = useRead(reads.stores, "stores" + generation);
  return (
    <section className="pv-section" aria-labelledby="pv-stores">
      <h3 id="pv-stores">{pc.stores(l)}</h3>
      <p className="pv-note">{pc.storesLead(l)}</p>
      <ReadState l={l} title={pc.stores(l)} read={got.read} onRetry={got.reload}>
        {(data) => (
          <div className="live-table pv-table-wrap">
            <table className="pv-table">
              <caption className="visually-hidden">{pc.stores(l)}</caption>
              <thead><tr>
                <th scope="col">{pc.colStore(l)}</th><th scope="col">{pc.colCopies(l)}</th><th scope="col">{pc.colKeys(l)}</th>
                <th scope="col" className="pv-num">{pc.colInstances(l)}</th><th scope="col" className="pv-num">{pc.colLost(l)}</th>
              </tr></thead>
              <tbody>
                {data.stores.map((s) => {
                  const v = storeVerification(s, data.remote_assurance);
                  return (
                    <tr key={s.name} data-store-kind={s.kind}>
                      <td className="pv-first"><Mono v={s.name} /><span className="pv-sub">{pc.storeKind(l, s.kind, s.backend)}</span></td>
                      <td data-label={pc.colCopies(l)} className={v === "declared" ? "live-strong" : undefined}>{pc.verification(l, v)}</td>
                      <td data-label={pc.colKeys(l)}>{pc.keys(l, s.key_responsibility)}</td>
                      <td data-label={pc.colInstances(l)} className="pv-num">{s.instances}</td>
                      <td data-label={pc.colLost(l)} className="pv-num">{s.lost}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </ReadState>
    </section>
  );
}
