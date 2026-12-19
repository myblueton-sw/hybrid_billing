import { useCallback, useEffect, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { Reader } from "./runs-api";
import type { Explanation } from "./explain-api";
import { monthHref } from "./runs-model";
import { x } from "./explain-copy";
import { MoneyLines, Ltr, RowBadge } from "./RunParts";
import { ChargeExplanation } from "./ChargeExplanation";
import { PageHeader } from "../../../../shared/page-header/PageHeader";

export function ChargeDetail({ l, reader, period, contract, query, exact, names, onReview, tools }: {
  l: Locale; reader: Reader; period: string; contract: string; query: URLSearchParams; exact: boolean; names: ReadonlyMap<string, string>; onReview: (review: string) => void; tools?: ReactNode;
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
      <div className="statement-head">
        <div>
          <PageHeader
            l={l}
            crumbs={[
              { label: x(l, "crumbBilling") },
              { label: x(l, "crumbRuns"), href: monthHref("", query) },
              { label: period, href: monthHref(period, query, { row: contract }) },
              { label: x(l, "short") },
            ]}
            title={<bdi className="b08x-customer">{name}</bdi>}
          />
          <div className="b08x-page-meta">
            <Ltr v={period} />
            {data && <RowBadge l={l} status={data.top.status} />}
            {data?.top.name && data.top.name !== name && <span className="b08r-muted">{x(l, "contract")} · <bdi>{data.top.name}</bdi></span>}
          </div>
        </div>
        {data && !data.withheld && data.lines && <div className="b08x-charge-total">
          <h2>{x(l, "calculatedCharge")}</h2>
          <MoneyLines l={l} money={data.top.charge} exact={exact} />
          {tools}
        </div>}
        {data?.withheld && tools}
      </div>
      <ChargeExplanation l={l} reader={reader} period={period} contract={contract} exact={exact} lang={lang} onLoaded={loaded} />
    </div>
  );
}
