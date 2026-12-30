import type { Directory, Entry } from "./PortfolioDirectory";
import type { FlowProps } from "./PortfolioFlow";
import { periods } from "./portfolio-model";

export type FocusSelector = {
  Account: string;
  SubAccount: string;
  Tag: string;
  Value: string;
  Resource: string;
};
export type FocusProof = {
  Selector: FocusSelector;
  Receipt: string;
  Rows: number;
};
export type FocusReading = {
  Provider: string;
  Account: string;
  SubAccount: string;
  Resource: string;
  Tags: Record<string, string>;
  Month: string;
  Metric: string;
  Quantity: number;
  Rows: number;
};

export const blankSource: FocusSelector = {
  Account: "",
  SubAccount: "",
  Tag: "",
  Value: "",
  Resource: "",
};
export function sourceName(f: FocusSelector) {
  return [
    "FOCUS",
    f.Account,
    f.SubAccount,
    f.Tag && f.Tag + "=" + f.Value,
    f.Resource,
  ]
    .filter(Boolean)
    .join(" · ");
}
function matches(r: FocusReading, f: FocusSelector, unit?: Entry) {
  return (
    !!unit &&
    r.Month >= unit.From &&
    r.Month <= unit.Through &&
    r.Account === f.Account &&
    (!f.SubAccount || f.SubAccount === r.SubAccount) &&
    (!f.Resource || f.Resource === r.Resource) &&
    (!f.Tag || (!!f.Value && r.Tags?.[f.Tag] === f.Value))
  );
}
export function previewSource(
  book: Directory,
  editing?: Entry,
  unit?: Entry,
  metric?: string,
) {
  const f = editing?.Meter?.Focus;
  const sources = book.Focus ?? [];
  const hits = f ? sources.filter((r) => matches(r, f, unit)) : [];
  const others = (book.Entries ?? []).filter(
    (x) => x.ID !== editing?.ID && x.Meter?.Focus,
  );
  const conflict = others.find((x) => {
    const org = book.Entries?.find((o) => o.ID === x.Meter!.Unit);
    return hits.some((r) => matches(r, x.Meter!.Focus!, org));
  });
  const mixed = hits.some((r) => r.Metric !== metric);
  return {
    hits,
    conflict,
    mixed,
    invalid: !hits.length || !!conflict || mixed,
  };
}
export function SourceFields({
  book,
  unit,
  f,
  metric,
  preview,
  change,
  t,
}: {
  book: Directory;
  unit: Entry;
  f: FocusSelector;
  metric: string;
  preview: ReturnType<typeof previewSource>;
  change: (f: FocusSelector) => void;
  t: FlowProps["t"];
}) {
  const rows = (book.Focus ?? []).filter(
    (r) =>
      r.Metric === metric && r.Month >= unit.From && r.Month <= unit.Through,
  );
  const accounts = rows.filter((r) => r.Account === f.Account);
  const subs = accounts.filter(
    (r) => !f.SubAccount || r.SubAccount === f.SubAccount,
  );
  const tags = subs.filter((r) => !f.Tag || r.Tags?.[f.Tag] === f.Value);
  const all = t("All", "전체", "الكل"),
    choose = t("Choose", "선택", "اختر");
  function field(
    label: string,
    key: keyof FocusSelector,
    values: string[],
    base: FocusSelector,
    required = false,
  ) {
    const choices = [...new Set(values.filter(Boolean))].sort();
    return (
      <label>
        {label}
        <select
          value={f[key]}
          onChange={(e) => change({ ...base, [key]: e.target.value })}
          disabled={!choices.length}
        >
          <option value="">{required ? choose : all}</option>
          {choices.map((v) => (
            <option key={v} value={v}>
              {key === "Account"
                ? rows.find((r) => r.Account === v)?.Provider + " · "
                : ""}
              {v}
            </option>
          ))}
        </select>
      </label>
    );
  }
  return (
    <>
      <p>
        {t(
          "Choose a billing account with the same usage unit. All selected filters must match. Quantities update after source verification.",
          "같은 사용량 단위의 청구 계정을 선택하세요. 선택한 조건을 모두 충족하는 행만 원천 검증 후 자동 집계합니다.",
          "اختر حساب فوترة بوحدة استهلاك مطابقة. تُجمع تلقائيًا الصفوف المطابقة لجميع الشروط بعد التحقق من المصدر.",
        )}
      </p>
      <div className="org-fields">
        {field(
          t("Billing account", "청구 계정", "حساب الفوترة"),
          "Account",
          rows.map((r) => r.Account),
          blankSource,
          true,
        )}
        {f.Account && (
          <>
            {field(
              t("Subaccount", "하위 계정", "الحساب الفرعي"),
              "SubAccount",
              accounts.map((r) => r.SubAccount),
              { ...blankSource, Account: f.Account },
            )}
            {field(
              t("Tag key", "태그 키", "مفتاح الوسم"),
              "Tag",
              subs.flatMap((r) => Object.keys(r.Tags ?? {})),
              { ...f, Value: "", Resource: "" },
            )}
            {f.Tag &&
              field(
                t("Tag value", "태그 값", "قيمة الوسم"),
                "Value",
                subs.map((r) => r.Tags?.[f.Tag]),
                { ...f, Resource: "" },
                true,
              )}
            {field(
              t("Resource", "리소스", "المورد"),
              "Resource",
              tags.map((r) => r.Resource),
              f,
            )}
          </>
        )}
      </div>
      <div aria-live="polite">
        {!rows.length || preview.mixed ? (
          <p>
            {t(
              "No compatible source for this unit and period.",
              "해당 단위와 기간에 맞는 원천 데이터가 없습니다.",
              "لا يوجد مصدر مطابق للوحدة والفترة.",
            )}
          </p>
        ) : preview.conflict ? (
          <p role="alert">
            {t(
              "Already mapped to",
              "이미 연결된 사용량",
              "استهلاك مرتبط مسبقًا",
            )}{" "}
            · {preview.conflict.ID}
          </p>
        ) : (
          f.Account && (
            <div className="org-months">
              {periods.map((m) => {
                const matches = preview.hits.filter((r) => r.Month === m);
                return (
                  <div key={m}>
                    <bdi>{m}</bdi>
                    <br />
                    <strong>
                      {m < unit.From || m > unit.Through ? (
                        t("Outside term", "기간 외", "خارج الفترة")
                      ) : !matches.length ? (
                        t("No match", "일치 없음", "لا تطابق")
                      ) : (
                        <bdi dir="ltr">
                          {matches
                            .reduce((n, r) => n + r.Quantity, 0)
                            .toLocaleString("en-US")}{" "}
                          {metric}
                        </bdi>
                      )}
                    </strong>
                    {!!matches.length && (
                      <small>
                        {" "}
                        · {matches.reduce((n, r) => n + r.Rows, 0)}{" "}
                        {t("rows", "행", "صفًا")}
                      </small>
                    )}
                  </div>
                );
              })}
            </div>
          )
        )}
      </div>
    </>
  );
}
