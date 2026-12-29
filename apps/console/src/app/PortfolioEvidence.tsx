import type { ReactNode } from "react";
import { format, type Panel, type Translator } from "./portfolio-model";

export function policyName(t: Translator, key: string) {
  if (key === "inherit")
    return t("Inherit", "상위 정책 따르기", "وراثة السياسة");
  return key === "equal"
    ? t("Equal per customer", "고객별 균등", "بالتساوي بين العملاء")
    : t("By usage", "사용량 비례", "حسب الاستهلاك");
}

export function scopeLabels(t: Translator): Record<string, string> {
  return {
    line: t("Service in contract", "계약 내 서비스", "خدمة ضمن العقد"),
    contract: t("Contract", "계약", "العقد"),
    customer: t("Customer", "고객", "العميل"),
    service: t(
      "Service across customers",
      "업무 서비스별 전체 고객",
      "الخدمة لجميع العملاء",
    ),
    month: t("Monthly default", "월 기본값", "الافتراضي الشهري"),
  };
}

type Entry = { Account: string; Contract: string; Cost: number };

export function AllocationAmounts({
  p,
  row,
}: {
  p: Panel;
  row: Entry & { Charge: number };
}) {
  const { data: d, t } = p;
  const x = d.Evidence?.[row.Account];
  const msp = d.Profile === "msp";
  const issued = d.Phase === "issued";
  const rate = x?.Rate ?? d.ContractRates?.[row.Contract];
  const cost = d.SourceAccounts
    ? t("Allocated cost", "배분 원가", "التكلفة الموزعة")
    : t("Cost", "원가", "التكلفة");
  const markup = issued
    ? t("Markup and corrections", "가산·정정 합계", "الزيادة والتصحيحات")
    : t("Contract markup", "계약 가산액", "الزيادة التعاقدية");
  return (
    <section className="pf-calculation">
      <h3>
        {msp
          ? t("Charge breakdown", "청구액 계산 내역", "تفاصيل الرسوم")
          : t("Cost breakdown", "원가 구성", "تفاصيل التكلفة")}{" "}
        <small>USD</small>
      </h3>
      <dl className="pf-breakdown">
        {x && (
          <>
            <div>
              <dt>{t("Direct cost", "직접 원가", "التكلفة المباشرة")}</dt>
              <dd dir="ltr">{format(x.Direct)}</dd>
            </div>
            <div>
              <dt>{t("Shared cost", "공통 비용", "التكلفة المشتركة")}</dt>
              <dd dir="ltr">{format(x.Shared)}</dd>
            </div>
          </>
        )}
        <div className="pf-subtotal">
          <dt>{cost}</dt>
          <dd dir="ltr">{format(row.Cost)}</dd>
        </div>
        {msp && (
          <>
            <div>
              <dt>
                {markup}
                {!issued && rate != null && (
                  <>
                    {" "}
                    <bdi dir="ltr">({rate}%)</bdi>
                  </>
                )}
              </dt>
              <dd dir="ltr">
                {row.Charge > row.Cost && "+"}
                {format(row.Charge - row.Cost)}
              </dd>
            </div>
            <div>
              <dt>
                {issued
                  ? t("Charges", "청구액", "الرسوم")
                  : t("Calculated charges", "계산된 청구액", "الرسوم المحسوبة")}
              </dt>
              <dd dir="ltr">{format(row.Charge)}</dd>
            </div>
          </>
        )}
      </dl>
    </section>
  );
}

