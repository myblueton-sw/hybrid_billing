import type { Locale } from "../../../shared/types";
import { attentionOf, connStateOf, utcTime, type CheckProblem, type Connection, type Delivery } from "./connections";
import { t, type CopyKey } from "./screen-copy";
import { Ltr, ProblemNote, slot } from "./parts";

const reasons = ["not_configured", "installation_key", "manifest_changed", "read_failed", "multiple_files", "no_rows", "replacement_limit", "mapping_not_adopted",
  "artifact_conflict", "trust_hold"] as const;

export const connStateKey = (c: Connection): CopyKey => `conn.state.${connStateOf(c)}`;
export function connNextKey(c: Connection, canCheck: boolean | null): CopyKey {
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
  const text = t(l, "conn.delivery", { rows: delivery.rows, state: t(l, delivery.late ? "conn.deliveryLate" : "conn.deliveryCounted") });
  return <>{slot(text, "time", <Ltr>{utcTime(delivery.at)}</Ltr>)}</>;
}

export function ConnectionState({ l, connection }: { l: Locale; connection: Connection }) {
  const why = attentionText(l, connection);
  return (
    <>
      <strong>{t(l, connStateKey(connection))}</strong>
      {why && <span className="cell-secondary cloud-conn-why">{why}</span>}
    </>
  );
}

export type CheckAction = { busy: boolean; problem: CheckProblem | null; onCheck: () => void; onReload: () => void };

export function ConnectionStatus({ l, connection, canCheck, check, withState = true, title = "conn.title", note = null }: {
  l: Locale; connection: Connection; canCheck: boolean; check: CheckAction; withState?: boolean; title?: CopyKey; note?: CopyKey | null;
}) {
  const state = connStateOf(connection);
  const next = connection.stopped
    ? t(l, "conn.nextStopped")
    : !connection.readerConfigured
      ? t(l, "conn.nextNoReader")
      : connection.nextCheckAt
        ? null
        : t(l, "conn.nextUnscheduled");
  return (
    <section className="cloud-summary cloud-conn" aria-labelledby={`cloud-conn-${connection.id}`}>
      <h3 id={`cloud-conn-${connection.id}`}>{t(l, title)}</h3>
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
          <dd>{connection.lastCheckedAt ? <Ltr>{utcTime(connection.lastCheckedAt)}</Ltr> : t(l, "conn.notChecked")}</dd>
        </div>
        <div>
          <dt>{t(l, "conn.nextCheck")}</dt>
          <dd>{next ?? <Ltr>{utcTime(connection.nextCheckAt!)}</Ltr>}</dd>
        </div>
        <div>
          <dt>{t(l, "col.delivery")}</dt>
          <dd>
            <DeliveryText l={l} delivery={connection.latest} />
          </dd>
        </div>
      </dl>
      {connection.held.length > 0 && (
        <>
          <h4>{t(l, "conn.held")}</h4>
          <ul className="cloud-conn-held">
            {connection.held.map((h) => (
              <li key={`${h.period}-${h.held}`}>
                {slot(t(l, "conn.heldLine", { held: h.held }), "period", <Ltr>{h.period}</Ltr>)} {reasonText(l, h.reason)}{" "}
                {h.active === null ? t(l, "conn.heldNone") : t(l, "conn.heldActive", { active: h.active })}
              </li>
            ))}
          </ul>
        </>
      )}
      {check.problem && check.problem !== "noReader" && <ProblemNote l={l} problem={check.problem} onRetry={check.onCheck} onReload={check.onReload} />}
      {check.problem === "noReader" && <p role="alert">{t(l, "conn.noReader")}</p>}
      {!canCheck ? (
        <p className="cloud-rights">{t(l, "conn.noRight")}</p>
      ) : !connection.readerConfigured ? (
        <p className="cloud-note">{t(l, "conn.noReader")}</p>
      ) : (
        <div className="cloud-actions">
          <button type="button" aria-busy={check.busy || undefined} aria-disabled={check.busy || undefined} onClick={() => !check.busy && check.onCheck()}>
            {t(l, check.busy ? "conn.checking" : "conn.checkNow")}
          </button>
        </div>
      )}
    </section>
  );
}
