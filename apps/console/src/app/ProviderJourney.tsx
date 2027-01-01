import { ConnectionActivation } from "./ConnectionActivation";
import { useEffect, useState } from "react";
import { text } from "../shared/copy";
import type { Locale } from "../shared/types";
import { Button } from "../shared/controls/Button";
import { planningUrl } from "../planning/routing";
import { serviceQuery } from "./service-navigation";
import { providerNames, providerProfileName } from "./provider-names";
import { guides } from "./FocusDirectory";
import { scheduleProfiles } from "./schedule-profiles";
import { instructions, type Provider } from "./ProviderSetup";
import { connectionLabel } from "./CollectedCosts";
import { objectSources, scheduleText, useSchedule } from "./schedule-view";
import "./provider-journey.css";

const ids = Object.keys(providerNames);

export function providerInfo(
  l: Locale,
  id: string,
  profiles = scheduleProfiles(l),
) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const name = providerNames[id];
  const key = providerProfileName(id);
  const info = profiles[id as keyof typeof profiles];
  const group = objectSources.has(id)
    ? 0
    : ["gcp", "databricks", "snowflake"].includes(id)
      ? 1
      : ["atlas", "pinecone", "redis"].includes(id)
        ? 3
        : 2;
  const method = [
    t("Storage export", "스토리지 내보내기", "تصدير إلى التخزين"),
    t("Data query", "데이터 조회", "استعلام البيانات"),
    t("Direct API", "API 직접 연동", "واجهة API مباشرة"),
    t("Report generation", "보고서 생성", "إنشاء التقارير"),
  ][group];
  const guide =
    id === "magalu"
      ? "https://docs.magalu.cloud/docs/devops-tools/apis/consumption"
      : id === "pinecone"
        ? "https://docs.pinecone.io/reference/api/2026-10/admin/cost-usage-exports/create-a-cost-usage-export"
        : (guides[key] ?? instructions(l)[id as Provider]?.docs);
  return { name, info, method, group, guide, id };
}

type Base = {
  l: Locale;
  params: URLSearchParams;
  demo: boolean;
  native: boolean;
  mode: "overview" | "add" | "schedule";
  restricted?: boolean;
};
type Props = Base &
  Pick<
    ReturnType<typeof useSchedule>,
    "view" | "error" | "available" | "load" | "busy"
  >;
export function ProviderEntry({ csrf, ...props }: Base & { csrf: string }) {
  const { available, load, view, error, busy } = useSchedule(
    csrf,
    props.demo,
    props.native,
    !!props.restricted,
  );
  return (
    <ProviderJourney {...{ ...props, available, load, view, error, busy }} />
  );
}

