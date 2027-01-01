import { ProviderEntry } from "./ProviderJourney";
import { ConnectionNav, connectionPanel } from "./ConnectionJourney";
import { t as connectionText } from "../modules/onboarding/setup/screen-copy";
import { BackToTop } from "./BackToTop";
import { AdministratorGuide, guideTitle } from "./AdministratorGuide";
import { operationsSuffix } from "../shared/scope-query";
import {operationsPage,OperationsBar} from "./MSPOperations";
import {ScheduleInbox} from "./RecurringInvoices";
import {Portfolio} from "./Portfolio";
import {PortfolioNav} from "./PortfolioNav";
import {costSearchTerms,inspectionParams,portfolioProfile,periods,menus,labels as portfolioLabels,tr as portfolioText} from "./portfolio-model";
import { CollectionSchedule } from "./CollectionSchedule";
import {FocusCycle, cyclePaths} from "./FocusCycle";
import {DemoFocus} from "./DemoFocus";
import {DemoPanel} from "./showback/Panel";
import { useOwnerBook,businessPage,invoiceTitle,analysisTitle } from "./owner-book";
import { LiveCostNotice } from "../modules/onboarding/setup/Recipe";
import {CasePanel} from "../modules/customer-portal/pages/workspace/CasePanel";
import { operationLinks } from "./operation-links";
import { OwnerWorkspace } from "./OwnerWorkspace";
import { DataSource, dataSourceKind, useHeaderDisclosure } from "./DataSource";
import { scopeSignature } from "../shared/scope-signature";
import { previewLabel, previewScenarios } from "../shared/state-view/preview";
import RemainingEntryShell from "./RemainingEntryShell";
import { presentationAudience } from "./remaining-screens";
import { liveScreens } from "./live-screens";
import { producerContext } from "./review-context";
import { screenTabText } from "./ScreenTabLabel";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Mode } from "../shared/types";
import { localeOf, shellLocale } from "../service/helpers";
import { billingContext, collectionScope, serviceQuery } from "./service-navigation";
import ServiceNavigation from "./ServiceNavigation";
import { parentFor, sectionLabelFor, relatedScreens, screenLabel } from "./service-ia";
import { interimScreen, interimTab } from "./interim-panels";
import { NotYetAvailable } from "./InterimPanel";
import ScopeBar from "./ScopeBar";
import { pageTitleOf, pageDescriptionOf, dataSourceDetailOf } from "./page-title";
import { PageHeader } from "../shared/page-header/PageHeader";
import { RelatedWork, type RelatedLink } from "./RelatedWork";
import "../shared/page-header/page-header.css";
import "../shared/review-panel.css";
import "../shared/tabs/tabs.css";
import "../shared/filter-toolbar/filter-toolbar.css";
import "../shared/filter-toolbar/attach-row.css";
import "../shared/filter-toolbar/account-list.css";
import { useSelectedTabInView } from "../shared/tabs/selected-tab";
import DemoData from "./DemoData";
import AccountMenu from "./AccountMenu";
import ServiceHeader, { NavToggle, navPanelId } from "./ServiceHeader";
import { accountActionKeys, navHidden, navMode, persistentNavQuery, utilityPlace, type AccountActionKey } from "./shell-keys";
import { shellCopy } from "./shell-copy";
import { Button } from "../shared/controls/Button";
import { Dialog } from "../shared/dialog/Dialog";
import { ToastProvider } from "../shared/toast/Toast";
import "../shared/dialog/dialog.css";
import "../shared/toast/toast.css";
import "./demo-data.css";
import "./interim.css";
import "./scope-bar.css";
import logo from "../../../../packages/design-system/assets/logo/hb-lockup-reverse.svg";
import searchIcon from "../../../../packages/design-system/assets/icons/search.svg";
import "./service-shell.css";
import { useLocation, setNavigationGuard } from "../shared/navigation";
import {
  planningScreens,
  legacyReviewMap,
  type PlanningScreen,
} from "../planning/registry";
import {
  resolveRoute,
  planningUrl,
  visibleTo,
  type Audience,
} from "../planning/routing";
import { titles, menuNames, local } from "../planning/copy";
import ScreenBody from "./ScreenBody";
import { useOperatingMode, useService } from "../service/context";
import ReviewPanel from "../shared/ReviewPanel";
import { PreviewLabel } from "../shared/state-view/SignedOut";
import HeaderSelect from "./HeaderSelect";
import * as credits from "../modules/history/pages/credits-cases/copy";
import {
  environment as claimEnvironment,
  reviewContext as claimContext,
} from "../modules/calculation/pages/claim-history/copy";
import {
  environment as inboxEnvironment,
  reviewContext as inboxContext,
} from "../modules/issuance/pages/approval-inbox/copy";
import "../planning/planning.css";
import "./workspaces.css";
import "./task-layout.css";
import "./workflow.css";
import { guardUnload } from "../shared/unload-intent";
import { clearPlaces, setPlaceFrame } from "../shared/list-place";
import { PageChrome } from "../shared/page-chrome";
const personas = ["all", "OP", "AM", "PR", "BL", "AP", "CP", "AU", "CU", "IA"];
export default function App() {
  const serviceSession = useService();
  const operating = useOperatingMode();
  const workDisclosure = useHeaderDisclosure();
  const helpDisclosure = useHeaderDisclosure();
  const [guideOpen,setGuideOpen]=useState(false);
  const openGuide=()=>{
    const menu=helpDisclosure.current;
    if(menu?.open){menu.open=false;menu.querySelector("summary")?.focus()}
    setGuideOpen(true);
  };
  const [mobile, setMobile] = useState(() => window.innerWidth < 768);
  const [wide, setWide] = useState(() => window.innerWidth >= 1024);
  const [navOpen, setNavOpen] = useState(false);
  const [chromeHolds, setChromeHolds] = useState(0);
  const chromeHidden = chromeHolds > 0;
  const holdChrome = useCallback((change: 1 | -1) => setChromeHolds((n) => Math.max(0, n + change)), []);
  useEffect(() => {
    const media = window.matchMedia("(max-width: 767px)");
    const persistent = window.matchMedia(persistentNavQuery);
    const update = () => {
      setMobile(media.matches);
      setWide(persistent.matches);
      if (persistent.matches) setNavOpen(false);
    };
    media.addEventListener("change", update);
    persistent.addEventListener("change", update);
    return () => {
      media.removeEventListener("change", update);
      persistent.removeEventListener("change", update);
    };
  }, []);
  const hash = useLocation(),
    params = new URLSearchParams(hash.split("?")[1]);
  const l = shellLocale(hash, localeOf(location.search));
  const privateAdmin = !!serviceSession?.ownerCosts;
  const ownerBook=useOwnerBook(privateAdmin?serviceSession?.session.csrf:undefined);
  const developer = !privateAdmin && params.get("review") === "1";
  const mode: Mode =
    params.has("mode") && params.get("mode") !== "synthetic"
      ? "unconnected"
      : "synthetic";
  const [audiencePreview, setAudience] = useState<Audience>("admin"),
    [personaPreview, setPersona] = useState("all"),
    [search, setSearch] = useState(""),
    [dirty, setDirty] = useState(false),
    [scenarioPreview, setScenario] = useState("normal"),
    [view, setView] = useState({ key: "", state: "{}", items: [] as string[] });
  const [jobsOpen, setJobsOpen] = useState(false);
  const [demoServer, setDemoServer] = useState(false);
  const activeSession = serviceSession?.session;
  const [caseSession,setCaseSession] = useState<typeof activeSession>();
  useEffect(()=>{
    if (privateAdmin || !activeSession || activeSession.role!=="administrator") return;
    const controller=new AbortController();
    fetch("/api/v1/portal/cases/access", {signal:controller.signal, cache:"no-store", credentials:"same-origin", redirect:"error",
      headers:{"X-HB-Client":"console","X-CSRF-Token":activeSession.csrf}})
      .then(async response=>response.ok && (await response.json()).operator===true)
      .then(allowed=>{if (!controller.signal.aborted) setCaseSession(allowed ? activeSession : undefined);})
      .catch(()=>{if(!controller.signal.aborted) setCaseSession(undefined);});
    return ()=>controller.abort();
  },[activeSession, privateAdmin]);
  const caseAccess = !privateAdmin && !!activeSession && (demoServer || activeSession===caseSession);
  const menuTrigger = useRef<HTMLButtonElement>(null),
    jobTrigger = useRef<HTMLButtonElement>(null),
    jobsReturn = useRef<HTMLElement | null>(null),
    tabList = useRef<HTMLElement>(null);
  const audience: Audience = privateAdmin ? "admin" : developer
    ? audiencePreview
    : presentationAudience(hash);
  const persona = developer ? personaPreview : "all";
  const scenario = developer ? scenarioPreview : "normal";
  setPlaceFrame({ audience, persona, scenario, mode });
  useEffect(() => { clearPlaces(); }, [audience, persona, scenario, mode]);
  const context = useMemo(
    () => ({
      audience,
      viewable: new Set(
        planningScreens
          .filter(
            (s) =>
              persona === "all" ||
              s.exampleRoles.includes(persona) ||
              s.audience === "prelogin",
          )
          .map((s) => s.id),
      ),
      assistant:
        audience === "admin" &&
        (persona === "all" || ["BL", "PR", "AP", "CP", "OP"].includes(persona)),
      designTools: audience === "admin" && developer,
    }),
    [audience, persona, developer],
  );
  const route = resolveRoute(hash || "#/home", context),
    screen = route.screen;
  const customerPage = !privateAdmin && screen?.id === "O04" && !!route.objectId;
  const chargePage = !privateAdmin && screen?.id === "B08" && /^\d{4}-(0[1-9]|1[0-2])$/.test(route.objectId ?? "") && (!!route.subjectId || /^[A-Za-z0-9._:-]{1,128}$/.test(params.get("charge") ?? ""));
  const scope = params.get("scope") === "sample-b" ? "sample-b" : "sample-a";
  const live = liveScreens(screen, audience, params, !!serviceSession, route);
  const {
    liveImports, liveReconcile, liveReconciliation, liveSourceData, liveEvidence, liveConnections, liveOnboarding, liveNormalized, liveRoles, liveCollectedSource, liveCredits, liveClaims, liveInbox, liveBilling, livePricing,
    liveOverview, liveIntake, receiptInspection, connectionInspection, remaining, liveReadWorkbench, liveService,
  } = live;
  const caseQueue = caseAccess && serviceSession && screen?.id === "B11" && audience === "admin";
  const navigationId = !developer && route.cloud && route.cloud.kind !== "detail" ? "S02" : screen?.id;
  const business=privateAdmin && businessPage(navigationId??"",params);
  const demoFocusAccess = !privateAdmin && demoServer && serviceSession?.session.role==="administrator" && audience==="admin" && !developer;
  const profile=portfolioProfile(activeSession?.user??"",params);
  const operator=demoFocusAccess && activeSession?.user==="sample-admin" && profile==="msp" && params.get("practice")==="1";
  const ops=operator && screen && !route.denied && !route.objectId && !route.cloud && !route.tab && !route.step && !route.tool ? operationsPage(screen.id,params) : undefined;
  const returnMonth=periods.find(month=>month===params.get("returnMonth"));
  const toolsContext = demoFocusAccess ? operationsSuffix(params) : "";
  const backToOverview = <a className="df-shortcut" href={"#/home?lang="+l+"&portfolio="+profile+(returnMonth?"&cycle-month="+returnMonth:"")}>{local(l,["운영 홈으로","Operations home","الرئيسية"])}</a>;
  const directoryMode=demoFocusAccess && !!screen && !route.objectId && !route.cloud && !route.tab && !route.step && !params.get("view") && !["practice","exercise","schedule","collected","setup","bill-month","demoFocus","showback"].some(k=>params.has(k)) && Object.values(menus).some(list=>list.includes(screen.id));
  const cycle = !directoryMode && demoFocusAccess && !!screen && Object.hasOwn(cyclePaths,screen.id) && !route.objectId && !route.cloud && !route.tab && !route.step && !params.get("view") && !params.has("practice") && !params.has("schedule") && !params.has("collected") && !params.has("setup") && !params.has("bill-month");
  const nativeCollector = !privateAdmin && !demoServer && activeSession?.role==="administrator" && activeSession.user==="admin" && audience==="admin" && !developer;
  const collector = (demoFocusAccess || privateAdmin || nativeCollector) && !!screen && ["S02","S04","B08"].includes(screen.id) && !route.cloud && !route.objectId;
  const unified = !!serviceSession && audience === "admin" && !privateAdmin && !developer && !["local","preview"].includes(params.get("service") ?? "");
  const manage = unified && connectionInspection && !route.cloud && !cycle && !directoryMode;
  const setupPage = unified && live.cloudOnboarding && !cycle && !directoryMode;
  const choosing = setupPage && !route.cloud && !route.objectId && !params.has("schedule") &&
    (params.get("setup") === "choose" || (!params.has("setup") && !params.has("exercise") && !params.has("collected")));
  const focusDemo = !choosing && demoFocusAccess && (live.cloudOnboarding && params.get("setup")!=="manual" || screen?.id==="S04" && params.get("demoFocus")==="1");
  const sbDemo=screen?.id==="B03"&&!privateAdmin&&audience==="admin"&&(!serviceSession&&mode==="synthetic"||demoServer);
  const sbOpen=sbDemo&&params.get("showback")==="1";
  const scheduleInbox = demoFocusAccess && activeSession && ["sample-admin","sample-admin-2"].includes(activeSession.user) && screen?.id==="B09" && !route.objectId && !route.denied;
  const journeyTitle = manage ? connectionText(l,"journey.title") : setupPage && params.get("schedule")==="1" && collector ? connectionText(l,"journey.schedule") : setupPage ? connectionText(l,"journey.add") : "";
  const pageTitle = journeyTitle ? journeyTitle : scheduleInbox ? local(l,["일반 업무 승인함","General approvals","اعتمادات العمل العامة"]) : directoryMode && screen ? portfolioLabels(profile,portfolioText(l))[screen.id] : privateAdmin&&navigationId==="B08"&&!params.has("schedule")?local(l,["월 정산","Monthly settlement","التسوية الشهرية"]):(privateAdmin||sbOpen)&&navigationId==="B03"?local(l,["서비스별 비용","Costs by service","التكاليف حسب الخدمة"]):privateAdmin && navigationId==="S02"?local(l,["계정 추가","Add account","إضافة حساب"]):privateAdmin && navigationId==="R01"?analysisTitle(l):privateAdmin && navigationId==="I01"?invoiceTitle(l,business):navigationId ? pageTitleOf(l, navigationId, operating.profile) : "";
  const portfolioKey = JSON.stringify([l,profile,screen?.id,...["cycle-month","area","unit","analysis","group"].map(k=>params.get(k))]);
  const screenKey = directoryMode ? portfolioKey : `${liveService}:${screen?.id ?? route.path}:${audience}:${scopeSignature(screen?.id ?? "", screen?.scopeKeys ?? [], params)}:${scope}:${route.objectId ?? ""}:${mode}:${scenario}:${persona}:${liveOverview || liveCollectedSource || liveReadWorkbench || liveSourceData || liveEvidence || liveOnboarding || connectionInspection ? params.toString() : ""}`;
  const tabs = directoryMode || cycle || screen?.id === "U02" || privateAdmin || sbOpen ? [] : (screen?.tabs ?? []);
  const requestedTab = params.get("view") ?? (!developer && screen?.id==="M03" ? "grants" : route.tab ?? route.step);
  const tab = tabs.some((t) => t.key === requestedTab)
    ? requestedTab!
    : (tabs[0]?.key ?? "");
  useSelectedTabInView(tabList, `${screen?.id ?? ""}:${tab}:${l}`);
  const onState = useCallback(
    (state: string, items: string[]) =>
      setView((old) =>
        old.key === screenKey &&
        old.state === state &&
        old.items.join("|") === items.join("|")
          ? old
          : { key: screenKey, state, items },
      ),
    [screenKey],
  );
  const canLeave = () => {
    const allowed =
      !dirty ||
      window.confirm(
        local(l, [
          "저장하지 않은 입력을 버릴까요?",
          "Discard unsaved input?",
          "هل تريد تجاهل المدخلات غير المحفوظة؟",
        ]),
      );
    if (allowed) setNavigationGuard(null);
    return allowed;
  };
  function navigate(path: string, changes: Record<string, string> = {}) {
    if (!canLeave()) return;
    setDirty(false);
    setSearch("");
    setNavOpen(false);
    const q = serviceQuery(params, screen?.id ?? "");
    if(directoryMode) {q.set("portfolio",profile);if(params.get("area"))q.set("area",params.get("area")!);}
    location.hash = planningUrl(path, q, changes);
  }
  function changeScope(changes: Record<string, string>) {
    if (!canLeave()) return;
    setDirty(false);
    const keys = Object.keys(changes);
    const languageOnly = keys.length === 1 && keys[0] === "lang";
    const next = languageOnly && (directoryMode||ops) && location.hash.split("?")[0] === "#" + route.path
      ? inspectionParams()
      : new URLSearchParams(params);
    if (connectionInspection)
      for (const key of [...next.keys()])
        if (key.startsWith("connection-")) next.delete(key);
    const url = planningUrl(route.path, next, { ...changes, view: ops || manage ? params.get("view")??"":tab });
    if (languageOnly) {
      history.replaceState(history.state, "", url);
      window.dispatchEvent(new HashChangeEvent("hashchange"));
      return;
    }
    location.hash = url;
  }
  function previewAudience(next: Audience, path?: string) {
    if (!canLeave()) return;
    setDirty(false);
    setAudience(next);
    setPersona("all");
    setScenario("normal");
    location.hash = planningUrl(
      path ??
        (next === "admin"
          ? "/home"
          : next === "customer"
            ? "/portal/overview"
            : "/login"),
      new URLSearchParams({ lang: l, ...(developer ? { review: "1" } : {}) }),
    );
  }
  useEffect(() => {
    document.documentElement.lang = l;
    document.documentElement.dir = l === "ar" ? "rtl" : "ltr";
    document.title = `${pageTitle || "Hybrid Billing"} · Hybrid Billing`;
  }, [pageTitle]);
  useEffect(() => {
    if (!livePricing) setDirty(false);
    if (!document.activeElement?.closest("form[data-live-filter]")) document.getElementById("main")?.focus({ preventScroll: true });
  }, [screenKey]);
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      if (document.activeElement === document.body) document.getElementById("main")?.focus({ preventScroll: true });
    });
    return () => cancelAnimationFrame(frame);
  }, [tab]);
  useEffect(() => {
    const h = guardUnload(() => dirty);
    window.addEventListener("beforeunload", h);
    return () => window.removeEventListener("beforeunload", h);
  }, [dirty]);
  useEffect(() => {
    const nextQuery = new URLSearchParams(params);
    if (route.legacyId?.startsWith("entry-"))
      nextQuery.set("entry-view", route.legacyId);
    const expected = planningUrl(route.path, nextQuery);
    if (
      route.legacyId ||
      (!route.screen && !route.tool && !hash.startsWith("#" + route.path))
    ) {
      history.replaceState(null, "", expected);
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    }
  }, [hash, route.path, route.legacyId]);
  useEffect(() => {
    setNavigationGuard(
      () =>
        !dirty ||
        window.confirm(
          local(l, [
            "저장하지 않은 입력을 버릴까요?",
            "Discard unsaved input?",
            "هل تريد تجاهل المدخلات غير المحفوظة؟",
          ]),
        ),
    );
    return () => setNavigationGuard(null);
  }, [dirty, l, screenKey]);
  const allowed = planningScreens.filter((s) => visibleTo(s, context));
  const paired = unified && allowed.some(s => s.id === "S01") && allowed.some(s => s.id === "S02");
  const filtered = allowed.filter((s) =>
    (paired && s.id === "S01" && [connectionText(l,"journey.title"),connectionText(l,"journey.add"),local(l,screenLabel("S02",operating.profile)),"S02","AWS","FOCUS"].some(word=>word.toLowerCase().includes(search.toLowerCase()))) ||
    `${privateAdmin && s.id==="R01"?analysisTitle(l):privateAdmin && s.id==="I01"?invoiceTitle(l,business):privateAdmin && s.id==="S02"?local(l,["계정 추가 사용자 초대 AWS Azure GCP OCI FOCUS","Add account invite user AWS Azure GCP OCI FOCUS","إضافة حساب دعوة مستخدم AWS"]):""} ${local(l, screenLabel(s.id, operating.profile))} ${costSearchTerms(operating.profile,s.id,true)} ${privateAdmin && s.id==="B03"?local(l,["서비스별 비용","Costs by service","التكاليف حسب الخدمة"]):""} ${s.id}`
      .toLowerCase()
      .includes(search.toLowerCase()),
  );
  const providerAccess = nativeCollector || (demoFocusAccess && activeSession?.user==="sample-admin");
  const entry = (mode:"overview"|"add") => serviceSession && <ProviderEntry key={JSON.stringify([serviceSession.session.csrf,serviceSession.session.workspace,demoFocusAccess,nativeCollector,mode,params.get("connector")])} mode={mode} params={params} l={l} demo={demoFocusAccess} native={nativeCollector} restricted={!providerAccess} csrf={serviceSession.session.csrf}/>;
  const journey = manage ? {
    panel: connectionPanel(params),
    scheduledOverview: paired && providerAccess,
    addHref: paired ? planningUrl("/onboarding", serviceQuery(params, "S01"), {setup:"choose"}) : undefined,
  } : undefined;
  const previousDeveloper = useRef(developer);
  useEffect(() => {
    if (previousDeveloper.current && !developer) {
      setAudience("admin");
      setPersona("all");
      setScenario("normal");
      setSearch("");
    }
    previousDeveloper.current = developer;
  }, [developer]);
  const menuSearch = (
    <label className="planning-search">
      <span className="sr-only">{shellCopy.searchMenu(l)}</span>
      <img className="planning-search-icon" src={searchIcon} alt="" />
      <input
        id="screen-search"
        type="search"
        placeholder={shellCopy.searchMenu(l)}
        value={search}
        onChange={(e) => setSearch(e.target.value)}
      />
    </label>
  );
  const sidebar = directoryMode && screen ? <PortfolioNav l={l} profile={profile} screen={screen.id} params={params} search={search} admin={activeSession?.user==="sample-admin"} close={()=>{setSearch("");setNavOpen(false)}}/> : (
    <>
      <ServiceNavigation
        locale={l}
        unified={paired}
        ledger={operator}
        entries={filtered}
        business={business}
        caseQueue={caseAccess}
        searching={!!search.trim()}
        active={navigationId}
        query={serviceQuery(params, screen?.id ?? "")}
        collection={collector ? params : undefined}
        onNavigate={navigate}
        developer={developer}
        mode={operating}
      />
    </>
  );
  const portal = audience === "customer";

  const environment: string =
    connectionInspection
      ? local(l, [
          "연결 등록 근거 조회",
          "Connection registration inspection",
          "فحص تسجيلات الاتصال",
        ])
      : liveIntake
        ? local(l, ["원천 파일 수집 서비스", "Source file intake service", "خدمة استلام ملفات المصدر"])
      : liveNormalized
        ? local(l, ["정규화 서비스", "Normalization service", "خدمة التوحيد"])
      : liveReconcile
        ? local(l, ["대사 서비스", "Reconciliation service", "خدمة المطابقة"])
      : live.liveMeters
        ? local(l, ["VM 이력 서비스", "VM history service", "خدمة سجل الأجهزة الافتراضية"])
      : liveRoles
        ? local(l, ["원천 역할 서비스", "Source role service", "خدمة أدوار المصدر"])
      : receiptInspection
        ? local(l, [
            "수집 접수 조회",
            "Collection receipt inspection",
            "فحص إيصالات التجميع",
          ])
        : remaining
          ? local(l, [
              "업무 서비스 미연결",
              "Work service not connected",
              "خدمة العمل غير متصلة",
            ])
          : liveCredits
            ? credits.environment(l)
            : liveClaims
              ? claimEnvironment(l)
              : liveInbox
                ? inboxEnvironment(l)
                : local(
                    l,
                    liveOverview ||
                      liveCollectedSource ||
                      livePricing ||
                      liveBilling
                      ? [
                          "수집 FOCUS 샘플 · 공개·합성 출처",
                          "Collected FOCUS samples · public and synthetic sources",
                          "عينات FOCUS مجمعة · مصادر عامة وتجريبية",
                        ]
                      : liveService
                        ? [
                            "로컬 검증 환경 · 합성 데이터",
                            "Local validation · synthetic data",
                            "تحقق محلي · بيانات تجريبية",
                          ]
                        : mode === "synthetic"
                          ? [
                              "데모 환경 · 합성 데이터",
                              "Demo · synthetic data",
                              "عرض تجريبي · بيانات اصطناعية",
                            ]
                          : [
                              "데이터 미연결",
                              "Data not connected",
                              "البيانات غير متصلة",
                            ],
                  );
  const nav = navMode(wide, !portal);
  const drawerOpen = nav === "toggle" && navOpen;
  useEffect(() => {
    if (!drawerOpen) return;
    document.getElementById("screen-search")?.focus();
    const close = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setNavOpen(false);
      menuTrigger.current?.focus();
    };
    document.addEventListener("keydown", close);
    return () => document.removeEventListener("keydown", close);
  }, [drawerOpen]);
  const place = utilityPlace(nav, wide, mobile);
  const hasTasks = (developer || !interimScreen("U03")) && allowed.some((s) => s.id === "U03");
  const hasAssistant = (developer || !interimScreen("A01")) && context.assistant && allowed.some((s) => s.id === "A01");
  const openJobs = () => {
    const menu = jobTrigger.current?.closest("details") ?? null;
    const active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const fromMenu = !!menu && !!active && menu.contains(active);
    jobsReturn.current = drawerOpen
      ? menuTrigger.current
      : fromMenu
        ? menu.querySelector<HTMLElement>("summary")
        : active && active !== document.body
          ? active
          : document.querySelector<HTMLElement>(".account-menu-button");
    if (menu) menu.open = false;
    setNavOpen(false);
    setJobsOpen(true);
  };
  const closeJobs = () => setJobsOpen(false);
  const tools = !privateAdmin && (
    <>
      <details ref={workDisclosure} className="planning-work shell-disclosure">
        <summary className="header-control">
          {local(l, ["내 작업", "My work", "أعمالي"])}
          <span className="shell-chevron" aria-hidden="true" />
        </summary>
        <div className="shell-popover">
          {hasTasks && (
            <button type="button" onClick={() => navigate("/tasks")}>
              {local(l, [
                "내 작업·알림",
                "My work and notifications",
                "أعمالي والإشعارات",
              ])}
            </button>
          )}
          <button type="button" ref={jobTrigger} onClick={openJobs}>
            {local(l, ["실행 중 작업", "Background jobs", "المهام الخلفية"])}
          </button>
          {hasAssistant && (
            <button type="button" onClick={() => navigate("/assistant")}>AI Assistant</button>
          )}
        </div>
      </details>
      <details ref={helpDisclosure} className="planning-help shell-disclosure">
        <summary className="header-control">
          {local(l, ["도움말", "Help", "المساعدة"])}
          <span className="shell-chevron" aria-hidden="true" />
        </summary>
        <div className="shell-popover">
          {audience==="admin" && place.tools==="header" && <button type="button" data-guide-entry="help" onClick={openGuide}>{guideTitle(l)}</button>}
          <button type="button" onClick={() => navigate("/help/contribute")}>
            {local(l, [
              "기여·지원",
              "Contribution and support",
              "المساهمة والدعم",
            ])}
          </button>
        </div>
      </details>
    </>
  );
  const language = (
      <HeaderSelect
        label="Language"
        value={l}
        options={[
          { value: "ko", label: "한국어" },
          { value: "en", label: "English (US)" },
          { value: "ar", label: "العربية (الإمارات)" },
        ]}
        onChange={(lang) => changeScope({ lang })}
      />
  );
  const headerUtilities = (
    <>
      {place.tools === "header" && tools}
      {place.language === "header" && language}
    </>
  );
  const navUtilities = nav === "toggle" && (
    <div className="shell-utilities">
      {place.tools === "nav" && tools}
      {place.language === "nav" && language}
    </div>
  );
  const supportPage = route.tool === "/help/contribute";
  const accountLabels: Record<AccountActionKey, [string, () => void]> = {
    tasks: [local(l, ["내 작업·알림", "My work and notifications", "أعمالي والإشعارات"]), () => navigate("/tasks")],
    jobs: [local(l, ["실행 중 작업", "Background jobs", "المهام الخلفية"]), openJobs],
    assistant: ["AI Assistant", () => navigate("/assistant")],
    guide: [guideTitle(l),openGuide],
    support: [local(l, ["기여·지원", "Contribution and support", "المساهمة والدعم"]), () => navigate("/help/contribute")],
    security: [local(l, titles.M05), () => navigate("/my-security")],
    developer: [local(l, ["개발 모드 종료", "Exit developer mode", "إنهاء وضع المطور"]), () => changeScope({ review: "" })],
    "signin-preview": [local(l, ["로그인 전 시안으로", "Open sign-in preview", "فتح معاينة الدخول"]), () => previewAudience("unauthenticated")],
  };
  const account = (
    <AccountMenu
      l={l}
      session={privateAdmin ? undefined : serviceSession?.session}
      environment={privateAdmin ? local(l, ["개인 관리자","Private administrator","المسؤول الخاص"]) : environment}
      preview={privateAdmin ? undefined : <PreviewLabel l={l} />}
      onSignOut={serviceSession?.signOut}
      actions={privateAdmin ? [] : accountActionKeys({ developer, guide: audience==="admin" && place.tools!=="header", toolsInAccount: place.tools === "account", tasks: hasTasks, assistant: hasAssistant }).map((key) => ({
        key,
        label: accountLabels[key][0],
        onSelect: accountLabels[key][1],
      }))}
    />
  );
  const demoData = serviceSession && <DemoData l={l} session={serviceSession.session} onDemoServer={setDemoServer} />;
  const relatedLinks: RelatedLink[] =
    screen && !chromeHidden && relatedScreens(screen.id).some((id) => allowed.some((s) => s.id === id))
      ? relatedScreens(screen.id)
          .flatMap((id) => {
            const target = allowed.find((s) => s.id === id && (developer || !interimScreen(id)));
            if (!target) return [];
            const { suffix, changes } = billingContext(screen.id, id, params, route.objectId);
            const path = target.path + suffix;
            if (collector) Object.assign(changes, collectionScope(params, path));
            return [{ id, label: local(l, screenLabel(id, operating.profile)), href: planningUrl(path, serviceQuery(params, screen.id), changes), onGo: () => navigate(path, changes) }];
          })
      : [];
  const workflow = screen && !developer && !chromeHidden && !chargePage && !customerPage && !!serviceSession && audience==="admin"
    ? (screen.id==="B08" && tab==="charges" && params.has("bill-month") ? ["B08"] : paired && screen.id === "S03" ? ["S01", ...operationLinks.S03] : operationLinks[screen.id] ?? []).flatMap(id=>{
        const target=allowed.find(item=>item.id===id);
        if (!target || interimScreen(id)) return [];
        const query=serviceQuery(params,screen.id);
        const period=query.get("period");
        const {suffix,changes}=billingContext(screen.id,id,params,route.objectId);
        const path=target.path+(suffix || (id==="B08" && period && /^\d{4}-(0[1-9]|1[0-2])$/.test(period) ? "/"+period : ""));
        if (collector) Object.assign(changes, collectionScope(params, path));
        if (screen.id==="B08" && id==="I01" && route.objectId && /^\d{4}-(0[1-9]|1[0-2])$/.test(route.objectId)) changes.period=route.objectId;
        const label=paired && id === "S01" ? connectionText(l,"journey.title") : suffix ? local(l,["월별 청구로 돌아가기","Return to monthly billing","العودة للفوترة الشهرية"])+" · "+suffix.slice(1) : local(l,screenLabel(id,operating.profile));
        return [{id,label,href:planningUrl(path,query,changes),onGo:()=>navigate(path,changes)}];
      }) : [];
  const destinations = [...workflow, ...relatedLinks.filter(link=>!workflow.some(action=>action.id===link.id))];
  const hasExtra=destinations.length>0;
  const quickLinks=workflow.length && screen?.id!=="I02" ? destinations.slice().sort((a,b)=>Number(b.id==="B08" && params.has("bill-month"))-Number(a.id==="B08" && params.has("bill-month"))) : [];
  const fileHandoff = screen?.id === "I02" && relatedLinks.find((link) => link.id === "I03");

  const relatedMenu = <RelatedWork key="related" l={l} links={destinations} />;
  const fileLink = fileHandoff && <a key="file" className="file-handoff-link" href={fileHandoff.href}>{fileHandoff.label}</a>;
  const shortcuts = <nav className="job-links" aria-label={local(l,["관련 업무","Related work","الأعمال ذات الصلة"])}>
                {quickLinks.map(link=><a key={link.id} href={link.href} onClick={e=>{
                  if(e.ctrlKey||e.metaKey||e.shiftKey||e.altKey)return;
                  e.preventDefault();
                  link.onGo();
                }}>{link.label}</a>)}
              </nav>;
  const reviewTools = (
    <details className="planning-review-tools">
      <summary>
        {local(l, [
          "시안 검토 도구",
          "Preview review tools",
          "أدوات مراجعة المعاينة",
        ])}
      </summary>
      <div className="planning-controls">
        {!portal && !liveService && (
          <label className="planning-workspace">
            {shellCopy.exampleWorkspace(l)}
            <select
              value={scope}
              onChange={(e) => changeScope({ scope: e.target.value })}
            >
              <option value="sample-a">
                {local(l, [
                  "예제 공간 A",
                  "Example workspace A",
                  "مساحة تجريبية A",
                ])}
              </option>
              <option value="sample-b">
                {local(l, [
                  "예제 공간 B",
                  "Example workspace B",
                  "مساحة تجريبية B",
                ])}
              </option>
            </select>
          </label>
        )}
        <label>
          {local(l, [
            "사용자 구분 미리보기",
            "Audience preview",
            "معاينة فئة المستخدم",
          ])}
          <select
            value={audience}
            onChange={(e) => previewAudience(e.target.value as Audience)}
          >
            <option value="admin">
              {local(l, ["내부 사용자", "Internal user", "مستخدم داخلي"])}
            </option>
            <option value="customer">
              {local(l, ["고객", "Customer", "عميل"])}
            </option>
            <option value="unauthenticated">
              {local(l, ["로그인 전", "Before sign-in", "قبل الدخول"])}
            </option>
          </select>
        </label>
        {audience === "admin" && (
          <label>
            {local(l, [
              "예제 역할 · 권한 부여 아님",
              "Example persona · grants nothing",
              "شخصية تجريبية · لا تمنح صلاحيات",
            ])}
            <select
              value={persona}
              onChange={(e) => {
                if (canLeave()) {
                  setPersona(e.target.value);
                  setDirty(false);
                }
              }}
            >
              {personas
                .filter((p) => p !== "CU")
                .map((p) => (
                  <option key={p}>{p}</option>
                ))}
            </select>
          </label>
        )}
        <label>
          {local(l, ["데이터 모드", "Data mode", "نمط البيانات"])}
          <select
            value={mode}
            onChange={(e) => changeScope({ mode: e.target.value })}
          >
            <option value="synthetic">
              {local(l, ["합성 예제", "Synthetic examples", "أمثلة تجريبية"])}
            </option>
            <option value="unconnected">
              {local(l, ["미연결", "Unconnected", "غير متصل"])}
            </option>
          </select>
        </label>
        <label>
          {local(l, ["상태 예제", "State example", "مثال الحالة"])}
          <select
            value={scenario}
            onChange={(e) => {
              if (canLeave()) {
                setDirty(false);
                setScenario(e.target.value);
              }
            }}
          >
            {previewScenarios.map((s) => (
              <option key={s} value={s}>
                {local(l, [previewLabel[s][1], previewLabel[s][0], previewLabel[s][2]])}
              </option>
            ))}
          </select>
        </label>
        {audience === "admin" && (
          <Button onClick={() => navigate("/design/screens")}>
            {local(l, [
              "전체 화면 찾아보기",
              "Browse all screens",
              "استعراض الشاشات",
            ])}
          </Button>
        )}
      </div>
      <p>
        {local(l, [
          "합성 시안 전용입니다. 역할·사용자 구분 선택은 실제 인증이나 권한을 부여하지 않습니다.",
          "Synthetic preview only. Persona and audience choices provide no real authentication or authority.",
          "معاينة تجريبية فقط. اختيار الفئة أو الدور لا يمنح مصادقة أو صلاحية فعلية.",
        ])}
      </p>
    </details>
  );
  if (audience === "unauthenticated" && screen) {
    return (
      <RemainingEntryShell
        key={screen.id + ":" + l + ":" + tab}
        screenId={screen.id}
        locale={l}
        params={params}
        view={tab}
        onDirty={setDirty}
      />
    );
  }

  const views = tabs.filter(t => developer || (screen && !interimTab(screen.id, t.key)));
  const viewLabel = (t: typeof views[number], i: number) =>
    (screen?.archetype.includes("wizard") ? `${i + 1}. ` : "") + (screen ? screenTabText(screen.id, l, t) : "");
  const selectView = (key: string) => {
    if (!screen) return;
    if ((liveReadWorkbench || connectionInspection) && tab === key) return;
    if (!liveReadWorkbench && !canLeave()) return;
    if (liveReadWorkbench) setNavigationGuard(null);
    if (!livePricing) setDirty(false);
    const next = new URLSearchParams(params);
    if (connectionInspection) {
      for (const field of [...next.keys()]) if (field.startsWith("connection-")) next.delete(field);
    }
    location.hash = planningUrl(screen.path, next, { view: key });
  };
  return (
    <ToastProvider l={l}>
    <div
      className={`planning-app service-shell ${connectionInspection ? "connection-inspection-shell" : ""} ${remaining ? "remaining-service-shell" : ""} ${screen?.id === "U01" || liveCollectedSource || liveReadWorkbench ? "overview-shell" : ""} ${portal ? "planning-portal" : ""} ${liveSourceData ? "live-source-screen" : ""} ${liveEvidence ? "live-evidence-screen" : ""} ${liveConnections ? "live-connections-screen" : ""} ${liveOnboarding ? "live-onboarding-screen" : ""}`}
    >
      <a
        className="skip"
        href="#main"
        onClick={(e) => {
          e.preventDefault();
          document.getElementById("main")?.focus();
        }}
      >
        {local(l, ["본문 바로가기", "Skip to content", "انتقل إلى المحتوى"])}
      </a>
      {developer && <div className="planning-preview">
        <span>
          {liveOverview ||
          liveCollectedSource ||
          livePricing ||
          liveBilling ||
          connectionInspection
            ? local(l, [
                "수집 FOCUS 샘플 · 공개·합성 출처 · 조회 전용",
                "Collected FOCUS samples · public/synthetic sources · read only",
                "عينات FOCUS مجمعة · مصادر عامة وتجريبية · قراءة فقط",
              ])
            : liveOnboarding
              ? local(l, [
                  "로컬 온보딩 근거 · 합성 입력 전용 · 개통 승인 미연결",
                  "Local onboarding evidence · synthetic input only · activation approval not connected",
                  "أدلة تهيئة محلية · مدخلات تجريبية فقط · اعتماد التشغيل غير متصل",
                ])
              : liveConnections
                ? local(l, [
                    "로컬 연결 현황 · 실제 설정·수신 메타데이터 · 합성 입력 전용",
                    "Local connection status · actual configuration and reception metadata · synthetic input only",
                    "حالة اتصال محلي · إعدادات وبيانات استقبال فعلية · مدخلات تجريبية فقط",
                  ])
                : liveEvidence
                  ? local(l, [
                      "로컬 증빙 열람 · 원본 검증·텍스트 추출 · 합성 입력 전용",
                      "Local evidence inspection · verified original text extract · synthetic input only",
                      "فحص أدلة محلي · مقتطف نصي من أصل متحقق منه · مدخلات تجريبية فقط",
                    ])
                  : liveSourceData
                    ? local(l, [
                        "로컬 명세 조회 · 실제 저장 데이터 · 합성 입력 전용",
                        "Local source inspection · actual stored rows · synthetic input only",
                        "فحص مصدر محلي · صفوف مخزنة فعلية · مدخلات تجريبية فقط",
                      ])
                    : liveReconciliation
                      ? local(l, [
                          "로컬 대사 · 실제 저장 근거 조회 · 합성 데이터 전용",
                          "Local reconciliation · actual stored evidence · synthetic data only",
                          "مطابقة محلية · أدلة مخزنة فعلية · بيانات تجريبية فقط",
                        ])
                      : liveImports
                        ? local(l, [
                            "로컬 서비스 연동 · 실제 검증·저장 · 합성 입력 전용",
                            "Local service integration · actual validation and persistence · synthetic input only",
                            "تكامل خدمة محلية · تحقق وحفظ فعليان · مدخلات تجريبية فقط",
                          ])
                        : local(l, [
                            "인터랙티브 시안 · 합성 데이터 · 실제 서비스 미연결",
                            "Interactive preview · synthetic data · services not connected",
                            "معاينة تفاعلية · بيانات تجريبية · الخدمات غير متصلة",
                          ])}
        </span>
        {audience === "admin" && (
          <Button onClick={() => previewAudience("admin", "/design/screens")}>
            {local(l, [
              "시안 전체 보기",
              "All screen candidates",
              "جميع المعاينات",
            ])}
          </Button>
        )}
      </div>}
      <ServiceHeader
        logo={logo}
        toggle={nav === "toggle" && (
          <NavToggle l={l} open={navOpen} toggleRef={menuTrigger} onToggle={() => setNavOpen((o) => !o)} />
        )}
        homeHref={planningUrl(portal ? "/portal/overview" : "/home", params)}
        onHome={() => navigate(portal ? "/portal/overview" : "/home")}
        environment={privateAdmin ? null : <DataSource l={l} source={dataSourceKind(!!serviceSession, demoServer)} detail={dataSourceDetailOf(l, caseAccess && screen?.id==="B11" ? undefined : screen?.id, environment)} />}
        search={nav === "persistent" ? menuSearch : undefined}
        utilities={<div className="shell-utilities">{headerUtilities}</div>}
        account={account}
      />
      {developer && reviewTools}
      {portal && (
        <nav
          className="planning-portal-nav"
          aria-label={local(l, [
            "고객 메뉴",
            "Customer navigation",
            "تنقل العميل",
          ])}
        >
          {["C01", "C02", "C03", "U03"].map((id) => (
            <button
              key={id}
              aria-current={screen?.id === id ? "page" : undefined}
              onClick={() =>
                navigate(planningScreens.find((s) => s.id === id)!.path)
              }
            >
              {local(l, titles[id])}
            </button>
          ))}
        </nav>
      )}
      <div className="planning-layout">
        {nav !== "none" && (
          <div
            id={navPanelId}
            className="planning-sidebar"
            data-nav={nav}
            hidden={navHidden(nav, navOpen) || undefined}
            onKeyDown={(e) => {
              if (nav !== "toggle" || e.key !== "Escape") return;
              e.preventDefault();
              setNavOpen(false);
              menuTrigger.current?.focus();
            }}
          >
            {nav === "toggle" && (
              <div className="shell-drawer-head">
                <Button
                  variant="ghost"
                  icon="close"
                  className="shell-drawer-close"
                  onClick={() => {
                    setNavOpen(false);
                    menuTrigger.current?.focus();
                  }}
                >
                  <span className="sr-only">{local(l, ["메뉴 닫기", "Close navigation", "إغلاق التنقل"])}</span>
                </Button>
              </div>
            )}
            {nav === "toggle" && menuSearch}
            {navUtilities}
            {sidebar}
          </div>
        )}
        {drawerOpen && (
          <div
            className="shell-scrim"
            aria-hidden="true"
            onClick={() => {
              setNavOpen(false);
              menuTrigger.current?.focus();
            }}
          />
        )}
        <main data-operations={demoFocusAccess && params.get("practice")==="1" || undefined} data-page={developer ? undefined : screen?.id} id="main" tabIndex={-1} className="planning-main">
          {scheduleInbox && activeSession && <ScheduleInbox key={activeSession.csrf} l={l} csrf={activeSession.csrf}/>}
          {!privateAdmin && (ops || demoFocusAccess && screen?.id==="B09" || directoryMode || cycle || focusDemo || (collector && params.has("schedule")) ? <div hidden>{demoData}</div> : demoData)}
          {operator && screen ? <OperationsBar l={l} params={params} id={screen.id} sharedPage={!!ops}/> : demoFocusAccess && !directoryMode && !cycle && backToOverview}
          {ops && activeSession ? <Portfolio key={activeSession.csrf+portfolioKey+ops.id+ops.screen} profile="msp" admin params={ops.scope} csrf={activeSession.csrf} l={l} screen={ops.screen} operation={ops.id}/> : directoryMode && screen && activeSession ? <Portfolio key={activeSession.csrf+portfolioKey} profile={profile} admin={activeSession.user==="sample-admin"} params={params} csrf={activeSession.csrf} l={l} screen={screen.id}/> : !privateAdmin && route.tool ? (
            <>
              <PageHeader
                l={l}
                crumbs={[]}
                title={supportPage ? accountLabels.support[0] : local(l, [
                  "전체 화면 시안",
                  "All screen candidates",
                  "جميع معاينات الشاشات",
                ])}
                description={supportPage ? undefined : local(l, [
                  "기획 기준 49개 화면 · 각 화면에서 개별 검수",
                  "49 planning screens · review each screen separately",
                  "49 شاشة حسب التخطيط · مراجعة كل شاشة منفردة",
                ])}
              />
              {supportPage ? (
                <div className="planning-panel support-panel">
                  <a
                    href="https://github.com/myblueton-sw/hybrid_billing"
                    target="_blank"
                    rel="noreferrer"
                  >
                    GitHub
                  </a>
                </div>
              ) : (
                <div className="planning-directory">
                  {planningScreens.map((s) => (
                    <button
                      key={s.id}
                      onClick={() =>
                        previewAudience(
                          s.audience === "prelogin"
                            ? "unauthenticated"
                            : s.audience === "portal"
                              ? "customer"
                              : "admin",
                          s.path,
                        )
                      }
                    >
                      <small>
                        {s.id} · {local(l, menuNames[s.menu])}
                      </small>
                      <strong>{local(l, titles[s.id])}</strong>
                      <span>{s.path}</span>
                    </button>
                  ))}
                </div>
              )}
            </>
          ) : screen ? (
            <>
              {!chargePage && !customerPage && !cycle && <PageHeader
                l={l}
                crumbs={[
                  { label: local(l, sectionLabelFor(screen.id, operating.profile) ?? menuNames[screen.menu]) },
                  ...relatedLinks.filter((r) => r.id === parentFor(screen.id)).map((r) => ({ label: r.label, href: r.href })),
                  { label: pageTitle },
                ]}
                devId={developer ? screen.id : undefined}
                tags={developer ? [{ label: local(l, ["검토 시안", "Review candidate", "معاينة للمراجعة"]), cue: "plain" }] : []}
                title={pageTitle}
                compact={!developer}
                description={cycle || privateAdmin ? undefined : pageDescriptionOf(l, screen.id, operating.profile)}
                actions={cycle || manage || (paired && route.cloud) || (setupPage && !choosing && !focusDemo && !params.has("schedule")) ? undefined : setupPage && paired ? [
                  <a key="connections" href={planningUrl("/connections", serviceQuery(params, screen.id))}>{connectionText(l,"hub.back")}</a>
                ] : privateAdmin ? [<div className="owner-switch" key="owner-switch">
                  <button type="button" aria-pressed={!business} onClick={()=>{if(business)navigate("/home");}}>{local(l,["개인 비용","Personal costs","تكاليفي"])}</button>
                  <button type="button" aria-pressed={business} onClick={()=>{if(!business)navigate("/customers");}}>{local(l,["고객 청구","Client billing","فوترة العملاء"])}</button>
                </div>] : fileLink
                  ? mobile ? [fileLink] : [fileLink, relatedMenu]
                  : quickLinks.length && (params.has("bill-month") || (!mobile && quickLinks.length<=2)) ? [shortcuts] : hasExtra ? [relatedMenu] : undefined}
                review={developer && (
                  <ReviewPanel
                    screen={screen.id}
                    locale={l}
                    context={JSON.stringify({
                      shellMode: developer ? "developer" : "service",
                      profile:
                        liveOverview ||
                        liveCollectedSource ||
                        livePricing ||
                        liveBilling
                          ? "collected-focus-samples-v1"
                          : liveService
                            ? "local-service-synthetic-v1"
                            : "planning-preview",
                      mode,
                      extensions: [],
                      audience,
                      legacy: screen.reactBodies,
                      scope,
                      tab,
                      period:
                        liveOverview ||
                        liveCollectedSource ||
                        livePricing ||
                        liveBilling
                          ? (params.get("focus-period") ?? "all")
                          : (params.get("period") ?? "2026-10"),
                      organization:
                        liveOverview ||
                        liveCollectedSource ||
                        livePricing ||
                        liveBilling
                          ? "server-authorized-focus-accounts"
                          : (params.get("le") ?? "DEMO-ORG-01"),
                      currency:
                        liveOverview ||
                        liveCollectedSource ||
                        livePricing ||
                        liveBilling
                          ? "source-currencies"
                          : (params.get("ccy") ?? "USD"),
                      objectId: route.objectId ?? null,
                      persona,
                      scenario,
                      dirty,
                      state: view.key === screenKey ? view.state : "{}",
                      ...(liveInbox ? inboxContext : {}),
                      ...(liveClaims ? claimContext : {}),
                      ...(liveCredits ? credits.reviewContext : {}),
                      ...producerContext(live),
                    })}
                    items={
                      view.key === screenKey && view.items.length
                        ? view.items
                        : [`${screen.id}:region:${tab}`]
                    }
                  />
                )}
              />}
              {!cycle && !privateAdmin && !["U01", "U02"].includes(screen.id) && !liveCollectedSource && !liveService && (
                <ScopeBar
                  l={l}
                  period={params.get("period") ?? "2026-10"}
                  organization={screen.id === "M05" ? undefined : (params.get("le") ?? "DEMO-ORG-01")}
                  organizations={portal ? ["DEMO-ORG-01"] : ["DEMO-ORG-01", "DEMO-ORG-02"]}
                  currency={screen.id === "M05" ? undefined : (params.get("ccy") ?? "USD")}
                  currencies={["USD", "KRW", "EUR"]}
                  asOf="2026-11-03T12:00Z"
                  onChange={changeScope}
                />
              )}
              {manage && !chromeHidden && <ConnectionNav l={l} params={params} views={views} tab={tab}
                history={allowed.some(s=>s.id==="S03")} schedule={paired && providerAccess} />}
              <nav
                ref={tabList}
                className="tab-list planning-tabs"
                style={
                  manage || tabs.length === 0 ||
                  chromeHidden ||
                  interimScreen(screen.id) ||
                  liveBilling ||
                  liveOverview ||
                  liveInbox ||
                  (liveService &&
                  !(
                    liveOverview ||
                    liveCollectedSource ||
                    liveNormalized ||
                    liveReconcile ||
                    liveRoles ||
                    livePricing ||
                    liveInbox ||
                    liveClaims ||
                    liveCredits ||
                    connectionInspection ||
                    remaining
                  ))
                    ? { display: "none" }
                    : undefined
                }
                aria-label={local(l, [
                  "화면 보기",
                  "Screen views",
                  "عروض الشاشة",
                ])}
              >
                {mobile && !developer && views.length > 2 && views.some(t => t.key === tab) ? (
                  <label className="view-picker">
                    <span>{local(l, ["화면 보기", "View", "العرض"])}</span>
                    <select value={tab} onChange={e => selectView(e.target.value)}>
                      {views.map((t,i) => <option key={t.key} value={t.key}>{viewLabel(t,i)}</option>)}
                    </select>
                  </label>
                ) : views.map((t, i) => {
                  const label = viewLabel(t, i);
                  return (
                  <button
                    key={t.key}
                    type="button"
                    data-label={label}
                    aria-current={tab === t.key ? "page" : undefined}
                    onClick={() => selectView(t.key)}
                  >
                    {label}
                    {interimTab(screen.id, t.key) && " "}
                    {interimTab(screen.id, t.key) && <NotYetAvailable l={l} />}
                  </button>
                  );
                })}
              </nav>
              {developer &&
                screen.id !== "S04" &&
                ["S01", "S02", "S03", "S04", "S05", "S06"].includes(
                  screen.id,
                ) && (
                  <Button className="live-mode-switch"
                    onClick={() =>
                      changeScope({
                        service: liveService ? "preview" : "local",
                      })
                    }
                  >
                    {local(
                      l,
                      liveService
                        ? [
                            "시안 데이터로 전환",
                            "Switch to preview data",
                            "التبديل إلى المعاينة",
                          ]
                        : [
                            "로컬 서비스에 연결",
                            "Connect local service",
                            "الاتصال بالخدمة المحلية",
                          ],
                    )}
                  </Button>
                )}
              {!cycle && !privateAdmin && demoServer && !developer && audience === "admin" && ["U02", "B08", "B09", "I01"].includes(screen.id) && <LiveCostNotice l={l} />}
              <div
                id="content" data-workspace-page={screen.id}
                key={
                  manage ? JSON.stringify([serviceSession?.session.workspace,serviceSession?.session.user,l,serviceQuery(params,screen.id).toString()]) :
                  liveReadWorkbench || remaining || (collector && params.get("schedule")==="1")
                    ? screen.id + ":" + l
                    : screenKey + ":" + tab + (liveService ? ":" + l : "")
                }
              >
                {cycle&&<div className="fc-heading"><h1>{pageTitle}</h1>{backToOverview}</div>}
                {!cycle&&sbDemo&&<a href={"#/allocations?lang="+l+toolsContext+(sbOpen?"":"&showback=1")}>{sbOpen?local(l,["비용 배분으로 돌아가기","Back to cost allocation","العودة إلى توزيع التكاليف"]):local(l,["서비스별 비용","Costs by service","التكاليف حسب الخدمة"])}</a>}
                <PageChrome.Provider value={holdChrome}>
                  {!cycle && !manage && !setupPage && !params.has("schedule") && demoFocusAccess && !focusDemo && ["S01","S02","S03","S04"].includes(screen.id) && !route.objectId && !route.cloud &&
                    <a className="df-shortcut" href={(screen.id==="S04"?"#/source-data?demoFocus=1&":"#/onboarding?exercise=1&")+"lang="+l+toolsContext}>
                      {screen.id==="S04"?local(l,["FOCUS 데모 비용 보기","View FOCUS demo costs","عرض تكاليف FOCUS التجريبية"]):local(l,["FOCUS 데모 연결 및 수집 내역","FOCUS demo connections and deliveries","اتصالات FOCUS التجريبية والدفعات"])}
                    </a>}
                  {!cycle && !setupPage && collector && serviceSession && (screen.id==="S02" || !params.has("schedule")) && <a className="df-shortcut" href={"#/onboarding?lang="+l+toolsContext+(params.get("schedule")==="1"?"":"&schedule=1")}>{params.get("schedule")==="1"?local(l,["서비스 설정으로 돌아가기","Back to service setup","العودة إلى إعداد الخدمة"]):local(l,["자동 수집 관리","Manage automatic collection","إدارة الجمع التلقائي"])}</a>}
                  {journey?.panel==="list" && paired && providerAccess && entry("overview")}
                  {choosing ? entry("add") : cycle && serviceSession ? <FocusCycle key={serviceSession.session.csrf + screen.id + params.get("cycle-month")} l={l} csrf={serviceSession.session.csrf} screen={screen.id} params={params} onState={onState}/> : collector && serviceSession && params.get("schedule")==="1" ? <CollectionSchedule key={JSON.stringify([serviceSession.session.csrf,serviceSession.session.workspace,demoFocusAccess,nativeCollector,screen.id,params.get("connector")])} initial={params.get("connection")??""} screen={screen.id} native={nativeCollector} l={l} csrf={serviceSession.session.csrf} demo={demoFocusAccess} onState={onState}/> : focusDemo && serviceSession ? <DemoFocus toolsContext={toolsContext} key={serviceSession.session.csrf+screen.id+params.get("collected")} collected={params.get("collected")==="1"} l={l} costs={screen.id==="S04"} csrf={serviceSession.session.csrf} onState={onState}/> : sbOpen?<DemoPanel l={l}/>:privateAdmin && serviceSession ? <OwnerWorkspace ledger={ownerBook} id={screen.id} hash={hash} l={l} csrf={serviceSession.session.csrf} onState={onState}/> : caseQueue && serviceSession ? <CasePanel demoQueue={demoServer} session={serviceSession.session} locale={l}/> : <ScreenBody journey={journey} live={live} screen={screen} l={l} params={route.subjectId ? new URLSearchParams([...[...params].filter(([k]) => k !== "charge"), ["charge", route.subjectId]]) : params} tab={tab} audience={audience} mode={mode} scenario={scenario} scope={scope} portal={portal}
                    objectId={route.objectId} cloud={route.cloud} serviceSession={serviceSession} onState={onState} setDirty={setDirty} canLeave={canLeave} />}
                </PageChrome.Provider>
              </div>
              {!privateAdmin && mobile && fileHandoff && <div className="mobile-related">{relatedMenu}</div>}
              {developer && <p className="planning-legacy-map">
                {local(l, [
                  "기존 화면 연결",
                  "Legacy screen mapping",
                  "ربط الشاشات السابقة",
                ])}
                :{" "}
                {Object.entries(legacyReviewMap)
                  .filter(([id]) => screen.reactBodies.includes(id))
                  .map(([id]) => id)
                  .join(", ") || "—"}
              </p>}
            </>
          ) : (
            <section className="planning-panel planning-unavailable" role="status">
              <h1>
                {privateAdmin ? local(l, ["열 수 없는 화면입니다.", "View unavailable", "العرض غير متاح"]) : local(l, [
                  "현재 예제 범위에서 열 수 있는 화면 없음",
                  "No screen available in this preview scope",
                  "لا توجد شاشة متاحة في نطاق المعاينة",
                ])}
              </h1>
            </section>
          )}
          {serviceSession && audience === "admin" && !developer && (
            <BackToTop label={local(l, ["맨 위로", "Back to top", "العودة إلى الأعلى"])} />
          )}
        </main>
      </div>
      {guideOpen && audience === "admin" && <AdministratorGuide l={l} onClose={()=>setGuideOpen(false)} />}
      {jobsOpen && (
        <Dialog
          l={l}
          className="planning-jobs"
          size="small"
          titleId="planning-jobs-title"
          title={local(l, ["백그라운드 작업", "Background jobs", "المهام الخلفية"])}
          onClose={closeJobs}
          returnFocusTo={jobsReturn}
          footer={
            <Button autoFocus onClick={closeJobs}>
              {local(l, ["닫기", "Close", "إغلاق"])}
            </Button>
          }
        >
          <p>
            {local(l, [
              "실제 작업 서비스가 연결되지 않았습니다. 화면에서 수행한 초안 검토는 작업을 생성하지 않습니다.",
              "Job service is not connected. Reviewing a local draft does not create a job.",
              "خدمة المهام غير متصلة. مراجعة مسودة محلية لا تنشئ مهمة.",
            ])}
          </p>
        </Dialog>
      )}
    </div>
    </ToastProvider>
  );
}
