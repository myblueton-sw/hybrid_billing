import { useRef, useState } from "react";
import type { Locale } from "../../../shared/types";
import type { SetupDetail } from "./api";
import { accountDisplay, accountValue, cloudHref, handoffLink, hubPath, hubStateOf, optionsAt, outcomeOf, stepKeyOf, wizardEntries, wizardRoute } from "./model";
import { t } from "./screen-copy";
import { nextKey, stateKey } from "./states";
import { CopyButton, displayDate, Ltr, ProblemNote, type Say, type Write } from "./parts";
import { OperatorLink, Recipe, StackGuide, useLocalOperator } from "./Recipe";
import { ImplicitText, optionLabel, questionLabel } from "./steps";
import { RetireConfirm } from "./Wizard";
import type { Saving } from "./use-setup";
import type { Connection } from "./connections";
import { CheckButton, ConnectionState, ConnectionStatus, connNextKey, type CheckAction } from "./Connection";
import { Icon } from "../../../shared/controls/Icon";
import { Button } from "../../../shared/controls/Button";


export type DetailProps = {
  l: Locale;
  detail: SetupDetail;
  params: URLSearchParams;
  origin: string;
  panel: boolean;
  saving: Saving;
  say: Say;
  write?: Write;
  onClose: () => void;
  onRetire: () => void;
  onReload: () => void;
  onRetry?: () => void;
  connection?: Connection;
  check?: (id: string) => CheckAction;
};

