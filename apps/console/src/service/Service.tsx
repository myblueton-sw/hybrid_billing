import { Invitation, createTitle } from "./CreateAccount";
import { CorrectionReview } from "../app/SplitInvoices";
import { CustomerInvoices, portalRoute } from "../modules/customer-portal/pages/workspace/CustomerInvoices";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../shared/types";
import HeaderSelect from "../app/HeaderSelect";
import logo from "../../../../packages/design-system/assets/logo/hb-lockup-reverse.svg";
import { BillingDrawing } from "./BillingDrawing";
import { c, retryPhrase } from "./copy";
import { fragmentToken, serviceClient, ServiceError, type LinkInfo, type OrganizationChoice, type ServiceClient, type Session } from "./api";
import { ServiceContext } from "./context";
import { adminClient } from "./admin";
import { ServiceAccountRecoveryProvider } from "../modules/identity/pages/service-accounts/recovery-context";
import { Reauthenticate } from "./Reauthenticate";
import { stepUpGate } from "./reauth-model";
import { leaveDeliberately, stayAgain, watchRestore } from "../shared/unload-intent";
import "./service.css";
import { ownerClient, ownerConsole, restoreOwnerCosts, sessionChanged } from "./owner";
import { text as localText } from "../shared/copy";
import { localPreviewLogin } from "./local-preview";
import { loadDemoSignIn, type DemoSignIn } from "./demo-signin";
import { afterSignIn, emailValid, localeOf, loginValid, passwordProblem, serviceUrl, shellLocale } from "./helpers";
import { clearPlaces, identityChanged } from "../shared/list-place";
import { Button } from "../shared/controls/Button";
export { serviceMode } from "./helpers";

export function Notice({ locale: l }: { locale: Locale }) {
  const text = useRef<HTMLParagraphElement>(null);
  const [open, setOpen] = useState(false);
  const [clipped, setClipped] = useState(false);
  useLayoutEffect(() => {
    const p = text.current;
    if (!p || typeof ResizeObserver === "undefined") return;
    const measure = () => setClipped(p.scrollWidth > p.clientWidth + 1);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(p);
    return () => observer.disconnect();
  }, [l]);
  return (
    <div className="prelaunch-notice" role="note" data-open={open || undefined}>
      <p ref={text} id="prelaunch-text"><strong>{c.noticeLead(l)}</strong> {c.notice(l)}</p>
      {(clipped || open) && (
        <button type="button" className="prelaunch-more" aria-expanded={open} aria-controls="prelaunch-text" onClick={() => setOpen((o) => !o)}>
          {c.noticeMore(l)}
        </button>
      )}
    </div>
  );
}

function entryUrl(view: "signin" | "create", locale: Locale) {
  const portal = typeof location !== "undefined" && portalRoute(location.hash);
  return serviceUrl(view, locale) + (portal ? "#/portal/overview" : "");
}

function Frame({ locale: l, children, onLocale }: { locale: Locale; children: ReactNode; onLocale: (l: Locale) => void }) {
  useLayoutEffect(() => {
    document.documentElement.lang = l;
    document.documentElement.dir = l === "ar" ? "rtl" : "ltr";
  }, [l]);
  return (
    <div className="entry-shell service-entry" lang={l} dir={l === "ar" ? "rtl" : "ltr"}>
      <a className="skip" href="#main" onClick={(e) => { e.preventDefault(); document.getElementById("main")?.focus(); }}>
        {c.skip(l)}
      </a>
      <Notice locale={l} />
      <div className="service-access">
        <div className="service-identity">
          <a className="brand service-brand" dir="ltr" href={entryUrl("signin", l)}>
            <img className="brand-logo" src={logo} width="155" height="32" alt="Hybrid Billing" />
          </a>
          <p>{c.costManagement(l)}<br />{c.customerBilling(l)}</p>
          <BillingDrawing />
        </div>
        <div className="service-language">
          <HeaderSelect
            label={c.language(l)}
            value={l}
            options={[
              { value: "en", label: "English (US)" },
              { value: "ko", label: "한국어" },
              { value: "ar", label: "العربية (الإمارات)" },
            ]}
            onChange={(v) => onLocale(v as Locale)}
          />
        </div>
        <main id="main" className="service-main" tabIndex={-1}>
          {children}
        </main>
      </div>
    </div>
  );
}

