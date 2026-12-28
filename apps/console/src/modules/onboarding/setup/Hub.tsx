import type { Locale } from "../../../shared/types";
import { Denied, SignedOut } from "../../../shared/state-view/SignedOut";
import type { Problem, SetupRow } from "./api";
import { cloudHref, detailRoute, hubStateOf, lastFour, newRoute } from "./model";
import { t } from "./screen-copy";
import { displayDate, Ltr, ProblemNote } from "./parts";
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

export function HubView({ l, data, conns = { status: "loading" }, params, selected, onMore, onRetry }: {
  l: Locale; data: HubData; conns?: ConnRead; params: URLSearchParams; selected: string | null; onMore: () => void; onRetry: () => void;
}) {
  const connect = (
    <a className="cloud-primary-link" href={cloudHref(params, newRoute)}>
      {t(l, "hub.connect")}
    </a>
  );
  const loading = data.status === "loading";
  const notice = hubNotice(conns);
  const delivery = conns.status === "error" || (conns.status === "ready" && conns.data.bySetup.size > 0);
  return (
    <section className="cloud-hub" aria-labelledby="cloud-hub-title" aria-busy={loading || undefined}>
      <header className="cloud-hub-head">
        <h2 id="cloud-hub-title">{t(l, "hub.title")}</h2>
        {data.status === "ready" && data.rows.length > 0 && connect}
      </header>
      {!delivery && !(data.status === "ready" && data.rows.length === 0) && <p className="cloud-prose">{t(l, "hub.purpose")}</p>}
      {notice === "hub.noticeReading" ? (
        <details className="cloud-frequency">
          <summary>{t(l, "hub.schedule")}</summary>
          <p className="cloud-note">{t(l, notice)}</p>
        </details>
      ) : notice && <p className="cloud-notice">{t(l, notice)}</p>}
      {conns.status === "error" && data.status === "ready" && data.rows.length > 0 && (
        <p role="status" className="cloud-note">
          {t(l, "conn.readError")}
        </p>
      )}
      {loading && <p role="status">{t(l, "hub.loading")}</p>}
      {data.status === "error" && data.problem === "signedOut" && <SignedOut l={l} headingLevel={3} />}
      {data.status === "error" && data.problem === "denied" && <Denied l={l} headingLevel={3} id="cloud-denied" target={t(l, "hub.title")} onRecheck={onRetry} />}
      {data.status === "error" && data.problem !== "signedOut" && data.problem !== "denied" && <ProblemNote l={l} problem={data.problem} onRetry={onRetry} onReload={onRetry} />}
      {data.status === "ready" && data.rows.length === 0 && (
        <div className="cloud-empty">
          <p>
            <strong>{t(l, "hub.empty")}</strong>
          </p>
          <p className="cloud-prose">{t(l, "hub.emptyPurpose")}</p>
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
                  <th scope="col">{t(l, "col.cloud")}</th>
                  <th scope="col">{t(l, "col.scope")}</th>
                  <th scope="col">{t(l, "col.state")}</th>
                  {delivery && <th scope="col">{t(l, "col.delivery")}</th>}
                  <th scope="col">{t(l, "col.next")}</th>
                  <th scope="col" className="cloud-col-created">
                    {t(l, "col.created")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {data.rows.map((row) => {
                  const state = hubStateOf(row);
                  const four = row.accountLast4 ? lastFour(row.accountLast4) : "";
                  const conn = conns.status === "ready" ? conns.data.bySetup.get(row.id) : undefined;
                  return (
                    <tr key={row.id} aria-current={selected === row.id ? "true" : undefined}>
                      <th scope="row">
                        <a id={`cloud-row-${row.id}`} href={cloudHref(params, detailRoute(row.id))}>
                          <bdi>{row.label}</bdi>
                        </a>
                        {four && (
                          <span className="cell-secondary">
                            {" "}
                            <Ltr mono>{"••" + four}</Ltr>
                          </span>
                        )}
                      </th>
                      <td data-label={t(l, "col.cloud")}>{row.cloud === "aws" ? t(l, "cloud.aws") : <Ltr>{row.cloud}</Ltr>}</td>
                      <td data-label={t(l, "col.scope")}>{scopeText(l, row)}</td>
                      <td data-label={t(l, "col.state")} data-row-wide="">
                        {conn ? <ConnectionState l={l} connection={conn} /> : t(l, stateKey(state))}
                        {conn && (
                          <span className="cloud-timing">
                            {conn.lastCheckedAt ? <>{t(l, "conn.lastChecked")} <Ltr>{utcTime(conn.lastCheckedAt)}</Ltr></> : t(l, "conn.notChecked")}
                          </span>
                        )}
                      </td>
                      {delivery && (
                        <td data-label={t(l, "col.delivery")} data-row-wide="">
                          {conn ? (
                            <>
                              {conn.latest ? (
                                <>
                                  <Ltr>{utcTime(conn.latest.at)}</Ltr>
                                  <span className="cloud-timing">
                                    {t(l, "hub.period")} <Ltr>{conn.latest.period}</Ltr> · {t(l, "hub.revision")} <Ltr>{conn.latest.revision}</Ltr>
                                  </span>
                                  <span className="cloud-timing">
                                    {t(l, conn.latest.rows === 1 ? "hub.oneRow" : "hub.rowsCount", { rows: conn.latest.rows })} · {t(l, conn.latest.late ? "conn.deliveryLate" : "conn.deliveryCounted")}
                                  </span>
                                </>
                              ) : t(l, "conn.deliveryNone")}
                              {conn.held.some((h) => h.outcome === "held") && <span className="cell-secondary cloud-conn-why">{t(l, "conn.heldShort")}</span>}
                              {conn.held.some((h) => h.outcome === "refused") && <span className="cell-secondary cloud-conn-why">{t(l, "conn.refusedShort")}</span>}
                            </>
                          ) : (
                            t(l, conns.status === "ready" ? "conn.notConnected" : "conn.unknown")
                          )}
                        </td>
                      )}
                      <td data-label={t(l, "col.next")}>{t(l, conn ? connNextKey(conn, null) : nextKey(state))}</td>
                      <td data-label={t(l, "col.created")} className="cloud-col-created">
                        <Ltr>{displayDate(row.createdAt) || "—"}</Ltr>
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
    </section>
  );
}
