import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient } from "../../../../service/context";
import { useRead } from "../../../../shared/preservation/parts";
import { vmReads, type AssetDetail, type AssetPage, type Checkpoints, type Sources, type Usage, type Uses } from "./api";
import { vc } from "./copy";
import { previousUTCDay } from "./format";
import { chosenSource, failureOf, hashWith, idParam, itemsOf, shownTab, summaryOf, tabOf, tabsFor } from "./model";
import { Header, Loading, Problem, ReadBody, RightsLine, Shell, SummaryStrip, TabBar } from "./parts";
import { CollectionPanel } from "./Collection";
import { AssetFacts, AssetList, AssetPager, UsageForm, UsageResult } from "./Assets";
import { IntervalsTab } from "./IntervalCommands";
import { AttributionTab } from "./AttributionCommands";
import { StatementsTab } from "./StatementCommands";
import { CapacityTab } from "./Capacity";
import "../../../../shared/domain-screen-ui/work/screen.css";
import "../../../identity/pages/users/live.css";
import "../../../../service/service.css";
import "./vm.css";
import { Button } from "../../../../shared/controls/Button";

type Props = { locale: Locale; params: URLSearchParams; onState?: (state: string, items: string[]) => void };
type Reads = ReturnType<typeof vmReads>;
type Cursors = Record<"spans_after" | "placements_after" | "counters_after", string>;
const noCursors: Cursors = { spans_after: "", placements_after: "", counters_after: "" };

const focusId = (id: string) => { const e = document.getElementById(id); e?.focus(); e?.scrollIntoView({ block: "start" }); };

export default function VMHistory({ locale: l, params, onState }: Props) {
  const api = useAdminClient();
  const reads = useMemo(() => vmReads(api), [api]);
  const asked = tabOf(params);
  const wanted = idParam(params, "source"), asset = idParam(params, "asset"), host = idParam(params, "host");
  const sources = useRead(() => reads.sources(), "sources");
  const lastSources = useRef<Sources | null>(null);
  if (sources.read.state === "ready") lastSources.current = sources.read.data;
  const refreshing = sources.read.state === "loading" && !!lastSources.current;
  const list = sources.read.state === "ready" ? sources.read.data : refreshing ? lastSources.current : null;
  const source = list ? (wanted ? list.sources.find((s) => s.name === wanted) ?? null : chosenSource(list.sources, "")) : null;
  const name = source?.name ?? "";
  const tab = list ? shownTab(asked, list.rights) : asked;
  const checkpoints = useRead<Checkpoints | null>(() => (name ? reads.checkpoints(name) : Promise.resolve(null)), `cp:${name}`);
  const uses = useRead<Uses | null>(() => (name ? reads.uses() : Promise.resolve(null)), `uses:${name}`);
  useEffect(() => {
    onState?.(JSON.stringify({ tab, source: name, sources: sources.read.state, checkpoints: checkpoints.read.state }), itemsOf(tab));
  }, [tab, name, sources.read.state, checkpoints.read.state, onState]);
  const go = (changes: Record<string, string>) => { location.hash = hashWith(location.hash, changes); };
  const shell = (body: ReactNode) => <Shell l={l}>{body}</Shell>;
  const title = <h2 id="vm-title">{vc(l, "title")}</h2>;
  if (!list && sources.read.state === "loading") return shell(<>{title}<Loading l={l} list="listSources" /></>);
  if (sources.read.state === "error") return shell(<>{title}<Problem l={l} error={sources.read.error} thing="thingSource" onRetry={sources.reload} /></>);
  const data = list as Sources;
  if (data.sources.length === 0) return shell(<>{title}<RightsLine l={l} rights={data.rights} /><p className="vm-empty" data-state="empty">{vc(l, "noSources")}</p></>);
  if (!source) return shell(<>{title}<RightsLine l={l} rights={data.rights} /><Problem l={l} kind="notFound" thing="thingSource" onChooseSource={() => go({ source: "", asset: "" })} /></>);
  const summary = summaryOf(source, checkpoints.read.state === "ready" ? checkpoints.read.data : null, uses.read.state === "ready" ? uses.read.data : null);
  return shell(
    <>
      <Header l={l} sources={data} source={source} onSource={(s) => go({ source: s, asset: "" })} />
      {name==="synthetic-vcenter:demo" && <div className="vm-sample"><span>{vc(l,"sampleHistory")}</span>
        {tab!=="assets" && <Button onClick={()=>go({view:"assets",asset:""})}>{vc(l,"sampleAssets")} ({source.assets})</Button>}
      </div>}
      <RightsLine l={l} rights={data.rights} />
      <div className="vm-summary-slot">{checkpoints.read.state === "loading" || uses.read.state === "loading" ? <Loading l={l} list="listSummary" /> : <SummaryStrip l={l} summary={summary} />}</div>
      <TabBar l={l} shown={tabsFor(data.rights)} current={tab} />
      {tab === "capacity" ? <CapacityTab l={l} reads={reads} />
        : tab === "collection" ? (
          <ReadBody l={l} read={checkpoints.read} list="listStreams" thing="thingSource" onRetry={checkpoints.reload} onChooseSource={() => go({ source: "" })}>
            {(c) => (c ? <CollectionPanel l={l} data={c} /> : null)}
          </ReadBody>
        ) : tab === "statements" ? (
          <StatementsTab key={name} l={l} reads={reads} source={name} zone={data.billingZone} rights={data.rights} onChanged={sources.reload} onChooseSource={() => go({ source: "" })} />
        ) : tab === "attribution" ? (
          <AttributionTab key={name} l={l} reads={reads} source={name} zone={data.billingZone} rights={data.rights} host={host} onChanged={() => { sources.reload(); uses.reload(); }}
            onChooseSource={() => go({ source: "", host: "" })} />
        ) : tab === "intervals" ? (
          <IntervalsTab key={name} l={l} reads={reads} source={name} zone={data.billingZone} rights={data.rights} asset={asset} onAsset={(id) => go({ asset: id })} onChanged={sources.reload}
            onChooseSource={() => go({ source: "", asset: "" })} />
        ) : <AssetsTab key={name} l={l} reads={reads} source={name} synthetic={source.synthetic} asset={asset} onSelect={(id) => go({ asset: id })} onChooseSource={() => go({ source: "", asset: "" })} />}
    </>,
  );
}

