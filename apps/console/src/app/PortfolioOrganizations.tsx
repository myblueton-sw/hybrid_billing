import {policyState} from "./portfolio-model";
import type { FocusProof } from "./PortfolioFocusMeter";
import { useState } from "react";
import type { FlowProps } from "./PortfolioFlow";
import {
  periods,
  format,
  portfolioHeaders,
  clearScope,
} from "./portfolio-model";
import type { Directory, Entry } from "./PortfolioDirectory";
import { Button } from "../shared/controls/Button";
import { Grid } from "./PortfolioTable";
import "./portfolio-organizations.css";

type Consumer = { Unit: string; Product: string; Weight: number };
export type ProductSplit = {
  ServiceID?: string;
  Metered?: boolean;
  Source: string;
  Owner: string;
  Consumers: Consumer[];
};
export type ProductInput = {
  Account: string;
  Parent: string;
  Affiliate: string;
  Provider: string;
  Service: string;
  Cost: number[];
};
export type ProductBasis = {
  Meter?: {
    Focus?: FocusProof;
    ReadingID: string;
    Metric: string;
    Quantity: number;
    Total: number;
  };
  ServiceID?: string;
  ProductID?: string;
  Account: string;
  Source: string;
  Service: string;
  Owner: string;
  Product: string;
  Consumer: string;
  Weight: number;
  SourceCost: number;
  Amount: number;
};

function divide(cents: number, weights: number[], rows: Consumer[]) {
  const total = BigInt(weights.reduce((a, b) => a + b, 0));
  const products = weights.map((w) => BigInt(cents) * BigInt(w));
  const result = products.map((v) => Number(v / total));
  const order = products
    .map((v, i) => ({ i, r: Number(v % total) }))
    .sort(
      (a, b) => b.r - a.r || rows[a.i].Unit.localeCompare(rows[b.i].Unit, "en"),
    );
  for (const { i } of order.slice(0, cents - result.reduce((a, b) => a + b, 0)))
    result[i]++;
  return result;
}

function preview(cents: number, rate: number, rows: Consumer[]) {
  const costs = divide(
    cents,
    rows.map((r) => r.Weight),
    rows,
  );
  const charge = Number((BigInt(cents) * BigInt(rate) + 50n) / 100n);
  return { cents, charge, costs, shares: divide(charge, costs, rows) };
}

