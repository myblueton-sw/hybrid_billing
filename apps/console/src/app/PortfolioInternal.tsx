import { allocationRatio } from "./PortfolioTrace";
import { useState } from "react";
import { Button } from "../shared/controls/Button";
import { type FlowProps, Command } from "./PortfolioFlow";
import { format, portfolioHeaders, type Translator } from "./portfolio-model";

export type SavedScope = {
  Name: string;
  Area: string;
  Provider: string;
  Business: string;
  Account: string;
};

export function ScopeViews(p: FlowProps) {
  const { t, data: d, params, href, screen } = p;
  const [name, setName] = useState("");
  const book = d.Saved;
  if (!book) return null;
  const selected = {
    Area: params.get("area") ?? "",
    Business: params.get("business") ?? "",
    Provider: params.get("provider") ?? "",
    Account: params.get("account") ?? "",
  };
  const current = book.Views?.find(
    (v) =>
      v.Area === selected.Area &&
      v.Provider === selected.Provider &&
      v.Business === selected.Business &&
      v.Account === selected.Account,
  );
  if (!book.Views?.length && !Object.values(selected).some(Boolean))
    return null;
  const open = (v: SavedScope) => {
    location.hash = href(screen, {
      area: v.Area,
      provider: v.Provider,
      business: v.Business,
      account: v.Account,
    });
  };
  return (
    <details className="pf-view-group">
      <summary>
        {t("Saved groups", "저장한 그룹", "المجموعات المحفوظة")}{" "}
        {current && <bdi> · {current.Name}</bdi>}
      </summary>
      <p>
        {t(
          "Group units, providers, accounts and services for reporting only. Access and assignments stay unchanged.",
          "조직·계열사, 공급사, 계정, 서비스를 조회용으로 묶습니다. 권한과 비용 귀속은 그대로 유지됩니다.",
          "اجمع الوحدات والمزوّدين والحسابات والخدمات للتقارير فقط. لا تتغير الصلاحيات أو التوزيعات.",
        )}
      </p>
      <div className="pf-tools">
        {book.Views?.map((v) => (
          <Button size="compact" key={v.Name} onClick={() => open(v)}>
            <bdi>{v.Name}</bdi>
          </Button>
        ))}
        {current ? (
          <Command
            action="remove-view"
            p={p}
            fields={{
              InternalProfile: d.Profile,
              Revision: book.Revision,
              Saved: current,
            }}
            label={t("Remove group", "조회 그룹 삭제", "إزالة المجموعة")}
          >
            <bdi>{current.Name}</bdi>
          </Command>
        ) : (
          Object.values(selected).some(Boolean) && (
            <>
              <label>
                {t("Group name", "조회 그룹 이름", "اسم المجموعة")}
                <input
                  value={name}
                  maxLength={48}
                  onChange={(ev) => setName(ev.target.value)}
                />
              </label>
              <Command
                p={p}
                action="save-view"
                fields={{
                  InternalProfile: d.Profile,
                  Revision: book.Revision,
                  Saved: { ...selected, Name: name.trim() },
                }}
                disabled={
                  !name.trim() ||
                  book.Views?.some(
                    (v) => v.Name.toLowerCase() === name.trim().toLowerCase(),
                  )
                }
                label={t("Save group", "그룹 저장", "حفظ المجموعة")}
              />
            </>
          )
        )}
      </div>
    </details>
  );
}

function basis(t: Translator, group: boolean) {
  return t(
    "The internal share is included in cost and rounded per account. Default rate "+(group?15:100)+"% unless a policy applies.",
    "내부 부담액은 원가에 포함되며 계정별로 반올림합니다. 정책이 없는 계정에는 기본 "+(group?15:100)+"%를 적용합니다.",
    "الحصة ضمن التكلفة وتقرّب لكل حساب. النسبة الافتراضية "+(group?15:100)+"% عند غياب السياسة.",
  );
}

