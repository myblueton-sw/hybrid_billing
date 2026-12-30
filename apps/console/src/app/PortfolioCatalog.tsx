import {
  type FocusSelector,
  SourceFields,
  previewSource,
  blankSource,
  sourceName,
} from "./PortfolioFocusMeter";
import { useState } from "react";
import type { FlowProps } from "./PortfolioFlow";
import type { Entry, Directory } from "./PortfolioDirectory";
import { periods, portfolioHeaders } from "./portfolio-model";
import { Button } from "../shared/controls/Button";
import { Grid } from "./PortfolioTable";

export type Reading = {
  ServiceID: string;
  ProductID: string;
  Unit: string;
  Focus?: FocusSelector;
  Values: Record<string, number>;
};
type Kind = "product" | "service" | "meter";
export function Catalog({
  p,
  book,
  mode,
}: {
  p: FlowProps;
  book: Directory;
  mode: "catalog" | "meter";
}) {
  const { t, data: d, href } = p;
  const rows = book.Entries ?? [];
  const of = (kind: Entry["Kind"]) => rows.filter((x) => x.Kind === kind);
  const products = of("product"),
    services = of("service"),
    orgs = of("org");
  const [editing, set] = useState<Entry>();
  const [removing, remove] = useState(false);
  const [busy, work] = useState(false);
  const [error, say] = useState("");
  const [filter, select] = useState(p.params.get("service-id") ?? "");
  const lookup = (id: string) => rows.find((x) => x.ID === id);
  const name = (id: string) =>
    lookup(id)?.Name ?? d.Units?.find((u) => u.ID === id)?.Name ?? id;
  function path(id: string) {
    const parts = [name(id)];
    for (let i = 0; i < 9; i++) {
      const x = lookup(id);
      if (x?.Kind !== "org") break;
      id = x.Division;
      parts.unshift(name(id));
    }
    return parts.join(" / ");
  }
  const meter = editing?.Meter;
  const unit = lookup(meter?.Unit ?? "");
  const current = lookup(meter?.ServiceID ?? filter);
  const titles = {
    product: t("Product", "제품", "المنتج"),
    service: t("Service", "서비스", "الخدمة"),
    meter: t("Monthly usage", "월별 사용량", "الاستهلاك الشهري"),
  };
  const add = {
    product: t("Add product", "제품 추가", "إضافة منتج"),
    service: t("Add service", "서비스 추가", "إضافة خدمة"),
    meter: t("Record usage", "사용량 등록", "تسجيل الاستهلاك"),
  };
  const reading = mode === "meter";
  const org = t("Organization", "조직", "الوحدة التنظيمية"),
    metric = t("Usage unit", "사용량 단위", "وحدة الاستهلاك");
  const edit = t("Edit", "수정", "تعديل"),
    del = t("Remove", "삭제", "حذف"),
    actions = t("Actions", "관리", "إجراءات");
  const choose = t("Choose", "선택", "اختر");
  const kind = editing?.Kind as Kind;
  const referenced = (id: string) =>
    rows.some(
      (x) =>
        x.Meter?.ProductID === id ||
        x.Meter?.ServiceID === id ||
        x.Split?.ServiceID === id ||
        (x.Split?.ServiceID && x.Split.Consumers.some((c) => c.Product === id)),
    );
  const open = (x?: Entry, retire = false) => {
    set(x);
    remove(retire);
    say("");
  };
  function start(k: Kind) {
    open({
      ID: "",
      Kind: k,
      Name: "",
      From: "",
      Through: "",
      Target: "",
      Group: "",
      Percent: 0,
      Accounts: [],
      Division: "",
      Meter:
        k === "meter"
          ? {
              ServiceID: filter || services[0]?.ID || "",
              Unit: "",
              ProductID: products[0]?.ID ?? "",
              Values: {},
            }
          : undefined,
    });
  }
  function patch(v: Partial<Entry>) {
    if (editing) set({ ...editing, ...v });
    say("");
  }
  const duplicate =
    meter &&
    rows.some(
      (x) =>
        x.ID !== editing?.ID &&
        x.Meter?.ServiceID === meter.ServiceID &&
        x.Meter.ProductID === meter.ProductID &&
        x.Meter.Unit === meter.Unit,
    );
  const preview = previewSource(book, editing, unit, current?.Metric);
  const manual = t("Manual", "직접 입력", "إدخال يدوي");
  const invalid = meter
    ? !unit ||
      !meter.ProductID ||
      !current ||
      duplicate ||
      (meter.Focus
        ? preview.invalid
        : !Object.values(meter.Values).length ||
          Object.values(meter.Values).some(
            (n) => !Number.isSafeInteger(n) || n < 0 || n > 1e12,
          ))
    : !editing?.Name.trim() ||
      /[|·]/.test(editing.Name) ||
      (kind === "service" && !editing.Metric?.trim());
  async function save() {
    if (!editing || busy || (!removing && invalid)) return;
    work(true);
    say("");
    try {
      const r = await fetch("/api/v1/demo/portfolio", {
        method: "POST",
        redirect: "error",
        headers: portfolioHeaders(p.csrf),
        body: JSON.stringify({
          Action: removing ? "retire-entry" : "save-entry",
          InternalProfile: "group",
          Version: d.Version,
          Month: d.Month,
          Revision: book.Revision,
          Entry: {
            ...editing,
            Meter: meter?.Focus ? { ...meter, Values: {} } : meter,
            Name: editing.Name.trim(),
            Metric: editing.Metric?.trim(),
          },
        }),
      });
      if (!r.ok) {
        say(
          r.status === 409
            ? t(
                "Check locked months or refresh for the latest revision.",
                "잠긴 월을 확인하거나 새로 고침하세요.",
                "تحقق من الأشهر المقفلة أو حدّث الصفحة.",
              )
            : t(
                "Check duplicate names and linked rules. Each active month needs readings and a positive total.",
                "이름 중복과 연결된 배분 규칙을 확인하세요. 적용 월마다 사용량이 필요하며 합계는 0보다 커야 합니다.",
                "تحقق من تكرار الاسم والقواعد المرتبطة. يجب إدخال قراءات بمجموع موجب لكل شهر نشط.",
              ),
        );
        return;
      }
      open();
      p.reload();
    } catch {
      say(
        t(
          "Refresh to verify the result.",
          "새로 고침해 저장 결과를 확인하세요.",
          "حدّث الصفحة للتحقق من الحفظ.",
        ),
      );
    } finally {
      work(false);
    }
  }
  const buttons = (x: Entry) => (
    <div className="pf-tools">
      <Button size="compact" onClick={() => open(x)}>
        {edit}
      </Button>
      {!referenced(x.ID) && (
        <Button size="compact" onClick={() => open(x, true)}>
          {del}
        </Button>
      )}
    </div>
  );
  const options = (xs: Entry[]) =>
    xs.map((x) => (
      <option key={x.ID} value={x.ID}>
        {x.Kind === "org" ? path(x.ID) : x.Name} · {x.ID}
      </option>
    ));
  const picker = (
    key: "ServiceID" | "ProductID" | "Unit",
    caption: string,
    items: Entry[],
  ) =>
    meter && (
      <label>
        {caption}
        <select
          disabled={!!editing?.ID}
          value={meter[key]}
          onChange={(e) =>
            patch({
              Meter: {
                ...meter,
                Focus: meter.Focus ? blankSource : undefined,
                [key]: e.target.value,
                Values: {},
              },
            })
          }
        >
          <option value="">{choose}</option>
          {options(items)}
        </select>
      </label>
    );
  const help = t(
    "Map verified FOCUS usage or enter whole units manually. Leave missing months blank and enter 0 for no usage.",
    "검증된 FOCUS 사용량을 연결하거나 직접 입력하세요. 직접 입력 시 정수로 입력하고 미확인 월은 비워 두세요. 사용하지 않은 월은 0을 입력하세요.",
    "اربط استهلاك FOCUS المتحقق منه أو أدخله يدويًا. أدخل أعدادًا صحيحة واترك المفقود فارغًا وأدخل 0 عند عدم الاستخدام.",
  );
  if (editing)
    return (
      <div className="org-map">
        <h2>
          {removing ? del : editing.ID ? edit : add[kind]}{" "}
          {editing.ID && (
            <>
              {" · "}{titles[kind]}{" · "}<bdi dir="ltr">{editing.ID}</bdi>
            </>
          )}
        </h2>
        {removing ? (
          <p>
            {meter
              ? name(meter.ServiceID) +
                " · " +
                name(meter.ProductID) +
                " · " +
                path(meter.Unit)
              : editing.Name}{" "}
            ·{" "}
            {t(
              "Remove this entry?",
              "이 항목을 삭제할까요?",
              "حذف هذا العنصر؟",
            )}
          </p>
        ) : meter ? (
          <>
            <p>{help}</p>
            <div className="org-fields">
              {picker("ServiceID", titles.service, services)}
              {picker("ProductID", titles.product, products)}
              {picker("Unit", org, orgs)}
            </div>
            {unit && current && (
              <>
                <h3>
                  {titles.meter} · <bdi>{current.Metric}</bdi>
                </h3>
                <label>
                  {t("Usage source", "사용량 원천", "مصدر الاستهلاك")}
                  <select
                    value={meter.Focus ? "focus" : "manual"}
                    onChange={(e) =>
                      patch({
                        Meter: {
                          ...meter,
                          Focus:
                            e.target.value === "focus"
                              ? blankSource
                              : undefined,
                          Values: meter.Focus ? {} : meter.Values,
                        },
                      })
                    }
                  >
                    <option value="manual">{manual}</option>
                    <option value="focus">
                      {t(
                        "FOCUS · Automatic",
                        "FOCUS · 자동 집계",
                        "FOCUS · تجميع تلقائي",
                      )}
                    </option>
                  </select>
                </label>
                {meter.Focus ? (
                  <SourceFields
                    book={book}
                    unit={unit}
                    metric={current.Metric!}
                    f={meter.Focus}
                    preview={preview}
                    t={t}
                    change={(Focus) => patch({ Meter: { ...meter, Focus } })}
                  />
                ) : (
                  <div className="org-months">
                    {periods.map((m) => {
                      const outside = m < unit.From || m > unit.Through;
                      const locked = book.Locked?.includes(m);
                      return (
                        <label key={m}>
                          <bdi>{m}</bdi>
                          {outside ? (
                            t("Outside term", "기간 외", "خارج الفترة")
                          ) : (
                            <input
                              type="number"
                              min={0}
                              max={1e12}
                              step={1}
                              dir="ltr"
                              readOnly={locked}
                              value={meter.Values[m] ?? ""}
                              onChange={(e) => {
                                const values = { ...meter.Values };
                                if (!e.target.value) delete values[m];
                                else values[m] = Number(e.target.value);
                                patch({ Meter: { ...meter, Values: values } });
                              }}
                            />
                          )}{" "}
                          {locked && (
                            <small>{t("Locked", "잠김", "مقفل")}</small>
                          )}
                        </label>
                      );
                    })}
                  </div>
                )}
              </>
            )}
            {duplicate && (
              <p role="alert">
                {t(
                  "Edit the existing reading for this organization and product.",
                  "이 조직과 제품의 기존 사용량을 수정하세요.",
                  "عدّل القراءة الحالية لهذه الوحدة والمنتج.",
                )}
              </p>
            )}
          </>
        ) : (
          <div className="org-fields">
            <label>
              {titles[kind]}
              <input
                value={editing.Name}
                maxLength={kind === "service" ? 22 : 23}
                onChange={(e) => patch({ Name: e.target.value })}
              />
            </label>
            {kind === "service" && (
              <label>
                {metric}
                <input
                  list="org-focus-units"
                  value={editing.Metric ?? ""}
                  disabled={!!editing.ID && referenced(editing.ID)}
                  maxLength={24}
                  onChange={(e) => patch({ Metric: e.target.value })}
                />
                <datalist id="org-focus-units">
                  {[...new Set(book.Focus?.map((r) => r.Metric))]
                    .sort()
                    .map((v) => (
                      <option key={v} value={v} />
                    ))}
                </datalist>
              </label>
            )}
          </div>
        )}
        {error && <p role="alert">{error}</p>}
        <div className="pf-tools">
          <Button
            variant="primary"
            busy={busy}
            blocked={busy || !!(!removing && invalid)}
            onClick={() => void save()}
          >
            {removing ? del : t("Save", "저장", "حفظ")}
          </Button>
          <Button blocked={busy} onClick={() => open()}>
            {t("Cancel", "취소", "إلغاء")}
          </Button>
        </div>
      </div>
    );
  const ready = products.length && services.length && orgs.length;
  return (
    <div className="org-map">
      {reading ? (
        <>
          <div className="pf-row">
            <h2>{titles.meter}</h2>
            {!!ready && (
              <Button variant="primary" onClick={() => start("meter")}>
                {add.meter}
              </Button>
            )}
          </div>
          <p>{help}</p>
          {!ready ? (
            <p>
              {t(
                "Add a product, service and organization first.",
                "제품, 서비스, 조직을 먼저 등록하세요.",
                "أضف منتجًا وخدمة ووحدة أولًا.",
              )}{" "}
              <a href={href("B03", { manage: "catalog" })}>
                {titles.product} · {titles.service}
              </a>{" "}
              <a href={href("O04", { manage: "org" })}>{org}</a>
            </p>
          ) : (
            <>
              <label>
                {titles.service}
                <select value={filter} onChange={(e) => select(e.target.value)}>
                  <option value="">{t("All", "전체", "الكل")}</option>
                  {options(services)}
                </select>
              </label>
              <Grid
                title={titles.meter}
                t={t}
                head={[
                  titles.service + " · " + titles.product,
                  org,
                  ...periods,
                  actions,
                ]}
                rows={of("meter")
                  .filter((x) => !filter || filter === x.Meter?.ServiceID)
                  .map((x) => {
                    const r = x.Meter!;
                    return {
                      id: x.ID,
                      cells: [
                        <bdi>
                          {name(r.ServiceID)} · {name(r.ProductID)}{" "}
                          <small>({lookup(r.ServiceID)?.Metric})</small>
                          <br />
                          <small>
                            {r.Focus ? sourceName(r.Focus) : manual}
                          </small>
                        </bdi>,
                        <bdi>
                          {path(r.Unit)} · {r.Unit}
                        </bdi>,
                        ...periods.map((m) => (
                          <bdi dir="ltr">
                            {r.Values[m]?.toLocaleString("en-US") ?? "—"}
                          </bdi>
                        )),
                        buttons(x),
                      ],
                    };
                  })}
              />
              <a href={href("B03", { manage: "split" })}>
                {t(
                  "Product allocation",
                  "제품·서비스 배분",
                  "توزيع المنتجات والخدمات",
                )}{" "}
                ›
              </a>
            </>
          )}
        </>
      ) : (
        <>
          {(["product", "service"] as const).map((k) => (
            <section key={k}>
              <div className="pf-row">
                <h2>{titles[k]}</h2>
                <Button onClick={() => start(k)}>{add[k]}</Button>
              </div>
              <Grid
                title={titles[k]}
                t={t}
                head={[
                  titles[k],
                  "ID",
                  ...(k === "service" ? [metric] : []),
                  actions,
                ]}
                rows={of(k).map((x) => ({
                  id: x.ID,
                  cells: [
                    <bdi>{x.Name}</bdi>,
                    x.ID,
                    ...(k === "service" ? [x.Metric] : []),
                    buttons(x),
                  ],
                }))}
              />
            </section>
          ))}
          <a href={href("B03", { manage: "meter" })}>{titles.meter} ›</a>
        </>
      )}
    </div>
  );
}
