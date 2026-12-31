import { LiveFilterForm } from "../../../../shared/controls/LiveFilterForm";
import { Icon } from "../../../../shared/controls/Icon";
import { lc } from "../../../../shared/list/list-copy";
import { operationsSuffix } from "../../../../shared/scope-query";
import { CreateDraft } from "./drafts/Create";
import { DataNote } from "../../../../shared/DataNote";
import { Denied, SignedOut, signedOutTitleId } from "../../../../shared/state-view/SignedOut";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import { DraftOutcomes } from "./drafts/Outcomes";
import { useDrafts } from "./drafts/use-drafts";
import { decisionFamily } from "./decision-api";
import DraftScreen from "./drafts/Screen";
import ResultScreen from "./results/Screen";
import { useDocuments } from "./documents/use-documents";
import { Failure } from "./documents/Fields";
import { Attempts } from "./documents/Review";
import { useDecision } from "./use-decision";
import { DecisionResult } from "./DecisionPanel";
import { dc } from "./decision-copy";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import {
  query,
  load,
  ServiceError,
  type Data,
  type View,
  type ReadResult,
} from "./api";
import { t, kinds, kindLabel, tabLabel } from "./copy";
import Inbox from "./Inbox";
import { InboxTabs } from "./Tabs";
import { useBulk } from "./use-bulk";
import { useWide } from "./use-wide";
import { ix } from "./inbox-copy";
import { liveOnly } from "./inbox-model";
import "./screen.css";
import { Button } from "../../../../shared/controls/Button";
type State = {
  key: string;
  result?: ReadResult;
  error?: string;
  requestId?: string;
};
const items = [
  "B09:draft:create-entry",
  "B09:scope:request-filter",
  "B09:data:inbox",
  "B09:action:inspect-request",
  "B09:data:result-card",
  "B09:data:evidence-boundary",
  "B09:data:decision-history",
  "B09:data:delegation-boundary",
  "B09:data:recognition-boundary",
  "B09:state:async-unconnected",
  "B09:documents:scope",
  "B09:documents:history",
  "B09:documents:inspection",
  "B09:documents:permission-readiness",
  "B09:documents:explicit-fields",
  "B09:documents:validation-review",
  "B09:documents:governed-actions",
  "B09:documents:propose",
  "B09:documents:confirm",
  "B09:documents:revoke",
  "B09:documents:prepare",
  "B09:documents:attempt-results",
  "B09:documents:identical-retry",
  "B09:documents:owned-recovery",
  "B09:documents:reauthentication",
];
const requestKey = (p: URLSearchParams, view: View) =>
  JSON.stringify([
    query(p, view).toString(),
    [...p]
      .filter(
        ([k]) => !k.startsWith("approval-") && !["view", "lang"].includes(k),
      )
      .sort(),
  ]);
