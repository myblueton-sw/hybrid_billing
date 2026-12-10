import { useEffect, useRef, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { useRead } from "../../../../shared/preservation/parts";
import type { Capacity, JournalShare, Profile, ProfileVersion, VMReads } from "./api";
import { pc, type PKey } from "./capacity-copy";
import { basisPoints, bytesText, mib } from "./capacity-model";
import { vc } from "./copy";
import { cols } from "./Intervals";
import { Code, Count, Facts, ReadBody, Stamp, Worded } from "./parts";
import {
  basisWords, boundaryWords, capacityUnitWords, chargeWords, kindWords, measuredWords, quantityWords, roleWords, roundingWords, streamWords, versionStateWords, type Words,
} from "./words";
import { Button } from "../../../../shared/controls/Button";

const n = (v: number) => v.toLocaleString("en-US");

function Who({ l, who, at }: { l: Locale; who: string; at: string }) {
  if (!who && !at) return <>{pc(l, "notYet")}</>;
  return <>{who ? <Code l={l} v={who} /> : vc(l, "notStated")}{", "}{at ? <Stamp l={l} at={at} /> : vc(l, "notStated")}</>;
}

function Listed({ l, words, codes }: { l: Locale; words: Words; codes: string[] }) {
  if (codes.length === 0) return <>{vc(l, "notStated")}</>;
  return <ul className="vm-codes">{codes.map((c) => <li key={c}><Worded l={l} words={words} code={c} /></li>)}</ul>;
}

function Bytes({ l, bytes, missing }: { l: Locale; bytes: number; missing?: PKey }) {
  if (bytes === 0 && missing) return <>{pc(l, missing)}</>;
  return <><bdi dir="ltr">{mib(bytes)}</bdi><span className="vm-secondary vm-bytes">{pc(l, "bytes", { n: bytesText(bytes) })}</span></>;
}

function SizeFact({ l, bytes }: { l: Locale; bytes: number }) {
  if (bytes === 0) return <>{pc(l, "notReported")}</>;
  return <><bdi dir="ltr">{pc(l, "mibValue", { mib: mib(bytes) })}</bdi><span className="vm-secondary vm-bytes">{pc(l, "bytes", { n: bytesText(bytes) })}</span></>;
}

function settingsRows(l: Locale, v: ProfileVersion): [string, ReactNode][] {
  const s = v.settings;
  const secs = (x: number) => (x ? pc(l, "seconds", { n: n(x) }) : vc(l, "notStated"));
  return [
    [pc(l, "streams"), <Listed key="streams" l={l} words={streamWords} codes={s.streams} />],
    [pc(l, "retention"), s.retention.length === 0 ? vc(l, "notStated")
      : <ul key="retention" className="vm-codes">{s.retention.map((r) => <li key={r.interval}>{pc(l, "retentionItem", { interval: n(r.interval), seconds: n(r.seconds) })}</li>)}</ul>],
    [pc(l, "bases"), <Listed key="bases" l={l} words={basisWords} codes={s.bases} />],
    [pc(l, "boundary"), <Worded key="boundary" l={l} words={boundaryWords} code={s.boundaryRule} />],
    [pc(l, "still"), secs(s.stillSeconds)],
    [pc(l, "tolerance"), pc(l, "toleranceValue", { pct: basisPoints(s.toleranceBP), bp: n(s.toleranceBP) })],
    [pc(l, "energyCharge"), <Worded key="charge" l={l} words={chargeWords} code={s.energyCharge} />],
    [pc(l, "cpuBasis"), <Worded key="cpu" l={l} words={measuredWords} code={s.cpuBasis} />],
    [pc(l, "memoryBasis"), <Worded key="memory" l={l} words={measuredWords} code={s.memoryBasis} />],
    [pc(l, "granule"), secs(s.granule)],
    [pc(l, "capacityUnit"), <Worded key="unit" l={l} words={capacityUnitWords} code={s.capacityUnit} />],
    [pc(l, "quantum"), <span key="quantum"><Code l={l} v={s.quantum} />{" · "}<Worded l={l} words={roundingWords} code={s.rounding} /></span>],
    [pc(l, "sealAfter"), s.sealAfterHours ? pc(l, "sealAfterValue", { n: n(s.sealAfterHours) }) : vc(l, "notStated")],
    [pc(l, "status"), pc(l, s.provisional ? "provisional" : "confirmed")],
  ];
}

function Labels({ l, v }: { l: Locale; v: ProfileVersion }) {
  const labels = v.settings.labels;
  const heads: PKey[] = ["colAsset", "colCounter", "colQuantity", "colKind", "colUnit", "colRole", "colInterval", "colCollected"];
  return (
    <details className="vm-evidence" data-labels={labels.length}>
      <summary>{pc(l, "labels", { n: labels.length })}</summary>
      <div className="table-wrap"><table className="data-table row-list">
        <caption className="visually-hidden">{pc(l, "labels", { n: labels.length })}</caption>
        {cols([10, 24, 14, 12, 8, 16, 8, 8])}
        <thead><tr>{heads.map((k) => <th key={k} scope="col" className={k === "colInterval" ? "cell-num" : undefined}>{pc(l, k)}</th>)}</tr></thead>
        <tbody>{labels.map((x) => (
          <tr key={x.asset + x.name}>
            <td data-label={pc(l, "colAsset")}>{x.asset === "vm" ? vc(l, "kindVM") : x.asset === "host" ? vc(l, "kindHost") : <Code l={l} v={x.asset} />}</td>
            <th scope="row" data-label={pc(l, "colCounter")}><Code l={l} v={x.name} /></th>
            <td data-label={pc(l, "colQuantity")}><Worded l={l} words={quantityWords} code={x.quantity} values={{ unit: x.unit }} /></td>
            <td data-label={pc(l, "colKind")}><Worded l={l} words={kindWords} code={x.kind} /></td>
            <td data-label={pc(l, "colUnit")}><Code l={l} v={x.unit} />{x.sourceUnit && <span className="vm-secondary">{pc(l, "sourceUnit", { unit: x.sourceUnit })}</span>}</td>
            <td data-label={pc(l, "colRole")}><Worded l={l} words={roleWords} code={x.role} /></td>
            <td data-label={pc(l, "colInterval")} className="cell-num">{x.interval ? n(x.interval) : vc(l, "notStated")}</td>
            <td data-label={pc(l, "colCollected")}>{pc(l, x.collected ? "collectedYes" : "collectedNo")}</td>
          </tr>
        ))}</tbody>
      </table></div>
    </details>
  );
}

export function ProfilePanel({ l, profile }: { l: Locale; profile: Profile }) {
  const a = profile.active;
  return (
    <section className="vm-block" aria-labelledby="vm-profile-title" data-profile={a.version} data-item="B02:vm:profile">
      <h3 id="vm-profile-title">{pc(l, "profileTitle")}</h3>
      <Facts rows={[
        [pc(l, "version"), <span key="v"><bdi dir="ltr">{n(a.version)}</bdi>{a.settings.name && <span className="vm-secondary"><Code l={l} v={a.settings.name} /></span>}</span>],
        [pc(l, "state"), <Worded key="s" l={l} words={versionStateWords} code={a.state} />],
        [pc(l, "origin"), pc(l, a.installed ? "installed" : "approvedChange")],
        ...(a.installed ? [] : [[pc(l, "proposed"), <Who key="p" l={l} who={a.proposer} at={a.proposed} />], [pc(l, "approved"), <Who key="a" l={l} who={a.approver} at={a.decided} />]] as [string, ReactNode][]),
      ]} />
      {profile.pending && <p className="vm-notice" data-pending={profile.pending.version}>{pc(l, "pending", { n: n(profile.pending.version), who: profile.pending.proposer || vc(l, "notStated") })}</p>}
      <h4>{pc(l, "settings")}</h4>
      <Facts rows={settingsRows(l, a)} />
      <Labels l={l} v={a} />
      <h4 id="vm-zones-title">{pc(l, "zones")}</h4>
      {profile.zones.length === 0 ? <p data-zones="0">{pc(l, "zonesNone")}</p> : (
        <div className="table-wrap"><table className="data-table row-list" aria-labelledby="vm-zones-title" data-zones={profile.zones.length}>
          {cols([20, 22, 18, 20, 20])}
          <thead><tr>{(["colZone", "colFrom", "state", "colProposedBy", "colApprovedBy"] as PKey[]).map((k) => <th key={k} scope="col">{pc(l, k)}</th>)}</tr></thead>
          <tbody>{profile.zones.map((z) => (
            <tr key={z.number}>
              <th scope="row" data-label={pc(l, "colZone")}><Code l={l} v={z.zone} /></th>
              <td data-label={pc(l, "colFrom")}>{z.from ? <Stamp l={l} at={z.from} /> : vc(l, "notStated")}</td>
              <td data-label={pc(l, "state")}><Worded l={l} words={versionStateWords} code={z.state} /></td>
              <td data-label={pc(l, "colProposedBy")}><Who l={l} who={z.proposer} at={z.proposed} /></td>
              <td data-label={pc(l, "colApprovedBy")}><Who l={l} who={z.approver} at={z.decided} /></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
    </section>
  );
}

function ShareCell({ l, s }: { l: Locale; s: JournalShare }) {
  if (!s.percent) return <>{pc(l, "notSet")}</>;
  return <><bdi dir="ltr">{n(s.percent)}</bdi><span className="vm-secondary vm-bytes">{pc(l, "shareOf", { mib: mib(s.shareBytes) })}</span></>;
}

function StorageRow({ l, item, used, bound, share }: { l: Locale; item: PKey; used: ReactNode; bound: ReactNode; share: ReactNode }) {
  return (
    <tr data-row={item}>
      <th scope="row" data-label={pc(l, "colItem")}>{pc(l, item)}</th>
      <td data-label={pc(l, "colUsedMiB")} className="cell-num">{used}</td>
      <td data-label={pc(l, "colLimitMiB")} className="cell-num">{bound}</td>
      <td data-label={pc(l, "colShare")} className="cell-num">{share}</td>
    </tr>
  );
}

function CountRow({ l, item, used, bound }: { l: Locale; item: PKey; used: ReactNode; bound: ReactNode }) {
  return (
    <tr data-row={item}>
      <th scope="row" data-label={pc(l, "colItem")}>{pc(l, item)}</th>
      <td data-label={pc(l, "colUsed")} className="cell-num">{used}</td>
      <td data-label={pc(l, "colLimit")} className="cell-num">{bound}</td>
    </tr>
  );
}

export function CapacityPanel({ l, capacity: c }: { l: Locale; capacity: Capacity }) {
  const used = (bytes: number, measured: boolean) => (measured ? <Bytes l={l} bytes={bytes} /> : <>{pc(l, "notMeasured")}</>);
  const bound = (bytes: number) => <Bytes l={l} bytes={bytes} missing="notSet" />;
  const na = <>{pc(l, "notApplicable")}</>;
  const limit = (v: number) => (v ? n(v) : pc(l, "notSet"));
  return (
    <section className="vm-block" aria-labelledby="vm-capacity-title" data-capacity="" data-item="B02:vm:journal-capacity">
      <h3 id="vm-capacity-title" tabIndex={-1}>{pc(l, "capacityTitle")}</h3>
      <div className="table-wrap"><table className="data-table row-list vm-capacity">
        <caption>{pc(l, "storage")}</caption>
        {cols([34, 22, 22, 22])}
        <thead><tr><th scope="col">{pc(l, "colItem")}</th><th scope="col" className="cell-num">{pc(l, "colUsedMiB")}</th><th scope="col" className="cell-num">{pc(l, "colLimitMiB")}</th>
          <th scope="col" className="cell-num">{pc(l, "colShare")}</th></tr></thead>
        <tbody>
          <StorageRow l={l} item="vmJournal" used={used(c.journalBytes, c.journalMeasured)} bound={bound(c.journalBoundBytes)} share={na} />
          <StorageRow l={l} item="workspaceBudget" used={<>{pc(l, "notReported")}</>} bound={bound(c.workspaceBudgetBytes)} share={na} />
          <StorageRow l={l} item="energyJournal" used={used(c.energyUse.journalBytes, c.energyUse.journalMeasured)} bound={bound(c.energyUse.journalBoundBytes)} share={na} />
          <StorageRow l={l} item="intakeShare" used={na} bound={bound(c.intake.boundBytes)} share={<ShareCell l={l} s={c.intake} />} />
          <StorageRow l={l} item="connectorShare" used={na} bound={bound(c.connector.boundBytes)} share={<ShareCell l={l} s={c.connector} />} />
        </tbody>
      </table></div>
      <div className="table-wrap"><table className="data-table row-list vm-capacity">
        <caption>{pc(l, "counts")}</caption>
        {cols([34, 32, 34])}
        <thead><tr><th scope="col">{pc(l, "colItem")}</th><th scope="col" className="cell-num">{pc(l, "colUsed")}</th><th scope="col" className="cell-num">{pc(l, "colLimit")}</th></tr></thead>
        <tbody>
          <CountRow l={l} item="workspaces" used={<Count l={l} n={c.workspaces} />} bound={limit(c.workspaceCap)} />
          <CountRow l={l} item="heldReadings" used={<><Count l={l} n={c.heldReadings} />{c.heldReadingBytes > 0 && <span className="vm-secondary vm-bytes">{pc(l, "heldMemory", { mib: mib(c.heldReadingBytes), bytes: bytesText(c.heldReadingBytes) })}</span>}</>} bound={na} />
          <CountRow l={l} item="heldProposals" used={<Count l={l} n={c.heldProposals} />} bound={na} />
          <CountRow l={l} item="activeUses" used={<Count l={l} n={c.energyUse.activeUses} />}
            bound={c.energyUse.usesPerWorkspace ? <>{n(c.energyUse.usesPerWorkspace)}<span className="vm-secondary">{pc(l, "perWorkspace")}</span></> : pc(l, "notSet")} />
          <CountRow l={l} item="releasedUses" used={<Count l={l} n={c.energyUse.releasedUses} />} bound={na} />
          <CountRow l={l} item="quantityVMDays" used={na} bound={limit(c.quantityVMDays)} />
          <CountRow l={l} item="energyHostDays" used={na} bound={limit(c.energyHostDays)} />
        </tbody>
      </table></div>
      <h4>{pc(l, "year")}</h4>
      <p className="vm-secondary">{pc(l, "yearLead")}</p>
      <Facts rows={[
        [pc(l, "yearJournal"), <SizeFact key="j" l={l} bytes={c.sourceYearJournalBytes} />],
        [pc(l, "yearStatements"), <SizeFact key="s" l={l} bytes={c.statementBytes} />],
        [pc(l, "yearClaims"), <SizeFact key="c" l={l} bytes={c.claimMemoryBytes} />],
        [pc(l, "yearEnergy"), <SizeFact key="e" l={l} bytes={c.energyUse.sourceYearJournalBytes} />],
        [pc(l, "yearIntake"), <SizeFact key="i" l={l} bytes={c.intake.yearNeedBytes} />],
        [pc(l, "yearConnector"), <SizeFact key="k" l={l} bytes={c.connector.yearNeedBytes} />],
        [pc(l, "exhaustion"), c.exhaustionDays ? pc(l, "exhaustionDays", { n: n(c.exhaustionDays) }) : pc(l, "notEstimated")],
      ]} />
      {c.alert && (
        <div className="vm-notes" data-alert="">
          <h4>{pc(l, "full")}</h4>
          <p>{pc(l, "fullLead")}</p>
          <p className="vm-server-text"><bdi dir="ltr" lang="en">{c.alert}</bdi></p>
        </div>
      )}
    </section>
  );
}

export function CapacityTab({ l, reads }: { l: Locale; reads: VMReads }) {
  const profile = useRead<Profile>(() => reads.profile(), "profile");
  const capacity = useRead<Capacity>(() => reads.capacity(), "capacity");
  const again = useRef(false);
  useEffect(() => {
    if (capacity.read.state !== "ready" || !again.current) return;
    again.current = false;
    document.getElementById("vm-capacity-title")?.focus();
  }, [capacity.read.state]);
  const busy = capacity.read.state === "loading";
  return (
    <section className="vm-panel" aria-labelledby="vm-capacity-tab-title" data-panel="capacity" data-item="B02:vm:capacity">
      <h2 id="vm-capacity-tab-title">{vc(l, "capacity")}</h2>
      <p className="vm-lead">{vc(l, "leadCapacity")}</p>
      <ReadBody l={l} read={profile.read} list="listProfile" thing="thingProfile" onRetry={profile.reload}>{(p) => <ProfilePanel l={l} profile={p} />}</ReadBody>
      <ReadBody l={l} read={capacity.read} list="listCapacity" thing="thingJournal" onRetry={capacity.reload}>{(c) => <CapacityPanel l={l} capacity={c} />}</ReadBody>
      {capacity.read.state !== "error" && (
        <div className="vm-pager">
          <Button className="vm-button" blocked={busy} onClick={() => { if (!busy) { again.current = true; capacity.reload(); } }}>
            {pc(l, "readAgain")}
          </Button>
        </div>
      )}
    </section>
  );
}
