import { FilePicker } from "../../../../shared/controls/FilePicker";
import { useEffect, useRef, useState } from "react";
import {
  SignedOut,
  isSignedOut,
} from "../../../../shared/state-view/SignedOut";
import "./service.css";
import UploadReview from "./UploadReview";
import {
  receptionScope,
  validIntent,
  validRevision,
  type UploadIntent,
} from "./review";
import type { Locale } from "../../../../shared/types";
import { text as t } from "../../../../shared/copy";
import {
  request,
  ServiceError,
  type Profile,
  type Receipts,
  type Receipt,
} from "./api";
import { Button } from "../../../../shared/controls/Button";
export default function LiveImports({
  locale: l,
  onState,
  onDirty,
  objectId,
}: {
  locale: Locale;
  objectId?: string;
  onDirty: (dirty: boolean) => void;
  onState: (state: string, items: string[]) => void;
}) {
  const [profile, setProfile] = useState<Profile | null>(null),
    [receipts, setReceipts] = useState<Receipts | null>(null);
  const [file, setFile] = useState<File | null>(null),
    [version, setVersion] = useState("1.3"),
    [revision, setRevision] = useState("1");
  const [busy, setBusy] = useState(false),
    [error, setError] = useState<ServiceError | null>(null),
    [notice, setNotice] = useState("");
  const [review, setReview] = useState<UploadIntent | null>(null);
  const input = useRef<HTMLInputElement>(null),
    submit = useRef<HTMLButtonElement>(null),
    alert = useRef<HTMLDivElement>(null),
    sending = useRef(false);
  const [selected, setSelected] = useState<Receipt | null>(null);
  const controller = useRef<AbortController | null>(null),
    epoch = useRef(0);
  const copy = (en: string, ko: string, ar: string) => t(l, en, ko, ar);
  const fileError =
    file?.size === 0
      ? copy(
          "Choose a non-empty CSV file.",
          "빈 파일입니다. 데이터가 있는 CSV를 선택하세요.",
          "الملف فارغ. اختر ملف CSV يحتوي على بيانات.",
        )
      : file && profile && file.size > profile.max_bytes
        ? copy(
            "File exceeds the size limit.",
            "파일 크기가 한도를 초과했습니다.",
            "يتجاوز الملف الحد المسموح به.",
          )
        : "";
  const revisionError = !validRevision(revision);
  const ready =
    profile && file && validIntent(file, version, revision, profile);
  const evidence = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (selected && !objectId) evidence.current?.focus();
  }, [selected, objectId]);
  const statusLabel = (value: string) =>
    ({
      verified: copy(
        "Validated candidate",
        "검증된 후보",
        "مرشح تم التحقق منه",
      ),
      pending: copy("Pending", "대기", "قيد الانتظار"),
      sealed: copy("Published", "공개됨", "منشور"),
      terminal: copy("Storage complete", "저장 완료", "اكتمل الحفظ"),
      unknown: copy(
        "Outcome unknown — inspect before retry",
        "결과 미확정 — 재시도 전 확인",
        "النتيجة غير معروفة — افحص قبل إعادة المحاولة",
      ),
    })[value] ?? value;
  function clearFile() {
    setFile(null);
    if (input.current) input.current.value = "";
    onDirty(false);
  }
  function clearProtected() {
    setProfile(null);
    setReceipts(null);
    setSelected(null);
    setReview(null);
    setNotice("");
    clearFile();
  }
  const run = async (intent?: UploadIntent) => {
    if (intent && sending.current) return;
    if (intent) sending.current = true;
    setReview(null);
    const sequence = ++epoch.current;
    controller.current?.abort();
    const c = new AbortController();
    controller.current = c;
    setBusy(true);
    setError(null);
    setNotice("");
    setSelected(null);
    setReceipts(null);
    try {
      const p = await request<Profile>("/profile", c.signal);
      if (sequence !== epoch.current) return;
      if (intent && receptionScope(p) !== receptionScope(intent.profile))
        throw new ServiceError("reception_scope_changed", "");
      setProfile(p);
      if (intent) {
        if (!validIntent(intent.file, intent.version, intent.revision, p))
          throw new ServiceError("input_envelope", "");
        const result = await request<{
          state: string;
          duplicate: boolean;
          request_id: string;
        }>("", c.signal, {
          method: "POST",
          headers: {
            "Content-Type": "text/csv",
            "X-Focus-Version": intent.version,
            "X-Source-Revision": intent.revision,
          },
          body: intent.file,
        });
        if (sequence !== epoch.current) return;
        clearFile();
        setNotice(
          result.state === "quarantined"
            ? copy(
                "Quarantined. Not eligible for billing.",
                "격리되었습니다. 청구에 사용할 수 없습니다.",
                "تم العزل. غير مؤهل للفوترة.",
              )
            : result.duplicate
              ? copy(
                  "Existing receipt returned; no duplicate import.",
                  "기존 수집 결과를 반환했습니다. 중복 수집하지 않았습니다.",
                  "تم إرجاع الاستلام السابق دون استيراد مكرر.",
                )
              : copy(
                  "Validation stored. Worker confirmation is still required.",
                  "검증 결과를 저장했습니다. 담당자 확인은 아직 필요합니다.",
                  "تم حفظ التحقق. لا يزال تأكيد المسؤول مطلوباً.",
                ),
        );
      }
      const r = await request<Receipts>(
        objectId ? "/" + encodeURIComponent(objectId) : "",
        c.signal,
      );
      if (sequence === epoch.current) {
        if (objectId && r.releases[0]?.release_id !== objectId)
          throw new ServiceError("scope_denied", "");
        setReceipts(r);
        if (objectId) setSelected(r.releases[0]);
      }
    } catch (e) {
      if (sequence === epoch.current && !c.signal.aborted) {
        setError(
          e instanceof ServiceError
            ? e
            : new ServiceError("service_unavailable", ""),
        );
        clearProtected();
        if (
          !objectId &&
          e instanceof ServiceError &&
          e.code === "revision_conflict"
        ) {
          try {
            const freshProfile = await request<Profile>("/profile", c.signal);
            const freshReceipts = await request<Receipts>("", c.signal);
            if (sequence === epoch.current) {
              setProfile(freshProfile);
              setReceipts(freshReceipts);
            }
          } catch {
            if (sequence === epoch.current) {
              setProfile(null);
              setReceipts(null);
            }
          }
        }
      }
    } finally {
      if (intent) sending.current = false;
      if (sequence === epoch.current) setBusy(false);
    }
  };
  useEffect(() => {
    onDirty(false);
    void run();
    return () => {
      epoch.current++;
      controller.current?.abort();
    };
  }, []);
  useEffect(
    () =>
      onState(
        JSON.stringify({
          live: true,
          profile,
          busy,
          error: error?.code,
          selected,
          receipts,
          review: review
            ? {
                version: review.version,
                revision: review.revision,
                bytes: review.file.size,
                scope: receptionScope(review.profile),
              }
            : null,
        }),
        [
          "S03:service:receive",
          "S03:service:receipts",
          "S03:service:scope",
          "S03:service:errors",
          "S03:service:review-reception",
          "S03:service:exact-detail",
        ],
      ),
    [profile, busy, error, selected, receipts, review, onState],
  );
  const inspect = async (id: string) => {
    const sequence = ++epoch.current;
    controller.current?.abort();
    const c = new AbortController();
    controller.current = c;
    setBusy(true);
    setError(null);
    setSelected(null);
    try {
      const r = await request<Receipts>("/" + encodeURIComponent(id), c.signal);
      if (sequence === epoch.current) {
        if (r.releases[0]?.release_id !== id)
          throw new ServiceError("scope_denied", "");
        setSelected(r.releases[0]);
      }
    } catch (e) {
      if (sequence === epoch.current && !c.signal.aborted) {
        setError(
          e instanceof ServiceError
            ? e
            : new ServiceError("service_unavailable", ""),
        );
        clearProtected();
      }
    } finally {
      if (sequence === epoch.current) setBusy(false);
    }
  };
  useEffect(() => {
    if (error) alert.current?.focus();
  }, [error]);
  return (
    <section className="planning-body live-imports">
      <header>
        <h2>
          {copy(
            "Source imports · connected local service",
            "원천 수집 · 로컬 서비스 연결",
            "استيراد المصادر · خدمة محلية متصلة",
          )}
        </h2>
        <p>
          {copy(
            "Actual validation and persistence using synthetic billing files. This local operator profile does not provide production login or input publication.",
            "합성 청구 파일을 실제로 검증하고 저장합니다. 이 로컬 작업자 환경은 운영 로그인이나 입력 확정·공개를 제공하지 않습니다.",
            "تحقق وحفظ فعليان لملفات فوترة تجريبية. لا يوفر هذا الملف المحلي تسجيل دخول إنتاجياً أو نشر المدخلات.",
          )}
        </p>
        <Button busy={busy} onClick={() => void run()}>
          {copy("Refresh from server", "서버에서 다시 조회", "تحديث من الخادم")}
        </Button>
      </header>
      {objectId && (
        <a href={`#/imports?lang=${l}&service=local`}>
          {copy("Return to imports", "수집 목록으로", "العودة إلى الاستيرادات")}
        </a>
      )}
      {busy && (
        <p role="status">
          {copy(
            "Processing server request…",
            "서버 요청 처리 중…",
            "جارٍ معالجة الطلب…",
          )}
        </p>
      )}
      {isSignedOut(error) && <SignedOut l={l} />}
      {error && !isSignedOut(error) && (
        <div role="alert" ref={alert} tabIndex={-1}>
          <strong>
            {error.code === "source_admission" || error.code === "source_fields"
              ? copy(
                  "File rejected. Check the CSV columns, account and period, then refresh before choosing the corrected file.",
                  "파일을 접수하지 못했습니다. CSV 열과 계정, 기간을 확인하고 서버에서 다시 조회한 뒤 수정한 파일을 선택하세요.",
                  "رُفض الملف. راجع أعمدة CSV والحساب والفترة، ثم حدّث البيانات قبل اختيار الملف المصحح.",
                )
              : error.code === "revision_conflict"
                ? copy(
                    "This revision already contains different data. Use a new revision for the changed file.",
                    "같은 리비전에 다른 파일이 저장되어 있습니다. 변경된 파일은 새 리비전으로 올리세요.",
                    "هذه المراجعة تحتوي على بيانات مختلفة. استخدم مراجعة جديدة للملف المعدل.",
                  )
                : copy(
                    "Request not completed. Inspect saved receipts below, or refresh from server before retrying.",
                    "요청이 완료되지 않았습니다. 아래 수집 결과를 확인하거나 서버에서 다시 조회한 후 재시도하세요.",
                    "لم يكتمل الطلب. افحص الاستلامات أدناه أو حدّث من الخادم قبل إعادة المحاولة.",
                  )}
          </strong>
          <details>
            <summary>
              {copy("Technical details", "기술 참조", "تفاصيل تقنية")}
            </summary>
            <bdi dir="ltr">
              {error.code} {error.requestId}
            </bdi>
          </details>
        </div>
      )}
      {notice && (
        <p className="live-notice" role="status">
          {notice}
        </p>
      )}
      {profile && (
        <section className="planning-panel">
          <h3>
            {copy(
              "Server-authorized source",
              "서버에서 허용한 원천",
              "المصدر المسموح به من الخادم",
            )}
          </h3>
          <dl className="live-scope">
            <div>
              <dt>{copy("Account", "계정", "الحساب")}</dt>
              <dd>
                <bdi dir="ltr">{profile.account}</bdi>
              </dd>
            </div>
            <div>
              <dt>{copy("Period", "기간", "الفترة")}</dt>
              <dd>
                <bdi dir="ltr" className="live-timestamp">
                  {profile.period_start}
                </bdi>
                <bdi dir="ltr" className="live-timestamp">
                  {profile.period_end}
                </bdi>
              </dd>
            </div>
            <div className="live-identity">
              <dt>
                {copy(
                  "Workspace / connection",
                  "워크스페이스 / 연결",
                  "مساحة العمل / الاتصال",
                )}
              </dt>
              <dd>
                <bdi dir="ltr">{profile.workspace}</bdi>
                <br />
                <bdi dir="ltr">{profile.connection}</bdi>
              </dd>
            </div>
          </dl>
        </section>
      )}
      {!objectId && (
        <form
          className="planning-panel planning-form"
          onSubmit={(e) => {
            e.preventDefault();
            if (
              file &&
              profile &&
              validIntent(file, version, revision, profile)
            ) {
              setReview({
                file,
                version,
                revision,
                profile: { ...profile, versions: [...profile.versions] },
              });
            } else setError(new ServiceError("input_envelope", ""));
          }}
        >
          <h3>
            {copy(
              "Receive billing CSV",
              "청구 CSV 수집",
              "استلام ملف CSV للفوترة",
            )}
          </h3>
          <div className="live-fields">
            <label>
              {copy("File", "파일", "الملف")}
              <FilePicker
                locale={l}
                filename={file?.name ?? ""}
                ref={input}

                accept=".csv,text/csv"
                aria-invalid={!!fileError}
                aria-describedby="live-file-help"
                required
                disabled={busy}
                onChange={(e) => {
                  setReview(null);
                  setNotice("");
                  if (profile) setError(null);
                  setFile(e.target.files?.[0] ?? null);
                  onDirty(Boolean(e.target.files?.[0]));
                }}
              />
              <small id="live-file-help" aria-live="polite">
                {fileError && (
                  <strong className="live-error">{fileError} </strong>
                )}
                {profile && (
                  <>
                    CSV · {profile.max_bytes / 1048576} MiB{" "}
                    {copy("maximum", "이하", "كحد أقصى")}
                  </>
                )}
              </small>
            </label>
            <label>
              {copy("FOCUS version", "FOCUS 버전", "إصدار FOCUS")}
              <select
                value={version}
                disabled={busy}
                onChange={(e) => {
                  setVersion(e.target.value);
                  setReview(null);
                  if (file) onDirty(true);
                }}
              >
                {(profile?.versions ?? ["1.2", "1.3"]).map((v) => (
                  <option key={v}>{v}</option>
                ))}
              </select>
            </label>
            <label>
              {copy("Source revision", "원천 리비전", "مراجعة المصدر")}
              <input
                inputMode="numeric"
                aria-invalid={revisionError}
                aria-describedby={
                  revisionError ? "live-revision-error" : undefined
                }
                pattern="[1-9][0-9]{0,18}"
                required
                value={revision}
                disabled={busy}
                onChange={(e) => {
                  setRevision(e.target.value);
                  setReview(null);
                  if (file) onDirty(true);
                }}
              />
              {revisionError && (
                <small
                  className="live-error"
                  id="live-revision-error"
                  role="alert"
                >
                  {copy(
                    "Enter an integer from 1 to",
                    "정수 입력 범위 1 ~",
                    "أدخل عدداً صحيحاً من 1 إلى",
                  )}{" "}
                  <bdi>9223372036854775807</bdi>
                </small>
              )}
            </label>
          </div>
          <p>
            {copy(
              "Same revision and bytes return the saved receipt. Changed bytes require a new revision.",
              "같은 리비전·파일은 저장된 결과를 반환합니다. 내용이 바뀌면 새 리비전이 필요합니다.",
              "تعيد المراجعة والبيانات المتطابقتان الاستلام المحفوظ. تتطلب البيانات المعدلة مراجعة جديدة.",
            )}
          </p>
          <div className="live-actions">
            <p id="live-submit-reason" role="status">
              {busy
                ? copy(
                    "Wait for the current request.",
                    "현재 요청이 끝날 때까지 기다려 주세요.",
                    "انتظر انتهاء الطلب الحالي.",
                  )
                : !profile
                  ? copy(
                      "Connect to the service before uploading.",
                      "서비스 연결 후 업로드할 수 있습니다.",
                      "اتصل بالخدمة قبل الرفع.",
                    )
                  : !file
                    ? copy(
                        "Select a file to enable upload.",
                        "파일을 선택하면 수집할 수 있습니다.",
                        "اختر ملفاً لتفعيل الرفع.",
                      )
                    : !ready
                      ? copy(
                          "Check file size, supported version and positive revision range.",
                          "파일 크기·지원 버전·양수 리비전 범위를 확인하세요.",
                          "تحقق من حجم الملف والإصدار المدعوم ونطاق المراجعة الموجب.",
                        )
                      : copy(
                          "Ready to review the selected file before reception.",
                          "수집 전에 선택한 파일을 확인할 수 있습니다.",
                          "جاهز لمراجعة الملف المحدد قبل الاستلام.",
                        )}
            </p>
            <Button
              type="submit"
              ref={submit}
              aria-describedby="live-submit-reason"
              variant="primary"
              blocked={busy || !ready}
            >
              {copy("Review file", "파일 확인", "مراجعة الملف")}
            </Button>
          </div>
        </form>
      )}
      {review && (
        <UploadReview
          locale={l}
          intent={review}
          onCancel={() => {
            setReview(null);
            submit.current?.focus();
          }}
          onConfirm={() => {
            const pinned = review;
            setReview(null);
            submit.current?.focus();
            void run(pinned);
          }}
        />
      )}
      {receipts && !objectId && (
        <section className="planning-panel">
          <h3>
            {copy("Saved imports", "저장된 수집 결과", "الاستيرادات المحفوظة")}
          </h3>
          {!receipts.releases.length && (
            <p>
              {copy(
                "No saved imports.",
                "저장된 수집 결과가 없습니다.",
                "لا توجد استيرادات محفوظة.",
              )}
            </p>
          )}
          {receipts.releases.length > 0 && (
            <div className="planning-table" tabIndex={0}>
              <table>
                <thead>
                  <tr>
                    {[
                      copy("Receipt", "수집 ID", "الاستلام"),
                      copy("Revision", "리비전", "المراجعة"),
                      copy("Rows", "행 수", "الصفوف"),
                      copy(
                        "Validation / persistence",
                        "검증 / 저장 상태",
                        "التحقق / الحفظ",
                      ),
                    ].map((x) => (
                      <th key={x}>{x}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {receipts.releases.map((r) => (
                    <tr key={r.release_id}>
                      <td data-label={copy("Receipt", "수집 ID", "الاستلام")}>
                        <button
                          className="live-receipt-link"
                          disabled={busy}
                          onClick={() => void inspect(r.release_id)}
                        >
                          <bdi dir="ltr">{r.release_id}</bdi>
                        </button>
                      </td>
                      <td data-label={copy("Revision", "리비전", "المراجعة")}>
                        <bdi dir="ltr">{r.source_revision}</bdi>
                      </td>
                      <td data-label={copy("Rows", "행 수", "الصفوف")}>
                        <bdi dir="ltr">{r.row_count}</bdi>
                      </td>
                      <td
                        data-label={copy(
                          "Validation / persistence",
                          "검증 / 저장 상태",
                          "التحقق / الحفظ",
                        )}
                      >
                        {statusLabel(r.state)} /{" "}
                        {statusLabel(r.operation_state)}
                        <small>
                          <bdi dir="ltr">
                            {r.state} / {r.operation_state}
                          </bdi>
                        </small>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {receipts.more_releases && (
            <p>
              {copy(
                "Showing the latest 25 receipts. More exist.",
                "최근 25건을 표시합니다. 이전 결과가 더 있습니다.",
                "عرض أحدث 25 استلاماً. توجد نتائج إضافية.",
              )}
            </p>
          )}
          <h3>{copy("Quarantine", "격리 결과", "العزل")}</h3>
          {!receipts.quarantine.length && (
            <p>
              {copy(
                "No quarantine receipts.",
                "격리 결과가 없습니다.",
                "لا توجد استلامات معزولة.",
              )}
            </p>
          )}
          {receipts.quarantine.map((r) => (
            <dl className="live-quarantine" key={r.receipt_id}>
              <dt>
                <strong>
                  {copy(
                    "Blocked — not eligible for billing",
                    "차단 — 청구에 사용할 수 없음",
                    "محظور — غير مؤهل للفوترة",
                  )}
                </strong>
              </dt>
              <dt>
                {copy(
                  "Quarantined receipt",
                  "격리된 수집 결과",
                  "استلام معزول",
                )}
              </dt>
              <dd>
                <bdi dir="ltr">{r.receipt_id}</bdi>
              </dd>
              <dt>{copy("Revision", "리비전", "المراجعة")}</dt>
              <dd>
                <bdi dir="ltr">{r.source_revision}</bdi>
              </dd>
              <dt>
                {copy("Validation failed", "입력 검증 실패", "فشل التحقق")}
              </dt>
              <dd>
                {r.reason === "decimal_syntax" && (
                  <p>
                    {copy(
                      "Check the decimal format of amounts and quantities.",
                      "금액과 수량의 소수 표기를 확인하세요.",
                      "تحقق من التنسيق العشري للمبالغ والكميات.",
                    )}
                  </p>
                )}
                <bdi dir="ltr">{r.reason}</bdi>
              </dd>
              <dt>{copy("Persistence state", "저장 상태", "حالة الحفظ")}</dt>
              <dd>
                {statusLabel(r.operation_state)}{" "}
                <bdi dir="ltr">({r.operation_state})</bdi>
              </dd>
            </dl>
          ))}
          {receipts.more_quarantine && (
            <p>
              {copy(
                "Only the latest 25 quarantine receipts are shown.",
                "격리 결과는 최근 25건만 표시합니다.",
                "يتم عرض أحدث 25 استلاماً معزولاً فقط.",
              )}
            </p>
          )}
        </section>
      )}
      {selected && (
        <section className="planning-panel" aria-live="polite">
          <h3 ref={evidence} tabIndex={-1}>
            {copy("Persisted evidence", "저장된 검증 근거", "الأدلة المحفوظة")}
          </h3>
          <dl>
            {Object.entries(selected).map(([k, v]) => (
              <div key={k}>
                <dt>
                  {(
                    {
                      release_id: copy("Receipt", "수집 ID", "الاستلام"),
                      source_revision: copy(
                        "Source revision",
                        "원천 리비전",
                        "مراجعة المصدر",
                      ),
                      state: copy(
                        "Validation state",
                        "검증 상태",
                        "حالة التحقق",
                      ),
                      operation_state: copy(
                        "Persistence state",
                        "저장 상태",
                        "حالة الحفظ",
                      ),
                      row_count: copy("Rows", "행 수", "الصفوف"),
                      version: copy(
                        "FOCUS version",
                        "FOCUS 버전",
                        "إصدار FOCUS",
                      ),
                      file_digest: copy(
                        "Original hash",
                        "원본 해시",
                        "بصمة الأصل",
                      ),
                      manifest_digest: copy(
                        "Manifest hash",
                        "매니페스트 해시",
                        "بصمة البيان",
                      ),
                      registry_digest: copy(
                        "Registry hash",
                        "레지스트리 해시",
                        "بصمة السجل",
                      ),
                      created_at: copy(
                        "Received at",
                        "수집 시각",
                        "وقت الاستلام",
                      ),
                      duplicate: copy(
                        "Duplicate replay",
                        "중복 요청",
                        "إعادة طلب مكرر",
                      ),
                    } as Record<string, string>
                  )[k] ?? k}
                </dt>
                <dd>
                  <bdi>{String(v)}</bdi>
                </dd>
              </div>
            ))}
          </dl>
        </section>
      )}
    </section>
  );
}
