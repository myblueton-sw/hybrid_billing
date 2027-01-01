import type { Locale } from "../../../shared/types";
import { Denied, SignedOut } from "../../../shared/state-view/SignedOut";
import type { Problem, SetupRow } from "./api";
import { cloudHref, detailRoute, hubStateOf, lastFour, newRoute, wizardRoute } from "./model";
import { t } from "./screen-copy";
import { Ltr, ProblemNote } from "./parts";
import { optionLabel } from "./steps";
import { nextKey, stateKey } from "./states";
import { utcTime, type Connections } from "./connections";
import { ConnectionState, connNextKey } from "./Connection";
import { Button } from "../../../shared/controls/Button";

export type HubData = { status: "loading" } | { status: "error"; problem: Problem } | { status: "ready"; rows: SetupRow[]; next: number | null; more: "idle" | "loading" | Problem };
export type ConnRead = { status: "loading" } | { status: "error"; problem: Problem } | { status: "ready"; data: Connections };

export function hubNotice(conns: ConnRead): "hub.notice" | "hub.noticeReading" | "hub.noticeNoReader" | null {
  if (conns.status !== "ready") return null;
  if (conns.data.bySetup.size === 0) return "hub.notice";
  return [...conns.data.bySetup.values()].every((c) => c.readerConfigured) ? "hub.noticeReading" : "hub.noticeNoReader";
}

export function scopeText(l: Locale, row: SetupRow): string {
  if (row.scope === undefined) return t(l, "scope.unavailable");
  if (row.scope === null) return t(l, "scope.none");
  return optionLabel(l, row.cloud, `${row.cloud}.scope`, row.scope);
}