export function Organizations({
  p,
  book,
  mode,
}: {
  p: FlowProps;
  book: Directory;
  mode: "org" | "split";
}) {
  const { t, href, names, data: d } = p;
  const mapping = mode === "split";
  const entries = book.Entries ?? [];
  const products = entries.filter((x) => x.Kind === "product");
  const services = entries.filter((x) => x.Kind === "service");
  const catalogName = (id: string) =>
    entries.find((x) => x.ID === id)?.Name ?? id;
  const nodes = entries.filter((e) => e.Kind === "org");
  const rules = entries.filter((e) => e.Kind === "split");
  const roots = (d.Units ?? []).filter((u) => u.Division === "Mirae Group");
  const [root, choose] = useState(
    roots.find((r) => r.ID === p.params.get("affiliate"))?.ID ??
      roots[0]?.ID ??
      "",
  );
  const [item, set] = useState<Entry>();
  const [busy, working] = useState(false);
  const [remove, confirm] = useState(false);
  const [message, say] = useState("");
  const affiliate = t("Affiliate", "계열사", "الشركة التابعة");
  const organization = t("Organization", "조직", "الوحدة التنظيمية");
  const add = t("Add organization", "조직 추가", "إضافة وحدة");
  const configure = t(
    "Map product and service",
    "제품·서비스 매핑",
    "ربط المنتج والخدمة",
  );
  const create = mapping ? configure : add;
  const change = t("Edit", "수정", "تعديل");
  const del = t("Remove", "삭제", "حذف");
  const cost = t("Assigned cost", "귀속 원가", "التكلفة المخصصة");
  const share = t("Internal share", "내부 부담액", "الحصة الداخلية");
  const product = t("Product", "제품", "المنتج");
  const target = t("Consumer", "비용 부담 조직", "الوحدة المستفيدة");
  const weight = t("Weight (%)", "배분율 (%)", "الوزن (%)");
  const owner = t("Service owner", "서비스 담당 조직", "مالك الخدمة");
  const period = t("Period", "적용 기간", "الفترة");
  const sources = book.Inputs ?? [];
  const tree = [
    { ID: root, Name: roots.find((u) => u.ID === root)?.Name ?? "", depth: 0 },
  ];
  function walk(id: string, depth: number) {
    for (const child of nodes.filter((n) => n.Division === id)) {
      tree.push({ ...child, depth });
      walk(child.ID, depth + 1);
    }
  }
  walk(root, 1);
  const label = (id: string) => {
    const u = d.Units?.find((v) => v.ID === id);
    return u ? u.Name + " · " + u.ID : id;
  };
  const selectUnits = tree.map((u) => (
    <option key={u.ID} value={u.ID}>
      {"　".repeat(u.depth) + label(u.ID)}
    </option>
  ));
  function open(entry?: Entry, retire = false) {
    set(entry);
    confirm(retire);
    say("");
  }
  const source = sources.find((s) => s.Account === item?.Split?.Source);
  const newest = d.Month;
  const serviceID = item?.Split?.ServiceID;
  const metric = services.find((x) => x.ID === serviceID)?.Metric;
  const metered = !!item?.Split?.Metered;
  const legacy = !!item?.ID && !serviceID;
  const fixed = t("Fixed percentages", "고정 비율", "نسب ثابتة");
  const dynamic = t("Monthly usage", "월별 사용량", "الاستهلاك الشهري");
  const reading = (service: string, r: Consumer, m: string) =>
    entries.find(
      (x) =>
        x.Meter &&
        x.Meter.ServiceID === service &&
        x.Meter.ProductID === r.Product &&
        x.Meter.Unit === r.Unit,
    )?.Meter?.Values[m];
  const [focusMonth, show] = useState(newest);

  const blank = (parent = root): Entry => ({
    ID: "",
    Kind: mode,
    Division: mapping ? "" : parent,
    From: mapping ? newest : periods[0],
    Through: mapping ? newest : periods[3],
    Name: mapping ? (services[0]?.Name ?? "") : "",
    Percent: mapping ? 15 : 0,
    Accounts: [],
    Group: "",
    Target: mapping ? root : "",
    Split: mapping
      ? {
          Source: "",
          ServiceID: services[0]?.ID,
          Owner: root,
          Consumers: [
            { Unit: "", Product: products[0]?.ID ?? "", Weight: 100 },
          ],
        }
      : undefined,
  });
  const rows = item?.Split?.Consumers ?? [];
  const total = rows.reduce((sum, r) => sum + r.Weight, 0);
  function patch(fields: Partial<Entry>) {
    if (item) set({ ...item, ...fields });
    say("");
  }
  function split(fields: Partial<ProductSplit>) {
    if (item?.Split) patch({ Split: { ...item.Split, ...fields } });
  }
  function update(index: number, fields: Partial<Consumer>) {
    split({
      Consumers: rows.map((r, i) => (i === index ? { ...r, ...fields } : r)),
    });
  }
  const months = periods.filter(
    (m) => item && m >= item.From && m <= item.Through,
  );
  const locked = months.some((m) => book.Locked?.includes(m));
  const conflicts = entries.some(
    (e) =>
      item &&
      e.ID !== item.ID &&
      e.From <= item.Through &&
      e.Through >= item.From &&
      ((e.Kind === "split" && e.Split?.Source === source?.Account) ||
        (e.Kind === "policy" &&
          !!e.Group &&
          entries
            .find((g) => g.ID === e.Group)
            ?.Accounts?.includes(source?.Account ?? ""))),
  );
  const inRange = (id: string) => {
    const node = nodes.find((n) => n.ID === id);
    return (
      !node ||
      (!!item && node.From <= item.From && node.Through >= item.Through)
    );
  };
  const byMonth = months.map((month) => ({
    month,
    weights: rows.map((r) =>
      metered ? reading(serviceID!, r, month) : r.Weight,
    ),
  }));
  const missing = byMonth.find((a) => a.weights.some((v) => v == null));
  const zero = byMonth.find((a) => a.weights.every((v) => v === 0));
  const validWeights = metered
    ? !missing && !zero
    : total === 100 &&
      rows.every(
        (r) => Number.isInteger(r.Weight) && r.Weight > 0 && r.Weight <= 100,
      );
  const validRate =
    !!item &&
    Number.isInteger(item.Percent) &&
    item.Percent > 0 &&
    item.Percent <= 100;
  const amounts =
    source && validWeights && validRate
      ? byMonth.map(({ month, weights }) => ({
          ...preview(
            source.Cost[periods.indexOf(month)],
            item!.Percent,
            rows.map((r, i) => ({ ...r, Weight: weights[i]! })),
          ),
          month,
          weights,
          total: weights.reduce<number>((a, v) => a + v!, 0),
        }))
      : [];
  const selected = amounts.find((a) => a.month === focusMonth) ?? amounts[0];
  const error =
    !item || remove
      ? ""
      : !months.length
        ? t("Check the dates.", "적용 기간을 확인하세요.", "تحقق من الفترة.")
        : !mapping
          ? !inRange(item.Division)
            ? t(
                "Use dates within the parent period.",
                "상위 조직의 적용 기간 안에서 선택하세요.",
                "اختر فترة ضمن فترة الوحدة الأم.",
              )
            : ""
          : locked
            ? t(
                "A submitted month is locked.",
                "승인을 요청한 달은 변경할 수 없습니다.",
                "لا يمكن تعديل شهر مرسل للاعتماد.",
              )
            : conflicts
              ? t(
                  "Another policy covers this source and period.",
                  "같은 원천과 기간에 적용되는 배분 정책이 있습니다.",
                  "تغطي سياسة أخرى هذا المصدر والفترة.",
                )
              : metered && missing
                ? missing.month +
                  " · " +
                  t(
                    "Record usage for each consumer.",
                    "부담 조직별 사용량을 등록하세요.",
                    "سجّل استهلاك كل مستفيد.",
                  )
                : metered && zero
                  ? zero.month +
                    " · " +
                    t(
                      "Total usage must be positive.",
                      "사용량 합계가 0이라 배분할 수 없습니다.",
                      "يجب أن يكون إجمالي الاستهلاك موجبًا.",
                    )
                  : !validWeights
                    ? t(
                        "Weights must total 100%.",
                        "배분율 합계를 100%로 맞추세요.",
                        "يجب أن يكون مجموع الأوزان 100٪.",
                      )
                    : !validRate
                      ? t(
                          "Use a rate from 1 to 100.",
                          "내부 부담률은 1~100%입니다.",
                          "أدخل نسبة بين 1 و100.",
                        )
                      : rows.some(
                            (r, i) =>
                              r.Unit &&
                              rows.findIndex((a) => a.Unit === r.Unit) !== i,
                          )
                        ? t(
                            "Select each organization once.",
                            "같은 조직을 두 번 지정할 수 없습니다.",
                            "اختر كل وحدة مرة واحدة.",
                          )
                        : !inRange(item.Split!.Owner) ||
                            rows.some((r) => !inRange(r.Unit))
                          ? t(
                              "Check the organization dates.",
                              "조직의 적용 기간을 확인하세요.",
                              "تحقق من فترات الوحدات.",
                            )
                          : amounts.some((a) =>
                                a.costs.some((n, i) => !n && a.weights[i]),
                              )
                            ? t(
                                "A share is below one cent.",
                                "1센트 미만 배분 항목이 있습니다.",
                                "توجد حصة أقل من سنت واحد.",
                              )
                            : "";
  const invalid =
    !!error ||
    !item?.Name.trim() ||
    (mapping && (!source || rows.some((r) => !r.Unit || !r.Product.trim())));
  async function save() {
    if (!item || busy || (!remove && invalid)) return;
    working(true);
    say("");
    try {
      const res = await fetch("/api/v1/demo/portfolio", {
        method: "POST",
        redirect: "error",
        headers: portfolioHeaders(p.csrf),
        body: JSON.stringify({
          Action: remove ? "retire-entry" : "save-entry",
          InternalProfile: "group",
          Month: d.Month,
          Version: d.Version,
          Revision: book.Revision,
          Entry: {
            ...item,
            Name: item.Name.trim(),
            Split: item.Split && {
              ...item.Split,
              Consumers: rows.map((r) => ({ ...r, Product: r.Product.trim() })),
            },
          },
        }),
      });
      if (!res.ok) {
        say(
          res.status === 409
            ? t(
                "The month is locked or data changed. Refresh to check.",
                "잠긴 기간이거나 데이터가 변경됐습니다. 새로 고침하세요.",
                "الشهر مقفل أو البيانات تغيرت. حدّث الصفحة.",
              )
            : t(
                "Check names, linked organizations and overlapping periods.",
                "이름 중복, 연결된 조직, 적용 기간을 확인하세요.",
                "تحقق من الأسماء والوحدات المرتبطة وتداخل الفترات.",
              ),
        );
        return;
      }
      open();
      p.reload();
    } catch {
      say(
        t(
          "Refresh to check the saved result.",
          "새로 고침해 저장 결과를 확인하세요.",
          "حدّث الصفحة للتحقق من الحفظ.",
        ),
      );
    } finally {
      working(false);
    }
  }
  const actions = (x: Entry) => (
    <div className="pf-tools">
      <Button size="compact" onClick={() => open(x)}>
        {change}
      </Button>
      <Button size="compact" onClick={() => open(x, true)}>
        {del}
      </Button>
    </div>
  );
  const date = (key: "From" | "Through", title: string) => (
    <label>
      {title}
      <select
        value={item?.[key]}
        onChange={(ev) => patch({ [key]: ev.target.value })}
      >
        {periods.map((m) => (
          <option key={m}>{m}</option>
        ))}
      </select>
    </label>
  );
  function allocation(x: Entry) {
    if (d.Month < x.From || d.Month > x.Through) return;
    const split = x.Split!;
    const cents = sources.find((s) => s.Account === split.Source)?.Cost[
      periods.indexOf(d.Month)
    ];
    const weights = split.Consumers.map((c) =>
      split.Metered ? reading(split.ServiceID!, c, d.Month) : c.Weight,
    );
    if (
      cents == null ||
      weights.some((v) => v == null) ||
      !weights.some((v) => v)
    )
      return;
    if (!cents)
      return { costs: weights.map(() => 0), shares: weights.map(() => 0) };
    return preview(
      cents,
      x.Percent,
      split.Consumers.map((c, i) => ({ ...c, Weight: weights[i]! })),
    );
  }
  const link = (id: string, area: string, month = d.Month, account = "") =>
    href(id, {
      ...clearScope,
      area,
      account,
      unit: account ? area : "",
      "cycle-month": month,
    });
  return (
    <div className="org-map">
      <div className="pf-row">
        <label>
          {affiliate}
          <select
            value={root}
            disabled={!!item}
            onChange={(ev) => {
              choose(ev.target.value);
              location.hash = href(p.screen, {
                manage: mode,
                affiliate: ev.target.value,
              });
            }}
          >
            {roots.map((u) => (
              <option key={u.ID} value={u.ID}>
                {label(u.ID)}
              </option>
            ))}
          </select>
        </label>
        {!item && mapping && (!products.length || !services.length) ? (
          <a href={href("B03", { manage: "catalog" })}>
            {t(
              "Add products and services first",
              "제품과 서비스를 먼저 등록하세요",
              "أضف المنتجات والخدمات أولًا",
            )}{" "}
            ›
          </a>
        ) : (
          !item && (
            <Button variant="primary" onClick={() => open(blank())}>
              {create}
            </Button>
          )
        )}
      </div>
      {!item && (!mapping || !rules.some((x) => x.Target === root)) && (
        <p>
          {mapping
            ? t(
                "Map one source to products. The source budget retains the unrecovered balance.",
                "원천 항목을 제품별로 나눕니다. 내부 부담액을 제외한 잔여 원가는 원천 예산에 남습니다.",
                "وزّع المصدر على المنتجات. يبقى الرصيد غير المحمّل في ميزانية المصدر.",
              )
            : t(
                "Choose a parent to add a team. Selecting a parent includes its descendants once.",
                "상위 조직을 선택해 하위 조직을 추가하세요. 상위 조직을 조회하면 하위 조직까지 한 번씩 포함합니다.",
                "أضف الوحدات تحت الوحدة الأم. يشمل اختيارها كل فرع مرة واحدة.",
              )}
        </p>
      )}
      {!item && !mapping && (
        <ul className="org-tree">
          {tree.map((u) => {
            const entry = nodes.find((n) => n.ID === u.ID);
            return (
              <li key={u.ID}>
                <div style={{ paddingInlineStart: u.depth + "rem" }}>
                  <a href={link("B08", u.ID)}>
                    <bdi>{label(u.ID)}</bdi>
                  </a>
                  {entry && (
                    <small>
                      <bdi>
                        {entry.From} – {entry.Through}
                      </bdi>
                    </small>
                  )}
                </div>
                <div className="pf-tools">
                  {u.depth < 8 && (
                    <Button size="compact" onClick={() => open(blank(u.ID))}>
                      {t("Add child", "하위 조직 추가", "إضافة فرع")}
                    </Button>
                  )}
                  {entry && actions(entry)}
                </div>
              </li>
            );
          })}
        </ul>
      )}
      {!item && mapping && (
        <Grid
          t={t}
          title={configure}
          head={[
            t("Service", "서비스", "الخدمة"),
            product + " · " + target,
            period,
            t("Recovery rate", "내부 부담률", "نسبة التحميل"),
            t("Actions", "관리", "إجراءات"),
          ]}
          rows={rules
            .filter((x) => x.Target === root)
            .map((x) => {
              const amounts = allocation(x);
              return {
                id: x.ID,
                cells: [
                  <>
                    <bdi>{x.Name}</bdi> · {x.Split!.Metered ? dynamic : fixed}
                    <small>
                      <bdi>{x.Split!.Source}</bdi> · <bdi>{x.ID}</bdi>
                    </small>
                  </>,
                  <>
                    {x.Split!.Consumers.map((c, i) => (
                      <div key={c.Unit}>
                        <a
                          href={link(
                            "B08",
                            c.Unit,
                            d.Month < x.From || d.Month > x.Through
                              ? x.From
                              : d.Month,
                            x.Split!.Source,
                          )}
                        >
                          <bdi>
                            {x.Split!.ServiceID
                              ? catalogName(c.Product)
                              : c.Product}{" "}
                            · {label(c.Unit)}
                          </bdi>
                        </a>
                        {amounts && (
                          <small>
                            <bdi dir="ltr">
                              {x.Split!.Metered
                                ? reading(
                                    x.Split!.ServiceID!,
                                    c,
                                    d.Month,
                                  )?.toLocaleString("en-US") +
                                  " " +
                                  services.find(
                                    (a) => a.ID === x.Split!.ServiceID,
                                  )?.Metric
                                : c.Weight + "%"}
                            </bdi>
                            {" · "}
                            {cost}{" "}
                            <bdi dir="ltr">{format(amounts.costs[i])} USD</bdi>
                            {" · "}
                            {share}{" "}
                            <bdi dir="ltr">{format(amounts.shares[i])} USD</bdi>
                          </small>
                        )}
                      </div>
                    ))}
                  </>,
                  <><bdi>{x.From===x.Through?x.From:x.From+" – "+x.Through}</bdi><small>{policyState(x,d.Month,t)}</small></>,
                  x.Percent + "%",
                  actions(x),
                ],
              };
            })}
        />
      )}
      {item && (
        <>
          <h2>
            {remove ? del : item.ID ? change : create} ·{" "}
            <bdi>{item.Name || label(root)}</bdi>
          </h2>
          {remove ? (
            <p>
              {t(
                "Remove this entry? Linked entries cannot be removed.",
                "이 항목을 삭제할까요? 다른 설정에서 사용 중이면 삭제할 수 없습니다.",
                "حذف هذا العنصر؟ لا يمكن حذف العناصر المرتبطة.",
              )}
            </p>
          ) : (
            <>
              <div className="org-fields">
                {mapping && (
                  <label>
                    {t("Source allocation", "원천 배분 항목", "توزيع المصدر")}
                    <select
                      value={item.Split!.Source}
                      onChange={(ev) => split({ Source: ev.target.value })}
                    >
                      <option value="">
                        {t("Choose source", "원천 선택", "اختر المصدر")}
                      </option>
                      {sources.map((s) => (
                        <option key={s.Account} value={s.Account}>
                          {s.Account} · {s.Provider} · {s.Service}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                <label>
                  {mapping
                    ? t("Business service", "업무 서비스", "خدمة الأعمال")
                    : t("Organization name", "조직명", "اسم الوحدة")}
                  {mapping ? (
                    <select
                      value={serviceID ?? ""}
                      onChange={(ev) => {
                        const id = ev.target.value;
                        if (id)
                          patch({
                            Name: catalogName(id),
                            Split: {
                              ...item.Split!,
                              ServiceID: id,
                              Consumers: rows.map((r) => ({
                                ...r,
                                Product: legacy
                                  ? (products.find((x) => x.Name === r.Product)
                                      ?.ID ?? "")
                                  : r.Product,
                              })),
                            },
                          });
                      }}
                    >
                      {legacy && (
                        <option value="">
                          {item.Name} ·{" "}
                          {t("Legacy label", "기존 직접 입력", "تسمية سابقة")}
                        </option>
                      )}
                      {services.map((x) => (
                        <option key={x.ID} value={x.ID}>
                          {x.Name} · {x.ID}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <input
                      maxLength={64}
                      value={item.Name}
                      onChange={(ev) => patch({ Name: ev.target.value })}
                    />
                  )}
                </label>
                {mapping ? (
                  <label>
                    {owner}
                    <select
                      value={item.Split!.Owner}
                      onChange={(ev) => split({ Owner: ev.target.value })}
                    >
                      {selectUnits}
                    </select>
                  </label>
                ) : (
                  <label>
                    {t("Parent", "상위 조직", "الوحدة الأم")}
                    <select
                      disabled={!!item.ID}
                      value={item.Division}
                      onChange={(ev) => patch({ Division: ev.target.value })}
                    >
                      {selectUnits}
                    </select>
                  </label>
                )}
                {date("From", t("Start month", "시작 월", "شهر البدء"))}
                {date(
                  "Through",
                  t(
                    "End month inclusive",
                    "종료 월 포함",
                    "شهر الانتهاء شاملًا",
                  ),
                )}
                {mapping && (
                  <label>
                    {t(
                      "Recovery rate (%)",
                      "내부 부담률 (%)",
                      "نسبة التحميل (%)",
                    )}
                    <input
                      type="number"
                      min="1"
                      max="100"
                      value={item.Percent || ""}
                      onChange={(ev) =>
                        patch({ Percent: Number(ev.target.value) })
                      }
                    />
                  </label>
                )}
              </div>
              {mapping && (
                <>
                  <div className="org-fields">
                    {!legacy && (
                      <label>
                        {t("Allocation method", "배분 방식", "طريقة التوزيع")}
                        <select
                          value={metered ? "meter" : "fixed"}
                          onChange={(e) =>
                            split({
                              Metered: e.target.value === "meter",
                              Consumers: rows.map((r, i) => ({
                                ...r,
                                Weight:
                                  e.target.value === "meter"
                                    ? 0
                                    : Math.floor(100 / rows.length) +
                                      (i < 100 % rows.length ? 1 : 0),
                              })),
                            })
                          }
                        >
                          <option value="fixed">{fixed}</option>
                          <option value="meter">
                            {dynamic} · {metric}
                          </option>
                        </select>
                      </label>
                    )}
                    {months.length > 1 && (
                      <label>
                        {t("Preview month", "미리보기 월", "شهر المعاينة")}
                        <select
                          value={selected?.month ?? months[0]}
                          onChange={(ev) => show(ev.target.value)}
                        >
                          {months.map((m) => (
                            <option key={m}>{m}</option>
                          ))}
                        </select>
                      </label>
                    )}
                  </div>
                  {metered && (
                    <p>
                      {t(
                        "Estimated by each consumer’s share of recorded usage.",
                        "등록한 사용량 중 각 조직이 차지하는 비율로 계산한 예상 금액입니다.",
                        "تقدير حسب حصة كل وحدة من الاستهلاك المسجل.",
                      )}{" "}
                      <a
                        href={href("B03", {
                          manage: "meter",
                          "service-id": serviceID!,
                        })}
                      >
                        {dynamic} ›
                      </a>
                    </p>
                  )}
                  <div className="pf-row">
                    <h3>
                      {target} ·{" "}
                      <bdi>
                        {metered
                          ? selected
                            ? selected.total.toLocaleString("en-US") +
                              " " +
                              metric
                            : "—"
                          : total + "%"}
                      </bdi>
                    </h3>
                    <Button
                      blocked={rows.length >= 16}
                      onClick={() =>
                        split({
                          Consumers: [
                            ...rows,
                            {
                              Product: rows[0].Product,
                              Unit: "",
                              Weight: metered ? 0 : Math.max(0, 100 - total),
                            },
                          ],
                        })
                      }
                    >
                      {t("Add consumer", "부담 조직 추가", "إضافة مستفيد")}
                    </Button>
                  </div>
                  {rows.map((r, i) => (
                    <div className="org-consumer" key={i}>
                      <label>
                        {product}
                        {!legacy ? (
                          <select
                            value={r.Product}
                            onChange={(ev) =>
                              update(i, { Product: ev.target.value })
                            }
                          >
                            <option value="">
                              {t("Choose", "선택", "اختر")}
                            </option>
                            {products.map((x) => (
                              <option key={x.ID} value={x.ID}>
                                {x.Name} · {x.ID}
                              </option>
                            ))}
                          </select>
                        ) : (
                          <input
                            maxLength={23}
                            value={r.Product}
                            onChange={(ev) =>
                              update(i, { Product: ev.target.value })
                            }
                          />
                        )}
                      </label>
                      <label>
                        {target}
                        <select
                          value={r.Unit}
                          onChange={(ev) =>
                            update(i, { Unit: ev.target.value })
                          }
                        >
                          <option value="">
                            {t("Choose", "선택", "اختر")}
                          </option>
                          {selectUnits}
                        </select>
                      </label>
                      {metered ? (
                        <div>
                          {dynamic}
                          <strong dir="ltr">
                            {selected
                              ? selected.weights[i]?.toLocaleString("en-US") +
                                " / " +
                                selected.total.toLocaleString("en-US")
                              : "—"}
                          </strong>
                        </div>
                      ) : (
                        <label>
                          {weight}
                          <input
                            type="number"
                            min="1"
                            max="100"
                            value={r.Weight || ""}
                            onChange={(ev) =>
                              update(i, { Weight: Number(ev.target.value) })
                            }
                          />
                        </label>
                      )}
                      <div>
                        {share} · {selected?.month}
                        <strong dir="ltr">
                          {selected ? format(selected.shares[i]) + " USD" : "—"}
                        </strong>
                      </div>
                      <Button
                        size="compact"
                        blocked={rows.length === 1}
                        onClick={() =>
                          split({ Consumers: rows.filter((_, j) => i !== j) })
                        }
                      >
                        {del}
                      </Button>
                    </div>
                  ))}
                  {source && (
                    <p>
                      {t("Source budget", "원천 예산", "ميزانية المصدر")} ·{" "}
                      <bdi>
                        {label(source.Affiliate)} · {source.Parent}
                      </bdi>
                    </p>
                  )}
                  {amounts.length > 0 && (
                    <Grid
                      title={period}
                      t={t}
                      head={[
                        period,
                        ...(metered ? [dynamic + " · " + metric] : []),
                        cost + " USD",
                        share + " USD",
                        t(
                          "Remaining cost USD",
                          "잔여 원가 USD",
                          "التكلفة المتبقية USD",
                        ),
                      ]}
                      rows={amounts.map((a) => ({
                        id: a.month,
                        cells: [
                          a.month,
                          ...(metered ? [a.total.toLocaleString("en-US")] : []),
                          ...[a.cents, a.charge, a.cents - a.charge].map(
                            (n) => (
                              <bdi className="pf-num" dir="ltr">
                                {format(n)}
                              </bdi>
                            ),
                          ),
                        ],
                      }))}
                    />
                  )}
                </>
              )}
            </>
          )}
          {(error || message) && <p role="alert">{error || message}</p>}
          <div className="pf-tools">
            <Button
              variant="primary"
              busy={busy}
              blocked={busy || (!remove && invalid)}
              onClick={() => void save()}
            >
              {remove ? del : t("Save", "저장", "حفظ")}
            </Button>
            <Button blocked={busy} onClick={() => open()}>
              {t("Cancel", "취소", "إلغاء")}
            </Button>
          </div>
        </>
      )}
      {!item && (
        <div className="pf-tools">
          <a
            href={href(mapping ? "O04" : "B03", {
              manage: mapping ? "org" : "split",
              affiliate: root,
            })}
          >
            {mapping
              ? t("Organization tree", "조직도", "الهيكل التنظيمي")
              : configure}
          </a>
          <a href={link("B08", root)}>{names.B08}</a>
          <a href={link("I01", root)}>{names.I01}</a>
        </div>
      )}
    </div>
  );
}
