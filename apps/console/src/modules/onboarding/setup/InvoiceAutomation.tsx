import { useEffect, useRef, useState } from "react";
import { attempt, type AdminClient } from "../../../service/admin";
import { useAdminClient } from "../../../service/context";
import { Button } from "../../../shared/controls/Button";
import { Dialog } from "../../../shared/dialog/Dialog";
import type { Locale } from "../../../shared/types";
import "./invoice-automation.css";

type Scope = {
  Connection: string;
  Company: number;
  Customer: number;
  Product: number;
  Tax: number;
};
type Row = {
  DemoResult?: {
    Amount: string;
    Invoice: string;
    Status: string;
    Number: string;
  };
  Contract: string;
  Customer: string;
  Issuer: string;
  Currency: string;
  Period: string;
  Zone: string;
  Cycle: string;
  Draft: string;
  Digest: string;
  State: string;
  Operator: string;
  Reviewer: string;
  Day: number;
  Hour: number;
  Minute: number;
  Last: string;
  Delivery: string;
  Paused: boolean;
  Scope: Scope | null;
};
type Page = {
  Revision: string;
  Enabled: boolean;
  Held: boolean;
  Connected: boolean;
  Origin: string;
  Database: string;
  Items: Row[];
  Check: string;
  Result: string;
  Next: string;
};
type Input = {
  zone: string;
  day: string;
  time: string;
  last: string;
  delivery: string;
  send: string;
  connection: string;
  company: string;
  partner: string;
  product: string;
  tax: string;
};
const text = (l: Locale) => (en: string, ko: string, ar: string) =>
  l === "ko" ? ko : l === "ar" ? ar : en;
const path = "/bill-runs/automation/settings";
const pad = (v: number) => String(v).padStart(2, "0");
const id = (r: Row) => r.Period + "_" + r.Contract;
const initial = (r: Row): Input => ({
  zone: r.Zone,
  day: String(r.Day),
  time: pad(r.Hour) + ":" + pad(r.Minute),
  last: r.Last,
  delivery: r.Delivery,
  send: r.Scope && !r.Paused ? "yes" : "no",
  connection: r.Scope?.Connection ?? "",
  company: String(r.Scope?.Company ?? ""),
  partner: String(r.Scope?.Customer ?? ""),
  product: String(r.Scope?.Product ?? ""),
  tax: String(r.Scope?.Tax ?? ""),
});
const load = async (api: AdminClient, after = "") => {
  const data = await api.read(
    path + (after ? "?after=" + encodeURIComponent(after) : ""),
  );
  if (typeof data.Revision !== "string" || !Array.isArray(data.Items))
    throw Error();
  return data as Page;
};

export function InvoiceAutomation({ l, user, onAvailable }: { onAvailable?: (ok:boolean) => void; l: Locale; user: string }) {
  const api = useAdminClient();
  const t = text(l);
  const [open, setOpen] = useState(false);
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    let current = true;
    load(api).then(
      () => {
        if (current) { setVisible(true); onAvailable?.(true); }
      },
      () => {
        if (current) { setVisible(false); onAvailable?.(false); }
      },
    );
    return () => {
      current = false;
    };
  }, [api, onAvailable]);
  const title = t(
    "Invoice automation",
    "청구서 자동 발행",
    "الإصدار التلقائي للفواتير",
  );
  if (!visible) return null;
  return (
    <section className="invoice-entry">
      <div>
        <h2>{title}</h2>
        <p>
          {t(
            "Monthly issuance and ERP Connect draft delivery",
            "월별 발행 일정과 ERP Connect 초안 전송",
            "الإصدار الشهري وإرسال المسودات عبر ERP Connect",
          )}
        </p>
      </div>
      <Button className="invoice-settings-open" onClick={() => setOpen(true)}>
        {t("Manage settings", "설정 관리", "إدارة الإعدادات")}
      </Button>
      {open && (
        <Settings
          api={api}
          l={l}
          title={title}
          user={user}
          close={() => setOpen(false)}
        />
      )}
    </section>
  );
}

