import { useState } from "react";
import type { Locale } from "../shared/types";
import { text } from "../shared/copy";
import { Button } from "../shared/controls/Button";
import { focusAccess } from "./focus-access";

type Service = {
  ID: string;
  Name: string;
  Grant: string;
  Guide: string;
  Account: string;
  Route: string;
  Status: string;
  Received: number;
  Rows: number;
  Version: string;
};
const names: Record<string, string> = {
  azure: "Azure",
  atlas: "MongoDB",
  ovh: "OVHCloud",
  redis: "Redis",
};
const reader: Record<string, string> = {
  cloudflare: "POST /accounts/{id}/billable/usage",
  coreweave: "GET /v1/billing/focus",
  grafana: "GET /api/orgs/{org}/focus",
  ibm: "GET /v1/focus-reports",
  magalu: "GET /consumption/usage",
  vercel: "GET /v1/billing/charges",
  atlas: "Atlas · FOCUS CSV",
  pinecone: "Admin API · ZIP",
  redis: "POST /cost-report",
  aws: "Data Exports → S3",
  azure: "Cost Management → Blob Storage",
  oci: "FOCUS Reports → Object Storage",
  alibaba: "Bill Subscription → OSS",
  huawei: "Cost Center → OBS",
  nebius: "Periodic Export → Object Storage",
  ovh: "/finops/bucketExport → S3",
  stackit: "Cost Management → Object Storage",
  tencent: "Bill Storage → COS",
  gcp: "BigQuery · FOCUS",
  snowflake: "SNOWFLAKE.BILLING.FOCUS_COST_USAGE_V1_3",
  databricks: "Unity Catalog → SQL Warehouse",
};
export function DemoAccess({
  l,
  source: x,
  busy,
  change,
}: {
  l: Locale;
  source: Service;
  busy: boolean;
  change: (action: string, id: string) => void;
}) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const profiles = focusAccess(l);
  const profile = profiles[(names[x.ID] ?? x.Name) as keyof typeof profiles];
  const [scenario, setScenario] = useState("connect");
  const access: Record<string, string> = {
    aws: t(
      "Use an IAM role that the collector can assume. Allow listing and reading the export prefix and decryption if required.",
      "수집기가 맡을 수 있는 IAM 역할에 내보내기 경로 목록 조회와 파일 읽기를 허용하세요. 암호화된 파일은 복호화 권한도 확인하세요.",
      "استخدم دور IAM يمكن للجامع تولّيه لسرد ملفات التصدير وقراءتها وفك التشفير عند الحاجة.",
    ),
    magalu: t(
      "Authorize a billing API key for tally-consumption-api.",
      "청구 API 키에 tally-consumption-api 접근을 허용하세요.",
      "امنح مفتاح الفوترة صلاحية tally-consumption-api.",
    ),
    atlas: t(
      "Grant the Atlas service account Organization Billing Viewer. Confirm the invoice for the organization.",
      "Atlas 서비스 계정에 Organization Billing Viewer를 부여하고 조직의 청구서를 확인하세요.",
      "امنح حساب الخدمة دور Organization Billing Viewer وتحقق من فاتورة المؤسسة.",
    ),
    pinecone: t(
      "Enterprise requires a service account with export access. Standard uses a manual download.",
      "Enterprise 서비스 계정에 내보내기 권한을 주세요. Standard는 직접 다운로드합니다.",
      "تتطلب Enterprise حساب خدمة بإذن التصدير. التنزيل يدوي في Standard.",
    ),
    redis: t(
      "Use the account key and user key of a Viewer or billing administrator.",
      "계정 키와 Viewer 또는 청구 관리자 사용자의 키가 모두 필요합니다.",
      "استخدم مفتاح الحساب ومفتاح المستخدم للقارئ أو مسؤول الفوترة.",
    ),
    azure: t(
      "Select the Entra tenant. Schedule FOCUS export for an eligible subscription and grant the reader Storage Blob Data Reader.",
      "Entra 테넌트에서 지원되는 구독의 FOCUS 내보내기를 예약하고 수집기에 Storage Blob Data Reader를 주세요.",
      "جدول تصدير FOCUS لاشتراك مؤهل في مستأجر Entra وامنح القارئ دور Storage Blob Data Reader.",
    ),
    ovh: t(
      "Authorize the export writer separately. Allow the reader to list and read the destination prefix.",
      "내보내기 전용 쓰기 권한을 설정하세요. 수집기는 대상 경로의 목록 조회와 읽기만 허용하세요.",
      "افصل إذن كتابة التصدير وامنح القارئ إذن السرد والقراءة فقط.",
    ),
    databricks: t(
      "Allow warehouse use and SELECT on the reviewed FOCUS view. Costs are estimates.",
      "SQL 웨어하우스 사용과 검토한 FOCUS 뷰의 SELECT 권한이 필요합니다. 금액은 추정치입니다.",
      "اسمح باستخدام مستودع SQL وبقراءة عرض FOCUS المراجع. التكاليف تقديرية.",
    ),
  };
  const issue: Record<string, string> = {
    identity: t(
      "Sign-in was not confirmed. Check the selected identity.",
      "인증되지 않았습니다. 수집 계정을 확인하세요.",
      "لم يتم تأكيد الهوية. تحقق من الحساب.",
    ),
    permission: t(
      "Read denied. Confirm the permission above for this account.",
      "읽기가 거부됐습니다. 이 계정에 위 권한이 있는지 확인하세요.",
      "رُفضت القراءة. تحقق من الصلاحية الموضحة للحساب.",
    ),
    delivery: t(
      "Access confirmed. No delivery yet. Check the source and period.",
      "접근 권한은 확인됐습니다. 아직 데이터가 없습니다. 대상과 기간을 확인하세요.",
      "تم تأكيد الوصول دون وصول البيانات بعد. تحقق من المصدر والفترة.",
    ),
  };
  const object = x.Route === "objects";
  const report = x.Route === "report";
  const next = object
    ? t(
        "List the approved folder and read the FOCUS files.",
        "허용된 경로를 조회하고 FOCUS 파일을 읽습니다.",
        "سرد المسار المصرّح به وقراءة ملفات FOCUS.",
      )
    : report
      ? t(
          "Request the report, check its status and download it.",
          "보고서를 요청하고 생성이 끝나면 다운로드합니다.",
          "طلب التقرير والتحقق من حالته وتنزيله.",
        )
      : x.Route === "query"
        ? t(
            "Run a bounded query on the approved view.",
            "승인된 뷰에서 지정 기간만 조회합니다.",
            "الاستعلام عن الفترة المحددة في العرض المعتمد.",
          )
        : t(
            "Read the selected period through the API.",
            "API에서 선택한 기간의 데이터를 읽습니다.",
            "قراءة الفترة المحددة عبر API.",
          );
  return (
    <div className="df-access" data-access={x.ID}>
      <div className="df-line">
        <strong>
          <bdi>{x.Name}</bdi> · {profile.scope} <bdi>{x.Account}</bdi>
        </strong>
        <a href={x.Guide} target="_blank" rel="noreferrer">
          {t("Official guide", "공식 가이드", "الدليل الرسمي")} ↗
        </a>
      </div>
      <div className="df-stages">
        <div>
          <strong>
            {t("1. Administrator setup", "1. 관리자 설정", "١. إعداد المسؤول")}
          </strong>
          <p>{access[x.ID] ?? profile.access}</p>
        </div>
        <div>
          <strong>
            {t("2. Collector access", "2. 수집 권한", "٢. صلاحيات الجمع")}
          </strong>
          <p>
            <bdi>{x.Grant}</bdi>
          </p>
          {object && (
            <p>
              {t(
                "List and read only the export path.",
                "내보내기 경로만 목록 조회·읽기 허용",
                "السرد والقراءة لمسار التصدير فقط",
              )}
            </p>
          )}
        </div>
        <div>
          <strong>{t("3. First read", "3. 첫 수집", "٣. أول قراءة")}</strong>
          <p>
            <bdi dir="ltr">{reader[x.ID]}</bdi>
          </p>
          <p>{next}</p>
        </div>
      </div>
      {x.Status === "ready" ? (
        <div className="df-tools">
          <label>
            {t("Demo scenario", "데모 시나리오", "سيناريو تجريبي")}
            <select
              value={scenario}
              onChange={(e) => setScenario(e.target.value)}
            >
              <option value="connect">
                {t("Access granted", "권한 승인", "وصول معتمد")}
              </option>
              <option value="missingIdentity">
                {t("Missing identity", "인증 누락", "الهوية مفقودة")}
              </option>
              <option value="missingGrant">
                {t("Read denied", "읽기 권한 부족", "القراءة مرفوضة")}
              </option>
              <option value="missingDelivery">
                {t("No delivery yet", "데이터 도착 전", "بانتظار البيانات")}
              </option>
            </select>
          </label>
          <Button
            variant="primary"
            busy={busy}
            onClick={() => change(scenario, x.ID)}
          >
            {t("Start demo connection", "데모 연결 시작", "بدء الربط التجريبي")}
          </Button>
        </div>
      ) : issue[x.Status] ? (
        <div className="df-line">
          <span role="status">{issue[x.Status]}</span>
          <Button
            variant="primary"
            busy={busy}
            onClick={() => change("retry", x.ID)}
          >
            {t(
              "Resolve in demo and retry",
              "데모에서 해결 후 재시도",
              "محاكاة الحل وإعادة المحاولة",
            )}
          </Button>
        </div>
      ) : (
        <div role="status">
          {x.Received > 0
            ? t(
                "First demo delivery verified",
                "데모 첫 수집 검증 완료",
                "تم التحقق من أول دفعة تجريبية",
              )
            : x.Status === "blocked"
              ? t(
                  "Check storage capacity.",
                  "저장 용량을 확인하세요.",
                  "تحقق من السعة.",
                )
              : x.Status === "paused"
                ? t("Collection paused", "수집 일시 중지", "الجمع متوقف مؤقتًا")
                : t(
                    "Waiting for first demo delivery",
                    "데모 첫 수집 대기 중",
                    "بانتظار أول دفعة تجريبية",
                  )}{" "}
          · <bdi>{x.Rows}</bdi> {t("rows", "행", "صفوف")}
        </div>
      )}
    </div>
  );
}
