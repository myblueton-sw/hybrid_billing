import { useCallback, useEffect, useRef, useState } from "react";
import { text } from "../shared/copy";
import { Button } from "../shared/controls/Button";
import type { Locale } from "../shared/types";
import "./collection-schedule.css";
import { focusAccess } from "./focus-access";
import { guides } from "./FocusDirectory";
import { instructions, type Provider } from "./ProviderSetup";
import {
  CollectedCosts,
  connectionLabel,
  collectorLink,
} from "./CollectedCosts";

import { providerNames as services } from "./provider-names";
const objectSources = new Set(
  "aws azure oci alibaba huawei nebius ovh stackit tencent".split(" "),
);
type Item = {
  id: string;
  status: string;
  revision: number;
  pin?: string;
  account?: string;
  exhausted?: boolean;
  seconds: number;
  attempts: number;
  next: number;
  enabled: boolean;
  start?: string;
  end?: string;
  last?: number;
  rows?: number;
  bytes?: number;
  parts?: number;
  manifest?: boolean;
};
type View = { items?: Item[]; inactive?: boolean };
type Props = {
  l: Locale;
  csrf: string;
  demo: boolean;
  native: boolean;
  screen: string;
  initial: string;
  onState: (value: string, items: string[]) => void;
};
export function CollectionSchedule({
  l,
  csrf,
  demo,
  native,
  screen,
  initial,
  onState,
}: Props) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const chosen = initial;
  const setId = (next: string) => {
    location.hash = collectorLink("onboarding", l, next);
  };
  const api = demo
    ? "/api/v1/demo/focus-schedule"
    : native
      ? "/api/v1/focus-schedule"
      : "/api/owner/focus-schedule";
  const costs = screen !== "S02";
  const [view, setView] = useState<View>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const pending = useRef<AbortController | null>(null);
  const load = useCallback(
    async (command?: object) => {
      pending.current?.abort();
      const ac = new AbortController();
      pending.current = ac;
      if (command) setBusy(true);
      try {
        const r = await fetch(api, {
          method: command ? "POST" : "GET",
          cache: "no-store",
          headers: {
            "X-HB-Local-Client": "1",
            "X-HB-Client": "console",
            "X-CSRF-Token": csrf,
            "Content-Type": "application/json",
          },
          body: command ? JSON.stringify(command) : undefined,
          signal: ac.signal,
        });
        if (!r.ok) throw Error(String(r.status));
        const result: View = await r.json();
        if (!ac.signal.aborted) {
          setView(result);
          setError("");
        }
      } catch (e) {
        if (!ac.signal.aborted) {
          setView(undefined);
          setError(e instanceof Error ? e.message : "failed");
        }
      } finally {
        if (!ac.signal.aborted) setBusy(false);
      }
    },
    [api, csrf],
  );
  useEffect(() => {
    if (!costs) void load();
    return () => pending.current?.abort();
  }, [load, costs]);
  const items = view?.items ?? [];
  const available = items.filter(
    (x) =>
      x.pin ||
      !items.some((y) => y.pin && y.id.split("--")[0] === x.id.split("--")[0]),
  );
  const item = chosen
    ? available.find((x) => x.id === chosen)
    : available.find((x) => x.pin) ?? available[0];
  const id = item?.id ?? chosen;
  const provider = id.split("--")[0];
  const labels: Record<string, string> = {
    azure: "Azure",
    atlas: "MongoDB",
    redis: "Redis",
    ovh: "OVHCloud",
  };
  const name = labels[provider] ?? services[provider];
  const access = focusAccess(l)[name as keyof ReturnType<typeof focusAccess>];
  const guide = guides[name] ?? instructions(l)[provider as Provider]?.docs;
  const accounts = available.filter((x) => x.id.split("--")[0] === provider);
  useEffect(() => {
    if (!busy && view?.items && (!demo || view.items.some((s) => s.enabled))) {
      const timer = setTimeout(() => void load(), demo ? 2200 : 10000);
      return () => clearTimeout(timer);
    }
  }, [view, busy, demo, load]);
  useEffect(() => {
    if (!costs)
      onState(JSON.stringify([id, item?.revision, error]), [
        "S02:schedule:control",
        "S02:schedule:receipt",
      ]);
  }, [costs, onState, id, item?.revision, error]);
  const change = (action: string) => {
    if (item && !busy)
      void load({
        provider: item.id,
        revision: item.revision,
        pin: item.pin,
        action,
      });
  };
  const status: Record<string, string> = {
    reapprove: t("Scope changed", "수집 범위 변경", "تغيّر النطاق"),
    report_failed: t("Report failed", "보고서 생성 실패", "فشل التقرير"),
    interrupted: t(
      "Collection interrupted",
      "수집기 실행 중단",
      "انقطع تشغيل أداة الجمع",
    ),
    ready: t("Ready to start", "시작 가능", "جاهز للبدء"),
    paused: t("Paused", "일시 중지", "متوقف مؤقتًا"),
    queued: t("Queued", "실행 대기", "في الانتظار"),
    running: t("Checking delivery", "전송 데이터 확인 중", "جارٍ فحص الدفعة"),
    success: t("Verified", "수집 검증 완료", "تم التحقق"),
    unchanged: t("No changes", "변경 없음", "لا تغيير"),
    report_pending: t(
      "Preparing report",
      "보고서 준비 중",
      "جارٍ إعداد التقرير",
    ),
    approval: t("Setup required", "관리자 설정 필요", "يلزم إعداد المسؤول"),
    identity: t("Check identity", "인증 확인 필요", "تحقق من الهوية"),
    permission: t(
      "Check read access",
      "읽기 권한 확인 필요",
      "تحقق من إذن القراءة",
    ),
    waiting: t("Waiting for delivery", "원본 대기", "بانتظار البيانات"),
    partial: t("Incomplete delivery", "수집 결과 불완전", "دفعة ناقصة"),
    changed_delivery: t(
      "Files changed during collection",
      "수집 중 파일 변경",
      "تغيرت الملفات أثناء الجمع",
    ),
    too_large: t(
      "Reduce the source window",
      "수집 기간 축소 필요",
      "قلّص فترة الجمع",
    ),
    scope: t("Check account scope", "계정 범위 확인 필요", "تحقق من النطاق"),
    period: t("Check the period", "기간 확인 필요", "تحقق من الفترة"),
    sdk: t(
      "Connector dependency missing",
      "수집기 설치 확인 필요",
      "تحقق من تثبيت الموصل",
    ),
    reconcile_submission: t(
      "Check the existing report request",
      "기존 보고서 요청 확인 필요",
      "تحقق من طلب التقرير السابق",
    ),
  };
  const label = (x: Item) =>
    x.exhausted
      ? t(
          "Stopped · check source",
          "자동 중지 · 확인 필요",
          "توقف · تحقق من المصدر",
        )
      : (status[x.status] ??
        t(
          "Check the source configuration",
          "원본 설정 확인 필요",
          "تحقق من إعداد المصدر",
        ));
  const time = (n?: number) =>
    n
      ? new Date(n * 1000).toISOString().slice(0, 19).replace("T", " ") + " UTC"
      : "—";
  const number = (n?: number) => (n === undefined ? "—" : n.toLocaleString(l));
  const headings = [
    t("Service", "서비스", "الخدمة"),
    t("Latest check", "최근 확인", "آخر فحص"),
    t("Parts", "파일·결과 묶음", "الأجزاء"),
    t("Rows", "행 수", "الصفوف"),
    t("Data size", "데이터 크기", "حجم البيانات"),
    t("Last verified", "마지막 검증", "آخر تحقق"),
  ];
  const running =
    item?.status === "running" ||
    item?.status === "queued" ||
    item?.status === "report_pending" ||
    item?.status === "reapprove";
  if (costs)
    return (
      <CollectedCosts
        l={l}
        initial={initial}
        api={api}
        csrf={csrf}
        billing={screen === "B08"}
        demo={demo}
        onState={onState}
      />
    );
  const statusId = "collection-status";
  return (
    <section className="fs-schedule">
      <header>
        <h2>{t("Automatic collection", "자동 수집", "الجمع التلقائي")}</h2>
        <p>
          {demo
            ? t(
                "Demo administrator · Synthetic deliveries only. No cloud requests.",
                "데모 관리자 · 모의 데이터만 수집하며 외부 계정에 접속하지 않습니다.",
                "مسؤول تجريبي · بيانات محاكاة فقط دون الاتصال بالسحابة.",
              )
            : t(
                "Only sources approved for this workspace can run. Provider usage charges may apply.",
                "이 작업 공간에서 승인한 원본만 실행합니다. 공급사 조회 비용이 발생할 수 있습니다.",
                "تعمل المصادر المعتمدة لهذه المساحة فقط. قد تفرض الخدمة رسوم استخدام.",
              )}
        </p>
        {demo && (
          <a
            className="df-shortcut"
            href={collectorLink("source-data", l, id)}
          >
            {t(
              "View collected costs",
              "수집 비용 보기",
              "عرض التكاليف المجمّعة",
            )}
          </a>
        )}
      </header>
      {error ? (
        <div role="alert">
          {error === "409"
            ? t(
                "The schedule changed. Refresh before continuing.",
                "수집 상태가 바뀌었습니다. 새로 고침하세요.",
                "تغيّر الجدول. حدّث الصفحة.",
              )
            : t(
                "Check your administrator session and collector.",
                "관리자 세션과 수집기 상태를 확인하세요.",
                "تحقق من جلسة المسؤول والجامع.",
              )}{" "}
          <Button onClick={() => void load()}>
            {t("Refresh", "새로 고침", "تحديث")}
          </Button>
        </div>
      ) : view?.inactive ? (
        <p role="status">
          {t(
            "The server needs the FOCUS scheduling worker. Existing connections remain available.",
            "서버에 자동 수집기 설정이 필요합니다. 기존 연결은 계속 사용할 수 있습니다.",
            "يلزم إعداد عامل الجمع في الخادم. الاتصالات الحالية متاحة.",
          )}
        </p>
      ) : view && !item ? (
        <div role="status">
          <p>
            {t(
              "This connection is unavailable.",
              "이 연결을 사용할 수 없습니다.",
              "هذا الاتصال غير متاح.",
            )}
          </p>
          {available.length > 0 && (
            <Button onClick={() => setId("")}>
              {t("View connections", "연결 보기", "عرض الاتصالات")}
            </Button>
          )}
        </div>
      ) : !item ? (
        <p role="status">{t("Loading…", "불러오는 중…", "جارٍ التحميل…")}</p>
      ) : (
        <>
          <div className="fs-bar">
            <label>
              {headings[0]}
              <select
                data-field="provider"
                value={provider}
                disabled={busy}
                onChange={(e) =>
                  setId(
                    available.find(
                      (x) => x.id.split("--")[0] === e.target.value,
                    )!.id,
                  )
                }
              >
                {[...new Set(available.map((x) => x.id.split("--")[0]))].map(
                  (k) => (
                    <option key={k} value={k}>
                      {services[k]}
                    </option>
                  ),
                )}
              </select>
            </label>
            <label>
              {t("Billing account", "청구 계정", "حساب الفوترة")}
              <select
                data-field="account"
                value={id}
                disabled={busy || accounts.length < 2}
                onChange={(e) => setId(e.target.value)}
              >
                {accounts.map((x) => (
                  <option value={x.id} key={x.id}>
                    {x.account
                      ? connectionLabel(x)
                      : t("Approval needed", "승인 필요", "يلزم الاعتماد")}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {!demo && access && (
            <div className="fs-controls">
              <strong>{access.method}</strong>
              <span>{access.access}</span>
              {guide && (
                <a href={guide} target="_blank" rel="noreferrer">
                  {t("Setup guide", "설정 안내", "دليل الإعداد")} ↗
                </a>
              )}
              <details>
                <summary>
                  {t("Add an account", "계정 추가", "إضافة حساب")}
                </summary>
                <p>
                  {access.next}{" "}
                  {t(
                    "Grant read access, then have the server operator approve the account and its source. Each account runs separately.",
                    "조회 권한을 부여한 뒤 서버 관리자에게 청구 계정과 원본 승인을 요청하세요. 계정마다 별도로 수집합니다.",
                    "امنح حق القراءة ثم اطلب اعتماد الحساب ومصدره من مشغل الخادم. يعمل كل حساب بشكل مستقل.",
                  )}
                </p>
                <p>
                  {t(
                    "On the server, replace DATA with the private data folder and team with a unique alias. Follow the prompts. Keep credentials in the worker environment.",
                    "서버에서 DATA는 비공개 데이터 폴더로, team은 계정별 별칭으로 바꿔 실행하세요. 안내에 따라 원본을 지정하고 인증 정보는 수집기 환경에만 설정하세요.",
                    "على الخادم استبدل DATA بمجلد البيانات الخاص وteam باسم حساب فريد. اتبع التعليمات واحفظ بيانات الاعتماد في بيئة الجمع فقط.",
                  )}
                </p>
                <code dir="ltr">
                  python tools/focus_approve.py --data DATA --connection{" "}
                  {provider}--team --approve{!native ? " --paired" : ""}
                </code>
              </details>
            </div>
          )}
          <div className="fs-bar fs-meta">
            <div>
              <span>{t("Check interval", "확인 주기", "فترة الفحص")}</span>
              <strong>
                {item.seconds === 30
                  ? t("30 seconds", "30초", "30 ثانية")
                  : item.seconds === 900
                    ? t("15 minutes", "15분", "15 دقيقة")
                    : item.seconds === 3600
                      ? t("Hourly", "매시간", "كل ساعة")
                      : item.seconds === 21600
                        ? t("Every six hours", "6시간", "كل ست ساعات")
                        : t("Daily", "매일", "يوميًا")}
              </strong>
            </div>
            <div>
              <span>{t("Next check", "다음 확인", "الفحص التالي")}</span>
              <strong>
                <bdi dir="ltr">{time(item.next)}</bdi>
              </strong>
            </div>
            <div>
              <span>{headings[1]}</span>
              <strong id={statusId} role="status" data-state={item.status}>
                {label(item)}
              </strong>
            </div>
          </div>
          {item.status === "approval" ? (
            <p>
              {t(
                "Ask your administrator to approve this service's billing scope and read identity on the server.",
                "관리자에게 이 서비스의 청구 범위와 수집용 계정 승인을 요청하세요. 비밀 키는 화면에 입력하지 않습니다.",
                "اطلب اعتماد نطاق الفوترة وهوية القراءة على الخادم.",
              )}
            </p>
          ) : (
            <>
              <p>
                {!demo && (
                  <>
                    {t("Account", "계정", "الحساب")}{" "}
                    <bdi dir="ltr">••••{item.account}</bdi> ·{" "}
                  </>
                )}
                <bdi dir="ltr">
                  {item.start} – {item.end}
                </bdi>{" "}
                {t("(end excluded)", "(종료일 제외)", "(باستثناء النهاية)")} ·{" "}
                {t("Checks", "확인 횟수", "الفحوص")}{" "}
                <bdi data-attempts={item.attempts}>{number(item.attempts)}</bdi>
                {item.last &&
                  objectSources.has(provider) &&
                  (item.status === "success" ||
                    item.status === "unchanged") && (
                    <>
                      {" "}
                      ·{" "}
                      {item.manifest
                        ? t(
                            "Manifest verified",
                            "매니페스트 검증 완료",
                            "تم التحقق من البيان",
                          )
                        : t(
                            "Inventory verified",
                            "파일 목록 검증 완료",
                            "تم التحقق من قائمة الملفات",
                          )}
                    </>
                  )}
              </p>
              {item.status === "reapprove" && (
                <p role="alert">
                  {item.enabled
                    ? t(
                        "Pause the previous schedule first.",
                        "이전 범위의 자동 수집을 먼저 중지하세요.",
                        "أوقف الجدول السابق أولاً.",
                      )
                    : t(
                        "Check the new account and dates before starting.",
                        "변경된 계정과 기간을 확인한 뒤 시작하세요.",
                        "تحقق من الحساب والفترة قبل البدء.",
                      )}
                </p>
              )}
              {item.exhausted && (
                <p role="alert">
                  {label({ ...item, exhausted: false })} ·{" "}
                  {t(
                    "Check the source, then restart.",
                    "원본을 확인한 후 자동 수집을 다시 시작하세요.",
                    "تحقق من المصدر ثم أعد التشغيل.",
                  )}
                </p>
              )}
              <div className="fs-controls">
                {!item.enabled &&
                item.status === "queued" ? null : !item.enabled ? (
                  <Button
                    variant="primary"
                    busy={busy}
                    data-action="start"
                    onClick={() => change("start")}
                  >
                    {item.status === "reapprove"
                      ? t(
                          "Start with new scope",
                          "변경된 범위로 시작",
                          "ابدأ بالنطاق الجديد",
                        )
                      : item.status === "paused"
                        ? t(
                            "Resume schedule",
                            "자동 수집 재개",
                            "استئناف الجمع",
                          )
                        : t("Start collection", "자동 수집 시작", "بدء الجمع")}
                  </Button>
                ) : (
                  <>
                    {!running && (
                      <Button
                        variant="primary"
                        busy={busy}
                        data-action="run"
                        onClick={() => change("run")}
                      >
                        {t("Check now", "지금 확인", "تحقق الآن")}
                      </Button>
                    )}
                    <Button
                      busy={busy}
                      data-action="pause"
                      onClick={() => change("pause")}
                    >
                      {t(
                        "Pause schedule",
                        "자동 수집 중지",
                        "إيقاف الجدول مؤقتًا",
                      )}
                    </Button>
                  </>
                )}
                {demo && objectSources.has(provider) && !running && (
                  <details>
                    <summary>
                      {t("Test delivery", "파일 검증 테스트", "اختبار الدفعة")}
                    </summary>
                    <Button
                      busy={busy}
                      data-action="partial"
                      onClick={() => change("partial")}
                    >
                      {t("Missing part", "파일 누락 재현", "جزء مفقود")}
                    </Button>
                    <Button
                      busy={busy}
                      data-action="large"
                      onClick={() => change("large")}
                    >
                      {t(
                        "Test 50,002 rows and stop · excluded from costs",
                        "50,002행 테스트 후 중지 · 비용 집계 제외",
                        "اختبار 50,002 صف ثم التوقف · مستبعد من التكاليف",
                      )}
                    </Button>
                  </details>
                )}
              </div>
              {item.status === "partial" &&
                objectSources.has(provider) &&
                !item.exhausted && (
                  <p role="alert">
                    {demo
                      ? t(
                          "Check now to retry with all parts.",
                          "‘지금 확인’을 누르면 모든 파일을 갖춰 다시 수집합니다.",
                          "تحقق الآن لإعادة المحاولة بكل الأجزاء.",
                        )
                      : t(
                          "Check the manifest and missing parts. Previous data is preserved.",
                          "매니페스트와 누락된 파일을 확인하세요. 이전 결과는 유지됩니다.",
                          "تحقق من البيان والأجزاء الناقصة. تبقى النتائج السابقة.",
                        )}
                  </p>
                )}
            </>
          )}
          <table>
            <caption>
              {t(
                "Results · last verified delivery",
                "수집 결과 · 마지막 검증에 성공한 데이터 기준",
                "نتائج الجمع · الأعداد من آخر دفعة تم التحقق منها",
              )}
            </caption>
            <thead>
              <tr>
                {headings.map((x) => (
                  <th key={x}>{x}</th>
                ))}
                <th>{t("Details", "상세", "التفاصيل")}</th>
              </tr>
            </thead>
            <tbody>
              {available
                .filter((x) => x.id === id || x.attempts > 0 || x.enabled)
                .sort((a, b) => Number(b.id === id) - Number(a.id === id))
                .map((x) => (
                  <tr
                    key={x.id}
                    data-source={x.id}
                    data-rows={x.rows}
                    data-status={x.status}
                  >
                    <th scope="row">
                      <button
                        type="button"
                        aria-pressed={id === x.id}
                        onClick={() => setId(x.id)}
                      >
                        <bdi>
                          {services[x.id.split("--")[0]]} · {connectionLabel(x)}
                        </bdi>
                      </button>
                    </th>
                    {[
                      label(x),
                      number(x.parts),
                      number(x.rows),
                      x.bytes ? (x.bytes / 1048576).toFixed(3) + " MiB" : "—",
                      time(x.last),
                    ].map((v, i) => (
                      <td key={i} data-label={headings[i + 1]}>
                        <bdi>{v}</bdi>
                      </td>
                    ))}
                    <td>
                      {x.rows ? (
                        <div className="fs-controls">
                          <a href={collectorLink("source-data", l, x.id)}>
                            {t("Explore", "비용 탐색기", "التكاليف")}
                          </a>
                          <a href={collectorLink("billing-runs", l, x.id)}>
                            {t("Billing", "월 정산", "التسوية")}
                          </a>
                        </div>
                      ) : (
                        "—"
                      )}
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
        </>
      )}
    </section>
  );
}