export function InternalSummary(p: FlowProps) {
  const { data: d, t, screen, href, params, names } = p;
  const g = d.Profile === "group";
  if (
    (!g && d.Profile !== "single_enterprise") ||
    !["B08", "I01"].includes(screen)
  )
    return null;
  const v = d.Detail ?? d.Filtered;
  const amount = v.Transfer;
  const status = d.Internal;
  const approved = status?.Phase === "approved";
  const pending = status?.Phase === "pending";
  const cut = [
    "area",
    "provider",
    "account",
    "business",
    "q",
    "state",
    "unit",
  ].some((k) => params.get(k));
  const next = screen === "B08" ? "I01" : "B08";
  return (
    <section className="pf-list pf-internal">
      <div className="pf-row">
        <h2>
          {screen === "B08"
            ? t("Assigned cost", "귀속 원가", "التكلفة المخصصة")
            : approved
              ? t(
                  "Approved internal share",
                  "승인된 내부 부담액",
                  "الحصة الداخلية المعتمدة",
                )
              : t(
                  "Estimated internal share",
                  "예상 내부 부담액",
                  "الحصة الداخلية المقدّرة",
                )}
        </h2>
        <strong dir="ltr">
          {format(screen === "B08" ? v.Cost : amount)} USD
        </strong>
      </div>
      <div className="pf-tools">
        <bdi>{d.Month}</bdi>
        {screen === "I01" && (
          <span className="pf-state">
            {approved
              ? t("Approved", "승인 완료", "معتمد")
              : pending
                ? t(
                    "Awaiting independent review",
                    "별도 검토자 승인 대기",
                    "بانتظار مراجع مستقل",
                  )
                : t("Not approved", "미승인", "غير معتمد")}
          </span>
        )}
        {approved && screen === "I01" && <bdi>{status.Approved}</bdi>}
        {d.Role !== "all" && (
          <span>{t("Only accessible accounts are included. The full statement may differ.", "조회 권한이 있는 계정만 포함하므로 전체 명세와 다를 수 있습니다.", "تقتصر المبالغ على الحسابات المصرح بها وقد تختلف عن الكشف الكامل.")}</span>
        )}
        {cut && (
          <span>
            {t("Selected scope only", "선택 범위만 표시", "النطاق المحدد فقط")}
          </span>
        )}
        {screen === "I01" && (
          <span>
            {t("Remaining cost", "잔여 원가", "التكلفة المتبقية")}{" "}
            <bdi>{format(v.Cost - amount)} USD</bdi>
          </span>
        )}
        <a href={href(next, { unit: d.Detail?.ID ?? "" }, true)}>
          {names[next]} ›
        </a>
      </div>
      {screen === "I01" && (
        <>
          <details className="pf-more">
            <summary>{t("Recovery rules","부담 기준","قواعد التحميل")}</summary>
            <p>{basis(t, g)}</p>
          </details>
          {status?.Digest && !cut && amount > 0 && (
            <Command
              p={p}
              action="submit-internal"
              label={t(
                "Request monthly approval",
                "월 전체 승인 요청",
                "طلب اعتماد الشهر بالكامل",
              )}
              fields={{ InternalProfile: d.Profile, Digest: status.Digest }}
            >
              <span>
                {d.Tenant} · {names[d.Profile]} · <bdi>{d.Month}</bdi>
              </span>
              <strong dir="ltr">{format(amount)} USD</strong>
              <span>
                {t(
                  "All providers and units. Review in a separate invoice reviewer session. No external posting.",
                  "전체 공급사와 조직이 대상입니다. 청구서 검토자 계정에서 승인하며 외부 전표는 전송하지 않습니다.",
                  "كل المزوّدين والوحدات. الاعتماد بحساب مراجع الفواتير دون ترحيل خارجي.",
                )}
              </span>
            </Command>
          )}
          {cut && (
            <a
              href={href(screen, {
                area: "",
                provider: "",
                business: "",
                account: "",
              })}
            >
              {t("View full month", "월 전체 보기", "عرض الشهر بالكامل")}
            </a>
          )}
          {!status && d.Month === "2026-02" && (
            <small>
              {t(
                "February stays open for testing. Use January to review internal cost statements.",
                "2월은 테스트를 위해 열어 둡니다. 승인 절차는 1월에서 확인하세요.",
                "فبراير مفتوح للاختبار. راجع الاعتماد في يناير.",
              )}
            </small>
          )}
        </>
      )}
    </section>
  );
}

