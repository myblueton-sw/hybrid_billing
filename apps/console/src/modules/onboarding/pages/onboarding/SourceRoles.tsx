import { useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { Session } from "../../../../service/api";
import { AdminError } from "../../../../service/admin";
import { CommandPanel, NoticeReset, useNotice } from "../../../../shared/preservation/CommandPanel";
import { pc } from "../../../../shared/preservation/copy";
import { idPattern } from "../../../../shared/preservation/model";
import { Mono, ReadState, Stamp, useRead } from "../../../../shared/preservation/parts";
import type { GuidanceValue, SourceRoles as Roles } from "../../../sources/pages/normalized-runs/api";
import { nc } from "../../../sources/pages/normalized-runs/copy";
import { roleNames } from "../../../sources/pages/normalized-runs/model";
import { describeFor, rolesTarget } from "../../../sources/pages/normalized-runs/parts";
import { useNormalizeContext, type NormalizeContext } from "../../../sources/pages/normalized-runs/Screen";
import "../../../../shared/domain-screen-ui/work/screen.css";
import "../../../identity/pages/users/live.css";
import "../../../../shared/list/list-pattern.css";
import "../../../../shared/preservation/preservation.css";
import "../../../sources/pages/imports-service/intake.css";
import "../../../sources/pages/normalized-runs/normalize.css";

type Props = { locale: Locale; params: URLSearchParams; session: Session; onSignOut: () => void };
type Key = { connection: string; provider: string };

export default function SourceRoles({ locale: l, params, session, onSignOut }: Props) {
  const [notice, setNotice, clearNotice] = useNotice();
  const ctx = useNormalizeContext(l, session, onSignOut, null, setNotice);
  const initial = { connection: params.get("connection") ?? "", provider: params.get("provider") ?? "" };
  const [draft, setDraft] = useState<Key>(initial);
  const [key, setKey] = useState<Key | null>(idPattern.test(initial.connection) && idPattern.test(initial.provider) ? initial : null);
  const [error, setError] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const k = { connection: draft.connection.trim(), provider: draft.provider.trim() };
    if (!idPattern.test(k.connection) || !idPattern.test(k.provider)) { setError(true); return; }
    setError(false);
    setKey(k);
  };
  return (
    <NoticeReset.Provider value={clearNotice}>
      <div className="remaining-security pv-live ik-live nz-live" data-layout="containers" dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
        <section className="ik-subject nz-intro" aria-labelledby="sr-title">
        <div className="live-toolbar"><h2 id="sr-title" tabIndex={-1}>{nc.roles(l)}</h2></div>
        <p className="pv-note">{nc.rolesLead(l)}</p>
        <form className="list-filters nz-subject-form" noValidate onSubmit={submit} aria-labelledby="sr-key">
          <h3 id="sr-key">{nc.chooseConnection(l)}</h3>
          {error && <p className="service-field-error" role="alert">{pc.field.invalid(l)}</p>}
          <div className="list-filter-grid">
            {(["connection", "provider"] as const).map((name) => (
              <div className="service-field" key={name}>
                <label htmlFor={"sr-" + name}>{name === "connection" ? nc.connection(l) : nc.provider(l)}</label>
                <input id={"sr-" + name} dir="ltr" autoComplete="off" spellCheck={false} value={draft[name]} aria-invalid={error || undefined} onChange={(e) => setDraft({ ...draft, [name]: e.target.value })} />
              </div>
            ))}
          </div>
          <div className="live-buttons"><button type="submit" className="live-secondary">{nc.show(l)}</button></div>
        </form>
        </section>
        {notice && <div id="nz-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p></div>}
        {key && <RolesView ctx={ctx} k={key} key={key.connection + "|" + key.provider + "|" + ctx.generation} />}
      </div>
    </NoticeReset.Provider>
  );
}

function RolesView({ ctx, k }: { ctx: NormalizeContext; k: Key }) {
  const { l, reads } = ctx;
  const got = useRead(() => reads.roles(k.connection, k.provider), "roles");
  if (got.read.state === "error" && got.read.error instanceof AdminError && got.read.error.failure === "busy" && got.read.error.code === "dependency_unavailable") {
    return (
      <div className="service-summary pv-refusal" role="alert" data-roles-stopped="true">
        <h5 className="pv-refusal-title">{nc.rolesStopped(l)}</h5>
        <p>{nc.rolesStoppedText(l)}</p>
        <button type="button" className="live-secondary" onClick={got.reload}>{pc.retry(l)}</button>
      </div>
    );
  }
  return (
    <ReadState l={l} title={nc.roles(l)} read={got.read} onRetry={got.reload}>
      {(r) => <RolesBody ctx={ctx} k={k} r={r} />}
    </ReadState>
  );
}

function RolesBody({ ctx, k, r }: { ctx: NormalizeContext; k: Key; r: Roles }) {
  const { l, api, revision, onDone, onSignOut } = ctx;
  const [open, setOpen] = useState("");
  const common = { l, api, target: rolesTarget, expected: revision, proposal: false, refusalTitle: nc.refusedTitle(l), onSignedOut: onSignOut, onClose: () => setOpen("") };
  const facts: [string, ReactNode][] = [[nc.connection(l), <Mono v={k.connection} />], [nc.provider(l), <Mono v={k.provider} />]];
  return (
    <>
      <section className="pv-section" aria-labelledby="sr-roles">
        <div className="pv-head">
          <h3 id="sr-roles">{nc.roles(l)}</h3>
          <button type="button" className="live-secondary" aria-expanded={open === "grant"} onClick={() => setOpen(open === "grant" ? "" : "grant")}>{nc.grant(l)}</button>
        </div>
        <div className={r.reading ? "live-note-rule" : "live-error"} role="status" data-reading={r.reading}><p className="live-strong">{nc.reading(l, r.reading)}</p></div>
        <p className="pv-note">{nc.setupNote(l)}</p>
        {open === "grant" && (
          <CommandPanel {...common} command="normalization.source_role_grant" action={nc.grant(l)} describe={describeFor(l, "normalization.source_role_grant")} facts={facts}
            fixed={{ connection: k.connection, provider: k.provider }}
            fields={[
              { name: "role", label: nc.colRole(l), kind: "select", options: roleNames.map((v) => ({ value: v, label: nc.role(l, v) })) },
              { name: "holder", label: nc.colHolder(l), kind: "id" },
              { name: "holder_kind", label: nc.holderKind(l), kind: "select", options: [{ value: "human", label: nc.human(l) }, { value: "service", label: nc.service(l) }] },
            ]}
            onDone={() => { setOpen(""); onDone(nc.done(l, nc.grant(l))); }} />
        )}
        <div className="live-table pv-table-wrap">
          <table className="pv-table nz-roles">
            <caption className="visually-hidden">{nc.roles(l)}</caption>
            <thead><tr><th scope="col">{nc.colRole(l)}</th><th scope="col">{nc.colHolder(l)}</th><th scope="col">{nc.colPeriod(l)}</th><th scope="col">{nc.colEffect(l)}</th><th scope="col">{nc.colAction(l)}</th></tr></thead>
            <tbody>
              {roleNames.map((role) => {
                const held = r.roles.filter((x) => x.role === role);
                const live = held.find((x) => x.active);
                return (
                  <tr key={role} data-role={role}>
                    <td className="pv-first"><span className="live-strong">{nc.role(l, role)}</span><span className="pv-sub"><Mono v={role} /></span></td>
                    <td data-label={nc.colHolder(l)}>{held.length === 0 ? nc.none(l) : held.map((x, i) => <span key={i} className="pv-sub"><Mono v={x.holder} /> · {x.active ? nc.active(l) : nc.ended2(l)}</span>)}</td>
                    <td data-label={nc.colPeriod(l)}>{live ? <><Stamp l={l} at={live.granted} /><span className="pv-sub">{live.expiry ? <Stamp l={l} at={live.expiry} /> : role === "collector_reader" ? nc.readerPeriod(l) : nc.untilWithdrawn(l)}</span></> : "—"}</td>
                    <td data-label={nc.colEffect(l)}>{nc.roleEffect(l, role)}</td>
                    <td data-label={nc.colAction(l)}>{live ? <button type="button" className="live-secondary" aria-expanded={open === role} aria-label={nc.withdrawRole(l, nc.role(l, role))} onClick={() => setOpen(open === role ? "" : role)}>{nc.withdrawShort(l)}</button> : "—"}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {roleNames.map((role) => open === role && (
          <CommandPanel key={role} {...common} command="normalization.source_role_withdraw" action={nc.withdrawRole(l, nc.role(l, role))} describe={describeFor(l, "normalization.source_role_withdraw")}
            note={<p>{nc.roleEffect(l, role)}</p>} facts={[...facts, [nc.colRole(l), nc.role(l, role)]]} fixed={{ connection: k.connection, role }}
            onDone={() => { setOpen(""); onDone(nc.done(l, nc.withdrawRole(l, nc.role(l, role)))); }} />
        ))}
      </section>
      <section className="pv-section" aria-labelledby="sr-guidance">
        <h3 id="sr-guidance">{nc.guidance(l)}</h3>
        <p className="pv-note">{nc.guidanceLead(l)}</p>
        <dl className="nz-guidance">
          <Guidance l={l} label={nc.storageCost(l)} g={r.guidance.storage_cost} />
          <Guidance l={l} label={nc.queryCost(l)} g={r.guidance.query_cost} />
          <Guidance l={l} label={nc.expectedPeriod(l)} g={r.guidance.expected_period} />
        </dl>
      </section>
    </>
  );
}

function Guidance({ l, label, g }: { l: Locale; label: string; g: GuidanceValue }) {
  return (
    <div data-guidance={g.state}>
      <dt>{label}</dt>
      <dd className="live-strong">{nc.guidanceState(l, g.state)}</dd>
      {g.value && <dd><span className="pv-sub">{nc.serviceText(l)}</span><bdi dir="ltr" lang="en">{g.value}</bdi></dd>}
      {g.label && <dd><bdi dir="ltr" lang="en" className="pv-sub">{g.label}</bdi></dd>}
    </div>
  );
}