function AssetsTab({ l, reads, source, synthetic, asset, onSelect, onChooseSource }: {
  l: Locale; reads: Reads; source: string; synthetic: boolean; asset: string; onSelect: (id: string) => void; onChooseSource: () => void;
}) {
  const [after, setAfter] = useState("");
  const page = useRead<AssetPage>(() => reads.assets(source, after), `assets:${source}:${after}`);
  const known = useRef<{ page: AssetPage; after: string } | null>(null);
  if (page.read.state === "ready") known.current = { page: page.read.data, after };
  const moved = useRef<"" | "page" | "back">("");
  const left = useRef("");
  useEffect(() => {
    if (asset) { left.current = asset; return; }
    if (left.current) { moved.current = "back"; }
  }, [asset]);
  useEffect(() => {
    if (page.read.state !== "ready" || asset || !moved.current) return;
    const row = moved.current === "back" ? document.querySelector<HTMLElement>(`[data-asset-button="${CSS.escape(left.current)}"]`) : null;
    moved.current = "";
    left.current = "";
    if (row) row.focus();
    else focusId("vm-assets-count");
  }, [page.read.state, asset]);
  const turn = (to: string) => { moved.current = "page"; setAfter(to); };
  const last = known.current?.page.assets.at(-1)?.id ?? "";
  return (
    <section className="vm-panel" aria-labelledby="vm-assets-title" data-panel="assets" data-item="B02:vm:assets">
      <h2 id="vm-assets-title">{vc(l, "assets")}</h2>
      <p className="vm-lead">{vc(l, "leadAssets")}</p>
      <div className="vm-split" data-open={asset ? "" : undefined}>
        <div className="vm-list">
          <ReadBody l={l} read={page.read} list="listAssets" thing="thingSource" onRetry={page.reload} onChooseSource={onChooseSource}>
            {(p) => <AssetList l={l} page={p} after={after} selected={asset} onSelect={onSelect} />}
          </ReadBody>
          <AssetPager l={l} after={known.current?.after ?? ""} more={!!known.current?.page.more} busy={page.read.state === "loading"} onFirst={() => turn("")} onNext={() => turn(last)} />
          {!asset && <p className="vm-secondary">{vc(l, "choose")}</p>}
        </div>
        {asset && <AssetPane key={asset} l={l} reads={reads} source={source} synthetic={synthetic} asset={asset} onBack={() => onSelect("")} />}
      </div>
    </section>
  );
}

function AssetPane({ l, reads, source, synthetic, asset, onBack }: { l: Locale; reads: Reads; source: string; synthetic: boolean; asset: string; onBack: () => void }) {
  const [cursors, setCursors] = useState<Cursors>(noCursors);
  const [period, setPeriod] = useState(() => previousUTCDay(new Date()));
  const detail = useRead<AssetDetail>(() => reads.asset(source, asset, cursors), `asset:${source}:${asset}:${JSON.stringify(cursors)}`);
  const usage = useRead<Usage>(() => reads.usage(source, asset, period.from, period.to), `usage:${source}:${asset}:${period.from}:${period.to}`);
  const focused = useRef(false);
  useEffect(() => {
    if (detail.read.state !== "ready" || focused.current) return;
    focused.current = true;
    focusId("vm-asset-title");
  }, [detail.read.state]);
  const refused = usage.read.state === "error" && failureOf(usage.read.error) === "rejected";
  return (
    <div className="vm-pane">
      <Button className="vm-button vm-back" onClick={onBack}>{vc(l, "back")}</Button>
      <h3 id="vm-asset-title" tabIndex={-1}><bdi dir="ltr" className="vm-code">{asset}</bdi></h3>
      <ReadBody l={l} read={detail.read} list="listAsset" thing="thingAsset" onRetry={detail.reload}>
        {(d) => (
          <AssetFacts l={l} source={source} detail={d} onMore={(k, v) => setCursors({ ...noCursors, [k]: v })}
            usage={<>
              <UsageForm l={l} from={period.from} to={period.to} onShow={(from, to) => setPeriod({ from, to })} />
              {refused ? <p className="service-field-error" role="alert">{vc(l, "periodRefused")}</p>
                : <ReadBody l={l} read={usage.read} list="listUsage" thing="thingAsset" onRetry={usage.reload}>{(u) => <UsageResult l={l} usage={u} synthetic={synthetic} />}</ReadBody>}
            </>} />
        )}
      </ReadBody>
    </div>
  );
}
