import type { DocumentBinding } from "./documents/use-documents";
import type { DecisionBinding } from "./use-decision";
import type { BulkBinding } from "./use-bulk";
import { useEffect, useRef } from "react";
import type { Locale } from "../../../../shared/types";
import type { ApprovalRecord, Data } from "./contract";
import { t } from "./copy";
import ResultCard, { SyntheticNotice } from "./ResultCard";
import { Button } from "../../../../shared/controls/Button";
import { lc } from "../../../../shared/list/list-copy";
import { FullTable } from "./FullTable";
import { RequestTable } from "./RequestTable";
import { BulkBar, BulkConfirm, BulkProgress, customerText } from "./BulkApprove";
import { BlockerLine, ExplainPane, FourEyesLine } from "./ExplainPane";
import { bulkCandidate, bulkSplit, fourEyesOf, ownRows } from "./inbox-model";
import { ix } from "./inbox-copy";

export type Picking = { picked: ReadonlySet<string>; set: (ids: ReadonlySet<string>) => void };

export default function Inbox({
  locale: l,
  data: d,
  selected,
  select,
  page,
  decision,
  documents,
  refresh,
  bulk,
  picking,
  view,
  wide,
  lang,
}: {
  decision: DecisionBinding;
  documents: DocumentBinding;
  refresh: () => void;
  locale: Locale;
  data: Data;
  selected: ApprovalRecord | undefined;
  select: (id: string | null) => void;
  page: (c: string | null) => void;
  bulk: BulkBinding;
  picking: Picking;
  view: string;
  wide: boolean;
  lang: string;
}) {
  const root = useRef<HTMLDivElement>(null),
    last = useRef<string | null>(null);
  useEffect(() => {
    if (selected && selected.id !== last.current) {
      [...root.current!.querySelectorAll<HTMLElement>("[data-b09-detail-heading]")].find((e) => e.getClientRects().length)?.focus();
    } else if (!selected && last.current) {
      const id = last.current;
      requestAnimationFrame(() =>
        [...(root.current?.querySelectorAll<HTMLButtonElement>("[data-b09-record]") ?? [])]
          .find((e) => e.dataset.b09Record === id && e.getClientRects().length)
          ?.focus(),
      );
    }
    last.current = selected?.id ?? null;
  }, [selected?.id]);
  const actor = d.actor.id;
  const capability = decision.capability;
  const bulkOn = view === "pending" && capability && bulk.available;
  const eligible = bulkOn ? d.records.filter((r) => bulkCandidate(r) && fourEyesOf(r, actor, capability).can) : [];
  const own = bulkOn ? ownRows(d.records, actor) : [];
  const pickedHere = d.records.filter((r) => picking.picked.has(r.id)).length;
  const running = bulk.state.phase === "running";
  const requestTitle = t(l, "Approval requests", "승인 요청", "طلبات الاعتماد");
  const counts = d.total === null ? (
    <><span>{t(l, "Total count unconfirmed", "전체 건수 미확인", "العدد الإجمالي غير مؤكد")}</span><span>{lc.onPage(l, d.records.length)}</span></>
  ) : (
    <span className="b09-count">
      {t(l, `Showing ${d.records.length} of ${d.total}`, `${d.total}건 중 ${d.records.length}건 표시`, `عرض ${d.records.length} من أصل ${d.total}`)}
    </span>
  );
  const pageStatus = (
    <p className="b09-meta b09-page-status" role="status">
      {counts}
      <span>{t(l, "Read as", "조회 사용자", "القراءة بصفة")}{" "}<bdi dir="ltr">{d.actor.label}</bdi></span>
    </p>
  );
  return (
    <div ref={root}>
      <SyntheticNotice locale={l} />
      <BulkConfirm l={l} bulk={bulk} />
      <BulkProgress l={l} bulk={bulk} refresh={refresh} />
      {!d.records.length ? (
        <section className="b09-empty">
          {pageStatus}
          <h2>{t(l, "No matching requests in this read", "현재 조회 결과에 일치하는 요청 없음", "لا طلبات مطابقة في هذه القراءة")}</h2>
          <p>{t(l, "This is the validated empty result for this view and filter, not an unconnected service.", "현재 보기·필터의 검증된 빈 응답입니다. 서비스 미연결 상태와는 다릅니다.", "هذه نتيجة فارغة متحقق منها لهذا العرض والمرشّح، وليست خدمة غير متصلة.")}</p>
        </section>
      ) : (
        <div className={`b09-workspace ${selected ? "has-detail" : ""}`}>
          <section className="b09-inbox">
            <h2>{requestTitle}</h2>
            {pageStatus}
            {bulkOn && (
              <BulkBar l={l} count={pickedHere} leftOut={own.length} blocked={running || bulk.state.phase === "confirm"}
                onApprove={() => bulk.open(bulkSplit(d.records, picking.picked, actor, capability))} onClear={() => picking.set(new Set())} />
            )}
            {!selected && <p className="b09-meta">{t(l, "Select a request to inspect its target, source amounts and evidence.", "요청을 선택하면 대상·원천 금액·근거를 확인할 수 있습니다.", "اختر طلباً لفحص هدفه ومبالغ المصدر وأدلته.")}</p>}
            <RequestTable l={l} records={d.records} selected={selected} select={select} actor={actor} capability={capability} picking={bulkOn ? picking : undefined} eligible={eligible} locked={running} compact={!!selected && wide} />
          </section>
          {selected && (
            <aside className="b09-desktop-detail">
              <p className="b09-back"><Button variant="ghost" size="compact" onClick={() => select(null)}>{ix(l, "backToList")}</Button></p>
              <ResultCard
                locale={l}
                decision={decision}
                documents={documents}
                refresh={refresh}
                surface="desktop"
                data={d}
                record={selected}
                close={() => select(null)}
                title={customerText(l, selected)}
                lead={<><FourEyesLine l={l} record={selected} actor={actor} capability={capability} /><BlockerLine l={l} record={selected} /></>}
                after={<ExplainPane l={l} record={selected} wide={wide} lang={lang} />}
              />
            </aside>
          )}
        </div>
      )}
      {(d.cursor !== null || d.next_cursor !== null) && <div className="b09-pager list-pager">
        <div className="list-pager-size">{counts}</div>
        <nav className="list-pager-nav" aria-label={lc.pages(l, requestTitle)}>
          <Button id="b09-first" blocked={d.cursor === null} onClick={() => page(null)} reasonId="b09-first-reason">{t(l, "First page", "처음으로", "الصفحة الأولى")}</Button>
          {d.cursor === null && <span id="b09-first-reason" className="visually-hidden">{lc.atFirst(l)}</span>}
          <Button id="b09-next" blocked={d.next_cursor === null} onClick={() => d.next_cursor !== null && page(d.next_cursor)} reasonId="b09-next-reason">{t(l, "Next page", "다음 페이지", "الصفحة التالية")}</Button>
          {d.next_cursor === null && <span id="b09-next-reason" className="visually-hidden">{lc.noNext(l)}</span>}
        </nav>
      </div>}
      <FullTable l={l} d={d} selected={selected} select={select} />
    </div>
  );
}
