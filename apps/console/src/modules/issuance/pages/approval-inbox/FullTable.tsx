import type { Locale } from "../../../../shared/types";
import type { ApprovalRecord, Data } from "./contract";
import { t, kindLabel, statusLabel, unknown } from "./copy";
import { SourceValue } from "./ResultCard";
import { Button } from "../../../../shared/controls/Button";

export function FullTable({ l, d, selected, select }: { l: Locale; d: Data; selected: ApprovalRecord | undefined; select: (id: string | null) => void }) {
  return (
    <>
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
    </>
  );
}
