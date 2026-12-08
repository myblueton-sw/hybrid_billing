import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../shared/types";
import { HidePageChrome } from "../../../shared/page-chrome";
import { setupCopy } from "./copy";
import type { SetupDetail } from "./api";
import {
  accountValue,
  answersOnPath,
  changePreview,
  cloudHref,
  conflictOf,
  exitPreview,
  handoffLink,
  hubPath,
  optionsAt,
  outcomeOf,
  previousEntry,
  shownEntry,
  stepNumber,
  unsupportedSource,
  wizardEntries,
  wizardRoute,
  type Entry,
} from "./model";
import { t, type CopyKey } from "./screen-copy";
import { LiveRegion, ProblemNote, type Say, type Write } from "./parts";
import { Recipe } from "./Recipe";
import { AccountField, ChangeLine, DetectedLine, OptionList, StepListItem, WhoStep, optionLabel, questionLabel, useAccountDraft } from "./steps";
import type { Saving } from "./use-setup";
import { connStateOf, type Connection } from "./connections";
import { ConnectionStatus, type CheckAction } from "./Connection";

export type WizardActions = {
  onAnswer: (question: string, option: string) => void;
  onAccount: (digits: string) => void;
  onMine: () => void;
  onExit: (exit: "use_detected" | "go_back") => void;
  onRetire: () => void;
  onReload: () => void;
  onRetry: () => void;
};

export type WizardProps = {
  l: Locale;
  detail: SetupDetail;
  params: URLSearchParams;
  requested: string | null;
  whoDone: boolean;
  origin: string;
  saving: Saving;
  live: string;
  say: Say;
  write?: Write;
  actions: WizardActions;
  connection?: Connection;
  check?: (id: string) => CheckAction;
  pollNote?: CopyKey | null;
};

const contextKey: Record<string, CopyKey> = {
  payer: "ctx.payer",
  resale: "ctx.resale",
  who: "ctx.who",
  account: "ctx.account",
  kind: "ctx.kind",
  scope: "ctx.scope",
  destination: "ctx.destination",
  kms: "ctx.kms",
  recipe: "ctx.recipe",
};

function titleOf(l: Locale, cloud: string, entry: Entry): string {
  switch (entry.kind) {
    case "question":
      return questionLabel(l, cloud, entry.question ?? "");
    case "who":
      return t(l, "who.title");
    case "account":
      return t(l, "step.account");
    case "recipe":
      return t(l, "recipe.title");
    case "unsupported":
      return t(l, "unsupported.title");
    case "conflict":
      return t(l, "conflict.title");
    default:
      return t(l, "error.title");
  }
}

function StepList({ l, detail, entries, params, accessLive }: { l: Locale; detail: SetupDetail; entries: Entry[]; params: URLSearchParams; accessLive: boolean }) {
  const kind = detail.evaluation?.path.find((s) => s.question.endsWith(".kind"))?.answer;
  return (
    <ol className="cloud-step-list">
      {entries.map((e) => (
        <StepListItem
          key={e.key}
          l={l}
          cloud={detail.cloud}
          entry={e}
          href={cloudHref(params, wizardRoute(detail.id), { step: e.key })}
          facts={detail.facts}
          kindAnswer={kind}
          options={e.implicit && e.question && detail.evaluation ? optionsAt(detail.cloud, detail.evaluation, e.question, detail.facts) : null}
          accessLive={accessLive}
        />
      ))}
    </ol>
  );
}

function QuestionBody({ l, detail, entry, saving, onAnswer, bar }: { l: Locale; detail: SetupDetail; entry: Entry; saving: Saving; onAnswer: WizardActions["onAnswer"]; bar: (continueNode: ReactNode) => ReactNode }) {
  const question = entry.question ?? "";
  const evaluation = detail.evaluation!;
  const options = optionsAt(detail.cloud, evaluation, question, detail.facts) ?? [];
  const answers = answersOnPath(evaluation);
  const initial = entry.answer ?? options.find((o) => o.preselected && o.enabled)?.id ?? "";
  const [selected, setSelected] = useState(initial);
  const [invalid, setInvalid] = useState(false);
  const changes = entry.status === "done" && selected && selected !== entry.answer ? changePreview(detail.cloud, answers, detail.facts, question, selected) : null;
  const submit = () => {
    if (saving.busy) return;
    if (!selected) {
      setInvalid(true);
      if (typeof document !== "undefined") document.querySelector<HTMLInputElement>(".cloud-options input")?.focus();
      return;
    }
    onAnswer(question, selected);
  };
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <DetectedLine l={l} cloud={detail.cloud} question={question} facts={detail.facts} />
      <OptionList
        l={l}
        cloud={detail.cloud}
        question={question}
        options={options}
        selected={selected}
        invalid={invalid}
        onSelect={(id) => {
          setSelected(id);
          setInvalid(false);
        }}
      />
      {invalid && (
        <p id="cloud-choose-error" className="cloud-error" role="alert">
          {t(l, "wiz.chooseOne")}
        </p>
      )}
      <ChangeLine l={l} cloud={detail.cloud} changes={changes} />
      {bar(
        <button type="submit" className="primary" aria-busy={saving.busy || undefined}>
          {t(l, "wiz.continue")}
        </button>,
      )}
    </form>
  );
}