export function HubView({ scheduledOverview, addHref, l, data, conns = { status: "loading" }, params, selected, onMore, onRetry }: {
  scheduledOverview?: boolean; addHref?: string; l: Locale; data: HubData; conns?: ConnRead; params: URLSearchParams; selected: string | null; onMore: () => void; onRetry: () => void;
}) {
  const connect = !scheduledOverview && (
    <a className="cloud-primary-link" href={addHref ?? cloudHref(params, newRoute)}>
      {t(l, addHref ? "journey.add" : "hub.connect")}
    </a>
  );
  const loading = data.status === "loading";
  const notice = hubNotice(conns);
  const delivery = conns.status === "error" || (conns.status === "ready" && conns.data.bySetup.size > 0);
  return (
    <section className="cloud-hub" aria-labelledby="cloud-hub-title" aria-busy={loading || undefined}>
      <header className="cloud-hub-head">
        <h2 id="cloud-hub-title">{t(l, scheduledOverview ? "hub.exports" : "hub.title")}</h2>
        {data.status === "ready" && data.rows.length > 0 && connect}
      </header>
      {!scheduledOverview && !delivery && !(data.status === "ready" && data.rows.length === 0) && <p className="cloud-prose">{t(l, "hub.purpose")}</p>}
      {notice && (!scheduledOverview || notice === "hub.noticeNoReader") && notice !== "hub.noticeReading" && <p className="cloud-notice">{t(l, notice)}</p>}
      {conns.status === "error" && data.status === "ready" && data.rows.length > 0 && (
        <p role="status" className="cloud-note">
          {t(l, "conn.readError")}
        </p>
      )}
      {loading && <p role="status">{t(l, "hub.loading")}</p>}
      {data.status === "error" && data.problem === "signedOut" && <SignedOut l={l} headingLevel={3} />}
      {data.status === "error" && data.problem === "denied" && <Denied l={l} headingLevel={3} id="cloud-denied" target={t(l, scheduledOverview ? "hub.exports" : "hub.title")} onRecheck={onRetry} />}
      {data.status === "error" && data.problem !== "signedOut" && data.problem !== "denied" && <ProblemNote l={l} problem={data.problem} onRetry={onRetry} onReload={onRetry} />}
      {data.status === "ready" && data.rows.length === 0 && (
        <div className="cloud-empty">
          <p>
            <strong>{t(l, scheduledOverview ? "hub.noExports" : "hub.empty")}</strong>
          </p>
          {!scheduledOverview && <p className="cloud-prose">{t(l, "hub.emptyPurpose")}</p>}
          {connect}
        </div>
      )}
      {data.status === "ready" && data.rows.length > 0 && (
        <>
          <div className="table-wrap cloud-table-wrap">
            <table className="data-table row-list cloud-table" data-delivery={delivery || undefined}>
              <caption className="sr-only">{t(l, "hub.rows")}</caption>
              <thead>
                <tr>
                  <th scope="col">{t(l, "col.name")}</th>
                  <th scope="col">{t(l, "col.state")}</th>
                  {delivery && <th scope="col">{t(l, "col.delivery")}</th>}
                  <th scope="col">{t(l, "col.next")}</th>
                </tr>
              </thead>
              <tbody>
                {data.rows.map((row) => {
                  const state = hubStateOf(row);
                  const four = row.accountLast4 ? lastFour(row.accountLast4) : "";
                  const conn = conns.status === "ready" ? conns.data.bySetup.get(row.id) : undefined;
                  const resume = !conn && conns.status === "ready" && state === "choosing" && !row.rulesChanged;
                  const next = conn ? connNextKey(conn, null) : nextKey(state);
                  const action = t(l, resume ? "next.choosing" : "journey.details");
                  return (
                    <tr key={row.id} aria-current={selected === row.id ? "true" : undefined}>
                      <th scope="row">
                        <a id={`cloud-row-${row.id}`} href={cloudHref(params, detailRoute(row.id))}>
                          <bdi>{row.label}</bdi>
                        </a>
                        <span className="cloud-timing">
                          <Ltr>{row.cloud === "aws" ? t(l, "cloud.aws") : row.cloud}</Ltr>
                          {four && <> · <Ltr mono>{"••" + four}</Ltr></>}
                        </span>
                      </th>
                      <td data-label={t(l, "col.state")} data-row-wide="">
                        {conn ? <ConnectionState l={l} connection={conn} /> : <strong>{t(l, stateKey(state))}</strong>}
                        <span className="cloud-timing">{scopeText(l, row)}</span>
                        {next !== "next.choosing" && next !== "conn.next.receiving" && next !== "next.retired" && next !== "next.unknown" &&
                          <span className="cloud-timing">{t(l, next)}</span>}
                      </td>
                      {delivery && (
                        <td data-label={t(l, "col.delivery")} data-row-wide="">
                          {conn ? (
                            <>
                              {conn.latest ? (
                                <>
                                  <Ltr>{utcTime(conn.latest.at)}</Ltr>
                                  {conn.latest.late && <span className="cloud-conn-why">{t(l, "conn.deliveryLate")}</span>}
                                </>
                              ) : t(l, "conn.deliveryNone")}
                              {conn.held.some((h) => h.outcome === "held") && <span className="cell-secondary cloud-conn-why">{t(l, "conn.heldShort")}</span>}
                              {conn.held.some((h) => h.outcome === "refused") && <span className="cell-secondary cloud-conn-why">{t(l, "conn.refusedShort")}</span>}
                            </>
                          ) : (
                            conns.status === "ready" ? scheduledOverview ? "—" : t(l, "conn.notConnected") : t(l, "conn.unknown")
                          )}
                        </td>
                      )}
                      <td data-label={t(l, "col.next")} className="cloud-row-action">
                        <a className={resume ? "connection-secondary" : undefined}
                          aria-label={action + " · " + row.label}
                          href={cloudHref(params, resume ? wizardRoute(row.id) : detailRoute(row.id))}>{action}</a>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          <div className="cloud-paging">
            <p>{t(l, data.next !== null ? "paging.more" : "paging.end", { n: data.rows.length })}</p>
            {data.next !== null && data.more !== "loading" && (
              <Button onClick={onMore}>
                {t(l, "paging.showMore")}
              </Button>
            )}
            {data.more === "loading" && <p role="status">{t(l, "paging.loading")}</p>}
            {data.more !== "idle" && data.more !== "loading" && <ProblemNote l={l} problem={data.more} onRetry={onMore} />}
          </div>
        </>
      )}
      {notice === "hub.noticeReading" && (
        <details className="cloud-frequency">
          <summary>{t(l, "hub.schedule")}</summary>
          <p className="cloud-note">{t(l, notice)}</p>
        </details>
      )}
    </section>
  );
}