export type ReviewItem = {
  Basis: {
    Profile: string;
    Month: string;
    Cost: number;
    Amount: number;
    Lines: {
      Unit: string;
      Provider: string;
      Service: string;
      Account: string;
      Cost: number;
      Share: number;
      Recipient?: string;
      Rule?: import("./PortfolioDirectory").Policy;
    }[];
  };
  Digest: string;
  Submitter: string;
};
export function InternalReview({
  row,
  version,
  csrf,
  t,
  reload,
}: {
  row: ReviewItem;
  version: string;
  csrf: string;
  t: Translator;
  reload: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const b = row.Basis;
  const group = b.Profile === "group";
  const units = new Map<string, number>();
  for (const line of b.Lines)
    units.set(line.Unit, (units.get(line.Unit) ?? 0) + line.Share);
  async function approve() {
    if (busy) return;
    setBusy(true);
    try {
      const res = await fetch("/api/v1/demo/portfolio", {
        method: "POST",
        redirect: "error",
        headers: portfolioHeaders(csrf),
        body: JSON.stringify({
          Action: "approve-internal",
          Month: b.Month,
          Version: version,
          Digest: row.Digest,
          InternalProfile: b.Profile,
        }),
      });
      if (!res.ok) throw Error();
      reload();
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="pf-list pf-internal">
      <h2>
        Mirae ·{" "}
        {group
          ? t("Group", "그룹사", "مجموعة")
          : t("Enterprise", "기업", "مؤسسة")}{" "}
        · <bdi>{b.Month}</bdi>
      </h2>
      <p>{basis(t, group)}</p>
      <p>
        {t("Cost", "원가", "التكلفة")} <bdi>{format(b.Cost)} USD</bdi> ·{" "}
        {t("Internal share", "내부 부담액", "الحصة الداخلية")}{" "}
        <strong dir="ltr">{format(b.Amount)} USD</strong> · {t("Remaining cost","잔여 원가","التكلفة المتبقية")} <bdi>{format(b.Cost-b.Amount)} USD</bdi>
      </p>
      <details>
        <summary>
          {t(
            "Review units and providers",
            "대상별 금액 및 공급사 검토",
            "مراجعة الوحدات والمزوّدين",
          )}{" "}
          ({units.size})
        </summary>
        {Array.from(units, ([unit, amount]) => (
          <details key={unit}>
            <summary>
              <bdi>
                {unit} · {format(amount)} USD
              </bdi>
            </summary>
            {b.Lines.filter((x) => x.Unit === unit).map((x) => (
              <div className="pf-row" key={x.Account}>
                {x.Recipient && <bdi>{x.Recipient}</bdi>}
                {x.Rule?.Product && <div>
                  <p><bdi>{x.Rule.Product.Product} · {x.Rule.Product.Service}</bdi></p>
                  <p>{t("Service owner","서비스 담당 조직","مالك الخدمة")} · <bdi>{x.Rule.Product.Owner}</bdi></p>
                  <p>{t("Consumer","비용 부담 조직","الوحدة المستفيدة")} · <bdi>{x.Rule.Product.Consumer}</bdi> · <bdi dir="ltr">{format(x.Rule.Product.SourceCost)} × ({allocationRatio(x.Rule.Product)}) ≈ {format(x.Cost)} USD</bdi></p>
                  {x.Rule.Product.Meter&&<p><bdi>{x.Rule.Product.Meter.ReadingID} · {allocationRatio(x.Rule.Product)} {x.Rule.Product.Meter.Metric}</bdi></p>}
                  <p>{t("Remaining cost","잔여 원가","التكلفة المتبقية")} · <bdi>{x.Rule.Product.Source}</bdi> · <bdi dir="ltr">{format(x.Cost-x.Share)} USD</bdi></p>
                </div>}
                {x.Rule && <bdi>{x.Rule.Name} · {x.Rule.Group} · {x.Rule.From} – {x.Rule.Through} · {x.Rule.Percent}%</bdi>}
                <bdi>
                  {x.Provider} · {x.Service} · {x.Account}
                </bdi>
                <bdi>
                  {format(x.Cost)} → {format(x.Share)} USD
                </bdi>
              </div>
            ))}
          </details>
        ))}
        <p>
          {t("Requested by", "요청자", "مقدم الطلب")} <bdi>{row.Submitter}</bdi>
        </p>
        <bdi>{row.Digest}</bdi>
        {failed ? (
          <p role="alert">
            {t(
              "Refresh and review again.",
              "새로 고침 후 다시 확인하세요.",
              "حدّث وراجع مجددًا.",
            )}
          </p>
        ) : (
          <>
            <p>
              <bdi>{b.Month}</bdi> · {t("All units and providers in this month", "이달의 전체 조직 및 공급사", "جميع الوحدات والمزوّدين لهذا الشهر")}
            </p>
            <Button variant="primary" busy={busy} blocked={busy} onClick={() => void approve()}>
              {t("Approve full month", "월 전체 승인", "اعتماد الشهر بالكامل")}
            </Button>
          </>
        )}
      </details>
    </section>
  );
}
