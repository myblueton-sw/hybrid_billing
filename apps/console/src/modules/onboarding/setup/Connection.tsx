import { RefreshButton } from "../../../shared/controls/Button";
import { StatusBadge } from "../../../shared/controls/StatusBadge";
import type { Locale } from "../../../shared/types";
import { attentionOf, connStateOf, utcTime, type CheckProblem, type Connection, type Delivery } from "./connections";
import { t, type CopyKey } from "./screen-copy";
import { Ltr, ProblemNote, slot } from "./parts";

const reasons = ["not_configured", "installation_key", "manifest_changed", "read_failed", "multiple_files", "part_header", "no_rows", "replacement_limit", "mapping_not_adopted",
  "artifact_conflict", "trust_hold"] as const;

export const connStateKey = (c: Connection): CopyKey => `conn.state.${connStateOf(c)}`;
export function connNextKey(c: Connection, canCheck: boolean | null): CopyKey {
  if (!c.stopped && c.lastCheck?.state === "partial") return "conn.retryFiles";
  const state = connStateOf(c);
  if (state !== "attention") return `conn.next.${state}`;
  if (canCheck === null) return "conn.next.open";
  if (!canCheck) return "conn.next.askAdmin";
  const why = attentionOf(c);
  if (why?.kind === "stopped") return "conn.next.stopped";
  if (why?.kind === "unknown") return "conn.next.unknownCause";
  return "conn.next.attention";
}

export function reasonText(l: Locale, reason: string): string {
  if (!reason) return "";
  return (reasons as readonly string[]).includes(reason) ? t(l, `conn.reason.${reason}` as CopyKey) : `${t(l, "conn.reason.other")} ${t(l, "conn.reason.code", { code: reason })}`;
}

export function attentionText(l: Locale, c: Connection): string {
  const a = attentionOf(c);
  if (!a) return "";
  if (a.kind === "stopped") return t(l, "conn.attention.stopped");
  if (a.kind === "denied") return t(l, "conn.attention.denied");
  if (a.kind === "reason") return reasonText(l, a.reason);
  return t(l, "conn.attention.unknown");
}

export function DeliveryText({ l, delivery }: { l: Locale; delivery: Delivery | null }) {
  if (!delivery) return <>{t(l, "conn.deliveryNone")}</>;
  return <><Ltr>{utcTime(delivery.at)}</Ltr> · {t(l, delivery.late ? "conn.deliveryLate" : "conn.deliveryCounted")}</>;
}

export function ConnectionState({ l, connection }: { l: Locale; connection: Connection }) {
  const why = attentionText(l, connection);
  const partial = !connection.stopped && connection.lastCheck?.state === "partial";
  const state = connStateOf(connection);
  const tone = partial || state === "attention" ? "warning" : state === "receiving" ? "success" : "neutral";
  return (
    <>
      <StatusBadge tone={tone}>{t(l, partial ? "conn.pendingFiles" : connStateKey(connection))}</StatusBadge>
      {why && <span className="cell-secondary cloud-conn-why">{why}</span>}
    </>
  );
}

export type CheckAction = { busy: boolean; problem: CheckProblem | null; onCheck: () => void; onReload: () => void };

export function CheckButton({ l, check }: { l: Locale; check: CheckAction }) {
  return (
    <RefreshButton variant="primary" className="cloud-check" blocked={check.busy} busy={check.busy} onClick={check.onCheck}>
      {t(l, check.busy ? "conn.checking" : "conn.checkNow")}
    </RefreshButton>
  );
}

export function ConnectionStatus({ l, connection, canCheck, check, withState = true, title = "conn.title", note = null }: {
  l: Locale; connection: Connection; canCheck: boolean; check: CheckAction; withState?: boolean; title?: CopyKey; note?: CopyKey | null;
}) {
  const state = connStateOf(connection);
  const delivery = connection.latest;
  const next = connection.stopped
    ? t(l, "conn.nextStopped")
    : !connection.readerConfigured
      ? t(l, "conn.nextNoReader")
      : connection.nextCheckAt
        ? null
        : t(l, "conn.nextUnscheduled");
  return (
    <section className="cloud-summary cloud-conn" aria-labelledby={`cloud-conn-${connection.id}`}>
      <div className="cloud-check-head">
        <h3 id={`cloud-conn-${connection.id}`}>{t(l, title)}</h3>
        {!canCheck ? (
          <p className="cloud-rights">{t(l, "conn.noRight")}</p>
        ) : !connection.readerConfigured ? (
          <p className="cloud-note">{t(l, "conn.noReader")}</p>
        ) : (
          withState && <CheckButton l={l} check={check} />
        )}
      </div>
      {connection.lastCheck?.outcome === "duplicate" && <p role="status">{t(l, "conn.duplicate")}</p>}
      {connection.lastCheck?.outcome === "superseded" && <p role="status">{t(l, "conn.superseded")}</p>}
      {delivery && (
        <>
          <dl className="cloud-month">
            <div><dt>{t(l, "conn.period")}</dt><dd><Ltr>{delivery.period}</Ltr></dd></div>
            <div><dt>{t(l, "conn.version")}</dt><dd>{delivery.revision}</dd></div>
            <div><dt>{t(l, "conn.files")}</dt><dd>{delivery.files ?? 1}</dd></div>
            <div><dt>{t(l, "conn.rows")}</dt><dd>{delivery.rows.toLocaleString(l)}</dd></div>
          </dl>

        </>
      )}
      {state === "waitingAccess" && <p>{t(l, "access.waiting")}</p>}
      {note && <p role="status">{t(l, note)}</p>}
      <dl className="cloud-facts">
        {withState && (
          <>
            <div>
              <dt>{t(l, "col.state")}</dt>
              <dd>
                <ConnectionState l={l} connection={connection} />
              </dd>
            </div>
            <div>
              <dt>{t(l, "col.next")}</dt>
              <dd>{t(l, connNextKey(connection, canCheck))}</dd>
            </div>
          </>
        )}
        <div>
          <dt>{t(l, "conn.lastChecked")}</dt>
          <dd>{connection.lastCheckedAt ? <Ltr>{utcTime(connection.lastCheckedAt, true)}</Ltr> : t(l, "conn.notChecked")}</dd>
        </div>
        <div>
          <dt>{t(l, "conn.nextCheck")}</dt>
          <dd>{next ?? <Ltr>{utcTime(connection.nextCheckAt!, true)}</Ltr>}</dd>
        </div>
        <div>
          <dt>{t(l, "col.delivery")}</dt>
          <dd>
            <DeliveryText l={l} delivery={connection.latest} />
          </dd>
        </div>
      </dl>
      {delivery && <p className="cloud-note cloud-method">{t(l, "conn.snapshot")}</p>}
      {connection.held.length > 0 && (
        <>
          <h4>{t(l, "conn.held")}</h4>
          <ul className="cloud-conn-held">
            {connection.held.map((h) => (
              <li key={`${h.period}-${h.held}`}>
                {slot(t(l, h.outcome === "refused" ? "conn.refusedLine" : "conn.heldLine", { held: h.held }), "period", <Ltr>{h.period}</Ltr>)} {reasonText(l, h.reason)}{" "}
                {h.active === null ? t(l, "conn.heldNone") : t(l, "conn.heldActive", { active: h.active })}
              </li>
            ))}
          </ul>
        </>
      )}
      {check.problem && check.problem !== "noReader" && <ProblemNote l={l} problem={check.problem} onRetry={check.onCheck} onReload={check.onReload} />}
      {check.problem === "noReader" && <p role="alert">{t(l, "conn.noReader")}</p>}
    </section>
  );
}
