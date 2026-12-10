import type { DocumentBinding } from "./documents/use-documents";
import type { DecisionBinding } from "./use-decision";
import { useEffect, useRef, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { ApprovalRecord, Data } from "./contract";
import { t, kindLabel, statusLabel, unknown } from "./copy";
import ResultCard, { SyntheticNotice, SourceValue } from "./ResultCard";
import { Button } from "../../../../shared/controls/Button";
import { lc } from "../../../../shared/list/list-copy";
export default function Inbox({
  locale: l,
  data: d,
  selected,
  select,
  page,
  decision,
  documents,
  refresh,
}: {
  decision: DecisionBinding;
  documents: DocumentBinding;
  refresh: () => void;
  locale: Locale;
  data: Data;
  selected: ApprovalRecord | undefined;
  select: (id: string | null) => void;
  page: (c: string | null) => void;
}) {
  const root = useRef<HTMLDivElement>(null),
    last = useRef<string | null>(null);
  useEffect(() => {
    if (selected && selected.id !== last.current) {
      [
        ...root.current!.querySelectorAll<HTMLElement>(
          "[data-b09-detail-heading]",
        ),
      ]
        .find((e) => e.getClientRects().length)
        ?.focus();
    } else if (!selected && last.current) {
      const id = last.current;
      requestAnimationFrame(() =>
        [
          ...(root.current?.querySelectorAll<HTMLButtonElement>(
            "[data-b09-record]",
          ) ?? []),
        ]
          .find((e) => e.dataset.b09Record === id && e.getClientRects().length)
          ?.focus(),
      );
    }
    last.current = selected?.id ?? null;
  }, [selected?.id]);
  const pageStatus = (
    <p className="b09-meta b09-page-status" role="status">
      <span>
        {d.total === null ? (
          t(
            l,
            "Total count unconfirmed",
            "전체 건수 미확인",
            "العدد الإجمالي غير مؤكد",
          )
        ) : (
          <>
            {t(l, "Exact request count", "전체 건수", "العدد الدقيق للطلبات")}{" "}
            <bdi className="b09-count" dir="ltr">
              {d.total}
            </bdi>
          </>
        )}
      </span>
      <span>
        {t(l, "This page", "현재 페이지", "هذه الصفحة")}{" "}
        <bdi className="b09-count" dir="ltr">
          {d.records.length}
        </bdi>
      </span>
      <span>
        {t(
          l,
          "Read as sample user",
          "조회 사용자(예제)",
          "القراءة بصفة مستخدم تجريبي",
        )}{" "}
        <bdi dir="ltr">{d.actor.label}</bdi>
      </span>
    </p>
  );
  return (
    <div ref={root}>
      <SyntheticNotice locale={l} />
      {!d.records.length ? (
        <section className="b09-empty">
          {pageStatus}
          <h2>
            {t(
              l,
              "No matching requests in this read",
              "현재 조회 결과에 일치하는 요청 없음",
              "لا طلبات مطابقة في هذه القراءة",
            )}
          </h2>
          <p>
            {t(
              l,
              "This is the validated empty result for this view and filter, not an unconnected service.",
              "현재 보기·필터의 검증된 빈 응답입니다. 서비스 미연결 상태와는 다릅니다.",
              "هذه نتيجة فارغة متحقق منها لهذا العرض والمرشّح، وليست خدمة غير متصلة.",
            )}
          </p>
        </section>
      ) : (
        <div className={`b09-workspace ${selected ? "has-detail" : ""}`}>
          <section className="b09-inbox">
            <h2>{t(l, "Approval requests", "승인 요청", "طلبات الاعتماد")}</h2>
            {pageStatus}
            {!selected && (
              <p className="b09-meta">
                {t(
                  l,
                  "Select a request to inspect its target, source amounts and evidence.",
                  "요청을 선택하면 대상·원천 금액·근거를 확인할 수 있습니다.",
                  "اختر طلباً لفحص هدفه ومبالغ المصدر وأدلته.",
                )}
              </p>
            )}
            <div className="b09-request-scroll">
              <table className="b09-request-table">
                <thead>
                  <tr>
                    <th scope="col">{t(l, "Target", "대상", "الهدف")}</th>
                    <th scope="col">{t(l, "Approval type", "승인 유형", "نوع الاعتماد")}</th>
                    <th scope="col">{t(l, "Period", "기간", "الفترة")}</th>
                    <th scope="col">{t(l, "Request reference", "요청 참조", "مرجع الطلب")}</th>
                    <th scope="col">{t(l, "Source status", "원천 상태", "حالة المصدر")}</th>
                  </tr>
                </thead>
                <tbody>
                  {d.records.map((r) => (
                    <InboxRow
                      key={r.id}
                      l={l}
                      r={r}
                      selected={selected?.id === r.id}
                      select={select}
                      detail={
                        <ResultCard
                          locale={l}
                          decision={decision} documents={documents}
                          refresh={refresh}
                          surface="mobile"
                          data={d}
                          record={r}
                          close={() => select(null)}
                        />
                      }
                    />
                  ))}
                </tbody>
              </table>
            </div>
          </section>
          {selected && (
            <aside className="b09-desktop-detail">
              <ResultCard
                locale={l}
                decision={decision} documents={documents}
                refresh={refresh}
                surface="desktop"
                data={d}
                record={selected}
                close={() => select(null)}
              />
            </aside>
          )}
        </div>
      )}
      <div className="b09-pager">
        <Button
          id="b09-first"
          blocked={d.cursor === null}
          onClick={() => page(null)}
          reasonId="b09-first-reason"
        >
          {t(l, "First page", "처음으로", "الصفحة الأولى")}
        </Button>
        {(d.cursor === null) && <span id="b09-first-reason" className="visually-hidden">{lc.atFirst(l)}</span>}
        <Button
          id="b09-next"
          blocked={d.next_cursor === null}
          onClick={() => d.next_cursor !== null && page(d.next_cursor)}
          reasonId="b09-next-reason"
        >
          {t(l, "Next page", "다음 페이지", "الصفحة التالية")}
        </Button>
        {(d.next_cursor === null) && <span id="b09-next-reason" className="visually-hidden">{lc.noNext(l)}</span>}
      </div>
      {d.records.length > 0 && (
        <details className="b09-full-table">
          <summary>
            {t(
              l,
              "Show full-column table",
              "전체 열 표 보기",
              "عرض جدول جميع الأعمدة",
            )}{" "}
            <bdi className="b09-count" dir="ltr">
              ({d.records.length})
            </bdi>
          </summary>
          <div
            className="table-wrap b09-table-region"
            role="region"
            tabIndex={0}
            aria-label={t(
              l,
              "Approval request evidence table",
              "승인 요청 근거 표",
              "جدول أدلة طلبات الاعتماد",
            )}
          >
            <table className="data-table">
              <colgroup>
                <col className="col-id" />
                <col className="col-state" />
                <col className="col-name" />
                <col className="col-name" />
                <col className="col-date" />
                <col className="col-state" />
                <col className="col-name" />
                <col className="col-date" />
                <col className="col-state" />
              </colgroup>
              <caption>
                {t(
                  l,
                  "Current-page request evidence. No amounts are flattened across currencies or bases.",
                  "현재 페이지 요청 근거입니다. 다른 통화·금액 기준을 하나의 금액으로 합치지 않습니다.",
                  "أدلة طلبات الصفحة الحالية. لا تُدمج العملات أو الأسس المختلفة في مبلغ واحد.",
                )}
              </caption>
              <thead>
                <tr>
                  {[
                    t(l, "Request reference", "요청 참조", "مرجع الطلب"),
                    t(l, "Approval type", "승인 유형", "نوع الاعتماد"),
                    t(l, "Target", "대상", "الهدف"),
                    t(l, "Entity / customer", "법인 / 고객", "الكيان / العميل"),
                    t(l, "Period", "기간", "الفترة"),
                    t(l, "Source status", "원천 상태", "حالة المصدر"),
                    t(
                      l,
                      "Author / decision actor",
                      "작성자 / 결정자",
                      "المؤلف / صاحب القرار",
                    ),
                    t(
                      l,
                      "Updated / deadline",
                      "갱신 / 기한",
                      "التحديث / الموعد",
                    ),
                    t(l, "Details", "상세", "التفاصيل"),
                  ].map((label) => (
                    <th scope="col" key={label}>
                      {label}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {d.records.map((r) => (
                  <tr key={r.id}>
                    <th scope="row">
                      <bdi dir="ltr">{r.id}</bdi>
                    </th>
                    <td>{kindLabel(l, r.kind)}</td>
                    <td>
                      <bdi dir="auto">{r.target.label}</bdi>
                    </td>
                    <td>
                      <SourceValue locale={l} value={r.target.entity} />
                      <br />
                      <SourceValue locale={l} value={r.target.customer} />
                    </td>
                    <td>
                      <SourceValue locale={l} value={r.target.period} />
                    </td>
                    <td>{statusLabel(l, r.status)}</td>
                    <td>
                      <bdi dir="auto">{r.author?.label ?? unknown(l)}</bdi>
                      <br />
                      <bdi dir="auto">{r.approver?.label ?? unknown(l)}</bdi>
                    </td>
                    <td>
                      <bdi dir="ltr">{r.updated_at}</bdi>
                      <br />
                      <SourceValue locale={l} value={r.deadline} />
                    </td>
                    <td>
                      <Button
                        data-b09-record={r.id}
                        onClick={() => select(r.id)}
                        aria-expanded={selected?.id === r.id}
                      >
                        {t(l, "Inspect request", "요청 근거 보기", "فحص الطلب")}
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </div>
  );
}

function InboxRow({
  l,
  r,
  selected,
  select,
  detail,
}: {
  l: Locale;
  r: ApprovalRecord;
  selected: boolean;
  select: (id: string | null) => void;
  detail: ReactNode;
}) {
  return (
    <>
      <tr aria-current={selected ? "true" : undefined}>
        <th scope="row">
          <Button
            variant="ghost"
            type="button"
            className={selected ? "selected" : ""}
            data-b09-record={r.id}
            aria-expanded={selected}
            onClick={() => select(selected ? null : r.id)}
            aria-label={t(
              l,
              `Inspect request ${r.id} ${r.target.label}`,
              `요청 ${r.id} ${r.target.label} 근거 보기`,
              `فحص الطلب ${r.id} ${r.target.label}`,
            )}
          >
            <bdi dir="auto">{r.target.label}</bdi>
          </Button>
        </th>
        <td data-label={t(l, "Approval type", "승인 유형", "نوع الاعتماد")}>{kindLabel(l, r.kind)}</td>
        <td data-label={t(l, "Period", "기간", "الفترة")}>{r.target.period ?? unknown(l)}</td>
        <td data-label={t(l, "Request reference", "요청 참조", "مرجع الطلب")}>
          <bdi dir="ltr">{r.id}</bdi>
        </td>
        <td data-label={t(l, "Source status", "원천 상태", "حالة المصدر")}>{statusLabel(l, r.status)}</td>
      </tr>
      {selected && (
        <tr className="b09-mobile-detail">
          <td colSpan={5}>{detail}</td>
        </tr>
      )}
    </>
  );
}