export function PasswordField({
  locale: l, id, label, value, onChange, autoComplete, hint, error,
}: {
  locale: Locale; id: string; label: string; value: string; onChange: (v: string) => void;
  autoComplete: string; hint?: string; error?: string;
}) {
  const [shown, setShown] = useState(false);
  const described = [hint ? id + "-hint" : "", error ? id + "-error" : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div className="service-field">
      <label htmlFor={id}>{label}</label>
      {hint && <p className="service-hint" id={id + "-hint"}>{hint}</p>}
      {error && (
        <p className="service-field-error" id={id + "-error"}>
          <span className="visually-hidden">{c.errorPrefix(l)} </span>
          {error}
        </p>
      )}
      <div className="service-password">
        <input
          id={id} type={shown ? "text" : "password"} value={value} dir="ltr"
          autoComplete={autoComplete} spellCheck={false} autoCapitalize="none"
          aria-invalid={error ? true : undefined} aria-describedby={described}
          onChange={(e) => onChange(e.target.value)}
        />
        <button
          type="button" className="service-toggle"
          aria-label={shown ? c.hideName(l, label) : c.showName(l, label)}
          onClick={() => setShown((s) => !s)}
        >
          {shown ? c.hide(l) : c.show(l)}
        </button>
      </div>
      <span className="visually-hidden" role="status">{shown ? c.visible(l, label) : c.hidden(l, label)}</span>
    </div>
  );
}

