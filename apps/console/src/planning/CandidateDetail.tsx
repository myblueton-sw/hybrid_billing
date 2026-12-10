import { local } from "./copy";
import { field, valueText } from "./fields";
import type { Locale } from "../shared/types";
import type { CandidateRow } from "./CandidateTable";
import { Dialog } from "../shared/dialog/Dialog";
import { Button } from "../shared/controls/Button";
export default function CandidateDetail({
  row,
  keys,
  locale: l,
  onClose,
}: {
  row: CandidateRow;
  keys: string[];
  locale: Locale;
  onClose: () => void;
}) {
  return (
    <Dialog
      l={l}
      className="planning-detail"
      size="side"
      titleId="planning-detail-title"
      title={<bdi>{row.id}</bdi>}
      onClose={onClose}
      headerEnd={
        <Button autoFocus onClick={onClose}>
          {local(l, ["닫기", "Close", "إغلاق"])}
        </Button>
      }
    >
      <p>
        {local(l, [
          "합성 데이터 상세 · 실제 서비스 미연결",
          "Synthetic detail · service not connected",
          "تفاصيل تجريبية · الخدمة غير متصلة",
        ])}
      </p>
      <dl>
        {[...new Set(keys)].map((k) => (
          <div key={k}>
            <dt>{field(l, k)}</dt>
            <dd>
              <bdi>
                {valueText(
                  l,
                  k === "id" ? row.id : (row.values[k] ?? "unconfigured"),
                )}
              </bdi>
            </dd>
          </div>
        ))}
      </dl>
      <section>
        <h3>
          {local(l, ["근거·개정", "Evidence and revision", "الدليل والمراجعة"])}
        </h3>
        <p>
          <bdi>
            {row.values.evidence ?? `${row.id}:EVIDENCE`} ·{" "}
            {row.values.revision ?? "r1"}
          </bdi>
        </p>
        <p>
          {local(l, [
            "예제 참조입니다. 원문 조회·승인·전달 서비스는 연결되지 않았습니다.",
            "Example reference. Original retrieval, approval and delivery services are not connected.",
            "مرجع تجريبي. خدمات الأصل والموافقة والتسليم غير متصلة.",
          ])}
        </p>
      </section>
    </Dialog>
  );
}
