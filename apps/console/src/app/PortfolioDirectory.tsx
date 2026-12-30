import type { FocusReading } from "./PortfolioFocusMeter";
import {Catalog, type Reading} from "./PortfolioCatalog";
import {Organizations, type ProductBasis, type ProductSplit, type ProductInput} from "./PortfolioOrganizations";
import { useState } from "react";
import type { FlowProps } from "./PortfolioFlow";
import {
  type View,
  periods as portfolioMonths,
  portfolioHeaders,
} from "./portfolio-model";
import { policyState } from "./portfolio-model";
import { Button } from "../shared/controls/Button";
import { Grid } from "./PortfolioTable";
import "./portfolio-directory.css";

export type Policy = {
  Product?: ProductBasis;
  Name: string;
  Group: string;
  From: string;
  Through: string;
  Percent: number;
  ID: string;
};
type Kind = "unit" | "group" | "policy";
export type Entry = Policy & {
  Kind: Kind | "org" | "split" | "product" | "service" | "meter";
  Metric?:string;
  Meter?:Reading;
  Split?:ProductSplit;
  Accounts: string[] | null;
  Target: string;
  Division: string;
};
export type Directory = {
  Focus?: FocusReading[];
  Inputs?: ProductInput[];
  Revision: number;
  Entries: Entry[] | null;
  Locked: string[] | null;
  Accounts: NonNullable<View["Choices"]>;
};