export function CostEvidence({
  p,
  row,
  children,
  invoice,
}: {
  p: Panel;
  row: Entry;
  children?: ReactNode;
  invoice?: boolean;
}) {
  const { data: d, t } = p;
  const x = d.Evidence?.[row.Account];
  const source = d.SourceAccounts?.[row.Account];
  const rate = x?.Rate ?? d.ContractRates?.[row.Contract];
  const monthly =
    x &&
    !x.Scope &&
    !x.Method &&
    d.Policy &&
    !Object.keys(d.Overrides ?? {}).length;
  const method = monthly ? d.Policy : x?.Method;
  const scope = monthly ? "month" : x?.Scope;
  const policy =
    method === "usage" || method === "equal" ? policyName(t, method) : method;
  const units = (v: number) =>
    (v / 1000).toLocaleString("en-US", { maximumFractionDigits: 3 }) +
    " " +
    x?.Unit;
  return (
    <>
      {invoice && x && (
        <section>
          <h3>
            {t("Cost breakdown", "원가 구성", "تفاصيل التكلفة")}{" "}
            <small>USD</small>
          </h3>
          <dl className="pf-breakdown">
            <div>
              <dt>{t("Direct cost", "직접 원가", "التكلفة المباشرة")}</dt>
              <dd>
                <bdi dir="ltr">{format(x.Direct)}</bdi>
              </dd>
            </div>
            <div>
              <dt>{t("Shared cost", "공통 비용", "التكلفة المشتركة")}</dt>
              <dd>
                <bdi dir="ltr">{format(x.Shared)}</bdi>
              </dd>
            </div>
            <div>
              <dt>{t("Total cost", "원가 합계", "إجمالي التكلفة")}</dt>
              <dd>
                <bdi dir="ltr">{format(row.Cost)}</bdi>
              </dd>
            </div>
          </dl>
        </section>
      )}
      <details className="pf-evidence">
        <summary>
          {t(
            "Allocation and account details",
            "배분 기준 및 계정 정보",
            "أساس التوزيع وتفاصيل الحساب",
          )}
        </summary>
        <dl className="pf-attributes">
          {row.Contract && (
            <div>
              <dt>{t("Contract", "계약", "العقد")}</dt>
              <dd>
                <bdi>{row.Contract}</bdi>
              </dd>
            </div>
          )}
          {(invoice || d.Phase === "issued") && rate != null && (
            <div>
              <dt>
                {t("Contract markup", "계약 가산율", "نسبة الزيادة التعاقدية")}
              </dt>
              <dd>
                <bdi dir="ltr">{rate}%</bdi>
              </dd>
            </div>
          )}
          {policy && (
            <div>
              <dt>
                {t(
                  "Shared cost policy",
                  "공통 비용 배분",
                  "سياسة توزيع التكلفة",
                )}
              </dt>
              <dd>
                {policy}
                {scope && <> · {scopeLabels(t)[scope] ?? scope}</>}
              </dd>
            </div>
          )}
          {source && (
            <div>
              <dt>{t("Billing account", "청구 계정", "حساب الفوترة")}</dt>
              <dd>
                <bdi>{source}</bdi>
              </dd>
            </div>
          )}
          <div>
            <dt>
              {source
                ? t("Allocation ID", "배분 ID", "معرّف التوزيع")
                : t("Account", "계정", "الحساب")}
            </dt>
            <dd>
              <bdi>{row.Account}</bdi>
            </dd>
          </div>
        </dl>
      </details>
      {(x || children) && (
        <details className="pf-evidence">
          <summary>
            {t(
              "Usage and source details",
              "사용량 및 수집 근거",
              "الاستخدام وتفاصيل المصدر",
            )}
          </summary>
          {x && (
            <dl className="pf-attributes">
              <div>
                <dt>{t("Demo meter", "데모 사용량", "عداد تجريبي")}</dt>
                <dd>
                  <bdi>{x.Product}</bdi>
                </dd>
              </div>
              <div>
                <dt>{t("Direct usage", "직접 사용량", "الاستخدام المباشر")}</dt>
                <dd>
                  <bdi>{units(x.Used)}</bdi>
                </dd>
              </div>
              <div>
                <dt>
                  {t("Shared usage", "배분된 사용량", "الاستخدام المشترك")}
                </dt>
                <dd>
                  <bdi>{units(x.SharedUnits)}</bdi>
                </dd>
              </div>
              {x.Linked && (
                <div>
                  <dt>{t("Linked account", "연결 계정", "الحساب المرتبط")}</dt>
                  <dd>
                    <bdi>{x.Linked}</bdi>
                  </dd>
                </div>
              )}
              {x.Tag && (
                <div>
                  <dt>{t("Tag", "태그", "الوسم")}</dt>
                  <dd>
                    <bdi>customer={x.Tag}</bdi>
                  </dd>
                </div>
              )}
              {x.Manual && (
                <div>
                  <dt>{t("Mapping", "매핑", "الربط")}</dt>
                  <dd>{t("Manual", "수동", "يدوي")}</dd>
                </div>
              )}
            </dl>
          )}
          {children}
        </details>
      )}
    </>
  );
}
