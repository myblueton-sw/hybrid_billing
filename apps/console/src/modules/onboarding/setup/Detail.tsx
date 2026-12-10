import { useRef, useState } from "react";
import type { Locale } from "../../../shared/types";
import type { SetupDetail } from "./api";
import { accountDisplay, accountValue, cloudHref, handoffLink, hubPath, hubStateOf, optionsAt, outcomeOf, stepKeyOf, wizardEntries, wizardRoute } from "./model";
import { t } from "./screen-copy";
import { nextKey, stateKey } from "./states";
import { CopyButton, displayDate, Ltr, ProblemNote, type Say, type Write } from "./parts";
import { Recipe } from "./Recipe";
import { ImplicitText, optionLabel, questionLabel } from "./steps";
import { RetireConfirm } from "./Wizard";
import type { Saving } from "./use-setup";
import type { Connection } from "./connections";
import { ConnectionState, ConnectionStatus, connNextKey, type CheckAction } from "./Connection";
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
          <a href={cloudHref(params, hubPath)}>{t(l, "hub.back")}</a>
        </p>
        {panel && (
          <Button className="cloud-panel-close" onClick={onClose}>
            {t(l, "panel.close")}
          </Button>
        )}
      </div>
      <h2 id="cloud-detail-title" className="cloud-detail-title" tabIndex={-1}>
        <bdi>{detail.label}</bdi>
      </h2>
      {detail.valuesMasked && <p className="cloud-rights">{t(l, "detail.viewOnly")}</p>}
      {detail.state === "retired" && <p>{t(l, "detail.retired")}</p>}
      {detail.rulesChanged && detail.invalidated.length > 0 && <p className="cloud-notice">{t(l, "detail.rulesChanged", { n: detail.invalidated.length })}</p>}
      <dl className="cloud-facts">
        <div>
          <dt>{t(l, "detail.cloud")}</dt>
          <dd>{detail.cloud === "aws" ? t(l, "cloud.aws") : <Ltr>{detail.cloud}</Ltr>}</dd>
        </div>
        <div>
          <dt>{t(l, "detail.account")}</dt>
          <dd>
            {account ? <Ltr mono>{account.text}</Ltr> : t(l, "detail.noAccount")}
            {account?.copyable && (
              <>
                {" "}
                <CopyButton l={l} value={account.text} name={t(l, "step.account")} say={say} write={write} />
              </>
            )}
          </dd>
        </div>
        <div>
          <dt>{t(l, "detail.state")}</dt>
          <dd>{connection ? <ConnectionState l={l} connection={connection} /> : t(l, stateKey(state))}</dd>
        </div>
        <div>
          <dt>{t(l, "detail.next")}</dt>
          <dd>{t(l, connection ? connNextKey(connection, !detail.valuesMasked) : nextKey(state))}</dd>
        </div>
        <div className="cloud-created">
          <dt>{t(l, "detail.created")}</dt>
          <dd>
            <Ltr>{displayDate(detail.createdAt) || "—"}</Ltr>
          </dd>
        </div>
      </dl>
      {connection && check && <ConnectionStatus l={l} connection={connection} canCheck={!detail.valuesMasked} check={check(connection.id)} withState={false} />}
      {saving.problem && <ProblemNote l={l} problem={saving.problem} saving onReload={onReload} onRetry={onRetry} />}
      {editable && (
        <div className="cloud-actions">
          <a className="cloud-primary-link" href={cloudHref(params, wizardRoute(detail.id))}>
            {t(l, "detail.continue")}
          </a>
          {link && <CopyButton l={l} value={link} name={t(l, "who.link")} text={t(l, "detail.copyLink")} say={say} success="copy.linkCopied" write={write} />}
          <button type="button" ref={retire} aria-busy={saving.busy || undefined} onClick={() => setAsking(true)}>
            {t(l, "detail.retire")}
          </button>
        </div>
      )}
      {editable && asking && (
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
      <section className="cloud-summary" aria-labelledby="cloud-answers-title">
        <h3 id="cloud-answers-title">{t(l, "detail.answers")}</h3>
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
      </section>
      {recipe && "recipe" in recipe && outcome && (
        <section className="cloud-summary" aria-labelledby="cloud-recipe-title">
          <h3 id="cloud-recipe-title">{t(l, "recipe.title")}</h3>
          <Recipe l={l} outcome={outcome} account={detail.values[accountValue] ?? ""} masked={detail.valuesMasked} say={say} write={write} headingLevel={3} />
        </section>
      )}
    </article>
  );
}