export function DirectoryManager({
  p,
  book,
  kind,
  mode,
}: {
  p: FlowProps;
  book: Directory;
  kind: Kind;
  mode?: "org" | "split" | "catalog" | "meter";
}) {
  const { t, data: d, names, href, screen } = p;
  const group = d.Profile === "group";
  const units = (d.Units ?? []).filter(u=>!group||u.Division==="Mirae Group");
  const divisions = Array.from(new Set(units.map((u) => u.Division)));
  const list = book.Entries ?? [];
  const active = list.filter((x) => x.Kind === kind);
  const [edit, setEdit] = useState<Entry>();
  const [retire, setRetire] = useState(false);
  const [search, find] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, error] = useState("");
  const labels = {
    unit: group
      ? t("Affiliates", "계열사", "الشركات التابعة")
      : t("Teams", "조직", "الفرق"),
    group: t("Service groups", "서비스 그룹", "مجموعات الخدمات"),
    policy: t("Account policies", "계정별 정책", "سياسات الحسابات"),
  };
  const create = {
    unit: group
      ? t("Add affiliate", "계열사 추가", "إضافة شركة تابعة")
      : t("Add team", "조직 추가", "إضافة فريق"),
    group: t(
      "Create service group",
      "서비스 그룹 만들기",
      "إنشاء مجموعة خدمات",
    ),
    policy: t("Create policy", "비용 배분 정책 만들기", "إنشاء سياسة"),
  };
  const unitName = (id: string) => units.find((u) => u.ID === id)?.Name ?? id;
  const groupName = (id: string) =>
    list.find((x) => x.ID === id)?.Name ??
    (group ? t("Affiliate default", "계열사 기본값", "قاعدة الشركة التابعة") : t("Team default", "조직 기본값", "قاعدة الفريق"));
  const line = (x: Entry) =>
    x.Kind === "unit"
      ? (names[x.Division] ?? x.Division)
      : x.Kind === "policy"
        ? [
            unitName(x.Target),
            groupName(x.Group),
            x.Percent + "%",
            ...(edit ? [x.From + " – " + x.Through]:[]),

          ].join(" · ")
        : x.Accounts?.join(", ");
  const months = portfolioMonths;
  const locked = book.Locked ?? [];
  const pending =
    edit &&
    kind === "policy" &&
    locked.some((m) => m >= edit.From && m <= edit.Through);
  const duplicate =
    edit &&
    list.some(
      (x) =>
        x.Kind === kind &&
        x.ID !== edit.ID &&
        x.Name.toLowerCase() === edit.Name.trim().toLowerCase(),
    );
  const accounts = edit?.Accounts ?? [];
  const disabled =
    !edit?.Name.trim() ||
    duplicate ||
    (kind === "group" && !accounts.length) ||
    (kind === "policy" &&
      (!edit?.Target ||
        !Number.isInteger(edit.Percent) ||
        edit.Percent < 1 ||
        edit.Percent > 100 ||
        edit.From > edit.Through ||
        pending));
  const effects =
    kind === "group"
      ? book.Accounts.filter((a) =>
          [a.Name, a.Account, a.Service]
            .join(" ")
            .toLowerCase()
            .includes(search.toLowerCase()),
        )
      : [];
  function open(x?: Entry, remove = false) {
    error("");
    setRetire(remove);
    find("");
    setEdit(x);
  }
  function patch(fields: Partial<Entry>) {
    if (edit) setEdit({ ...edit, ...fields });
    error("");
  }
  async function save() {
    if (busy || !edit || (!retire && disabled)) return;
    setBusy(true);
    error("");
    try {
      const res = await fetch("/api/v1/demo/portfolio", {
        method: "POST",
        redirect: "error",
        headers: portfolioHeaders(p.csrf),
        body: JSON.stringify({
          Action: retire ? "retire-entry" : "save-entry",
          InternalProfile: d.Profile,
          Month: d.Month,
          Version: d.Version,
          Revision: book.Revision,
          Entry: { ...edit, Name: edit.Name.trim() },
        }),
      });
      if (!res.ok) {
        error(
          res.status === 409
            ? t(
                "Check saved groups, locked months and the latest revision.",
                "저장한 그룹과 승인 대기·완료 월을 확인하세요. 다른 변경이 있으면 새로 고침하세요.",
                "راجع المجموعات المحفوظة والأشهر المقفلة ثم حدّث البيانات.",
              )
            : t(
                "Check for overlapping policies, linked groups or duplicate names.",
                "같은 기간에 중복 적용되는 정책, 연결된 그룹 또는 이름 중복을 확인하세요.",
                "تحقق من تداخل السياسات والمجموعات المرتبطة والأسماء المكررة.",
              ),
        );
        return;
      }
      open();
      p.reload();
    } catch {
      error(
        t(
          "Refresh and check the saved result.",
          "새로 고침해 저장 결과를 확인하세요.",
          "حدّث الصفحة للتحقق من الحفظ.",
        ),
      );
    } finally {
      setBusy(false);
    }
  }
  const cancel = t("Cancel", "취소", "إلغاء");
  const remove = t("Remove", "삭제", "حذف");
  const modify = t("Edit", "수정", "تعديل");
  const name = t("Name", "이름", "الاسم");
  const date = (field: "From" | "Through", label: string) => (
    <label>
      {label}
      <select
        value={edit?.[field]}
        onChange={(e) => patch({ [field]: e.target.value })}
      >
        {months.map((m) => (
          <option key={m} value={m} disabled={locked.includes(m)}>
            {m}
            {locked.includes(m) ? " · " + t("Locked", "잠김", "مقفل") : ""}
          </option>
        ))}
      </select>
    </label>
  );
  return (
    <section className="pf-directory-admin">
      <nav aria-label={t("Management", "관리", "الإدارة")}>
        <a href={href(group ? "O04" : screen)}>
          {t("Cost overview", "비용 현황", "نظرة عامة")}
        </a>
        {(Object.keys(labels) as Kind[]).map((k) => (
          <a
            key={k}
            href={href(group ? (k === "policy" ? "B03" : "O04") : screen, { manage: k })}
            aria-current={!mode && kind === k ? "page" : undefined}
          >
            {labels[k]}
          </a>
        ))}
        {group && <a href={href("O04",{manage:"org"})} aria-current={mode==="org"?"page":undefined}>{t("Organization tree","조직도","الهيكل التنظيمي")}</a>}
        {group && !!book.Inputs && <>
          <a href={href("B03",{manage:"catalog"})} aria-current={mode==="catalog"?"page":undefined}>{t("Products and services","제품·서비스 관리","المنتجات والخدمات")}</a>
          <a href={href("B03",{manage:"meter"})} aria-current={mode==="meter"?"page":undefined}>{t("Monthly usage","월별 사용량","الاستهلاك الشهري")}</a>
        </>}
        {group && !!book.Inputs && <a href={href("B03",{manage:"split"})} aria-current={mode==="split"?"page":undefined}>{t("Product allocation","제품·서비스 배분","توزيع المنتجات والخدمات")}</a>}
      </nav>
      {mode==="catalog"||mode==="meter" ? <Catalog p={p} book={book} mode={mode}/> : mode ? <Organizations p={p} book={book} mode={mode}/> : <>
      <div className="pf-row">
        <h2>
          {edit
            ? retire
              ? remove
              : edit.ID
                ? labels[kind] + " · " + modify
                : create[kind]
            : kind==="policy"?<>{d.Month} · {active.some(x=>x.From<=d.Month && d.Month<=x.Through)?t("Active policies","적용 정책","السياسات السارية")+" "+active.filter(x=>x.From<=d.Month && d.Month<=x.Through).length:t("No custom policy applies","적용 중인 사용자 정책 없음","لا توجد سياسة مخصصة سارية")}</>:labels[kind]}
        </h2>
        {!edit && (
          <Button
            variant="primary"
            onClick={() =>
              open({
                ID: "",
                Name: "",
                Kind: kind,
                Division: kind === "unit" ? divisions[0] : "",
                Accounts: [],
                Target: "",
                Group: "",
                From: kind === "policy" ? d.Month : "",
                Through: kind === "policy" ? d.Month : "",
                Percent: kind === "policy" ? (group ? 15 : 100) : 0,
              })
            }
          >
            {create[kind]}
          </Button>
        )}
      </div>
      {kind === "unit" && (
        <p>
          {group ? t(
            "Add an affiliate, then assign accounts with a dated policy. Existing demo affiliates stay available.",
            "계열사를 추가한 후 비용 배분 정책에서 계정과 적용 기간을 지정하세요. 기본 제공 계열사는 유지됩니다.",
            "أضف شركة تابعة ثم حدّد الحسابات والفترة في سياسة التوزيع. تبقى الشركات التجريبية متاحة.",
          ) : t(
            "Add a team, then assign accounts with a dated policy. Existing demo teams stay available.",
            "조직을 추가한 후 비용 배분 정책에서 계정과 적용 기간을 지정하세요. 기본 제공 조직은 유지됩니다.",
            "أضف فريقًا ثم حدّد الحسابات والفترة في سياسة التوزيع. تبقى الفرق التجريبية متاحة.",
          )}
        </p>
      )}
      {kind === "group" && (
        <p>
          {t(
            "Group specific service accounts. Costs move only when a policy applies.",
            "서비스별 청구 계정을 묶습니다. 비용 배분 정책이 적용되는 달에만 원가가 이동합니다.",
            "اجمع حسابات الخدمات المحددة. تنتقل التكاليف في أشهر السياسة فقط.",
          )}
        </p>
      )}
      {kind === "policy" && (
        <details className="pf-more">
          <summary>{t("Policy scope", "정책 적용 범위", "نطاق السياسة")}</summary>
          <p>
          {t(
            "A service group assigns the selected accounts to the recipient. The unit default covers its remaining accounts. Each share is part of cost, rounded per account.",
            "서비스 그룹을 지정하면 해당 계정의 원가가 선택한 대상으로 이동합니다. 나머지 계정에는 해당 대상의 기본값을 적용합니다. 내부 부담액은 원가에 포함되며 계정별로 반올림합니다.",
            "تنقل مجموعة الخدمات تكلفة حساباتها إلى الجهة المحددة. تنطبق قاعدة الوحدة على الحسابات المتبقية. الحصة جزء من التكلفة وتقرّب لكل حساب.",
          )}
          </p>
        </details>
      )}
      {edit ? (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void save();
          }}
        >
          <fieldset disabled={busy}>
            {retire ? (
              <p>
                <bdi>{edit.Name}</bdi> · {line(edit)}
              </p>
            ) : (
              <>
                <label>
                  {name}
                  <input
                    required
                    value={edit.Name}
                    maxLength={64}
                    onChange={(e) => patch({ Name: e.target.value })}
                  />
                </label>
                {duplicate && (
                  <small role="alert">
                    {t(
                      "Choose a different name.",
                      "다른 이름을 입력하세요.",
                      "اختر اسما آخر.",
                    )}
                  </small>
                )}
                {kind === "unit" && !group && (
                  <label>
                    {t("Division", "상위 부서", "القسم")}
                    <select
                      value={edit.Division}
                      onChange={(e) => patch({ Division: e.target.value })}
                    >
                      {divisions.map((x) => (
                        <option key={x} value={x}>
                          {names[x] ?? x}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                {kind === "group" && (
                  <>
                    <label>
                      {t(
                        "Service or account",
                        "서비스 또는 계정 검색",
                        "الخدمة أو الحساب",
                      )}
                      <input
                        type="search"
                        value={search}
                        onChange={(e) => find(e.target.value)}
                      />
                    </label>
                    <strong>
                      {t(
                        "Selected accounts",
                        "선택한 계정",
                        "الحسابات المحددة",
                      )}{" "}
                      · {accounts.length}
                    </strong>
                    <div className="pf-members">
                      {effects.map((a) => (
                        <label key={a.Account}>
                          <input
                            type="checkbox"
                            checked={accounts.includes(a.Account)}
                            onChange={(e) =>
                              patch({
                                Accounts: e.target.checked
                                  ? [...accounts, a.Account]
                                  : accounts.filter((id) => id !== a.Account),
                              })
                            }
                          />
                          <bdi>
                            {a.Name} · {a.Account}
                            {a.Service !== a.Name ? " · " + a.Service : ""}
                          </bdi>
                        </label>
                      ))}
                      {!effects.length && (
                        <p>{t("No matches", "검색 결과 없음", "لا نتائج")}</p>
                      )}
                    </div>
                  </>
                )}
                {kind === "policy" && (
                  <>
                    <label>
                      {t("Recipient", "배분 대상", "الجهة المستفيدة")}
                      <select
                        required
                        value={edit.Target}
                        onChange={(e) => patch({ Target: e.target.value })}
                      >
                        <option value="">{t("Select", "선택", "اختر")}</option>
                        {units.map((u) => (
                          <option value={u.ID} key={u.ID}>
                            {u.Name} · {u.ID}
                          </option>
                        ))}
                      </select>
                    </label>
                    <label>
                      {labels.group}
                      <select
                        value={edit.Group}
                        onChange={(e) => patch({ Group: e.target.value })}
                      >
                        <option value="">{groupName("")}</option>
                        {list
                          .filter((x) => x.Kind === "group")
                          .map((x) => (
                            <option value={x.ID} key={x.ID}>
                              {x.Name} ({x.Accounts?.length})
                            </option>
                          ))}
                      </select>
                    </label>
                    <label>
                      {t(
                        "Internal share (%)",
                        "내부 부담률 (%)",
                        "نسبة الحصة الداخلية (%)",
                      )}
                      <input
                        type="number"
                        required
                        min={1}
                        max={100}
                        step={1}
                        value={edit.Percent || ""}
                        onChange={(e) =>
                          patch({ Percent: Number(e.target.value) })
                        }
                      />
                    </label>
                    <div className="pf-policy-dates">
                      {date("From", t("First month", "시작 월", "شهر البدء"))}
                      {date(
                        "Through",
                        t(
                          "Last month (inclusive)",
                          "종료 월 (포함)",
                          "آخر شهر مشمول",
                        ),
                      )}
                    </div>
                    {pending && (
                      <small role="alert">
                        {t(
                          "The period includes a pending or approved month.",
                          "승인 대기 또는 승인 완료 월이 포함되어 있습니다.",
                          "تشمل الفترة شهرا قيد المراجعة أو معتمدا.",
                        )}
                      </small>
                    )}
                    {edit.From > edit.Through && (
                      <small role="alert">
                        {t(
                          "Check the last month.",
                          "종료 월을 확인하세요.",
                          "تحقق من آخر شهر.",
                        )}
                      </small>
                    )}
                  </>
                )}
              </>
            )}
            {failure && <p role="alert">{failure}</p>}
            <div className="pf-tools">
              <Button
                type="submit"
                variant="primary"
                blocked={!retire && !!disabled}
                busy={busy}
              >
                {retire ? remove : t("Save", "저장", "حفظ")}
              </Button>
              <Button type="button" onClick={() => open()}>
                {cancel}
              </Button>
            </div>
          </fieldset>
        </form>
      ) : (
        <>
          {active.length ? (
            <Grid
              title={labels[kind]}
              t={t}
              head={[
                name,
                t("Details", "설정 내역", "التفاصيل"),
                ...(kind==="policy"?[t("Effective period","적용 기간","فترة السريان")]:[]),
                t("Actions", "관리", "إجراءات"),
              ]}
              rows={active.map((x) => ({
                id: x.ID,
                cells: [
                  <bdi>{x.Name}</bdi>,
                  <bdi>{line(x)}</bdi>,
                  ...(kind==="policy"?[<><bdi>{x.From===x.Through?x.From:x.From+" – "+x.Through}</bdi><small>{policyState(x,d.Month,t)}</small></>]:[]),
                  <div className="pf-tools">
                    <Button onClick={() => open(x)}>{modify}</Button>
                    <Button onClick={() => open(x, true)}>{remove}</Button>
                  </div>,
                ],
              }))}
            />
          ) : (
            <p>
              {t(
                "No custom entries yet.",
                "추가한 항목이 없습니다.",
                "لا توجد عناصر مخصصة بعد.",
              )}
            </p>
          )}
          <a
            href={href("B08", {
              area: "",
              account: "",
              provider: "",
              business: "",
            })}
          >
            {names.B08} ›
          </a>
        </>
      )}
      </>}
    </section>
  );
}
