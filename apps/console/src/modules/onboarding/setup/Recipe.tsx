import { useEffect, useState } from "react";
import { Icon } from "../../../shared/controls/Icon";
import type { Locale } from "../../../shared/types";
import { setupCopy } from "./copy";
import { accountDisplay, outcomeOf, rules } from "./model";
import { t, type CopyKey } from "./screen-copy";
import { CopyButton, External, Ltr, slot, type Say, type Write } from "./parts";
import type { GuideStep } from "./rules";

export const exportSettings: [CopyKey, string][] = [
  ["set.type", "Standard data export"],
  ["set.table", "FOCUS 1.2 with AWS columns"],
  ["set.format", "gzip – text/csv"],
  ["set.versioning", "Create new data export file"],
  ["set.name", "hybrid-billing-focus"],
];

export const billingConsole = "https://console.aws.amazon.com/costmanagement/home#/bcm-data-exports";

export function useLocalOperator() {
  const [available, setAvailable] = useState(false);
  useEffect(() => {
    if (window.location.origin !== "http://127.0.0.1:5200") return;
    const controller = new AbortController();
    fetch("http://127.0.0.1:5281/available", { signal: controller.signal, credentials: "omit", referrerPolicy: "no-referrer", redirect: "error" })
      .then(response => setAvailable(response.status === 204))
      .catch(() => {});
    return () => controller.abort();
  }, []);
  return available;
}

export function OperatorLink({ l }: { l: Locale }) {
  return (
    <section className="cloud-auto">
      <h2>AWS · CloudFormation</h2>
      <p>{t(l, "auto.detail")}</p>
      <a className="button" data-variant="primary" href={`http://127.0.0.1:5281/?lang=${l}`} rel="noreferrer">{t(l, "auto.open")}</a>
    </section>
  );
}

export function StackGuide({ l }: { l: Locale }) {
  return (
    <details className="cloud-fold cloud-stack-guide">
      <summary>{t(l, "stack.title")}<Icon name="chevron-down" /></summary>
      <p>{t(l, "stack.info")}</p>
    </details>
  );
}

function NotSeeing({ l, step }: { l: Locale; step: GuideStep }) {
  return (
    <details className="cloud-guide-help">
      <summary>{t(l, "guide.notSeeing")}</summary>
      <p>{slot(t(l, "guide.checked"), "date", <Ltr>{step.checked}</Ltr>)}</p>
      <p>{setupCopy(step.alternative, l)}</p>
      <p>
        <External l={l} href={step.source}>
          {t(l, "guide.source")}
        </External>
      </p>
    </details>
  );
}

function ConsoleLabel({ l, step }: { l: Locale; step: GuideStep }) {
  const own = step.labels[l];
  const label = own ?? step.labels.en;
  if (!label) return null;
  return (
    <p className="cloud-guide-path">
      {t(l, "recipe.go")} <Ltr>{label}</Ltr>
      {!own && <span className="cloud-note"> {t(l, "guide.english")}</span>}
    </p>
  );
}

function AccountLine({ l, value, masked, say, write }: { l: Locale; value: string; masked: boolean; say: Say; write?: Write }) {
  const shown = accountDisplay(value, masked);
  if (!shown) return <p>{t(l, "recipe.noAccount")}</p>;
  const node = <Ltr mono>{shown.text}</Ltr>;
  return (
    <p className="cloud-account-line">
      {slot(t(l, shown.copyable ? "recipe.signInFull" : "recipe.signIn"), "account", node)}
      {shown.copyable && (
        <>
          {" "}
          <CopyButton l={l} value={shown.text} name={t(l, "step.account")} say={say} write={write} />
        </>
      )}
    </p>
  );
}

export function Recipe({ l, outcome, account, masked, say, write, headingLevel = 2, received = false }: { l: Locale; outcome: string; account: string; masked: boolean; say: Say; write?: Write; headingLevel?: 2 | 3; received?: boolean }) {
  const o = outcomeOf(outcome);
  if (!o || !("recipe" in o)) return null;
  const H = headingLevel === 2 ? "h3" : "h4";
  return (
    <div className="cloud-recipe">
      {!received && <p className="cloud-lead">{t(l, "recipe.cantRead")}</p>}
      <AccountLine l={l} value={account} masked={masked} say={say} write={write} />
      {o.recipe.guides.map((guide) => {
        const steps = rules.guides[guide] ?? [];
        const step = steps[0];
        if (guide === "aws.stack")
          return (
            <section key={guide} className="cloud-guide">
              <H>{t(l, "recipe.stack")}</H>
              <p>{t(l, "recipe.stackNone")}</p>
              <StackGuide l={l} />
            </section>
          );
        if (guide === "aws.data_export")
          return (
            <section key={guide} className="cloud-guide">
              <H>{t(l, "recipe.export")}</H>
              {step && <ConsoleLabel l={l} step={step} />}
              <p>
                <External l={l} href={billingConsole}>
                  {t(l, "recipe.open")}
                </External>
              </p>
              <p>{t(l, "recipe.settings")}</p>
              <dl className="cloud-settings">
                {exportSettings.map(([key, value]) => (
                  <div key={key}>
                    <dt>{t(l, key === "set.name" ? "set.nameNote" : key)}</dt>
                    <dd>
                      <Ltr mono>{value}</Ltr> <CopyButton l={l} value={value} name={t(l, key)} say={say} write={write} />
                    </dd>
                  </div>
                ))}
              </dl>
              <ul className="cloud-notes">
                <li>{t(l, "set.integration")}</li>
                <li>{t(l, "recipe.region")}</li>
                <li>{t(l, "recipe.quota")}</li>
              </ul>
              {step && <NotSeeing l={l} step={step} />}
            </section>
          );
        return (
          <section key={guide} className="cloud-guide">
            <H>{guide === "aws.key_policy" ? t(l, "recipe.key") : guide}</H>
            {step && <p>{setupCopy(step.alternative, l)}</p>}
            {step && <ConsoleLabel l={l} step={step} />}
            {step && <NotSeeing l={l} step={step} />}
          </section>
        );
      })}
    </div>
  );
}

export function LiveCostNotice({ l }: { l: Locale }) {
  const connected = useLocalOperator();
  if (!connected) return null;
  const [note, link] = l === "ko"
    ? ["이 화면은 데모입니다. 실제 AWS 비용은 데모 정산과 청구에 포함되지 않습니다.", "실제 AWS 수집 상태"]
    : l === "ar"
    ? ["هذه شاشة تجريبية. لا تدخل تكاليف AWS الفعلية في التسوية والفوترة التجريبيتين.", "حالة جمع بيانات AWS الفعلية"]
    : ["Demo view. Live AWS costs are excluded from demo settlement and billing.", "Live AWS collection status"];
  return <aside className="live-cost-notice">
    <span>{note}</span>
    <a href={`http://127.0.0.1:5281/?lang=${l}`} rel="noreferrer">{link}</a>
  </aside>;
}