export function DetailView({ l, detail, params, origin, panel, saving, say, write, onClose, onRetire, onReload, onRetry = onReload, connection, check }: DetailProps) {
  const [asking, setAsking] = useState(false);
  const retire = useRef<HTMLButtonElement>(null);
  const state = hubStateOf(detail);
  const available = useLocalOperator();
  const needsReader = connection?.lastCheck?.reason === "not_configured";
  const editable = !detail.valuesMasked && detail.state === "open" && !detail.cloudRemoved;
  const account = accountDisplay(detail.values[accountValue] ?? "", detail.valuesMasked);
  const entries = wizardEntries({ cloud: detail.cloud, evaluation: detail.evaluation, hasAccount: !!detail.values[accountValue], whoDone: false });
  const current = entries.find((e) => e.status === "current")?.key ?? "";
  const link = editable ? handoffLink(origin, detail.id, current) : "";
  const outcome = detail.evaluation?.next && "outcome" in detail.evaluation.next ? detail.evaluation.next.outcome : null;
  const recipe = outcomeOf(outcome);
  const kind = detail.evaluation?.path.find((s) => s.question.endsWith(".kind"))?.answer;
  return (
    <article className="cloud-detail" aria-labelledby="cloud-detail-title" data-panel={panel || undefined}>
      <div className="cloud-detail-top">
        <p className="cloud-back cloud-detail-back">
          <a href={cloudHref(params, hubPath)}><Icon name="chevron-down" />{t(l, "hub.back")}</a>
        </p>
        {panel && (
          <Button className="cloud-panel-close" onClick={onClose}>
            {t(l, "panel.close")}
          </Button>
        )}
      </div>
      <header className="cloud-identity">
        <div className="cloud-source-mark" aria-hidden="true" />
        <div className="cloud-name">
          <h2 id="cloud-detail-title" className="cloud-detail-title" tabIndex={-1}><bdi>{detail.label}</bdi></h2>
          <span className="cloud-state">{connection ? <ConnectionState l={l} connection={connection} /> : t(l, stateKey(state))}</span>
        </div>
        <div className="cloud-meta">
          <span>{detail.cloud === "aws" ? t(l, "detail.account") : <Ltr>{detail.cloud}</Ltr>} {account ? <Ltr mono>{account.text}</Ltr> : t(l, "detail.noAccount")}</span>
          {account?.copyable && <CopyButton l={l} value={account.text} name={t(l, "step.account")} say={say} write={write} />}
          <span>{t(l, "detail.created")} <Ltr>{displayDate(detail.createdAt) || "—"}</Ltr></span>
        </div>
        {connection?.readerConfigured && check && !detail.valuesMasked && <CheckButton l={l} check={check(connection.id)} />}
        {!needsReader && (!connection?.latest || connection.status === "needs_attention" || connection.lastCheck?.state === "partial") && (
          <p className="cloud-note">{t(l, connection ? connNextKey(connection, !detail.valuesMasked) : nextKey(state))}</p>
        )}
      </header>
      {detail.valuesMasked && <p className="cloud-rights">{t(l, "detail.viewOnly")}</p>}
      {detail.state === "retired" && <p>{t(l, "detail.retired")}</p>}
      {detail.rulesChanged && detail.invalidated.length > 0 && <p className="cloud-notice">{t(l, "detail.rulesChanged", { n: detail.invalidated.length })}</p>}
      {connection && !detail.valuesMasked && needsReader && (
        <div className="cloud-reader">
          <strong>{t(l, "register.reader")}</strong>
          <p>{t(l, "register.readerHelp")}</p>
          <div className="cloud-meta">
            <span>{t(l, "register.id")} <Ltr mono>{connection.id}</Ltr></span>
            <CopyButton l={l} value={connection.id} name={t(l, "register.id")} say={say} write={write} />
          </div>
          {available ? <OperatorLink l={l} /> : <StackGuide l={l} />}
        </div>
      )}
      {connection && check && <ConnectionStatus l={l} connection={connection} canCheck={!detail.valuesMasked} check={check(connection.id)} withState={false} />}
      {saving.problem && <ProblemNote l={l} problem={saving.problem} saving onReload={onReload} onRetry={onRetry} />}
      <details className="cloud-fold" open={!connection || undefined}>
        <summary>{t(l, "detail.settings")}<Icon name="chevron-down" /></summary>
        {editable && (
          <div className="cloud-actions">
            <a className="cloud-primary-link" href={cloudHref(params, wizardRoute(detail.id))}>
              {t(l, connection?.latest ? "detail.edit" : "detail.continue")}
            </a>
            {link && <CopyButton l={l} value={link} name={t(l, "who.link")} text={t(l, "detail.copyLink")} say={say} success="copy.linkCopied" write={write} />}
          </div>
        )}
        {(detail.evaluation?.path.length ?? 0) === 0 ? (
          <p>{t(l, "detail.noAnswers")}</p>
        ) : (
          <dl className="cloud-answers">
            {detail.evaluation!.path.map((s) => (
              <div key={s.question}>
                <dt>{questionLabel(l, detail.cloud, s.question)}</dt>
                <dd>
                  {s.implicit ? (
                    <ImplicitText
                      l={l}
                      cloud={detail.cloud}
                      question={s.question}
                      answer={s.answer}
                      facts={detail.facts}
                      kindAnswer={kind}
                      options={optionsAt(detail.cloud, detail.evaluation!, s.question, detail.facts)}
                    />
                  ) : (
                    <>
                      {optionLabel(l, detail.cloud, s.question, s.answer)}
                      {editable && (
                        <>
                          {" "}
                          <a href={cloudHref(params, wizardRoute(detail.id), { step: stepKeyOf(s.question) })}>
                            {t(l, "detail.change")}
                            <span className="sr-only"> {questionLabel(l, detail.cloud, s.question)}</span>
                          </a>
                        </>
                      )}
                    </>
                  )}
                </dd>
              </div>
            ))}
          </dl>
        )}
      </details>
      {recipe && "recipe" in recipe && outcome && (
        <details className="cloud-fold">
          <summary>{t(l, connection?.latest ? "detail.guide" : "recipe.title")}<Icon name="chevron-down" /></summary>
          <Recipe l={l} outcome={outcome} account={detail.values[accountValue] ?? ""} masked={detail.valuesMasked} say={say} write={write} headingLevel={3} received={!!connection?.latest} />
        </details>
      )}
      {editable && (
        <details className="cloud-fold">
          <summary>{t(l, "detail.end")}<Icon name="chevron-down" /></summary>
          <div className="cloud-actions">
            <button type="button" ref={retire} aria-busy={saving.busy || undefined} onClick={() => setAsking(true)}>
              {t(l, "detail.retire")}
            </button>
          </div>
          {asking && (
            <RetireConfirm
              l={l}
              onConfirm={() => {
                setAsking(false);
                onRetire();
              }}
              onCancel={() => {
                setAsking(false);
                retire.current?.focus();
              }}
            />
          )}
        </details>
      )}
    </article>
  );
}