function AccountBody({ l, detail, saving, onAccount, bar }: { l: Locale; detail: SetupDetail; saving: Saving; onAccount: WizardActions["onAccount"]; bar: (continueNode: ReactNode) => ReactNode }) {
  const saved = detail.valuesMasked ? "" : (detail.values[accountValue] ?? "");
  const draft = useAccountDraft(saved);
  useEffect(() => {
    const timer = setTimeout(() => draft.ref.current?.focus(), 400);
    return () => clearTimeout(timer);
  }, []);
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (!saving.busy && draft.check()) onAccount(draft.value);
      }}
    >
      <AccountField l={l} value={draft.value} onValue={draft.set} invalid={draft.invalid} taken={draft.taken} inputRef={draft.ref} />
      {bar(
        <button type="submit" className="primary" aria-busy={saving.busy || undefined}>
          {t(l, "wiz.continue")}
        </button>,
      )}
    </form>
  );
}

function UnsupportedBody({ l, detail, params, onRetire }: { l: Locale; detail: SetupDetail; params: URLSearchParams; onRetire: () => void }) {
  const outcome = outcomeOf(detail.evaluation?.next && "outcome" in detail.evaluation.next ? detail.evaluation.next.outcome : null);
  const source = unsupportedSource(detail.evaluation);
  const [asking, setAsking] = useState(false);
  const retire = useRef<HTMLButtonElement>(null);
  if (!outcome || !("not_supported" in outcome)) return null;
  return (
    <>
      <p>{setupCopy(outcome.not_supported.reason, l)}</p>
      <p>
        {t(l, "opt.alternative")} {setupCopy(outcome.not_supported.alternative, l)}
      </p>
      <div className="cloud-actions">
        {source && <a href={cloudHref(params, wizardRoute(detail.id), { step: source.split(".").slice(1).join("_") })}>{t(l, "unsupported.change")}</a>}
        <button type="button" ref={retire} onClick={() => setAsking(true)}>
          {t(l, "unsupported.retire")}
        </button>
      </div>
      {asking && (
        <RetireConfirm
          l={l}
          onConfirm={onRetire}
          onCancel={() => {
            setAsking(false);
            retire.current?.focus();
          }}
        />
      )}
    </>
  );
}

export function RetireConfirm({ l, onConfirm, onCancel }: { l: Locale; onConfirm: () => void; onCancel: () => void }) {
  const ref = useRef<HTMLParagraphElement>(null);
  useEffect(() => ref.current?.focus(), []);
  return (
    <div className="cloud-confirm" role="group" aria-labelledby="cloud-retire-ask">
      <p id="cloud-retire-ask" ref={ref} tabIndex={-1}>
        {t(l, "retire.ask")}
      </p>
      <div className="cloud-actions">
        <button type="button" className="primary" onClick={onConfirm}>
          {t(l, "retire.confirm")}
        </button>
        <button type="button" onClick={onCancel}>
          {t(l, "retire.cancel")}
        </button>
      </div>
    </div>
  );
}

function ConflictBody({ l, detail, saving, onExit }: { l: Locale; detail: SetupDetail; saving: Saving; onExit: WizardActions["onExit"] }) {
  const conflict = conflictOf(detail.evaluation);
  if (!conflict) return null;
  const answers = answersOnPath(detail.evaluation);
  const chosen = detail.evaluation?.path.find((s) => s.question === conflict.question)?.answer ?? "";
  const reported = detail.facts[conflict.fact] ?? "";
  const impact = (exit: "use_detected" | "go_back") => exitPreview(detail.cloud, conflict.outcome, answers, detail.facts, exit).filter((q) => q !== conflict.question);
  return (
    <>
      <dl className="cloud-compare">
        <div>
          <dt>{t(l, "conflict.chose")}</dt>
          <dd>{optionLabel(l, detail.cloud, conflict.question, chosen)}</dd>
        </div>
        <div>
          <dt>{t(l, "conflict.aws")}</dt>
          <dd>{reported ? optionLabel(l, detail.cloud, conflict.question, reported) : "—"}</dd>
        </div>
      </dl>
      <div className="cloud-actions">
        <button type="button" className="primary" aria-busy={saving.busy || undefined} onClick={() => !saving.busy && onExit("use_detected")}>
          {t(l, "conflict.use")}
        </button>
        <button type="button" aria-busy={saving.busy || undefined} onClick={() => !saving.busy && onExit("go_back")}>
          {t(l, "conflict.back")}
        </button>
      </div>
      <ChangeLine l={l} cloud={detail.cloud} changes={impact("use_detected")} />
    </>
  );
}

