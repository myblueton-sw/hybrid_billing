import { useOlderRows } from "../../../../shared/older-rows";
import { AdminError } from "../../../../service/admin";
import type { Tombstone } from "../../../../service/retention";
import { counted, plurals } from "./live-codes";
import { k } from "./live-copy";
import { artifactOf, rowId, runNumber } from "./live-model";
import { Code, Num, Stamp, href, ltr } from "./live-format";
import type { Shared } from "./LiveCommand";
import { Button } from "../../../../shared/controls/Button";

export function DecisionsView(shared: Shared) {
  const { l, page } = shared;
  const d = page.decisions;
  const t = d.tombstones;
  const facts = t.rows === null || t.next === null || t.total === null ? null : { total: t.total, next: t.next };
  const older = useOlderRows<Tombstone>(page.revision, facts, t.rows, shared.api.retentionTombstones, (e) => {
    if (e instanceof AdminError && e.failure === "denied") { void shared.onReload(); return true; }
    if (e instanceof AdminError && e.failure === "unauthenticated") { shared.onSignedOut(); return true; }
    if (e instanceof AdminError && e.code === "revision_conflict") { void shared.onReload(); return "restart"; }
    return false;
  }, false, (x) => x.artifact || null);
  const listed = facts === null ? t.rows : older.rows;
  const failed = older.status === "failed";
  return (
    <>
      <dl className="p04-facts p04-facts-4 p04-decision-facts">
        <div><dt>{k.factLedger(l)}</dt><dd><Code l={l} value={d.ledger} say={k.ledger} /></dd></div>
        <div><dt>{k.factEpoch(l)}</dt><dd><Code l={l} value={d.epoch} say={k.connection} /></dd></div>
        <div><dt>{k.factDurable(l)}</dt><dd><Code l={l} value={d.durable_commit} say={k.connection} /></dd></div>
        <div><dt>{k.factRestoreCheck(l)}</dt><dd><Code l={l} value={d.restore_check} say={k.connection} /></dd></div>
      </dl>
      <section className="p04-records" aria-labelledby="p04-records-title">
        <h3 id="p04-records-title">{k.deletionRecords(l)}</h3>
        <p className="p04-small">
          {t.window === null ? k.unknown(l) : counted(l, t.window, plurals.window, { t: t.total === null ? k.unknown(l) : String(t.total) })}
          {t.more === true && facts === null && <> {k.newest50(l)}</>}
          {t.more === null && <> {k.maybeMore(l)}</>}
        </p>
        {facts !== null && older.cut && listed !== null && <p className="p04-small live-quiet p04-records-count" role="status" ref={older.countRef} tabIndex={-1}>{k.recordsShown(l, listed.length, older.total)}</p>}
        {older.reset && <p className="p04-small p04-records-reset" role="status">{k.recordsReset(l)}</p>}
        {listed === null ? (
          <p className="live-empty">{k.unknown(l)}</p>
        ) : listed.length === 0 ? (
          <p className="live-empty">{t.total === 0 ? k.noRecords(l) : k.unknown(l)}</p>
        ) : (
          <div className="live-table">
            <table className="p04-table p04-records-table">
              <caption className="visually-hidden">{k.recordsCaption(l)}</caption>
              <colgroup><col className="p04-c28" /><col className="p04-c18" /><col className="p04-c18" /><col className="p04-c18" /><col className="p04-c18" /></colgroup>
              <thead>
                <tr>
                  <th scope="col">{k.colItem(l)}</th>
                  <th scope="col">{k.colClass(l)}</th>
                  <th scope="col">{k.colRun(l)}</th>
                  <th scope="col">{k.colRecorded(l)}</th>
                  <th scope="col">{k.colDecision(l)}</th>
                </tr>
              </thead>
              <tbody>
                {listed.map((x, i) => {
                  const n = runNumber(x.run);
                  const found = x.artifact ? artifactOf(page, x.artifact) : undefined;
                  return (
                    <tr key={x.artifact || "s" + i} id={x.artifact ? rowId("deleted", x.artifact) : undefined}>
                      <td className="p04-first" data-label={k.colItem(l)}>
                        {!x.artifact ? k.unknown(l) : found ? <a className="p04-link" href={href(l, "expiry", { class: found.group.class, artifact: x.artifact })}>{ltr(x.artifact)}</a> : ltr(x.artifact)}
                      </td>
                      <td data-label={k.colClass(l)}><Code l={l} value={x.class} say={k.className} /></td>
                      <td data-label={k.colRun(l)}>
                        {x.run && n && x.other_scope !== true ? <a className="p04-link" href={href(l, "deletion", { run: n })}>{ltr(x.run.label)}</a>
                          : x.other_scope === true ? <span className="p04-small-text">{k.runOutside(l)}</span>
                            : x.run || x.other_scope === null ? k.unknown(l) : k.none(l)}
                      </td>
                      <td data-label={k.colRecorded(l)}><Stamp l={l} at={x.at} /></td>
                      <td data-label={k.colDecision(l)}><Code l={l} value={x.decision} say={k.connection} /></td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
        {facts !== null && older.more && (
          <div className="p04-held-more p04-records-more">
            {failed && <p role="alert">{k.recordsFailed(l)}</p>}
            <Button type="button" className="p04-held-more-button p04-records-more-button" blocked={older.status === "loading"} onClick={older.load}>
              {failed ? k.heldTryAgain(l) : older.status === "loading" ? k.heldLoading(l) : k.recordsMore(l)}
            </Button>
          </div>
        )}
      </section>
    </>
  );
}