function Settings({
  api,
  l,
  user,
  title,
  close,
}: {
  api: AdminClient;
  l: Locale;
  user: string;
  title: string;
  close: () => void;
}) {
  const t = text(l);
  const [page, setPage] = useState<Page>();
  const [cursor, setCursor] = useState("");
  const [choice, setChoice] = useState("");
  const [values, setValues] = useState<Input>();
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [verified, setVerified] = useState(false);
  useEffect(() => {
    if (!verified) return;
    const timer = setTimeout(() => {
      setVerified(false);
      setMessage("");
    }, 270000);
    return () => clearTimeout(timer);
  }, [verified]);
  const serial = useRef(0);
  const clockHelp = useRef<HTMLParagraphElement>(null);
  const alert = useRef<HTMLDivElement>(null);
  const form = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (error) (clockHelp.current ?? alert.current)?.focus();
  }, [error]);
  const row = page?.Items.find((r) => id(r) === choice);
  const receipt = row?.DemoResult;
  const pending = row?.State === "pending";
  const active = row?.State === "active";
  const changed = row?.State === "changed";
  const review = pending && row?.Operator !== user;
  const editable = row?.State === "new" || row?.State === "inactive";
  const locked = busy || !editable || page?.Held;
  const erp = values?.delivery !== "off";
  const status: Record<string, string> = {
    completed: t("Schedule complete", "일정 종료", "انتهى الجدول"),
    new: t("Not configured", "미설정", "غير مضبوط"),
    pending: t(
      "Awaiting independent approval",
      "다른 담당자 승인 대기",
      "بانتظار اعتماد مستقل",
    ),
    active: t("Active", "사용 중", "مفعّل"),
    inactive: t(
      "Inactive · submit again to restart",
      "중지됨 · 다시 신청해 재개하세요",
      "متوقف · أعد الطلب للتفعيل",
    ),
    changed: t(
      "Settings changed. Revoke and review.",
      "설정이 변경됐습니다. 해제 후 다시 검토하세요.",
      "تغيّرت الإعدادات. ألغِ التفويض وراجعها.",
    ),
    host: t("Managed on the server", "서버에서 관리 중", "تُدار على الخادم"),
    blocked: t(
      "Check the server policy files.",
      "서버 정책 파일을 확인하세요.",
      "تحقق من ملفات السياسة على الخادم.",
    ),
  };
  function select(r?: Row) {
    setChoice(r ? id(r) : "");
    setValues(r ? initial(r) : undefined);
    setReason("");
    setVerified(false);
    setError("");
    setMessage("");
  }
  async function reload(after = cursor, preferred = choice) {
    const ticket = ++serial.current;
    setBusy(true);
    setError("");
    try {
      const data = await load(api, after);
      if (ticket !== serial.current) return;
      setCursor(after);
      setPage(data);
      select(data.Items.find((r) => id(r) === preferred) ?? data.Items[0]);
    } catch {
      if (ticket === serial.current) {
        setPage(undefined);
        setError(
          t(
            "Could not load settings. Check access and retry.",
            "설정을 불러오지 못했습니다. 권한을 확인하고 다시 시도하세요.",
            "تعذّر تحميل الإعدادات. تحقق من الصلاحيات وأعد المحاولة.",
          ),
        );
      }
    } finally {
      if (ticket === serial.current) setBusy(false);
    }
  }
  useEffect(() => {
    void reload("", "");
    return () => {
      serial.current++;
    };
  }, [api]);
  function update(key: keyof Input, value: string) {
    if (!values) return;
    setValues({ ...values, [key]: value });
    setVerified(false);
    setMessage("");
    setError("");
  }
  const needsCheck = erp && !verified;
  async function run(action: "configure" | "probe" | "confirm" | "revoke") {
    if (!page || !row || !values || busy) return;
    const controls = form.current?.querySelectorAll<HTMLInputElement>(
      "input,select,textarea",
    );
    if (action !== "revoke" && controls)
      for (const control of controls) if (!control.reportValidity()) return;
    if (action !== "revoke" && values.last < row.Period) {
      setError(
        t(
          "Choose an end month on or after the first month.",
          "마지막 청구 월은 첫 청구 월과 같거나 이후여야 합니다.",
          "يجب ألا يسبق الشهر الأخير الشهر الأول.",
        ),
      );
      return;
    }
    if (!reason.trim()) {
      setError(
        t(
          "Enter a reason for the change or check.",
          "변경 또는 확인 사유를 입력하세요.",
          "أدخل سبب التغيير أو التحقق.",
        ),
      );
      return;
    }
    const ticket = ++serial.current;
    const fields: Record<string, string> = { action, contract: row.Contract };
    if (row.Digest) fields.policy_digest = row.Digest;
    if (action !== "revoke") fields.draft_digest = row.Draft;
    if (action === "configure" || action === "probe") {
      const [hour, minute] = values.time.split(":");
      Object.assign(fields, {
        day: String(Number(values.day)),
        hour: String(Number(hour)),
        minute: String(Number(minute)),
        last: values.last,
        delivery: values.delivery,
      });
      if (row.Currency === "USD") fields.zone = values.zone;
      if (erp) fields.send = values.send;
      if (erp)
        for (const k of [
          "connection",
          "company",
          "partner",
          "product",
          "tax",
        ] as const)
          fields[k] = values[k];
    }
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const result = await api.command(
        "bill_run.automation",
        row.Cycle,
        page.Revision,
        reason.trim(),
        fields,
        attempt(),
      );
      if (ticket !== serial.current) return;
      if (action !== "probe") {
        await reload();
        return;
      }
      setMessage(
        t(
          "Checking the Odoo mapping…",
          "Odoo 연결 확인 중…",
          "جارٍ التحقق من الربط…",
        ),
      );
      for (let i = 0; i < 32; i++) {
        await new Promise((resolve) => setTimeout(resolve, 500));
        if (ticket !== serial.current) return;
        const next = await load(api, cursor);
        if (ticket !== serial.current) return;
        if (
          next.Check !== result.fields.check ||
          next.Revision !== result.revision
        )
          throw Error();
        setPage(next);
        if (next.Result === "verified") {
          setVerified(true);
          setMessage(
            t(
              "Odoo mapping verified for five minutes.",
              "Odoo 연결 확인 완료 · 5분간 유효",
              "تم التحقق من الربط لمدة خمس دقائق.",
            ),
          );
          return;
        }
        if (next.Result === "failed") break;
      }
      setMessage("");
      setError(
        t(
          "Odoo check failed. Check IDs, tax rate, rounding and server connection, then select Check Odoo connection again.",
          "Odoo 연결 확인 실패. 매핑 ID, 세율, 반올림 방식과 서버 연결을 확인한 뒤 ‘Odoo 연결 확인’을 다시 누르세요.",
          "تعذّر التحقق. راجع المعرّفات ومعدل الضريبة وطريقة التقريب واتصال الخادم، ثم اختر التحقق من اتصال Odoo مجددًا.",
        ),
      );
    } catch {
      if (ticket === serial.current) {
        setVerified(false);
        setMessage("");
        setError(
          t(
            "Could not confirm the result. Refresh and check the policy, permissions and approval before retrying.",
            "결과를 확인하지 못했습니다. 새로고침 후 정책·권한·승인 상태를 확인하세요.",
            "تعذر تأكيد النتيجة. حدّث البيانات وراجع السياسة والصلاحيات والاعتماد.",
          ),
        );
      }
    } finally {
      if (ticket === serial.current) setBusy(false);
    }
  }
  const footer = (
    <>
      {message && (
        <div className="invoice-feedback" role="status">
          {message}
        </div>
      )}{" "}
      {(pending || active || changed) && (
        <Button
          variant="destructive"
          data-act="revoke"
          blocked={busy || page?.Held}
          onClick={() => run("revoke")}
        >
          {t("Revoke policy", "정책 해제", "إلغاء التفويض")}
        </Button>
      )}
      <Button onClick={close} blocked={busy}>
        {t("Close", "닫기", "إغلاق")}
      </Button>
      {(editable || review) &&
        !page?.Held &&
        (needsCheck ? (
          <Button
            variant="primary"
            data-act="probe"
            blocked={busy || !page?.Connected}
            onClick={() => run("probe")}
          >
            {t(
              "Check Odoo connection",
              "Odoo 연결 확인",
              "التحقق من اتصال Odoo",
            )}
          </Button>
        ) : (
          <Button
            variant="primary"
            data-act={review ? "confirm" : "configure"}
            blocked={busy}
            onClick={() => run(review ? "confirm" : "configure")}
          >
            {review
              ? t("Approve policy", "정책 승인", "اعتماد السياسة")
              : t("Submit for approval", "승인 요청", "طلب الاعتماد")}
          </Button>
        ))}
    </>
  );
  return (
    <Dialog
      className="invoice-settings"
      lang={l}
      dir={l === "ar" ? "rtl" : "ltr"}
      size="large"
      titleId="invoice-settings-heading"
      title={title}
      l={l}
      closeBlocked={busy}
      onClose={close}
      footer={footer}
    >
      {error && (
        <div ref={alert} tabIndex={-1} role="alert">
          {error}{" "}
          <Button onClick={() => reload()} blocked={busy}>
            {t("Refresh", "새로고침", "تحديث")}
          </Button>
        </div>
      )}
      {!page && busy && (
        <p role="status">{t("Loading…", "불러오는 중…", "جارٍ التحميل…")}</p>
      )}
      {page?.Held && (
        <p role="alert">
          {t(
            "Changes are on hold.",
            "변경이 일시 중지됐습니다.",
            "التغييرات معلّقة.",
          )}
        </p>
      )}
      {page && !page.Enabled && (
        <p>
          {t(
            "Ask the host administrator to enable unattended invoicing before setting a schedule.",
            "서버 관리자에게 무인 자동 발행 활성화를 요청한 뒤 일정을 설정하세요.",
            "اطلب من مسؤول الخادم تفعيل الإصدار التلقائي قبل ضبط الجدول.",
          )}
        </p>
      )}
      {page?.Enabled && !row && (
        <p>
          {t(
            "No eligible invoices. Approve an original invoice in an open period and check your issue permissions.",
            "설정 가능한 청구서가 없습니다. 열린 청구 기간의 원본 청구서 승인과 발행 권한을 확인하세요.",
            "لا توجد فواتير مؤهلة. راجع اعتماد الفاتورة الأصلية وصلاحية الإصدار للفترة المفتوحة.",
          )}
        </p>
      )}
      {page && row && values && (
        <div className="invoice-grid" ref={form}>
          <div>
            <label>
              {t(
                "Contract and first billing month",
                "계약 및 첫 청구 월",
                "العقد وأول شهر للفوترة",
              )}
              <select
                name="contract"
                disabled={busy}
                value={choice}
                onChange={(e) =>
                  select(page.Items.find((r) => id(r) === e.target.value))
                }
              >
                {page.Items.map((r) => (
                  <option key={id(r)} value={id(r)}>
                    {r.Contract} · {r.Period} · {r.Currency}
                  </option>
                ))}
              </select>
            </label>
            <fieldset disabled={locked}>
              <legend>
                {t("Monthly schedule", "월별 발행 일정", "جدول الإصدار الشهري")}
              </legend>
              <label>
                {t(
                  "Last billing month (YYYY-MM)",
                  "마지막 청구 월 (연-월)",
                  "آخر شهر للفوترة (السنة والشهر)",
                )}
                <input
                  required
                  disabled={!!receipt}
                  name="last"
                  dir="ltr"
                  type="text"
                  placeholder="YYYY-MM"
                  maxLength={7}
                  pattern="[0-9]{4}-(0[1-9]|1[0-2])"
                  value={values.last}
                  onChange={(e) => update("last", e.target.value)}
                />
              </label>
              <div className="invoice-time">
                <label>
                  {t("Day of next month", "다음 달 발행일", "يوم الشهر التالي")}
                  <input
                    name="day"
                    dir="ltr"
                    required
                    type="number"
                    min="1"
                    max="31"
                    value={values.day}
                    onChange={(e) => update("day", e.target.value)}
                  />
                </label>
                <label>
                  {t(
                    "Issue time (24h)",
                    "발행 시각 (24시간)",
                    "وقت الإصدار (24 ساعة)",
                  )}
                  <input
                    name="time"
                    required
                    dir="ltr"
                    type="text"
                    placeholder="HH:MM"
                    maxLength={5}
                    pattern="([01][0-9]|2[0-3]):[0-5][0-9]"
                    value={values.time}
                    onChange={(e) => update("time", e.target.value)}
                  />
                </label>
              </div>
              {values.zone === "America/Los_Angeles" &&
                error &&
                editable &&
                /^0[12]:/.test(values.time) && (
                  <p
                    tabIndex={-1}
                    ref={clockHelp}
                    role="alert"
                    data-clock-help=""
                  >
                    {t(
                      "Check each scheduled month for a clock change. If the time repeats or is skipped, choose another time such as 09:00.",
                      "서머타임 전환일을 확인하세요. 발행 시각이 중복되거나 사라지는 달이 있으면 09:00 등 다른 시각을 선택하세요.",
                      "تحقق من تغير التوقيت في كل شهر. إذا تكرر الوقت أو لم يكن متاحًا، فاختر وقتًا آخر مثل 09:00.",
                    )}
                  </p>
                )}
              {row.Currency === "USD" &&
              row.State !== "host" &&
              row.State !== "blocked" ? (
                <>
                  <label>
                    {t(
                      "Schedule time zone",
                      "발행 일정 시간대",
                      "المنطقة الزمنية لجدول الإصدار",
                    )}
                    <select
                      name="zone"
                      value={values.zone}
                      onChange={(e) => update("zone", e.target.value)}
                    >
                      <option value="UTC">UTC</option>
                      <option value="America/Los_Angeles">
                        America/Los_Angeles
                      </option>
                    </select>
                  </label>
                  <p>
                    {t(
                      "The issue time, billing month and Odoo invoice date use this time zone. Tax jurisdiction stays the same.",
                      "발행 시각, 청구 월과 Odoo 청구서 날짜에 적용됩니다. 과세 관할은 바뀌지 않습니다.",
                      "يُحدّد وقت الإصدار وشهر الفوترة وتاريخ فاتورة Odoo وفق هذه المنطقة. لا تتغير الولاية الضريبية.",
                    )}
                  </p>
                  {values.zone === "America/Los_Angeles" && !error && (
                    <p>
                      {t(
                        "Times that repeat or disappear when the clocks change are unavailable.",
                        "서머타임 전환으로 중복되거나 사라지는 시각은 선택할 수 없습니다.",
                        "لا يمكن اختيار الأوقات التي تتكرر أو تختفي عند تغيير التوقيت.",
                      )}
                    </p>
                  )}
                </>
              ) : (
                <p>
                  <bdi>{row.Zone}</bdi>
                </p>
              )}
              <p>
                {t(
                  "Short months use the last day.",
                  "해당 일이 없는 달은 말일에 발행합니다.",
                  "يُستخدم آخر يوم إذا كان الشهر أقصر.",
                )}
              </p>
            </fieldset>
            {receipt ? (
              <section aria-live="polite" data-delivery={receipt.Status}>
                <h3>{t("Issue result", "발행 결과", "نتيجة الإصدار")}</h3>
                <dl>
                  <dt>{t("Demo amount", "데모 청구액", "مبلغ التجربة")}</dt>
                  <dd>
                    <bdi dir="ltr">
                      {receipt.Amount} {row.Currency}
                    </bdi>
                  </dd>
                  <dt>
                    {t(
                      "Issued invoice number",
                      "발행 청구서 번호",
                      "رقم الفاتورة الصادرة",
                    )}
                  </dt>
                  <dd>
                    <bdi dir="ltr">{receipt.Invoice || "—"}</bdi>
                  </dd>
                  <dt>
                    {t("Odoo entry number", "Odoo 전표 번호", "رقم قيد Odoo")}
                  </dt>
                  <dd>
                    <bdi dir="ltr">{receipt.Number || "—"}</bdi>
                    {" · "}
                    {receipt.Status === "posted"
                      ? t("Posted", "전기 완료", "مُرحّل")
                      : receipt.Status === "draft"
                        ? t("Draft", "초안", "مسودة")
                        : receipt.Status === "reconcile"
                          ? t(
                              "Check records",
                              "기록 대조 필요",
                              "تحتاج إلى مطابقة",
                            )
                          : receipt.Status === "checking"
                            ? t(
                                "Awaiting confirmation",
                                "회신 대기",
                                "بانتظار التأكيد",
                              )
                            : t("Not sent", "전송 전", "لم تُرسل")}
                  </dd>
                </dl>
                {(active || receipt.Status) && (
                  <Button
                    blocked={busy}
                    data-act="refresh"
                    onClick={() => reload()}
                  >
                    {t("Refresh status", "상태 새로고침", "تحديث الحالة")}
                  </Button>
                )}
              </section>
            ) : (
              <fieldset disabled={locked}>
                <legend>ERP Connect · Odoo 19</legend>
                <label>
                  {t(
                    "Odoo connection and rounding",
                    "Odoo 연결 및 반올림 방식",
                    "اتصال Odoo وطريقة التقريب",
                  )}
                  <select
                    name="delivery"
                    value={values.delivery}
                    onChange={(e) => update("delivery", e.target.value)}
                  >
                    <option value="off">
                      {t(
                        "Off · issue only",
                        "사용 안 함 · 발행만",
                        "متوقف · إصدار فقط",
                      )}
                    </option>
                    <option value="lines">
                      {t("Per line", "항목별", "لكل بند")}
                    </option>
                    <option value="aggregate">
                      {t("Aggregate", "합산", "إجمالي")}
                    </option>
                  </select>
                </label>
                {erp && (
                  <>
                    <label>
                      {t("Automatic delivery", "자동 전송", "الإرسال التلقائي")}
                      <select
                        name="send"
                        value={values.send}
                        onChange={(e) => update("send", e.target.value)}
                      >
                        <option value="no">
                          {t(
                            "Off · save connection only",
                            "꺼짐 · 연결만 저장",
                            "متوقف · حفظ الاتصال فقط",
                          )}
                        </option>
                        <option value="yes">
                          {t(
                            "Send draft after issue",
                            "발행 후 초안 전송",
                            "إرسال مسودة بعد الإصدار",
                          )}
                        </option>
                      </select>
                    </label>
                    <p>
                      {page.Connected ? (
                        <bdi dir="ltr">
                          {page.Origin} · {page.Database}
                        </bdi>
                      ) : (
                        t(
                          "Ask the host administrator to configure the Odoo endpoint and credential.",
                          "서버 관리자에게 Odoo 주소와 인증 정보 설정을 요청하세요.",
                          "اطلب من مسؤول الخادم إعداد عنوان Odoo وبيانات الاعتماد.",
                        )
                      )}
                    </p>
                    <label>
                      {t("Connection ID", "연결 ID", "معرّف الاتصال")}
                      <input
                        name="connection"
                        dir="ltr"
                        required
                        maxLength={128}
                        pattern="[a-zA-Z0-9_.\-]+"
                        value={values.connection}
                        onChange={(e) => update("connection", e.target.value)}
                      />
                    </label>
                    <div className="invoice-time">
                      {(["company", "partner", "product", "tax"] as const).map(
                        (k, i) => (
                          <label key={k}>
                            {
                              [
                                t("Company ID", "법인 ID", "معرّف الشركة"),
                                t("Customer ID", "고객 ID", "معرّف العميل"),
                                t("Product ID", "상품 ID", "معرّف المنتج"),
                                t("Sales tax ID", "매출세 ID", "معرّف الضريبة"),
                              ][i]
                            }
                            <input
                              dir="ltr"
                              required
                              name={k}
                              type="text"
                              inputMode="numeric"
                              pattern="[1-9][0-9]{0,14}"
                              value={values[k]}
                              onChange={(e) => update(k, e.target.value)}
                            />
                          </label>
                        ),
                      )}
                    </div>
                  </>
                )}
              </fieldset>
            )}
          </div>
          <aside>
            <h3 data-policy-state={row.State}>{status[row.State]}</h3>
            <p>
              {t("Customer", "고객", "العميل")} · <bdi>{row.Customer}</bdi>
            </p>
            <p>
              {t("Issuer", "발행 법인", "جهة الإصدار")} ·{" "}
              <bdi>{row.Issuer}</bdi>
            </p>
            <p>
              {t("Operator", "담당자", "المشغّل")} ·{" "}
              <bdi>{editable ? user : row.Operator}</bdi>
            </p>
            {row.Reviewer && (
              <p>
                {t("Approver", "승인자", "المعتمِد")} ·{" "}
                <bdi>{row.Reviewer}</bdi>
              </p>
            )}
            {receipt ? (
              <p>
                {t(
                  "Local demo · Sends one draft to Odoo for independent posting. MSP settlement is unchanged.",
                  "로컬 데모 · Odoo에 초안 한 건을 전송합니다. 재무 담당자가 전기하며 MSP 정산에는 반영되지 않습니다.",
                  "تجربة محلية · تُرسل مسودة واحدة إلى Odoo لترحيلها من قِبل مسؤول مالي مستقل دون تغيير تسوية MSP.",
                )}
              </p>
            ) : (
              <p>
                {t(
                  "Each invoice requires approval. Another operator must approve this policy. Reapprove after a server restart.",
                  "청구서마다 승인이 필요합니다. 정책은 다른 담당자가 승인해야 합니다. 서버 재시작 후 다시 승인하세요.",
                  "تحتاج كل فاتورة إلى اعتماد. يعتمد مشغّل آخر السياسة. أعد الاعتماد بعد إعادة تشغيل الخادم.",
                )}
              </p>
            )}
            {erp && !receipt && (
              <p>
                {t(
                  "Only a draft is sent. A separate finance reviewer approves posting in Odoo.",
                  "초안만 전송합니다. 전기는 Odoo에서 별도 재무 담당자가 승인합니다.",
                  "تُرسل الفاتورة كمسودة فقط. يعتمد مراجع مالي مستقل الترحيل في Odoo.",
                )}
              </p>
            )}
            {(editable || pending || active || changed) && (
              <label>
                {t(
                  "Reason for check or change",
                  "확인 또는 변경 사유",
                  "سبب التحقق أو التغيير",
                )}
                <textarea
                  rows={2}
                  name="reason"
                  maxLength={300}
                  required
                  disabled={busy}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </label>
            )}
          </aside>
        </div>
      )}
      {cursor && (
        <Button onClick={() => reload("")} blocked={busy}>
          {t("First page", "첫 페이지", "الصفحة الأولى")}
        </Button>
      )}
      {page?.Next && (
        <Button onClick={() => reload(page.Next)} blocked={busy}>
          {t("Next page", "다음 페이지", "الصفحة التالية")}
        </Button>
      )}
    </Dialog>
  );
}
