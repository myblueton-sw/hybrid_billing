import { useCallback, useEffect, useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { Reader } from "./runs-api";
import type { Explanation } from "./explain-api";
import { monthHref } from "./runs-model";
import { x, xRaw } from "./explain-copy";
import { c } from "./runs-copy";
import { Fill, Id, Ltr, RowBadge } from "./RunParts";
import { ChargeExplanation } from "./ChargeExplanation";

export function ChargeDetail({ l, reader, period, contract, query, exact, names, onReview }: {
  l: Locale; reader: Reader; period: string; contract: string; query: URLSearchParams; exact: boolean; names: ReadonlyMap<string, string>; onReview: (review: string) => void;
}) {
  const [data, setData] = useState<Explanation | null>(null);
  const [settled, setSettled] = useState(false);
  const lang = query.get("lang") ?? "";
  useEffect(() => { setData(null); setSettled(false); }, [period, contract]);
  const loaded = useCallback((d: Explanation | null) => { setData(d); setSettled(true); }, []);
  useEffect(() => {
    onReview(JSON.stringify({ phase: "charge-explanation", period, contract, status: settled ? (data ? "loaded" : "problem") : "loading", withheld: data?.withheld ?? null,
      layers: data?.layers.length ?? 0, lines: data?.lines?.totals.listed ?? null, notCharged: data?.notCharged.map((a) => [a.account, a.reason]) ?? [] }));
  }, [onReview, period, contract, data, settled]);
  const name = (data && ((data.top.customer && names.get(data.top.customer)) || data.top.name)) || contract;
  return (
    <div className="b08r-month b08x-page">
      <div className="b08r-month-head">
        <p><a href={monthHref(period, query, { row: contract })}><Fill text={c.backToMonth(l)} values={{ period: <Ltr v={period} /> }} /></a></p>
        <div className="b08r-title-row">
          <h2 id="b08x-title"><Fill text={xRaw(l, "title")} values={{ name: <span dir="auto">{name}</span> }} /></h2>
          {data && <RowBadge l={l} status={data.top.status} />}
        </div>
        <p className="b08r-muted"><Ltr v={period} /> · <Id v={contract} /></p>
      </div>
      <ChargeExplanation l={l} reader={reader} period={period} contract={contract} exact={exact} lang={lang} onLoaded={loaded} />
    </div>
  );
}