export function WizardView({ l, detail, params, requested, whoDone, origin, saving, live, say, write, actions, connection, check, pollNote = null }: WizardProps) {
  const retired = detail.state === "retired";
  const entries = retired ? [{ key: "error", kind: "error" as const, status: "current" as const, screen: true }] : wizardEntries({ cloud: detail.cloud, evaluation: detail.evaluation, hasAccount: !!detail.values[accountValue], whoDone });
  const entry = shownEntry(entries, requested);
  const { n, total } = stepNumber(entries, entry);
  const previous = previousEntry(entries, entry);
  const hub = cloudHref(params, hubPath);
  const link = handoffLink(origin, detail.id, entries.find((e) => e.status === "current")?.key ?? entry.key);
  const firstTotal = useRef(total);
  useEffect(() => {
    if (typeof document !== "undefined") document.getElementById("cloud-step-title")?.focus({ preventScroll: false });
  }, [entry.key]);
  useEffect(() => {
    if (total !== firstTotal.current) {
      firstTotal.current = total;
      say(t(l, "wiz.count", { total }));
    }
  }, [total]);
  const status = saving.busy ? t(l, "wiz.saving") : entry.kind === "recipe" ? t(l, "recipe.bar") : t(l, "wiz.stepOf", { n, total });
  const bar = (continueNode: ReactNode) => (
    <div className="cloud-bar">
      {previous ? <a href={cloudHref(params, wizardRoute(detail.id), { step: previous.key })}>{t(l, "wiz.previous")}</a> : <span />}
      <span className="cloud-bar-status">{status}</span>
      {continueNode}
    </div>
  );
  const context = contextKey[entry.key] ?? "ctx.default";
  let body: ReactNode;
  switch (entry.kind) {
    case "question":
      body = <QuestionBody key={entry.key} l={l} detail={detail} entry={entry} saving={saving} onAnswer={actions.onAnswer} bar={bar} />;
      break;
    case "account":
      body = <AccountBody key={entry.key} l={l} detail={detail} saving={saving} onAccount={actions.onAccount} bar={bar} />;
      break;
    case "who":
      body = (
        <>
          <WhoStep l={l} link={link} onMine={actions.onMine} say={say} write={write} />
          {bar(null)}
        </>
      );
      break;
    case "recipe":
      body = (
        <>
          <Recipe l={l} outcome={(detail.evaluation?.next as { outcome: string }).outcome} account={detail.values[accountValue] ?? ""} masked={detail.valuesMasked} say={say} write={write} />
          {connection && check ? (
            <ConnectionStatus l={l} connection={connection} canCheck={!detail.valuesMasked} check={check(connection.id)} title={connStateOf(connection) === "waitingAccess" ? "step.access" : "conn.title"} note={pollNote} />
          ) : (
            <section className="cloud-guide">
              <h3>{t(l, "step.access")}</h3>
              <p>{t(l, "access.none")}</p>
            </section>
          )}
          {bar(<a href={hub}>{t(l, "hub.back")}</a>)}
        </>
      );
      break;
    case "unsupported":
      body = <UnsupportedBody l={l} detail={detail} params={params} onRetire={actions.onRetire} />;
      break;
    case "conflict":
      body = <ConflictBody l={l} detail={detail} saving={saving} onExit={actions.onExit} />;
      break;
    default:
      body = (
        <>
          <p>{t(l, retired ? "detail.retired" : "error.body")}</p>
          <p>
            <a href={hub}>{t(l, "hub.back")}</a>
          </p>
        </>
      );
  }
  return (
    <div className="cloud-wizard" data-step={entry.key}>
      <HidePageChrome />
      <p className="cloud-back">
        <a href={hub}>{t(l, "hub.back")}</a>
      </p>
      <header className="cloud-wiz-head">
        <p className="cloud-wiz-label">
          <bdi>{detail.label}</bdi>
        </p>
      </header>
      {detail.rulesChanged && detail.invalidated.length > 0 && <p className="cloud-notice">{t(l, "detail.rulesChanged", { n: detail.invalidated.length })}</p>}
      <div className="cloud-wiz-grid">
        <nav className="cloud-steps" aria-label={t(l, "wiz.steps")}>
          <StepList l={l} detail={detail} entries={entries} params={params} accessLive={!!connection} />
        </nav>
        <section className="cloud-wiz-main" aria-labelledby="cloud-step-title" aria-busy={saving.busy || undefined}>
          <p className="cloud-step-of">{t(l, "wiz.stepOf", { n, total })}</p>
          <h2 id="cloud-step-title" tabIndex={-1}>
            {titleOf(l, detail.cloud, entry)}
          </h2>
          <details className="cloud-steps-more">
            <summary>{t(l, "wiz.allSteps")}</summary>
            <StepList l={l} detail={detail} entries={entries} params={params} accessLive={!!connection} />
          </details>
          {saving.problem && <ProblemNote l={l} problem={saving.problem} saving onReload={actions.onReload} onRetry={actions.onRetry} />}
          {body}
        </section>
        <aside className="cloud-context" aria-labelledby="cloud-context-title">
          <h3 id="cloud-context-title">{t(l, "wiz.inAws")}</h3>
          <p>{t(l, context)}</p>
        </aside>
        <details className="cloud-context-more">
          <summary>{t(l, "wiz.inAws")}</summary>
          <p>{t(l, context)}</p>
        </details>
      </div>
      <LiveRegion message={live} />
    </div>
  );
}