export function TextField({
  id, label, value, onChange, type = "text", autoComplete, error, locale: l,
}: {
  id: string; label: string; value: string; onChange: (v: string) => void; type?: string;
  autoComplete: string; error?: string; locale: Locale;
}) {
  return (
    <div className="service-field">
      <label htmlFor={id}>{label}</label>
      {error && (
        <p className="service-field-error" id={id + "-error"}>
          <span className="visually-hidden">{c.errorPrefix(l)} </span>
          {error}
        </p>
      )}
      <input
        id={id} type={type} value={value} dir="ltr" autoComplete={autoComplete}
        spellCheck={false} autoCapitalize="none" inputMode={type === "email" ? "email" : undefined}
        aria-invalid={error ? true : undefined} aria-describedby={error ? id + "-error" : undefined}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
}

export type Problems = Array<{ field: string; message: string }>;

export function Summary({ locale: l, title, problems, focusKey }: { locale: Locale; title: string; problems: Problems; focusKey: number }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => { if (focusKey) ref.current?.focus(); }, [focusKey]);
  return (
    <div className="service-summary" role="alert" tabIndex={-1} ref={ref}>
      <h2>{title}</h2>
      {problems.length > 0 && (
        <ul>
          {problems.map((p) => (
            <li key={p.field + p.message}>
              <a href={"#" + p.field} onClick={(e) => { e.preventDefault(); document.getElementById(p.field)?.focus(); }}>
                {p.message}
              </a>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function failureMessage(l: Locale, e: unknown, fallback = c.failed): string {
  if (e instanceof ServiceError) {
    if (e.failure === "limited") return c.limited(l, retryPhrase(l, e.retryAfter || 60));
    if (e.failure === "unavailable" || e.failure === "expired") return c.unavailable(l);
  }
  return fallback(l);
}

function Signup({ locale: l, client }: { locale: Locale; client: ServiceClient }) {
  const t = (en: string, ko: string, ar: string) => localText(l, en, ko, ar);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState(false);
  const [closed, setClosed] = useState(false);
  const [message, setMessage] = useState("");
  const [problems, setProblems] = useState<Problems>([]);
  const [tick, setTick] = useState(0);
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy || created || closed) return;
    const login = email.trim();
    const issues: Problems = [];
    if (!loginValid(login) || !/^[^@\s]+@[^@\s]+$/.test(login)) {
      issues.push({ field: "signup-email", message: login ? t("Enter a valid email address.", "올바른 이메일 주소를 입력하세요.", "أدخل عنوان بريد إلكتروني صالحًا.") : c.enterEmail(l) });
    }
    const problem = passwordProblem(l, password, login);
    if (problem) issues.push({ field: "signup-password", message: problem });
    setProblems(issues);
    setMessage("");
    setTick(n => n + 1);
    if (issues.length) return;
    setBusy(true);
    try {
      await client.signup(login, password);
      setCreated(true);
      const session = await client.login(login, password);
      if ("user" in session && session.role === "administrator" && session.workspace === "workspace") {
        sessionChanged();
        location.replace(serviceUrl("signin", l) + "#/onboarding?setup=choose&lang=" + l);
      }
    } catch (error) {
      if (error instanceof ServiceError && error.failure === "signup_closed") setClosed(true);
      else setMessage(failureMessage(l, error, c.check));
    } finally {
      setPassword("");
      setBusy(false);
    }
  };
  const error = (field: string) => problems.find(p => p.field === field)?.message;
  return (
    <div className="service-columns">
      <section className="service-task account-entry">
        <h1>{createTitle(l)}</h1>
        {created || closed ? <p role="status">{created
          ? t("Account created. Sign in to continue.", "계정을 만들었습니다. 로그인해 계속하세요.", "تم إنشاء الحساب. سجّل الدخول للمتابعة.")
          : t("Registration is closed. Sign in or ask your administrator for an invitation.", "가입이 마감되었습니다. 로그인하거나 관리자에게 초대를 요청하세요.", "التسجيل مغلق. سجّل الدخول أو اطلب دعوة من المسؤول.")}</p>
        : <>
          <p className="service-lead">{t(
            "This is the first administrator account. It lasts until this local server stops.",
            "첫 관리자 계정입니다. 이 로컬 서버를 종료하면 계정이 삭제됩니다.",
            "هذا حساب المسؤول الأول. ينتهي الحساب عند إيقاف الخادم المحلي.",
          )}</p>
          {(problems.length > 0 || message) && <Summary locale={l} title={message || c.check(l)} problems={problems} focusKey={tick} />}
          <form noValidate onSubmit={submit} aria-busy={busy}>
            <TextField locale={l} id="signup-email" label={c.email(l)} value={email} onChange={setEmail} autoComplete="username" type="email" error={error("signup-email")} />
            <PasswordField locale={l} id="signup-password" label={c.password(l)} value={password} onChange={setPassword} autoComplete="new-password"
              hint={c.rule(l)} error={error("signup-password")} />
            <div className="signup-actions">
              <button className="primary service-submit" type="submit" disabled={busy}>{busy ? c.saving(l) : createTitle(l)}</button>
            </div>
          </form>
        </>}
        <a className="account-return" href={entryUrl("signin", l)}>{c.backSignIn(l)}</a>
      </section>
    </div>
  );
}

export function SignIn({ locale: l, client, status, onSession, notice, signup = false }: {
  signup?: boolean;
  locale: Locale; client: ServiceClient; status: string; onSession: (s: Session, owner?: boolean) => void; notice?: ReactNode;
}) {
  const [choice, setChoice] = useState<(OrganizationChoice & { expires: number; issuer: ServiceClient }) | null>(null);
  const [selected, setSelected] = useState("");
  const heading = useRef<HTMLHeadingElement>(null);
  const [email, setEmail] = useState(""), [password, setPassword] = useState("");
  const [problems, setProblems] = useState<Problems>([]), [message, setMessage] = useState(""), [busy, setBusy] = useState(false), [tick, setTick] = useState(0);
  const loginButton = useRef<HTMLButtonElement>(null);
  const preview = localPreviewLogin(typeof location === "undefined" ? "" : location.hostname, typeof __LOCAL_PREVIEW_LOGIN__ === "undefined" ? null : __LOCAL_PREVIEW_LOGIN__);
  const fillPreview = () => {
    if (!preview || busy) return;
    setEmail(preview.email);
    setPassword(preview.password);
    setProblems([]);
    setMessage("");
    loginButton.current?.focus();
  };
  const [knownTraining,setTraining]=useState(false);
  const [demo, setDemo] = useState<DemoSignIn | null>(null);
  useEffect(() => {
    let live = true;
    void loadDemoSignIn().then((d) => { if (!live) return;
      setTraining(!!d?.accounts.some(a=>a.login==="invoice-reviewer@example.invalid") && !d?.accounts.some(a=>a.login!=="member@example.invalid" && Object.hasOwn(portalAccounts,a.login)));
      const accounts = d?.accounts.filter(a => portalRoute(location.hash) === Object.hasOwn(portalAccounts, a.login));
      setDemo(d && accounts?.length ? { ...d, accounts } : null); });
    return () => { live = false; };
  }, []);
  useEffect(() => {
    if (!choice) return;
    heading.current?.focus();
    const timeout = window.setTimeout(() => {
      setChoice(null);
      setMessage(c.ended(l));
      setTick(n => n + 1);
    }, Math.max(0, choice.expires - Date.now()));
    return () => window.clearTimeout(timeout);
  }, [choice, l]);
  const unified = ownerConsole && !portalRoute(location.hash);
  const signInAs = async (login: string, secret: string, sample = false) => {
    setBusy(true);
    try {
      const issuer = unified && !sample ? ownerClient() : client;
      if (sample) {
        const current = await loadDemoSignIn();
        const account = current?.accounts.find(a => a.login === login);
        if (!current || current.workspace !== demo?.workspace || !account ||
            portalRoute(location.hash) !== Object.hasOwn(portalAccounts, login)) {
          throw new ServiceError("unavailable");
        }
        secret = account.password;
      }
      const result = await issuer.login(login, secret);
      setPassword("");
      if ("workspaces" in result) {
        setSelected("");
        setChoice({ ...result, issuer, expires: Date.now() + 120000 });
      } else { sessionChanged(); onSession(result, unified && !sample); }
    } catch (err) {
      setPassword("");
      setMessage(failureMessage(l, err));
      setTick((n) => n + 1);
    } finally {
      setBusy(false);
    }
  };
  const signInDemo = (login: string) => {
    if (!demo || busy) return;
    if(knownTraining && login==="invoice-reviewer@example.invalid" && location.hash.split("?")[0]==="#/home") history.replaceState(null,"","#/home?review=split&lang="+l);
    setEmail(login);
    setPassword("");
    setProblems([]);
    setMessage("");
    void signInAs(login, "", true);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const found: Problems = [];
    if (!email.trim()) found.push({ field: "signin-email", message: c.enterEmail(l) });
    if (!password) found.push({ field: "signin-password", message: c.enterPassword(l) });
    setProblems(found);
    setMessage("");
    if (found.length) { setTick((n) => n + 1); return; }
    await signInAs(email.trim(), password);
  };
  if (choice) {
    const choose = async (e: FormEvent) => {
      e.preventDefault();
      if (!selected || busy) return;
      setBusy(true);
      try {
        const next = await choice.issuer.chooseOrganization(choice.selection_token, selected);
        sessionChanged();
        onSession(next, unified && choice.issuer !== client);
      } catch (err) {
        setChoice(null);
        setMessage(failureMessage(l, err, c.ended));
        setTick(n => n + 1);
      } finally {
        setBusy(false);
      }
    };
    return (
      <div className="service-columns">
        <section className="service-task">
          {notice}
          <h1 ref={heading} tabIndex={-1} id="organization-heading">{c.chooseOrganization(l)}</h1>
          <p className="service-lead"><bdi dir="ltr">{email}</bdi></p>
          <form onSubmit={choose} aria-busy={busy}>
            <fieldset className="service-organizations" aria-labelledby="organization-heading" disabled={busy}>
              {choice.workspaces.map(id => (
                <label key={id}>
                  <input type="radio" name="organization" value={id} checked={selected === id} onChange={() => setSelected(id)} required />
                  <bdi dir="ltr">{id}</bdi>
                </label>
              ))}
            </fieldset>
            <div className="service-actions">
              <Button type="submit" variant="primary" blocked={busy || !selected}>{busy ? c.signingIn(l) : c.continueSignIn(l)}</Button>
              <Button variant="ghost" blocked={busy} onClick={() => { setChoice(null); requestAnimationFrame(() => document.getElementById("signin-email")?.focus()); }}>{c.backSignIn(l)}</Button>
            </div>
          </form>
        </section>
      </div>
    );
  }
  const error = (f: string) => problems.find((p) => p.field === f)?.message;
  return (
    <div className="service-columns service-signin">
      <section className="service-task service-card">
        {notice}
        {status === "signed-out" && <p className="service-status" role="status">{c.signedOut(l)}</p>}
        {status === "ended" && <p className="service-status" role="status">{c.ended(l)}</p>}
        <h1>{c.signIn(l)}</h1>
        {unified && <p className="service-hint">{localText(l,"Sign in to view your connected AWS account. For sample data, choose a demo account below.","연결된 AWS 비용을 보려면 로그인하세요. 예시 데이터는 아래 데모 계정에서 확인할 수 있습니다.","سجّل الدخول لعرض تكاليف حساب AWS المتصل. للبيانات التجريبية اختر حسابًا أدناه.")}</p>}
        {(problems.length > 0 || message) && (
          <Summary locale={l} title={message || c.check(l)} problems={problems} focusKey={tick} />
        )}
        <form noValidate onSubmit={submit} aria-busy={busy}>
          <TextField locale={l} id="signin-email" label={c.email(l)} value={email} onChange={setEmail} type="email" autoComplete="username" error={error("signin-email")} />
          <PasswordField locale={l} id="signin-password" label={c.password(l)} value={password} onChange={setPassword} autoComplete="current-password" error={error("signin-password")} />
          <div className="service-actions">
            <button ref={loginButton} className="primary service-submit" type="submit" aria-disabled={busy}>
              {busy ? c.signingIn(l) : c.signIn(l)}
            </button>
            <a href={serviceUrl("help", l)}>{c.cantSignIn(l)}</a>
          </div>
        </form>
        <div className="account-start">
          <span>{localText(l, "New to Hybrid Billing?", "처음이신가요?", "هل تستخدم Hybrid Billing لأول مرة؟")}</span>
          <a id="create-account" href={entryUrl("create", l)}>{signup ? createTitle(l) : localText(l, "Join with invitation", "초대로 가입", "الانضمام بدعوة")}</a>
        </div>
        {(demo || preview) && (
          <details className="service-demo">
            <summary>{c.demoAccounts(l)}</summary>
            {demo && <p className="service-hint">{c.demoAccountsHint(l)}</p>}
            <div className="service-demo-accounts">
              {demo?.accounts.map((a) => (
                <Button key={a.login} blocked={busy} onClick={() => signInDemo(a.login)}>
                  <span className="sr-only">{c.signInAsDemo(l)} </span><span>{portalAccounts[a.login] ? (l==="ko"?"고객":l==="ar"?"عميل":"Customer") : a.login==="invoice-reviewer@example.invalid" ? (l==="ko"?"청구서 검토자":l==="ar"?"مراجع الفواتير":"Invoice reviewer") : (l==="ko"?"운영자":l==="ar"?"مشغّل":"Operator")} · <bdi dir="ltr">{a.login==="member@example.invalid" && knownTraining ? "Arbor Bay Retail · C0001" : portalAccounts[a.login] ?? a.login}</bdi></span><span className="entry-direction" aria-hidden="true" />
                </Button>
              ))}
              {preview && <Button blocked={busy} onClick={fillPreview}>{c.fillLocalSample(l)}</Button>}
            </div>
          </details>
        )}
      </section>
    </div>
  );
}

export function Help({ locale: l }: { locale: Locale }) {
  return (
    <div className="service-columns">
      <section className="service-task">
        <h1>{c.helpSignIn(l)}</h1>
        <div className="service-sections">
          <section><h2>{c.helpTitle(l)}</h2><p>{c.helpBody(l)}</p></section>
          <section><h2>{c.forgot(l)}</h2><p>{c.forgotBody(l)}</p></section>
          <section><h2>{c.attempts(l)}</h2><p>{c.attemptsBody(l)}</p></section>
          <section><h2>{c.restart(l)}</h2><p>{c.restartBody(l)}</p></section>
        </div>
        <a className="primary service-submit service-button-link" href={serviceUrl("signin", l)}>{c.backSignIn(l)}</a>
      </section>
      <aside className="service-help"><h2>{c.recoveryTitle(l)}</h2><p>{c.selfService(l)}</p></aside>
    </div>
  );
}

type LinkState =
  | { kind: "checking" }
  | { kind: "invalid" }
  | { kind: "retry"; error: unknown }
  | { kind: "ready"; info: LinkInfo }
  | { kind: "done"; info: LinkInfo };

export function Activate({ locale: l, client, token, purpose }: { locale: Locale; client: ServiceClient; token: string; purpose?: "set" }) {
  const [state, setState] = useState<LinkState>(token ? { kind: "checking" } : { kind: "invalid" });
  const [login, setLogin] = useState(""), [contact, setContact] = useState(""), [first, setFirst] = useState(""), [second, setSecond] = useState("");
  const [problems, setProblems] = useState<Problems>([]), [message, setMessage] = useState(""), [busy, setBusy] = useState(false), [tick, setTick] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (!token) return;
    let live = true;
    client.peek(token).then(
      (info) => live && setState(purpose && purpose !== info.purpose ? { kind: "invalid" } : { kind: "ready", info }),
      (e) => {
        if (!live) return;
        if (e instanceof ServiceError && e.failure === "link") setState({ kind: "invalid" });
        else setState({ kind: "retry", error: e });
      },
    );
    return () => { live = false; };
  }, [client, token, attempt, purpose]);
  useEffect(() => { if (state.kind === "done") heading.current?.focus(); }, [state.kind]);
  if (state.kind === "checking") return <div className="service-columns"><section className="service-task"><h1 role="status">{c.checking(l)}</h1></section></div>;
  if (state.kind === "retry")
    return (
      <div className="service-columns">
        <section className="service-task">
          <h1>{c.checkFailed(l)}</h1>
          <p className="service-lead" role="alert">{failureMessage(l, state.error)}</p>
          <Button variant="primary" className="service-submit" onClick={() => { setState({ kind: "checking" }); setAttempt((n) => n + 1); }}>
            {c.tryAgain(l)}
          </Button>
        </section>
      </div>
    );
  if (state.kind === "invalid")
    return (
      <div className="service-columns">
        <section className="service-task">
          <h1>{c.linkTitle(l)}</h1>
          <p className="service-lead">{c.linkBody(l)}</p>
          {purpose && <a className="account-return" href={entryUrl("create", l)}>{c.tryAgain(l)}</a>}
          <a className="primary service-submit service-button-link" href={entryUrl("signin", l)}>{c.goSignIn(l)}</a>
        </section>
      </div>
    );
  const info = state.info;
  const titles = { set: [c.setTitle, c.setDone], reset: [c.resetTitle, c.resetDone], activate: [c.activateTitle, c.activateDone] }[info.purpose];
  if (state.kind === "done")
    return (
      <div className="service-columns">
        <section className="service-task">
          <h1 tabIndex={-1} ref={heading}>{titles[1](l)}</h1>
          <p className="service-lead">{c.doneBody(l)}</p>
          <a className="primary service-submit service-button-link" href={
            info.purpose === "activate" && !ownerConsole
              ? serviceUrl("signin", l) + "&next=connections"
              : entryUrl("signin", l)
          }>{c.signIn(l)}</a>
        </section>
      </div>
    );
  const account = info.purpose === "activate" ? login : info.login;
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const found: Problems = [];
    if (info.purpose === "activate") {
      if (!login.trim()) found.push({ field: "link-login", message: c.enterSignInEmail(l) });
      else if (!loginValid(login.trim())) found.push({ field: "link-login", message: c.badSignInEmail(l) });
      if (!contact.trim()) found.push({ field: "link-contact", message: c.enterContact(l) });
      else if (!emailValid(contact.trim())) found.push({ field: "link-contact", message: c.badContact(l) });
    }
    const p = passwordProblem(l, first, account.trim());
    if (p) found.push({ field: "link-new", message: p });
    if (!second) found.push({ field: "link-confirm", message: c.enterAgain(l) });
    else if (first !== second) found.push({ field: "link-confirm", message: c.mismatch(l) });
    setProblems(found);
    setMessage("");
    if (found.length) { setFirst(""); setSecond(""); setTick((n) => n + 1); return; }
    setBusy(true);
    try {
      await client.redeem(token, first, info.purpose === "activate" ? { login: login.trim(), email: contact.trim() } : undefined);
      setFirst("");
      setSecond("");
      setState({ kind: "done", info });
    } catch (err) {
      setFirst("");
      setSecond("");
      if (err instanceof ServiceError && err.failure === "link") setState({ kind: "invalid" });
      else { setMessage(failureMessage(l, err, c.notCompleted)); setTick((n) => n + 1); }
    } finally {
      setBusy(false);
    }
  };
  const error = (f: string) => problems.find((p) => p.field === f)?.message;
  return (
    <div className="service-columns">
      <section className="service-task">
        <h1>{purpose ? createTitle(l) : titles[0](l)}</h1>
        {info.purpose !== "activate" && (
          <dl className="service-account"><dt>{c.email(l)}</dt><dd><bdi dir="ltr">{info.login}</bdi></dd></dl>
        )}
        {(problems.length > 0 || message) && <Summary locale={l} title={message || c.check(l)} problems={problems} focusKey={tick} />}
        <form noValidate onSubmit={submit} aria-busy={busy}>
          {info.purpose !== "activate" && (
            <input className="visually-hidden" tabIndex={-1} aria-hidden="true" autoComplete="username" value={info.login} readOnly />
          )}
          {info.purpose === "activate" && (
            <>
              <TextField locale={l} id="link-login" label={c.signInEmail(l)} value={login} onChange={setLogin} type="email" autoComplete="username" error={error("link-login")} />
              <TextField locale={l} id="link-contact" label={c.contactEmail(l)} value={contact} onChange={setContact} type="email" autoComplete="email" error={error("link-contact")} />
            </>
          )}
          <PasswordField locale={l} id="link-new" label={c.newPassword(l)} value={first} onChange={setFirst} autoComplete="new-password" hint={c.rule(l)} error={error("link-new")} />
          <PasswordField locale={l} id="link-confirm" label={c.confirmPassword(l)} value={second} onChange={setSecond} autoComplete="new-password" error={error("link-confirm")} />
          <button className="primary service-submit" type="submit" aria-disabled={busy}>
            {busy ? c.saving(l) : purpose ? createTitle(l) : info.purpose === "activate" ? c.activateButton(l) : c.setButton(l)}
          </button>
        </form>
        {purpose && <a className="account-return" href={entryUrl("signin", l)}>{c.backSignIn(l)}</a>}
      </section>
      {info.purpose !== "activate" && <aside className="service-help"><h2>{c.aboutLink(l)}</h2><p>{c.aboutLinkBody(l)}</p></aside>}
    </div>
  );
}

export function ServiceRoot({ app, client: given }: { app: ReactNode; client?: ServiceClient }) {
  const client = useMemo(() => given ?? (ownerConsole && location.pathname === "/activate" && new URLSearchParams(location.search).get("owner") === "1" ? ownerClient() : serviceClient()), [given]);
  const [locale, setLocale] = useState<Locale>(() => {
    const initial = localeOf(location.search);
    return location.pathname === "/activate" ? initial : shellLocale(location.hash, initial);
  });
  const [ownerCosts, setOwnerCosts] = useState(false);
  const [session, setSessionState] = useState<Session | null | undefined>(undefined);
  const sessionRef = useRef<Session | null | undefined>(undefined);
  const setSession = useCallback((next: Session | null | undefined) => {
    if (identityChanged(sessionRef.current, next)) clearPlaces();
    sessionRef.current = next;
    setSessionState(next);
  }, []);
  const [failed, setFailed] = useState(false);
  const [hash, setHash] = useState(location.hash);
  useEffect(() => {
    const update = () => {
      if (location.pathname === "/activate" && location.hash) {
        location.reload();
        return;
      }
      setHash(location.hash);
    };
    window.addEventListener("hashchange", update);
    return () => window.removeEventListener("hashchange", update);
  }, []);
  const params = new URLSearchParams(location.search);
  const [grant, setGrant] = useState("");
  const [signupOpen, setSignupOpen] = useState(false);
  const signup = signupOpen && !ownerConsole && !portalRoute(hash);
  const activating = location.pathname === "/activate";
  const [token] = useState(() => fragmentToken(location.hash));
  const [status, setStatus] = useState(() => params.get("status") ?? "");
  const [check, setCheck] = useState(0);
  const [prompt, setPromptState] = useState<{ opener: HTMLElement | null; n: number } | null>(null);
  const promptRef = useRef<typeof prompt>(null);
  const promptSequence = useRef(0);
  const setPrompt = useCallback((next: typeof prompt) => { promptRef.current = next;setPromptState(next); }, []);
  const lastFocus = useRef<HTMLElement | null>(null);
  useEffect(() => {
    const seen = (e: FocusEvent) => { if (e.target instanceof HTMLElement && !e.target.closest("dialog.service-reauth")) lastFocus.current = e.target; };
    document.addEventListener("focusin", seen);
    return () => document.removeEventListener("focusin", seen);
  }, []);
  const gate = useMemo(() => stepUpGate(() => {
    const active = document.activeElement;
    const opener = active instanceof HTMLElement && active !== document.body ? active : lastFocus.current;
    setPrompt({ opener, n: ++promptSequence.current });
  }), []);
  const matchesSession = useCallback((expected: Pick<Session, "user" | "workspace" | "csrf">) => {
    const current = sessionRef.current;
    return !!current && current.csrf === expected.csrf && current.user === expected.user && current.workspace === expected.workspace;
  }, []);
  const stepUp = useCallback(async () => {
    if (!session || !matchesSession(session)) return false;
    const approved = await gate.request();
    return approved && matchesSession(session);
  }, [gate, session?.csrf, session?.user, session?.workspace]);
  const authenticatedClient = useMemo(() => session ? adminClient(session.csrf, undefined, stepUp) : undefined, [session?.csrf, session?.user, session?.workspace, stepUp]);
  const retireAuthentication = useCallback((expected: Session) => {
    const current = sessionRef.current;
    if (!current || current.csrf !== expected.csrf || current.user !== expected.user || current.workspace !== expected.workspace) return;
    setSession(null);setStatus("ended");setPrompt(null);gate.settle(false);
  }, [gate, setSession, setPrompt]);
  useLayoutEffect(() => {
    if (!session || !authenticatedClient) return;
    return authenticatedClient.subscribeAuthenticationLoss(() => retireAuthentication(session));
  }, [authenticatedClient, session, retireAuthentication]);
  useEffect(() => watchRestore(window), []);
  useEffect(() => { if (session) stayAgain(); }, [session]);
  useEffect(() => () => gate.settle(false), [gate]);
  useLayoutEffect(() => {
    if (activating && location.hash) history.replaceState(null, "", location.pathname + location.search);
    if (!activating && params.has("status")) {
      const q = new URLSearchParams(location.search);
      q.delete("status");
      history.replaceState(null, "", location.pathname + "?" + q.toString() + location.hash);
    }
  }, []);
  useEffect(() => {
    if (activating) return;
    const expected = sessionRef.current;
    let active = true;
    let available = false;
    client.current(open => { available = open; }).then(
      async (s) => {
        if (!active || sessionRef.current !== expected) return;
        const owner = ownerConsole && s ? await restoreOwnerCosts(s) : false;
        if (!active || sessionRef.current !== expected) return;
        if (owner === null) {
          setSession(null);
          setStatus("ended");
          return;
        }
        setSignupOpen(!s && available);
        setOwnerCosts(owner);
        setFailed(false);
        setSession(s);
      },
      () => { if (active && sessionRef.current === expected) setFailed(true); },
    );
    return () => { active = false; };
  }, [client, activating, check]);
  useEffect(() => {
    if (!ownerConsole || !session || typeof BroadcastChannel === "undefined") return;
    const channel = new BroadcastChannel("hb-console-session");
    channel.onmessage = () => retireAuthentication(session);
    return () => channel.close();
  }, [session, retireAuthentication]);
  const changeLocale = (v: Locale) => {
    const q = new URLSearchParams(location.search);
    q.set("lang", v);
    history.replaceState(null, "", location.pathname + "?" + q.toString() + location.hash);
    setLocale(v);
  };
  const signOutIn = async (l: Locale) => {
    if (session) await client.logout(session).catch(() => undefined);
    sessionChanged();
    leaveDeliberately();
    location.assign(serviceUrl("signin", l, "signed-out") + (portalRoute(location.hash) ? "#/portal/overview" : ""));
  };
  if (activating) {
    return <Frame locale={locale} onLocale={changeLocale}><Activate locale={locale} client={client} token={token} /></Frame>;
  }
  if (session) {
    const shown = shellLocale(hash, locale);
    const signOut = () => { setLocale(shown); void signOutIn(shown); };
    if (!ownerCosts && session.user==="sample-invoice-reviewer" && session.workspace==="sample-workspace" && hash.split("?")[0]==="#/home" && new URLSearchParams(hash.split("?")[1]).get("review")==="split") return <CorrectionReview l={shown} csrf={session.csrf} signOut={signOut}/>;
    if (!ownerCosts && portalRoute(hash)) {
      return <CustomerInvoices key={hash} locale={shown} session={session} signOut={signOut} />;
    }
    return (
      <ServiceContext.Provider value={{ session, ownerCosts, signOut, endSession: () => retireAuthentication(session), stepUp, client: authenticatedClient }}>
        <ServiceAccountRecoveryProvider client={authenticatedClient!} session={session} isCurrentSession={matchesSession}>
        {!ownerCosts && <div lang={shown} dir={shown === "ar" ? "rtl" : "ltr"}><Notice locale={shown} /></div>}
        {app}
        {prompt && (
          <Reauthenticate
            key={prompt.n} locale={shown} login={session.login} workspace={session.workspace} csrf={session.csrf} opener={prompt.opener}
            onDone={(ok) => { if (!matchesSession(session) || promptRef.current !== prompt) return;setPrompt(null); gate.settle(ok); }}
            onSignedOut={() => { if (!matchesSession(session) || promptRef.current !== prompt) return;retireAuthentication(session); }}
          />
        )}
        </ServiceAccountRecoveryProvider>
      </ServiceContext.Provider>
    );
  }
  if (params.get("view") === "create" && session === null && !failed) {
    return <Frame locale={locale} onLocale={changeLocale}>
      {signup ? <Signup locale={locale} client={client} /> : grant
        ? <Activate locale={locale} client={client} token={grant} purpose="set" />
        : <Invitation locale={locale} onGrant={setGrant} back={entryUrl("signin", locale)} />}
    </Frame>;
  }
  if (params.get("view") === "help") return <Frame locale={locale} onLocale={changeLocale}><Help locale={locale} /></Frame>;
  if (session === undefined && !failed) return <Frame locale={locale} onLocale={changeLocale}><p className="service-loading" role="status">{c.loading(locale)}</p></Frame>;
  return (
    <Frame locale={locale} onLocale={changeLocale}>
      <SignIn signup={signup}
        locale={locale} client={client} status={failed ? "" : status}
        notice={failed ? (
          <div className="service-status service-unavailable" role="alert" key={check}>
            <p>{c.unavailable(locale)}</p>
            <Button onClick={() => setCheck((n) => n + 1)}>{c.tryAgain(locale)}</Button>
          </div>
        ) : undefined} onSession={(s,owner=false) => {
          const firstAdmin = params.get("next") === "connections" && !owner && s.workspace === "workspace" && s.role === "administrator";
          const target = firstAdmin ? "#/onboarding?setup=choose" : owner && (!location.hash || location.hash.split("?")[0]==="#/home") ? "#/source-data?view=overview" : location.hash;
          history.replaceState(null, "", "/?service=api&lang=" + locale + afterSignIn(target, locale));
          setHash(location.hash);
          setOwnerCosts(owner);
          setSession(s);
        }} />
    </Frame>
  );
}


const portalAccounts: Record<string, string> = {
  "member@example.invalid": "Demo Media Group · Oracle",
  "fintech@example.invalid": "Demo Fintech Ltd. · Azure",
  "retail@example.invalid": "Demo Retail Co. · Google Cloud",
  "north@example.invalid": "North Holdings · AWS",
};
