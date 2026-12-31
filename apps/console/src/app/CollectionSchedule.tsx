import { useEffect } from "react";
import { objectSources, scheduleText, useSchedule } from "./schedule-view";
import { ProviderJourney, providerInfo } from "./ProviderJourney";
import { text } from "../shared/copy";
import { Button } from "../shared/controls/Button";
import type { Locale } from "../shared/types";
import "./collection-schedule.css";

import {
  CollectedCosts,
  connectionLabel,
  collectorLink,
} from "./CollectedCosts";

import { providerNames as services } from "./provider-names";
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

  const costs = screen !== "S02";
  const { api, view, available, error, busy, load } = useSchedule(
    csrf,
    demo,
    native,
    costs,
  );
  const item = available.find((x) => x.id === chosen);
  const id = item?.id ?? "";
  const provider = id.split("--")[0];
  const { guide, method } = providerInfo(l, provider);
  const accounts = available.filter((x) => x.id.split("--")[0] === provider);
  useEffect(() => {
    if (!costs)
      onState(JSON.stringify([id, item?.revision, error]), [
        "S02:schedule:control",
        "S02:schedule:receipt",
      ]);
  }, [costs, onState, id, item?.revision, error]);
  const change = (action: string) => {
    if (item?.pin && !busy)
      void load({
        provider: item.id,
        revision: item.revision,
        pin: item.pin,
        action,
      });
  };
  const { label, time } = scheduleText(l);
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
  if (!chosen)
    return (
      <section className="fs-schedule">
        <ProviderJourney
          {...{ l, demo, native, view, available, error, load }}
          params={new URLSearchParams(location.hash.split("?")[1])}
          mode="schedule"
        />
      </section>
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
        {demo && item && (
          <a className="df-shortcut" href={collectorLink("source-data", l, id)}>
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
            <div>
              <span>{headings[0]}</span>
              <strong>
                <bdi>{services[provider]}</bdi>
              </strong>
              <Button blocked={busy} onClick={() => setId("")}>
                {t("Change service", "서비스 변경", "تغيير الخدمة")}
              </Button>
            </div>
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
          {!demo && (
            <div className="fs-controls">
              <strong>{method}</strong>
              {guide && (
                <a href={guide} target="_blank" rel="noreferrer">
                  {t("Setup guide", "설정 안내", "دليل الإعداد")} ↗
                </a>
              )}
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
          {!item.pin || item.status === "approval" ? (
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
