import { Icon } from "../shared/controls/Icon";
import { lc } from "../shared/list/list-copy";
import { DemoAccess } from "./DemoAccess";
import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import type { Locale } from "../shared/types";
import { text } from "../shared/copy";
import { Button } from "../shared/controls/Button";
import "./demo-focus.css";

type Source = {
  ID: string;
  Name: string;
  Version: string;
  Product: string;
  Account: string;
  Guide: string;
  Route: string;
  Grant: string;
  Cadence: string;
  Cumulative: boolean;
  Status: string;
  Received: number;
  Rows: number;
  Amount: string;
  Bytes: number;
  Columns: number;
  Needed: number;
  Next: number;
};
type View = {
  Items: Source[];
  Revision: number;
  Period: string;
  Used: number;
  Limit: number;
  Maximum: number;
  Auto: boolean;
  Interval: number;
  Days: number;
};
type Detail = {
  Examples?: Record<string, string>;
  Fields: {
    Name: string;
    Type: string;
    Level: string;
    Evidence: string;
    Nullable: boolean;
  }[];
  Rows: string[][];
};
type Translate = (en: string, ko: string, ar: string) => string;
type Props = {
  l: Locale;
  csrf: string;
  linkedPeriod?: string;
  toolsContext?: string;
  costs: boolean;
  collected?: boolean;
  onState: (value: string, items: string[]) => void;
};
const endpoint = "/api/v1/demo/focus";
const headers = (csrf: string) => ({
  "X-HB-Client": "console",
  "X-CSRF-Token": csrf,
  "Content-Type": "application/json",
});
const size = (n: number) =>
  n >= 1048576
    ? (n / 1048576).toFixed(2) + " MiB"
    : (n / 1024).toFixed(1) + " KiB";