export function ProviderJourney({
  l,
  params,
  demo,
  mode,
  restricted,
  view,
  error,
  available,
  load,
  busy,
}: Props) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const { label, time } = scheduleText(l, demo);
  const [query, setQuery] = useState("");
  const [purpose, setPurpose] = useState(0);
  const [copied, setCopied] = useState("");
  const overview = mode === "overview";
  const schedule = mode === "schedule";
  const selected = params.get("connector") ?? "";
  const profiles = scheduleProfiles(l);
  const providers = ids.map((id) => providerInfo(l, id, profiles));
  const current = providers.find((p) => p.id === selected);
  const base = serviceQuery(params, "S02");
  const href = (changes: Record<string, string>) =>
    planningUrl("/onboarding", base, changes);
  const choose = (connector: string) =>
    href(
      schedule ? { schedule: "1", connector } : { setup: "choose", connector },
    );
  const approved = available.filter(
    (x) =>
      x.pin &&
      x.account &&
      x.status !== "approval" &&
      ids.includes(x.id.split("--")[0]),
  );
  const accounts = approved.filter((x) => x.id.split("--")[0] === selected);
  const [requireChoice, setRequireChoice] = useState(false);
  const unavailable =
    !!error || !!view?.inactive || (!!view && accounts.length === 0);
  useEffect(() => {
    if (current && unavailable) setRequireChoice(true);
  }, [current?.id, unavailable]);
  const matches = providers.filter((p) =>
    [p.name, p.method, p.info.scope, p.id, p.info.method]
      .join(" ")
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );
  const demoLabel = t(
    "Demo data only · No cloud requests",
    "데모 데이터 전용 · 실제 계정에 접속하지 않습니다.",
    "بيانات تجريبية فقط دون الاتصال بالسحابة.",
  );
  const check =
    error === "409"
      ? t(
          "The connection changed. Refresh and review the account again.",
          "연결 정보가 바뀌었습니다. 새로고침 후 계정을 다시 확인하세요.",
          "تغيّر الاتصال. حدّث الصفحة وتحقق من الحساب مجددًا.",
        )
      : restricted || error === "403" || error === "401"
        ? t(
            "Contact the workspace administrator to check collection access.",
            "작업 공간 관리자에게 자동 수집 권한을 확인하세요.",
            "راجع مسؤول مساحة العمل للتحقق من صلاحية الجمع.",
          )
        : error
          ? t(
              "Could not load accounts. Check the collector and your session.",
              "계정을 불러올 수 없습니다. 수집기와 로그인 상태를 확인하세요.",
              "تعذر تحميل الحسابات. تحقق من أداة الجمع والجلسة.",
            )
          : !view
            ? t("Checking accounts…", "계정 확인 중…", "جارٍ فحص الحسابات…")
            : view.inactive
              ? t(
                  "Ask the server administrator to enable the collection worker.",
                  "서버 관리자에게 자동 수집기 활성화를 요청하세요.",
                  "اطلب من مسؤول الخادم تفعيل عامل الجمع.",
                )
              : null;
  const status = check && (
    <div className="pj-line" role={error ? "alert" : "status"}>
      {check}
      {!restricted && (view || error) ? (
        <Button onClick={() => void load()}>
          {t("Refresh", "새로고침", "تحديث")}
        </Button>
      ) : null}
    </div>
  );
  const title = t(
    "Scheduled accounts",
    "자동 수집 계정",
    "حسابات الجمع المجدول",
  );
  const action = t("Manage", "관리", "إدارة");
  const labels = [
    t("Service and account", "서비스 및 계정", "الخدمة والحساب"),
    t("Status", "상태", "الحالة"),
    t("Last verified", "마지막 검증", "آخر تحقق"),
    t("Next check", "다음 확인", "الفحص التالي"),
    action,
  ];
  const [filter, setFilter] = useState("");
  const [limit, setLimit] = useState(5);
  const visible = approved.filter((x) =>
    [providerNames[x.id.split("--")[0]], connectionLabel(x), label(x)]
      .join(" ")
      .toLowerCase()
      .includes(filter.trim().toLowerCase()),
  );
  const rows = () => (
    <>
      <div className="pj-line">
        <input
          type="search"
          aria-label={t("Search accounts", "계정 검색", "البحث عن حساب")}
          placeholder={t(
            "Search by service, account or status",
            "서비스, 계정 또는 상태 검색",
            "ابحث بالخدمة أو الحساب أو الحالة",
          )}
          value={filter}
          onChange={(e) => {
            setFilter(e.target.value);
            setLimit(5);
          }}
        />
        <span role="status">
          {t("Accounts", "계정", "الحسابات")}{" "}
          <bdi>
            {Math.min(visible.length, limit)} / {visible.length}
          </bdi>
        </span>
      </div>
      <div className="pj-rows">
        <div className="pj-labels">
          {labels.map((h) => (
            <span key={h}>{h}</span>
          ))}
        </div>
        {visible.slice(0, limit).map((x) => (
          <div className="pj-row" key={x.id}>
            <div>
              <strong>
                <bdi>{providerNames[x.id.split("--")[0]]}</bdi>
              </strong>{" "}
              <bdi dir="ltr">{connectionLabel(x)}</bdi>
            </div>
            <span data-label={labels[1]}>{label(x)}</span>
            <span data-label={labels[2]}>
              <bdi dir="ltr">{time(x.last)}</bdi>
            </span>
            <span data-label={labels[3]}>
              {x.next > 0 && x.enabled ? (
                <bdi dir="ltr">{time(x.next)}</bdi>
              ) : x.enabled ? (
                t("Pending", "대기 중", "قيد الانتظار")
              ) : (
                "—"
              )}
            </span>
            <a
              data-schedule-id={x.id}
              href={href({ schedule: "1", connection: x.id })}
              aria-label={
                action +
                " " +
                providerNames[x.id.split("--")[0]] +
                " " +
                connectionLabel(x)
              }
            >
              {action}
            </a>
          </div>
        ))}
      </div>
      {!visible.length && (
        <p>
          {t(
            "No matching accounts.",
            "일치하는 계정이 없습니다.",
            "لا توجد حسابات مطابقة.",
          )}
        </p>
      )}
      {visible.length > 5 && (
        <div className="pj-line">
          <Button
            onClick={() => setLimit(limit >= visible.length ? 5 : limit + 10)}
          >
            {limit >= visible.length
              ? t("Show fewer accounts", "계정 접기", "عرض حسابات أقل")
              : t(
                  "Show more accounts",
                  "계정 더보기",
                  "عرض المزيد من الحسابات",
                )}
          </Button>
        </div>
      )}
    </>
  );
  const select = t("Choose a service", "서비스 선택", "اختيار خدمة");
  if (overview)
    return (
      <section className="pj pj-overview">
        <header className="pj-line">
          <h2>{title}</h2>
          <a className="cloud-primary-link" href={choose("")}>
            {t("Add connection", "연결 추가", "إضافة اتصال")}
          </a>
        </header>
        {demo && <p>{demoLabel}</p>}
        {status ??
          (approved.length ? (
            rows()
          ) : (
            <p>
              {t(
                "No approved accounts. Add a connection to review requirements.",
                "승인된 계정이 없습니다. 연결 추가에서 서비스별 준비 사항을 확인하세요.",
                "لا توجد حسابات معتمدة. أضف اتصالاً لمراجعة المتطلبات.",
              )}
            </p>
          ))}
      </section>
    );
  if (!current) {
    return (
      <section className="pj connection-choice">
        <header className="pj-line">
          <h2>
            {schedule
              ? t(
                  "Choose a service to manage collection",
                  "자동 수집할 서비스 선택",
                  "اختر خدمة لإدارة الجمع",
                )
              : select}
          </h2>
          {demo && !schedule && (
            <a className="connection-secondary" href={href({ setup: "demo" })}>
              {t(
                "Practice with demo data",
                "데모 데이터로 연습",
                "التدرب بالبيانات التجريبية",
              )}
            </a>
          )}
        </header>
        {demo && <p>{demoLabel}</p>}

        <div className="pj-line">
          <input
            type="search"
            aria-label={t("Search services", "서비스 검색", "البحث عن خدمة")}
            placeholder={t(
              "Search by service or collection method",
              "서비스명 또는 수집 방식 검색",
              "ابحث بالخدمة أو بطريقة الجمع",
            )}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <span role="status">
            {t("Services", "서비스", "الخدمات")}{" "}
            <bdi>
              {matches.length} / {ids.length}
            </bdi>
          </span>
        </div>
        {status}
        {!matches.length && (
          <div className="pj-line">
            <p>
              {t(
                "No matching service.",
                "일치하는 서비스가 없습니다.",
                "لا توجد خدمة مطابقة.",
              )}
            </p>
            <Button onClick={() => setQuery("")}>
              {t("Clear search", "검색 초기화", "مسح البحث")}
            </Button>
          </div>
        )}
        {[0, 1, 2, 3].map((group) => {
          const entries = matches.filter((x) => x.group === group);
          return entries.length ? (
            <div key={group} className="pj-group">
              <h3>{entries[0].method}</h3>
              {entries.map((p) => {
                const count = approved.filter(
                  (x) => x.id.split("--")[0] === p.id,
                ).length;
                return (
                  <a key={p.id} data-connector={p.id} href={choose(p.id)}>
                    <strong>
                      <bdi>{p.name}</bdi>
                    </strong>
                    <span>
                      <bdi>{p.info.method}</bdi> · {p.info.scope}
                    </span>
                    <span data-count={count}>
                      {count
                        ? (demo
                            ? t("Demo accounts", "데모 계정", "حسابات تجريبية")
                            : t("Accounts", "계정", "الحسابات")) +
                          " " +
                          count
                        : t("View setup", "설정 보기", "عرض الإعداد")}
                    </span>
                    <span aria-hidden="true" dir="ltr">
                      {l === "ar" ? "‹" : "›"}
                    </span>
                  </a>
                );
              })}
            </div>
          ) : null;
        })}
      </section>
    );
  }
  const { name, info, method, guide } = current;
  const purposes = [
    t("Personal costs", "개인 비용 확인", "تكاليفي"),
    t("Internal reporting", "사내 비용 분석", "التقارير الداخلية"),
    t("Customer billing review", "고객 청구 검토", "مراجعة فوترة العملاء"),
  ];
  const checklist = [
    name + " · " + purposes[purpose],
    method + " · " + info.scope,
    info.access,
    t(
      "Confirm the workspace, exact account, period and potential fees before approving. Approval may start automatic collection.",
      "승인 전에 작업 공간, 대상 계정, 기간과 예상 비용을 확인하세요. 승인 시 자동 수집이 시작될 수 있습니다.",
      "تحقق من مساحة العمل والحساب والفترة والرسوم قبل الاعتماد. قد يبدأ الجمع تلقائيًا عند الاعتماد.",
    ),
    t(
      "Keep credentials on the collector. Remove temporary setup access after verification. Pause collection before revoking read access.",
      "인증 정보는 수집기에만 보관하세요. 검증 후 임시 설정 권한을 회수하고, 조회 권한을 해제하기 전에 수집을 중지하세요.",
      "احتفظ ببيانات الاعتماد في أداة الجمع فقط. أزل صلاحيات الإعداد المؤقتة بعد التحقق وأوقف الجمع قبل سحب صلاحية القراءة.",
    ),
  ].join("\n");
  return (
    <section className="pj connection-choice">
      <header className="pj-line">
        <h2>
          <bdi>{name}</bdi>
        </h2>
        <a href={choose("")}>
          {t("Change service", "서비스 변경", "تغيير الخدمة")}
        </a>
      </header>
      {demo && <p>{demoLabel}</p>}
      <div className="pj-focus">
        <div>
          <h3>
            {method} · <bdi>{info.scope}</bdi>
          </h3>
          {selected === "coreweave" && (
            <p>
              {t(
                "Usage only. No billable amounts.",
                "사용량만 수집합니다. 청구 금액은 제공되지 않습니다.",
                "بيانات استخدام فقط دون مبالغ للفوترة.",
              )}
            </p>
          )}
          {selected === "databricks" && (
            <p>
              {t(
                "Estimates are excluded from billing.",
                "예상 금액은 청구에서 제외됩니다.",
                "تُستبعد التقديرات من الفوترة.",
              )}
            </p>
          )}
          {status ??
            (accounts.length ? (
              <ConnectionActivation
                {...{ l, demo, accounts, busy, load, requireChoice }}
                manage={(connection) => href({ schedule: "1", connection })}
              />
            ) : (
              <div className="pj-line">
                <p>
                  {t(
                    "No approved account. Ask the administrator to approve this source, then refresh.",
                    "승인된 계정이 없습니다. 관리자에게 수집 원천 승인을 요청한 뒤 새로고침하세요.",
                    "لا يوجد حساب معتمد. اطلب اعتماد المصدر ثم حدّث الصفحة.",
                  )}
                </p>
                <Button onClick={() => void load()}>
                  {t("Refresh", "새로고침", "تحديث")}
                </Button>
              </div>
            ))}
        </div>
        <details className="pj-help">
          <summary>
            {t(
              "Administrator checklist",
              "관리자 준비 사항",
              "قائمة تحقق المسؤول",
            )}
          </summary>
          <label>
            {t("Purpose for checklist", "요청 목적", "غرض الطلب")}
            <select
              value={purpose}
              onChange={(e) => {
                setPurpose(Number(e.target.value));
                setCopied("");
              }}
            >
              {purposes.map((p, i) => (
                <option value={i} key={p}>
                  {p}
                </option>
              ))}
            </select>
          </label>
          <p>{checklist.split("\n").slice(2).join("\n\n")}</p>
          <Button
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(checklist);
                setCopied(
                  t(
                    "Copied. No request was sent.",
                    "복사했습니다. 요청은 전송되지 않았습니다.",
                    "تم النسخ دون إرسال طلب.",
                  ),
                );
              } catch {
                setCopied(
                  t(
                    "Copy unavailable. Select the text manually.",
                    "복사할 수 없습니다. 안내 문구를 직접 선택하세요.",
                    "تعذّر النسخ. حدد النص يدويًا.",
                  ),
                );
              }
            }}
          >
            {t("Copy checklist", "준비 사항 복사", "نسخ قائمة التحقق")}
          </Button>
          <span role="status">{copied}</span>
        </details>
        <div className="pj-links">
          {" "}
          {selected === "aws" && !schedule && (
            <a className="pj-export" href={href({ setup: "manual" })}>
              {t("Set up AWS export", "AWS 내보내기 설정", "إعداد تصدير AWS")}
            </a>
          )}
          {guide && (
            <a href={guide} target="_blank" rel="noreferrer">
              {t(
                "Provider instructions",
                "공급사 설정 안내",
                "تعليمات المزوّد",
              )}{" "}
              ↗
            </a>
          )}
        </div>
      </div>
    </section>
  );
}