function ApprovalScreen({
  locale: l,
  params,
  view: rawView,
  onState,
  onDirty,
}: {
  locale: Locale;
  params: URLSearchParams;
  view: string;
  onState: (s: string, i: string[]) => void;
  onDirty: (d: boolean) => void;
}) {
  const view = rawView as View,
    q = query(params, view),
    key = requestKey(params, view),
    [state, setState] = useState<State>({ key: "" }),
    [retry, setRetry] = useState(0),
    [attempts, setAttempts] = useState(0),
    [filtersOpen, setFiltersOpen] = useState(false),
    [search, setSearch] = useState(q.get("q") ?? ""),
    [selection, setSelection] = useState<{ key: string; id: string } | null>(
      null,
    ),
    seq = useRef(0),
    status = useRef<HTMLParagraphElement>(null),
    focusStatus = useRef(false),
    current = state.key === key ? state : undefined,
    data: Data | undefined =
      current?.result?.kind === "loaded" ? current.result.data : undefined,
    selected =
      data && selection?.key === key
        ? data.records.find((r) => r.id === selection.id)
        : undefined;
  useEffect(() => {
    const c = new AbortController(),
      n = ++seq.current;
    setState({ key });
    setSelection(null);
    setSearch(q.get("q") ?? "");
    load(q, c.signal)
      .then((result) => {
        if (!c.signal.aborted && n === seq.current) setState({ key, result });
      })
      .catch((e) => {
        if (!c.signal.aborted && n === seq.current)
          setState({
            key,
            error: e instanceof ServiceError ? e.code : "service_unavailable",
            requestId: e instanceof ServiceError ? e.requestId : undefined,
          });
      });
    return () => c.abort();
  }, [key, retry]);
  const phase = current?.error
      ? "error"
      : data
        ? "loaded"
        : current?.result?.kind === "unconnected"
          ? "unconnected"
          : current?.result?.kind === "unsupported"
            ? "unsupported"
            : "loading";
  const activeKind = kinds.find((kind) => kind === q.get("kind"));
  const filterCount = [liveOnly(params), activeKind, q.get("q")].filter(Boolean).length;
  const decision = useDecision(data, selected, JSON.stringify([key, data?.snapshot, data?.permission_revision]), phase === "loading" || phase === "error", () => reload(false));
  const documents = useDocuments(data, selected, JSON.stringify([key, data?.snapshot, data?.permission_revision]), phase === "loading" || phase === "error");
  const bulk = useBulk(() => reload(false));
  const wide = useWide();
  const [picked, setPicked] = useState<{ key: string; ids: ReadonlySet<string> }>({ key: "", ids: new Set() });
  const picking = { picked: picked.key === key ? picked.ids : new Set<string>(), set: (ids: ReadonlySet<string>) => setPicked({ key, ids }) };
  const drafts=useDrafts(),[draftEditing,setDraftEditing]=useState(false);
  const finalSelected=selected?.status==="approved"&&decisionFamily(selected)==="erp_final"?selected:undefined;
  useEffect(()=>{if(finalSelected?.evidence.revision)void drafts.store?.final(finalSelected.id,finalSelected.evidence.revision);else drafts.store?.clearSelection();},[drafts.store,finalSelected?.id,finalSelected?.evidence.revision,key,data?.snapshot,data?.permission_revision]);
  function openDraft(id:string){const next=new URLSearchParams(params);next.set("view","drafts");next.set("draft-id",id);location.hash=`#/approvals?${next}`;}
  const documentBusy = !!documents.state.draft || !!documents.state.review || documents.unresolved;
  const decisionBusy = bulk.state.phase === "running" || !!decision.state.action || Object.values(decision.state.entries).some(e => e.phase === "pending" || e.phase === "unknown");
  useEffect(() => onDirty(decisionBusy || documentBusy || draftEditing || drafts.unresolved), [decisionBusy, documentBusy, draftEditing, drafts.unresolved, onDirty]);
  const review = JSON.stringify({
      phase: "approval-read",
      variant: `${view}:${phase}:${data?.source_mode ?? "unbound"}`,
      requestKey: key,
      view,
      status: phase,
      scope: data?.auth_scope ?? "producer-unbound",
      snapshot: data?.snapshot ?? null,
      permission: data?.permission_revision ?? null,
      data: data ?? null,
      selected: selected ? [selected.id] : [],
      detail: !!selected,
      error: current?.error ?? null,
      requestId: current?.requestId ?? null,
      attempts,
      drafts: {selected:finalSelected?.id,context: drafts.state.context.loading?"loading":drafts.state.context.error??drafts.state.context.value?.submit_action??"idle",entries:drafts.state.entries.map(e=>[e.intent.target,e.phase,e.error])},
      documents: { enabled: documents.enabled, context: documents.state.context.phase, history: [documents.state.documents.phase,documents.state.preparations.phase], detail: [documents.state.document.phase,documents.state.preparation.phase], review: documents.state.review?.action, error: documents.state.error, entries: documents.state.entries.map(e => [e.intent.target,e.phase,e.error]) },
      bulk: { phase: bulk.state.phase, rows: bulk.state.phase === "running" || bulk.state.phase === "done" ? bulk.state.update.rows.map((r) => [r.id, r.phase, r.error]) : [] },
      live: liveOnly(params),
      decision: { checking: decision.state.checking, action: decision.state.action, error: decision.state.error, prepared: !!decision.state.preparation, entries: Object.values(decision.state.entries).map(e => [e.submission.target, e.phase, e.error]) },
    });
  const denied =
      !!current?.error &&
      /denied|revoked|forbidden/.test(current.error),
    stale =
      !!current?.error &&
      /stale|snapshot|permission_revision|cursor/.test(current.error);
  useEffect(() => onState(review, items), [review, onState]);
  useEffect(() => {
    if (focusStatus.current && phase !== "loading") {
      focusStatus.current = false;
      (denied ? document.getElementById("b09-denied") : status.current)?.focus();
    }
  }, [phase, data, denied]);
  function go(next: URLSearchParams, focus = true) {
    if(draftEditing&&!window.confirm(t(l,"Discard the unsaved draft form?","저장하지 않은 초안 입력을 버릴까요?","هل تريد تجاهل بيانات المسودة غير المحفوظة؟")))return;
    setState({ key: "pending" });
    setSelection(null);
    setAttempts((n) => n + 1);
    focusStatus.current = focus;
    if (requestKey(next, view) === key) {
      setState({ key });
      setRetry((n) => n + 1);
    }
    if (next.toString() !== params.toString())
      location.hash = `#/approvals?${next}`;
  }
  function scope(k: string, v: string) {
    const next = new URLSearchParams(params);
    if (v) next.set("approval-" + k, v);
    else next.delete("approval-" + k);
    for (const k of [
      "approval-cursor",
      "approval-snapshot",
      "approval-permission_revision",
    ])
      next.delete(k);
    go(next);
  }
  function clearFilters() {
    setSearch("");
    const next = new URLSearchParams(params);
    for (const key of ["kind", "q", "cursor", "snapshot", "permission_revision"]) next.delete("approval-" + key);
    go(next);
  }
  function refresh() { reload(true); }
  function reload(focus: boolean) {
    decision.store?.invalidatePreparation();
    documents.store?.invalidate();
    const next = new URLSearchParams(params);
    for (const k of [
      "approval-cursor",
      "approval-snapshot",
      "approval-permission_revision",
    ])
      next.delete(k);
    go(next, focus);
  }
  function page(cursor: string | null) {
    if (!data) return;
    const next = new URLSearchParams(params);
    if (cursor === null) next.delete("approval-cursor");
    else next.set("approval-cursor", cursor);
    next.set("approval-snapshot", data.snapshot);
    next.set("approval-permission_revision", data.permission_revision);
    go(next);
  }
  const errorCopy =
    current?.error === "producer_unbound"
      ? t(
          l,
          "This producer has not been bound or reviewed. Live request data was not displayed.",
          "연결 검토가 완료되지 않은 서비스입니다. 실제 요청 데이터를 표시하지 않았습니다.",
          "لم تُربط هذه الخدمة أو تُراجع. لم تُعرض بيانات طلبات حقيقية.",
        )
      : stale
          ? t(
              l,
              "The read or permission reference changed. Start a new query before selecting a request.",
              "조회·권한 기준이 바뀌었습니다. 새로 조회한 뒤 요청을 선택하세요.",
              "تغيّر مرجع القراءة أو الصلاحيات. ابدأ استعلاماً جديداً قبل اختيار الطلب.",
            )
          : t(
              l,
              "The request list could not be read safely. Retry or start a new query.",
              "요청 목록을 안전하게 읽지 못했습니다. 다시 시도하거나 새로 조회하세요.",
              "تعذرت قراءة قائمة الطلبات بأمان. أعد المحاولة أو ابدأ استعلاماً جديداً.",
            );
  return (
    <div
      className="b09-screen" data-layout="containers"
      data-b09-state={phase}
      data-b09-view={view}
      data-b09-selected={selected?.id ?? ""}
      data-b09-mode={data?.source_mode ?? "unbound"}
      aria-busy={phase === "loading"}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !e.defaultPrevented) {
          const d = (e.target as HTMLElement).closest<HTMLDetailsElement>(
            "details[open]",
          );
          if (d) {
            d.open = false;
            d.querySelector("summary")?.focus();
            e.preventDefault();
          } else if (selected && decision.state.entries[selected.id]?.phase !== "pending") {
            setSelection(null);
            e.preventDefault();
          }
        }
      }}
    >
      <DataNote>
          {dc(l,"help")}
      </DataNote>
      {phase !== "unconnected" && view !== "delegation" && !denied && (
        <LiveFilterForm textOnly
          className="b09-toolbar filter-toolbar"
          data-expanded={filtersOpen || view === "recognition"}
          onSubmit={(e) => {
            e.preventDefault();
            scope("q", search);
          }}
        >
          <button className="b09-filter-toggle" type="button" hidden={view === "recognition"} aria-expanded={filtersOpen} onClick={() => setFiltersOpen(!filtersOpen)}>
            <Icon name="chevron-down" />
            {filterCount ? lc.toggle(l, filterCount) : lc.filters(l)}
          </button>
          {view === "recognition" ? (
            <div className="b09-fixed-kind">
              <span>{t(l, "Approval type", "승인 유형", "نوع الاعتماد")}</span>
              <p>{kindLabel(l, "monthly_recognition")}</p>
            </div>
          ) : (
            <label htmlFor="b09-kind">
              {t(l, "Approval type", "승인 유형", "نوع الاعتماد")}
              <select
                id="b09-kind"
                value={q.get("kind") ?? ""}
                onChange={(e) => scope("kind", e.target.value)}
              >
                <option value="">
                  {t(
                    l,
                    "All request types",
                    "전체 요청 유형",
                    "جميع أنواع الطلبات",
                  )}
                </option>
                {kinds.map((k) => (
                  <option key={k} value={k}>
                    {kindLabel(l, k)}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label htmlFor="b09-search">
            {t(l, "Request search", "요청 검색", "بحث الطلبات")}
            <input
              id="b09-search"
              type="search"
              value={search}
              maxLength={128}
              onChange={(e) => setSearch(e.target.value)}
              aria-describedby="b09-search-help"
            />
            <small id="b09-search-help">
              {t(
                l,
                "Request reference and target label",
                "요청 참조·대상 이름",
                "مرجع الطلب واسم الهدف",
              )}
            </small>
          </label>
          <div className="filter-bar-actions">
            {params.get("practice") === "1" && (search || q.get("kind") || q.get("q")) && current?.error !== "unauthenticated" && (
              <Button onClick={clearFilters}>{lc.clear(l)}</Button>
            )}
            <Button variant="ghost" blocked={current?.error === "unauthenticated"} reasonId={signedOutTitleId} data-blocked={current?.error === "unauthenticated" ? "signed-out" : undefined} type="button" onClick={current?.error === "unauthenticated" ? undefined : refresh}>
              {t(l, "New query", "새 조회", "استعلام جديد")}
            </Button>
          </div>
          <label className="b09-live-only" htmlFor="b09-live-only">
            <input id="b09-live-only" type="checkbox" checked={liveOnly(params)} aria-describedby="b09-live-only-help"
              onChange={(e) => scope("origin", e.target.checked ? "live" : "all")} />
            {ix(l, "liveOnly")}
            <small id="b09-live-only-help">{ix(l, "liveOnlyHelp")}</small>
          </label>
        </LiveFilterForm>
      )}
      {!denied && (
      <p ref={status} tabIndex={-1} role="status" className="b09-meta attach-row">
        {phase === "loading"
          ? t(
              l,
              "Reading requests…",
              "요청을 불러오는 중입니다…",
              "جارٍ قراءة الطلبات…",
            )
          : phase === "unconnected" || phase === "unsupported"
            ? t(
                l,
                "Request count is unconfirmed",
                "요청 건수 미확인",
                "عدد الطلبات غير مؤكد",
              )
            : phase === "error"
              ? t(
                  l,
                  "Request evidence unavailable",
                  "요청 근거 조회 불가",
                  "أدلة الطلبات غير متاحة",
                )
              : dc(l,"evidence")}
        {data && (
          <>
            {" "}
            <bdi className="b09-count" dir="ltr">
              <time dateTime={data.observed_at}>{Number.isFinite(Date.parse(data.observed_at)) ? new Date(data.observed_at).toLocaleString(l, { timeZone: "UTC", dateStyle: "medium", timeStyle: "short" }) + " UTC" : data.observed_at}</time>
            </bdi>
          </>
        )}
      </p>
      )}
      <Failure locale={l} code={documents.error} />
      <Attempts locale={l} binding={documents} />
      {Object.values(decision.state.entries).filter(e => e.submission.target !== selected?.id && e.phase !== "refused").map(entry => <DecisionResult key={entry.submission.attempt.key} locale={l} entry={entry} retry={() => void decision.store?.retry(entry.submission.target)} refresh={refresh} reauthenticate={decision.reauthenticate} refreshFailed={phase === "error"} />)}
      {phase === "loading" ? (
        <p>
          {t(
            l,
            "Checking this view and its read response.",
            "현재 보기의 조회 응답을 확인하고 있습니다.",
            "جارٍ التحقق من استجابة القراءة لهذا العرض.",
          )}
        </p>
      ) : current?.error === "unauthenticated" ? (
        <SignedOut l={l} />
      ) : current?.error && denied ? (
        <Denied l={l} id="b09-denied" target={screenLocal(l, screenTitles.B09)} error={{ code: current.error, requestId: current.requestId ?? "" }} onRecheck={refresh} />
      ) : current?.error ? (
        <section role="alert" className="b09-error">
          <h2>
            {t(
              l,
              "Request list unavailable",
              "요청 목록 조회 불가",
              "قائمة الطلبات غير متاحة",
            )}
          </h2>
          <p>{errorCopy}</p>
          <div className="b09-actions">
            <Button id="b09-new-query" onClick={refresh}>
              {t(l, "New query", "새 조회", "استعلام جديد")}
            </Button>
            {!stale && current.error !== "producer_unbound" && (
              <Button
                id="b09-retry"
                onClick={() => {
                  setState({ key });
                  setSelection(null);
                  setRetry((n) => n + 1);
                  setAttempts((n) => n + 1);
                }}
              >
                {t(l, "Retry", "다시 시도", "إعادة المحاولة")}
              </Button>
            )}
          </div>
          <details>
            <summary>
              {t(l, "Technical reference", "기술 참조", "المرجع التقني")}
            </summary>
            <p className="b09-meta">
              <bdi dir="ltr">
                {current.error} {current.requestId}
              </bdi>
            </p>
          </details>
        </section>
      ) : phase === "unsupported" ? (
        <section className="b09-unconnected b09-unsupported" role="status">
          <h2>{t(l, "This request type is not supported yet", "이 요청 유형은 아직 지원하지 않습니다", "نوع الطلب هذا غير مدعوم بعد")}</h2>
          <p>{t(l, "The service does not serve this request type, so no requests are shown. Choose another type.", "서비스가 이 요청 유형을 제공하지 않아 요청을 표시하지 않습니다. 다른 유형을 선택하세요.", "لا تقدم الخدمة نوع الطلب هذا، لذا لا تُعرض طلبات. اختر نوعًا آخر.")}</p>
        </section>
      ) : phase === "unconnected" ? (
        <section className="b09-unconnected">
          <h2>
            {view === "delegation"
              ? t(
                  l,
                  "Delegation service is not connected",
                  "위임·대리 조회 서비스 미연결",
                  "خدمة التفويض والإنابة غير متصلة",
                )
              : t(
                  l,
                  "Approval request service is not connected",
                  "승인 요청 서비스 미연결",
                  "خدمة طلبات الاعتماد غير متصلة",
                )}
          </h2>
          <p>
            {view === "delegation"
              ? t(
                  l,
                  "An approval request or AP role does not establish delegation authority. No grant, substitute scope, ceiling or expiry has been verified.",
                  "승인 요청이나 AP 역할은 위임 권한이 아닙니다. 위임·대리 범위·한도·만료를 확인한 근거가 없습니다.",
                  "طلب الاعتماد أو دور AP لا يثبت صلاحية التفويض. لم تُتحقق منحة أو نطاق إنابة أو حد أو انتهاء.",
                )
              : t(
                  l,
                  "Requests cannot be shown because the service that provides them is not connected. This does not mean there are zero pending requests.",
                  "요청을 제공하는 서비스가 연결되지 않아 목록을 표시할 수 없습니다. 승인 대기 요청이 0건이라는 뜻은 아닙니다.",
                  "لا يمكن عرض الطلبات لأن خدمتها غير متصلة. لا يعني ذلك عدم وجود طلبات معلّقة.",
                )}
          </p>
          {view === "recognition" && (
            <p>
              {t(
                l,
                "Monthly expense recognition requests are separate from customer invoices, receivables, posting and collection. No monthly batches or reconciled amount are available.",
                "월별 비용 인식 요청은 고객 청구서·채권·전기·수납과 별개입니다. 월별 배치·대사 금액은 연결되지 않았습니다.",
                "طلبات الإثبات الشهري للمصروفات منفصلة عن فواتير العملاء والذمم والترحيل والتحصيل. لا تتوفر دفعات شهرية أو مبالغ مطابقة.",
              )}
            </p>
          )}
          <div className="b09-actions">
            {view !== "delegation" && (
              <Button id="b09-connect-retry" onClick={refresh}>
                {t(l, "Try again", "다시 조회", "المحاولة مجدداً")}
              </Button>
            )}
            <a href={`#/billing-runs?lang=${l}${operationsSuffix(params)}`}>
              {t(
                l,
                "Open billing input review",
                "청구 입력 검토로 이동",
                "فتح مراجعة مدخلات الفوترة",
              )}
            </a>
          </div>
        </section>
      ) : data ? (
        <Inbox
          locale={l}
          decision={decision} documents={documents}
          refresh={refresh}
          data={data}
          selected={selected}
          select={(id) => {if(!draftEditing||window.confirm(t(l,"Discard the unsaved draft form?","저장하지 않은 초안 입력을 버릴까요?","هل تريد تجاهل بيانات المسودة غير المحفوظة؟")))setSelection(id ? { key, id } : null);}}
          page={page}
          bulk={bulk}
          picking={picking}
          view={view}
          wide={wide}
          lang={params.get("lang") ?? l}
        />
      ) : null}
      {finalSelected&&<CreateDraft key={finalSelected.id+finalSelected.evidence.revision} locale={l} binding={drafts} request={finalSelected.id} digest={finalSelected.evidence.revision!} onDirty={setDraftEditing} onOpen={openDraft}/>}
      <DraftOutcomes locale={l} binding={drafts} onInspect={openDraft}/>
    </div>
  );
}

export default function Screen(props: Parameters<typeof ApprovalScreen>[0]) {
 const params = useMemo(() => {
   const next = new URLSearchParams(props.params);
   if (props.view === "pending" && ![...next.keys()].some(key => key.startsWith("approval-"))) next.set("approval-origin", "live");
   return next;
 }, [props.params, props.view]);
 return (
  <>
   <InboxTabs l={props.locale} view={props.view} params={props.params} />
   {props.view === "drafts" ? <DraftScreen locale={props.locale} onState={props.onState} onDirty={props.onDirty} /> : props.view === "results" ? <ResultScreen locale={props.locale} onState={props.onState} onDirty={props.onDirty} /> : <ApprovalScreen {...props} params={params} />}
  </>
 );
}