function FieldList({
  path,
  source,
  csrf,
  t,
}: {
  path: string;
  source: Source;
  csrf: string;
  t: Translate;
}) {
  const [detail, setDetail] = useState<Detail>();
  const [failed, setFailed] = useState(false);
  const [kind, setKind] = useState("");
  const [filter, setFilter] = useState("");
  const [page, setPage] = useState(0);
  const [row, setRow] = useState(0);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const ac = new AbortController();
    setFailed(false);
    void fetch(path + "/" + source.ID, {
      headers: headers(csrf),
      signal: ac.signal,
      cache: "no-store",
    })
      .then(async (r) => {
        if (!r.ok) throw Error();
        const result: Detail = await r.json();
        if (!ac.signal.aborted) setDetail(result);
      })
      .catch(() => {
        if (!ac.signal.aborted) {
          setDetail(undefined);
          setFailed(true);
        }
      });
    return () => ac.abort();
  }, [path, source.ID, csrf, source.Received, attempt]);
  const model = source.ID === "grafana" || source.ID === "ovh";
  const values = detail?.Rows[row];
  const columns =
    detail?.Fields.filter((f) => f.Evidence !== "unverified").map(
      (f) => f.Name,
    ) ?? [];
  const cell = (record: string[], name: string) =>
    record[columns.indexOf(name)] ?? "";
  const describe = (record: string[]) =>
    [
      cell(record, "ChargePeriodStart").slice(0, 10),
      cell(record, "ChargeCategory") === "Credit"
        ? t("Credit", "크레딧", "رصيد دائن")
        : cell(record, "SubAccountName") ||
          cell(record, "ResourceName") ||
          cell(record, "x_ClusterName") ||
          cell(record, "x_ZoneName"),
      cell(record, "BilledCost")
        ? cell(record, "BilledCost") + " " + cell(record, "BillingCurrency")
        : [cell(record, "ConsumedQuantity"), cell(record, "ConsumedUnit")].join(
            " ",
          ),
    ]
      .filter(Boolean)
      .join(" · ");
  const route: Record<string, string> = {
    api: t("API pages", "API 조회", "صفحات API"),
    report: t(
      "Report request and download",
      "보고서 생성·다운로드",
      "إنشاء التقرير وتنزيله",
    ),
    objects: t("Storage partitions", "저장소 파일", "ملفات التخزين"),
    query: t("Query results", "쿼리 결과", "نتائج الاستعلام"),
  };
  const label: Record<string, string> = {
    Mandatory: t("Required", "필수", "إلزامي"),
    Conditional: t("Conditional", "조건부", "مشروط"),
    Recommended: t("Recommended", "권장", "موصى به"),
    Provider: t("Provider", "공급사", "المزوّد"),
  };
  const evidence: Record<string, string> = {
    unverified: t(
      "Not listed for this route",
      "해당 방식의 문서에 없음",
      "غير مدرج لهذه الطريقة",
    ),
    reference: t("Guide example", "가이드 예시", "مثال الدليل"),
    model: t("Standard example", "표준 예시", "مثال معياري"),
    standard: t("Documented", "문서 확인", "موثق"),
    extension: t("Vendor field", "공급사 필드", "حقل المزوّد"),
  };
  let col = -1;
  const fields = detail?.Fields.map((f) => ({
    ...f,
    index: f.Evidence === "unverified" ? -1 : ++col,
  })).filter(
    (f) =>
      (!kind || kind === f.Evidence) &&
      f.Name.toLowerCase().includes(filter.trim().toLowerCase()),
  );
  return (
    <div className="df-fields">
      <div className="df-line">
        <strong>
          <bdi>{source.Product}</bdi> · {route[source.Route]}
        </strong>
        <a href={source.Guide} rel="noreferrer" target="_blank">
          {t("Provider guide", "공식 가이드", "دليل المزوّد")} ↗
        </a>
      </div>
      <p>
        {t("Simulated access", "모의 권한", "صلاحية محاكاة")} ·{" "}
        <bdi>{source.Grant}</bdi> ·{" "}
        <bdi dir="ltr" className="df-account">
          {source.Account}
        </bdi>
      </p>
      <p>
        {t(
          "Suggested provider check interval",
          "실제 연동 시 권장 확인 주기",
          "فترة التحقق المقترحة",
        )}{" "}
        ·{" "}
        {
          (
            {
              daily: t("Daily", "매일", "يوميًا"),
              hourly: t("Hourly", "매시간", "كل ساعة"),
              "15m": t("15 minutes", "15분", "15 دقيقة"),
              "6h": t("6 hours", "6시간", "6 ساعات"),
            } as Record<string, string>
          )[source.Cadence]
        }{" "}
        · {source.Rows} {t("demo rows", "데모 행", "صف تجريبي")}
      </p>
      <p>
        {source.Cumulative
          ? t(
              "Month-to-date snapshots replace earlier totals.",
              "월 누적본은 최신 파일 기준으로 집계합니다.",
              "يحل أحدث تقرير تراكمي محل الإجمالي السابق.",
            )
          : t(
              "Each delivery adds one day.",
              "하루치씩 추가로 집계합니다.",
              "تضيف كل دفعة بيانات يوم واحد.",
            )}{" "}
        {model
          ? t(
              "Full vendor schema unavailable. Values use the standard example.",
              "공급사 전체 필드가 확인되지 않아 FOCUS 표준으로 생성했습니다.",
              "المخطط الكامل غير متوفر، لذا تُستخدم أمثلة المعيار.",
            )
          : t(
              "Field rules follow FOCUS. Extension types are examples.",
              "필드 조건은 FOCUS 기준이며 공급사 확장 자료형은 예시입니다.",
              "تتبع الشروط معيار FOCUS وأنواع الحقول الإضافية أمثلة.",
            )}
      </p>
      {source.ID === "databricks" && (
        <p>
          {t(
            "Mapped cost estimate",
            "변환 규칙을 적용한 추정 비용",
            "تقدير تكلفة محوّل",
          )}
        </p>
      )}
      {failed ? (
        <div role="alert">
          {t(
            "Could not read fields.",
            "필드를 불러오지 못했습니다.",
            "تعذّرت قراءة الحقول.",
          )}{" "}
          <Button onClick={() => setAttempt((v) => v + 1)}>
            {t("Retry", "다시 시도", "إعادة المحاولة")}
          </Button>
        </div>
      ) : !detail ? (
        <p role="status">{t("Loading…", "불러오는 중…", "جارٍ التحميل…")}</p>
      ) : (
        <>
          <div className="df-tools">
            <label>
              {t("Find a field", "필드 검색", "بحث عن حقل")}
              <input
                type="search"
                dir="ltr"
                value={filter}
                onChange={(e) => {
                  setFilter(e.target.value);
                  setPage(0);
                }}
              />
            </label>
            <label>
              {t("Evidence", "근거", "الدليل")}
              <select
                value={kind}
                onChange={(e) => {
                  setPage(0);
                  setKind(e.target.value);
                }}
              >
                <option value="">
                  {t("All fields", "전체 필드", "كل الحقول")}
                </option>
                {Object.keys(evidence)
                  .filter((k) => detail.Fields.some((f) => f.Evidence === k))
                  .map((k) => (
                    <option key={k} value={k}>
                      {evidence[k]} (
                      {detail.Fields.filter((f) => f.Evidence === k).length})
                    </option>
                  ))}
              </select>
            </label>
            {values && (
              <label>
                {t("Sample row", "데이터 행", "صف البيانات")}
                <select
                  data-focus-row=""
                  dir="ltr"
                  value={row}
                  onChange={(e) => setRow(Number(e.target.value))}
                >
                  {detail.Rows.map((record, i) => (
                    <option key={i} value={i} dir="ltr">
                      {i + 1}. {describe(record)}
                    </option>
                  ))}
                </select>
              </label>
            )}
          </div>
          {!fields?.length ? (
            <p>
              {t(
                "No fields match.",
                "일치하는 필드가 없습니다.",
                "لا توجد حقول مطابقة.",
              )}
            </p>
          ) : (
            <table className="df-dictionary">
              <thead>
                <tr>
                  <th>{t("Field", "필드", "الحقل")}</th>
                  <th>{t("Type · rule", "자료형 · 조건", "النوع والشرط")}</th>
                  <th>{t("Evidence", "근거", "الدليل")}</th>
                  <th>{t("Demo value", "데모 값", "قيمة تجريبية")}</th>
                </tr>
              </thead>
              <tbody>
                {fields.slice(page * 8, page * 8 + 8).map((f) => (
                  <tr key={f.Name} data-field={f.Name}>
                    <th scope="row">
                      <bdi>{f.Name}</bdi>
                    </th>
                    <td
                      data-title={t(
                        "Type · rule",
                        "자료형 · 조건",
                        "النوع والشرط",
                      )}
                    >
                      <bdi>{f.Type}</bdi> · {label[f.Level]}
                      {!f.Nullable &&
                        " · " +
                          t("Not null", "빈값 불가", "لا يقبل قيمة فارغة")}
                    </td>
                    <td data-title={t("Evidence", "근거", "الدليل")}>
                      {evidence[f.Evidence]}
                    </td>
                    <td data-title={t("Demo value", "데모 값", "قيمة تجريبية")}>
                      {f.index >= 0 && values?.[f.index] ? (
                        <bdi dir="ltr">{values[f.index]}</bdi>
                      ) : (
                        <>
                          {f.index < 0
                            ? t("Excluded", "제외", "مستبعد")
                            : !values
                              ? t(
                                  "Awaiting data",
                                  "수집 전",
                                  "بانتظار البيانات",
                                )
                              : t(
                                  "No value in this row",
                                  "이 행에 값 없음",
                                  "لا توجد قيمة في هذا الصف",
                                )}
                          {detail.Examples?.[f.Name] && (
                            <div className="df-example">
                              {t("Example only", "참고 예시", "مثال فقط")} ·{" "}
                              <bdi dir="ltr">{detail.Examples[f.Name]}</bdi>
                            </div>
                          )}
                        </>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {fields && fields.length > 8 && (
            <div className="df-line df-pager">
              <bdi>
                {1 + page * 8}–{Math.min(fields.length, page * 8 + 8)} /{" "}
                {fields.length}
              </bdi>
              <div className="df-links">
                {page > 0 && (
                  <Button size="compact" onClick={() => setPage(page - 1)}>
                    {t("Previous", "이전", "السابق")}
                  </Button>
                )}
                {(page + 1) * 8 < fields.length && (
                  <Button size="compact" onClick={() => setPage(page + 1)}>
                    {t("Next", "다음", "التالي")}
                  </Button>
                )}
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}

function Storage({
  v,
  t,
  save,
  busy,
}: {
  v: View;
  t: Translate;
  save: (limit: number, auto: boolean) => void;
  busy: boolean;
}) {
  const [limit, setLimit] = useState(v.Limit);
  const [auto, setAuto] = useState(v.Auto);
  const low = limit < v.Used;
  const projected = v.Items.reduce(
    (n, x) => n + (x.Received ? (x.Bytes * v.Days) / x.Received : 0),
    0,
  );
  const blocked = v.Items.filter((s) => s.Status === "blocked");
  const deficit = blocked.reduce((a, b) => a + b.Needed, 0) + v.Used - v.Limit;
  const options = [
    ...new Set([8192, 65536, 262144, 1048576, 4194304, v.Maximum, v.Limit]),
  ].sort((a, b) => a - b);
  return (
    <div className="df-storage">
      <div className="df-line">
        <span>
          {t("Stored files", "저장된 파일", "الملفات المخزنة")}{" "}
          <bdi dir="ltr">
            {size(v.Used)} / {size(v.Limit)}
          </bdi>
        </span>
        <progress
          aria-label={t("Storage used", "저장 공간 사용량", "استخدام التخزين")}
          value={v.Used}
          max={v.Limit}
        />
        <span>
          {v.Auto
            ? t("Auto-expand up to", "자동 확장 상한", "توسيع تلقائي حتى") +
              " " +
              size(v.Maximum)
            : t("Fixed limit", "고정 한도", "حد ثابت")}
        </span>
      </div>
      {!!blocked.length && (
        <p role="status">
          {t(
            "Storage full. Increase the limit to resume.",
            "저장 공간이 부족합니다. 한도를 늘리면 이어서 수집합니다.",
            "التخزين غير كافٍ. ارفع الحد للاستئناف.",
          )}{" "}
          +<bdi>{size(deficit)}</bdi>
        </p>
      )}
      <details open={blocked.length > 0 || undefined}>
        <summary>
          {t("Storage settings", "저장 공간 설정", "إعدادات التخزين")}
        </summary>
        <div className="df-tools">
          <label>
            {t("Demo file limit", "데모 파일 한도", "حد ملفات العرض")}
            <select
              value={limit}
              onChange={(e) => setLimit(Number(e.target.value))}
            >
              {options.map((n) => (
                <option key={n} value={n}>
                  {size(n)}
                </option>
              ))}
            </select>
          </label>
          <label className="df-check">
            <input
              type="checkbox"
              checked={auto}
              onChange={(e) => setAuto(e.target.checked)}
            />
            {t("Expand automatically", "자동 확장", "توسيع تلقائي")}
          </label>
          {low ? (
            <span role="alert">
              {t(
                "Choose a limit above current usage.",
                "현재 사용량 이상을 선택하세요.",
                "اختر حدًا يغطي الاستخدام الحالي.",
              )}
            </span>
          ) : (
            (limit !== v.Limit || auto !== v.Auto) && (
              <Button busy={busy} onClick={() => save(limit, auto)}>
                {t("Apply", "적용", "تطبيق")}
              </Button>
            )
          )}
        </div>
        {projected > 0 && (
          <p>
            {t(
              "31 days at the observed mean per reporting service",
              "수집을 시작한 서비스의 일평균 기준 31일 예상량",
              "تقدير 31 يومًا حسب متوسط كل خدمة بدأت الجمع",
            )}{" "}
            · <bdi>{size(projected)}</bdi>{" "}
            {t(
              "Cumulative files may grow faster.",
              "누적 파일은 더 빠르게 커질 수 있습니다.",
              "قد تنمو الملفات التراكمية بوتيرة أسرع.",
            )}
          </p>
        )}
        <p>
          {t(
            "Counts received file bytes only. Metadata and temporary space are separate.",
            "수집 파일 크기만 계산합니다. 메타데이터와 임시 작업 공간은 별도입니다.",
            "يُحسب حجم الملفات فقط دون البيانات الوصفية ومساحة العمل المؤقتة.",
          )}
        </p>
      </details>
    </div>
  );
}

export function DemoFocus({
  l,
  csrf,
  costs,
  collected,
  onState,
  linkedPeriod,
  toolsContext = "",
}: Props) {
  const [period, setPeriod] = useState(
    linkedPeriod ?? (costs && !collected ? "2026-02" : ""),
  );
  const path = period ? endpoint + "-month/" + period : endpoint;
  const t: Translate = (a, b, c) => text(l, a, b, c);
  const [v, setView] = useState<View>();
  const [chosen, choose] = useState("");
  const servicePicker = useRef<HTMLSelectElement>(null);
  const [id, select] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const pending = useRef<AbortController | null>(null);
  const load = useCallback(
    async (command?: object) => {
      pending.current?.abort();
      const ac = new AbortController();
      pending.current = ac;
      setBusy(!!command);
      if (command) setNotice("");
      try {
        const res = await fetch(path, {
          method: command ? "POST" : "GET",
          headers: headers(csrf),
          cache: "no-store",
          signal: ac.signal,
          body: command ? JSON.stringify(command) : undefined,
        });
        if (!res.ok) throw Error(String(res.status));
        const next: View = await res.json();
        if (ac.signal.aborted) return;
        setError("");
        setView(next);
        if (command) setNotice("saved");
      } catch (e) {
        if (ac.signal.aborted) return;
        setNotice("");
        setView(undefined);
        select("");
        setError(e instanceof Error ? e.message : "failed");
      } finally {
        if (!ac.signal.aborted) setBusy(false);
      }
    },
    [path, csrf],
  );
  useEffect(() => {
    void load();
    return () => pending.current?.abort();
  }, [load]);
  useEffect(() => {
    if (
      !v ||
      busy ||
      !v.Items.some((x) => x.Status === "running" || x.Status === "preparing")
    )
      return;
    const timer = setTimeout(() => void load(), 2500);
    return () => clearTimeout(timer);
  }, [v, load, busy]);
  useEffect(() => {
    onState(
      JSON.stringify([path, v?.Revision, v?.Used, id, chosen, error]),
      costs
        ? ["S04:demo:costs"]
        : ["S02:demo:connect", "S02:demo:capacity", "S02:demo:fields"],
    );
  }, [onState, path, v, id, chosen, error, costs]);
  const back = (
    <a
      href={
        (costs
          ? "#/onboarding?setup=demo&lang="
          : "#/onboarding?setup=manual&lang=") +
        l +
        toolsContext
      }
    >
      {costs
        ? t("Demo services", "데모 서비스", "الخدمات التجريبية")
        : t("Set up AWS", "AWS 연결 설정", "إعداد اتصال AWS")}
    </a>
  );
  if (error)
    return (
      <div className="df-shell">
        <p role="alert">
          {error === "403" || error === "401"
            ? t(
                "Sign in directly as a demo administrator.",
                "데모 관리자 계정으로 직접 로그인하세요.",
                "سجّل الدخول مباشرة كمسؤول تجريبي.",
              )
            : error === "409"
              ? t(
                  "Settings changed. Reload to continue.",
                  "설정이 변경되었습니다. 다시 불러오세요.",
                  "تغيّرت الإعدادات. أعد التحميل.",
                )
              : t(
                  "Could not confirm the collection state.",
                  "수집 상태를 확인하지 못했습니다.",
                  "تعذّر تأكيد حالة الجمع.",
                )}
        </p>
        <Button onClick={() => void load()}>
          {t("Reload", "다시 불러오기", "إعادة التحميل")}
        </Button>{" "}
        {back}
      </div>
    );
  if (!v)
    return (
      <p role="status">
        {t(
          "Checking demo access…",
          "데모 권한 확인 중…",
          "جارٍ التحقق من الوصول…",
        )}
      </p>
    );
  const change = (Action: string, Provider: string) =>
    void load({ Action, Provider, Revision: v.Revision });
  const names: Record<string, string> = {
    ready: t("Demo ready", "연습 가능", "جاهز للتجربة"),
    identity: t("Sign-in needed", "인증 필요", "يلزم تسجيل الدخول"),
    permission: t("Permission needed", "권한 필요", "يلزم الإذن"),
    delivery: t("Awaiting data", "데이터 대기", "بانتظار البيانات"),
    running: t("Collecting", "수집 중", "جارٍ الجمع"),
    paused: t("Paused", "일시 중지", "متوقف مؤقتًا"),
    preparing: t("Preparing report", "보고서 생성 중", "جارٍ إعداد التقرير"),
    complete: t("Complete", "수집 완료", "مكتمل"),
    blocked: t("Storage full", "용량 부족", "التخزين ممتلئ"),
  };
  const available = v.Items.filter((x) => x.Status === "ready").length;
  const current = v.Items.find((x) => x.ID === chosen);
  const list = (current ? [current] : v.Items).filter(
    (x) => !costs || x.Received > 0,
  );
  const pick = (key: string) => {
    select("");
    choose(key);
  };
  const services = t("Service", "서비스", "الخدمة");
  const ready = v.Items.filter((x) => x.Received > 0);
  const info = (
    <div className="df-line">
      <span>
        <bdi>{v.Period}</bdi> ·{" "}
        {period ? (
          t("Sample services", "예시 서비스", "خدمات نموذجية") +
          " " +
          v.Items.length
        ) : ready.length ? (
          <>
            {t("First data received", "첫 수집 완료", "استلام أول دفعة")}{" "}
            <bdi>
              {ready.length} / {v.Items.length}
            </bdi>
          </>
        ) : current ? (
          current.Name
        ) : (
          t(
            "Select a service or connect all",
            "개별 또는 전체 연결을 선택하세요",
            "اختر خدمة أو اربط الكل",
          )
        )}{" "}
        ·{" "}
        {v.Items.every((x) => x.Status === "complete")
          ? period
            ? t(v.Days + " days", v.Days + "일", "عدد الأيام " + v.Days)
            : t("31 days complete", "31일 수집 완료", "اكتمل جمع 31 يومًا")
          : t(
              "One simulated day per 10s plus report time",
              "하루치씩 10초 간격 · 보고서 생성 시간 별도",
              "يوم كل 10 ثوانٍ إضافة إلى وقت إعداد التقرير",
            )}
      </span>
      <div className="df-links">
        {back}
        {!costs && (
          <a href={"#/source-data?demoFocus=1&lang=" + l + toolsContext}>
            {t(
              "View two sample months",
              "두 달치 예시 보기",
              "عرض شهرين تجريبيين",
            )}
          </a>
        )}
        {!costs && !!ready.length && (
          <a
            href={
              "#/source-data?demoFocus=1&collected=1&lang=" + l + toolsContext
            }
          >
            {t("View costs", "비용 보기", "عرض التكاليف")}
          </a>
        )}
        {costs && (
          <a href={"#/source-data?lang=" + l + toolsContext}>
            {t(
              "Other cost sources",
              "다른 비용 데이터",
              "مصادر التكلفة الأخرى",
            )}
          </a>
        )}
      </div>
    </div>
  );
  const storage = (
    <Storage
      key={v.Revision + "-" + v.Limit}
      t={t}
      v={v}
      busy={busy}
      save={(Limit, Auto) =>
        void load({ Action: "capacity", Limit, Auto, Revision: v.Revision })
      }
    />
  );
  return (
    <section className="df-shell" data-catalog={!costs || undefined}>
      {!linkedPeriod && (
        <>
          <header className="df-line">
            <div>
              <h2>
                {costs
                  ? t(
                      "FOCUS demo costs",
                      "FOCUS 데모 비용",
                      "تكاليف FOCUS التجريبية",
                    )
                  : t(
                      "Connect FOCUS demo services",
                      "FOCUS 데모 연결",
                      "ربط خدمات FOCUS التجريبية",
                    )}
              </h2>
              <p>
                {t(
                  "Synthetic data only. No cloud access or invoicing.",
                  "모의 데이터로만 수집합니다. 실제 계정에 접속하거나 청구서를 발행하지 않습니다.",
                  "بيانات تجريبية فقط دون اتصال فعلي أو إصدار فواتير.",
                )}
              </p>
            </div>
          </header>
          {costs && info}
        </>
      )}
      {!costs && current?.Status === "blocked" && storage}
      <div className="df-choose df-tools">
        {costs && !linkedPeriod && (
          <label>
            {t(
              "Billing month or collection results",
              "청구 월 또는 수집 결과",
              "شهر الفوترة أو نتائج الجمع",
            )}
            <select
              data-demo-period=""
              value={period}
              onChange={(e) => {
                pending.current?.abort();
                setView(undefined);
                setBusy(false);
                setPeriod(e.target.value);
                if (!e.target.value || !period) pick("");
              }}
            >
              <option value="2026-02">
                {t(
                  "February 2026 · sample",
                  "2026년 2월 · 예시",
                  "فبراير 2026 · مثال",
                )}
              </option>
              <option value="2026-01">
                {t(
                  "January 2026 · sample",
                  "2026년 1월 · 예시",
                  "يناير 2026 · مثال",
                )}
              </option>
              <option value="">
                {t(
                  "Collected demo data",
                  "직접 수집한 데모 데이터",
                  "بيانات التجربة المجمّعة",
                )}
              </option>
            </select>
          </label>
        )}
        <label>
          {t("Service", "서비스 선택", "اختيار الخدمة")}
          <select
            ref={servicePicker}
            data-demo-service=""
            value={chosen}
            onChange={(e) => pick(e.target.value)}
          >
            <option value="">
              {t("All services", "전체 서비스", "كل الخدمات")}
            </option>
            {(costs ? ready : v.Items).map((x) => (
              <option key={x.ID} value={x.ID}>
                {x.Name}
              </option>
            ))}
          </select>
        </label>
        {toolsContext && (
          <>
            {chosen && (
              <Button
                variant="ghost"
                onClick={() => {
                  pick("");
                  servicePicker.current?.focus();
                }}
              >
                {lc.clear(l)}
              </Button>
            )}
            <span role="status" className="df-count">
              {lc.exact(l)}{" "}
              <bdi>
                {list.length} / {costs ? ready.length : v.Items.length}
              </bdi>
            </span>
          </>
        )}
        {!linkedPeriod && !costs && !current && available > 0 && (
          <Button
            variant="secondary"
            busy={busy}
            onClick={() => change("connect", "all")}
          >
            {available === v.Items.length
              ? t("Connect all", "전체 연결", "ربط الكل")
              : t("Connect remaining", "남은 서비스 연결", "ربط المتبقي")}{" "}
            ({available})
          </Button>
        )}
      </div>
      {current && !costs && (
        <DemoAccess
          key={current.ID}
          l={l}
          source={current}
          busy={busy}
          change={change}
        />
      )}
      <span role="status" className="sr-only">
        {notice &&
          t("Settings saved", "설정을 저장했습니다", "حُفظت الإعدادات")}
      </span>
      {!list.length ? (
        <p>
          {t(
            "Connect a demo service first.",
            "데모 서비스를 먼저 연결하세요.",
            "اربط خدمة تجريبية أولًا.",
          )}
        </p>
      ) : (
        <table className="df-table">
          <thead>
            <tr>
              <th>{services}</th>
              <th>
                {period
                  ? t("Period", "대상 기간", "الفترة")
                  : t("Collection", "수집 상태", "حالة الجمع")}
              </th>
              {costs && (
                <>
                  <th className="df-number">{t("Fields", "필드", "الحقول")}</th>
                  <th className="df-number">
                    {t("Files", "파일 크기", "حجم الملفات")}
                  </th>
                  <th className="df-number">
                    {t("Demo cost", "데모 비용", "تكلفة تجريبية")}
                  </th>
                </>
              )}
              {!costs && (
                <th className="df-number">
                  {t("Actions", "작업", "الإجراءات")}
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {list.map((x) => {
              const expanded = id === x.ID;
              const amount =
                x.ID === "coreweave" ? (
                  t("Usage only", "사용량만 제공", "استخدام فقط")
                ) : x.Amount ? (
                  <>
                    {x.ID === "databricks" && (
                      <small>
                        {t("Estimate", "추정 비용", "تكلفة تقديرية")}{" "}
                      </small>
                    )}
                    <bdi dir="ltr">{x.Amount} USD</bdi>
                  </>
                ) : (
                  "—"
                );
              const action = [
                "ready",
                "permission",
                "identity",
                "delivery",
              ].includes(x.Status)
                ? "connect"
                : x.Status === "paused"
                  ? "resume"
                  : "pause";
              return (
                <Fragment key={x.ID}>
                  <tr
                    data-provider={x.ID}
                    className={expanded ? "df-chosen" : ""}
                  >
                    <th scope="row">
                      <button
                        className="df-name"
                        aria-expanded={expanded}
                        onClick={() => select(expanded ? "" : x.ID)}
                      >
                        <Icon name="chevron-down" />
                        <bdi>{x.Name}</bdi>{" "}
                        <small dir="ltr">v{x.Version}</small>
                      </button>
                    </th>
                    <td>
                      {period ? (
                        <bdi dir="ltr">
                          {v.Period} · {x.Rows} {t("rows", "행", "صف")}
                        </bdi>
                      ) : (
                        names[x.Status]
                      )}{" "}
                      {!period && x.Status !== "ready" && (
                        <bdi dir="ltr">
                          {x.Received}/{v.Days}
                        </bdi>
                      )}
                    </td>
                    {costs && (
                      <>
                        <td className="df-number">
                          <span>{t("Fields", "필드", "الحقول")} </span>
                          {x.Columns}
                        </td>
                        <td className="df-number">
                          <bdi>{x.Bytes ? size(x.Bytes) : "—"}</bdi>
                        </td>
                        <td className="df-number">{amount}</td>
                      </>
                    )}
                    {!costs && (
                      <td className="df-number df-action">
                        {action !== "connect" && x.Status !== "complete" && (
                          <Button
                            size="compact"
                            variant="ghost"
                            busy={busy}
                            onClick={() => change(action, x.ID)}
                          >
                            {action === "resume"
                              ? t("Resume", "재개", "استئناف")
                              : t("Pause", "일시 중지", "إيقاف مؤقت")}
                          </Button>
                        )}
                        {!current && action === "connect" && (
                          <Button
                            busy={busy}
                            size="compact"
                            aria-label={
                              x.Name + " " + t("Set up", "설정", "إعداد")
                            }
                            onClick={() => {
                              pick(x.ID);
                              requestAnimationFrame(() =>
                                document
                                  .querySelector<HTMLSelectElement>(
                                    ".df-choose select",
                                  )
                                  ?.focus(),
                              );
                            }}
                          >
                            {t("Set up", "설정", "إعداد")}
                          </Button>
                        )}
                      </td>
                    )}
                  </tr>
                  {expanded && (
                    <tr className="df-expanded">
                      <td colSpan={costs ? 5 : 3}>
                        {!costs && (
                          <dl className="df-metadata">
                            <div>
                              <dt>{t("Fields", "필드", "الحقول")}</dt>
                              <dd>{x.Columns}</dd>
                            </div>
                            <div>
                              <dt>{t("Files", "파일 크기", "حجم الملفات")}</dt>
                              <dd>{x.Bytes ? size(x.Bytes) : "—"}</dd>
                            </div>
                            <div>
                              <dt>
                                {t("Demo cost", "데모 비용", "تكلفة تجريبية")}
                              </dt>
                              <dd>{amount}</dd>
                            </div>
                          </dl>
                        )}
                        <FieldList
                          key={path + x.ID}
                          path={path}
                          source={x}
                          csrf={csrf}
                          t={t}
                        />
                      </td>
                    </tr>
                  )}
                </Fragment>
              );
            })}
          </tbody>
        </table>
      )}
      {!costs && !linkedPeriod && (
        <details
          className="df-options"
          open={
            (v.Items.some((x) => x.Status === "blocked") && !current) ||
            undefined
          }
        >
          <summary>
            {t(
              "Collection and storage",
              "수집 안내 및 저장 공간",
              "معلومات الجمع والتخزين",
            )}
          </summary>
          {info}
          {!current && storage}
        </details>
      )}
    </section>
  );
}
