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

export const billingConsole = "https://console.aws.amazon.com/costmanagement/";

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

export function Recipe({ l, outcome, account, masked, say, write, headingLevel = 2 }: { l: Locale; outcome: string; account: string; masked: boolean; say: Say; write?: Write; headingLevel?: 2 | 3 }) {
  const o = outcomeOf(outcome);
  if (!o || !("recipe" in o)) return null;
  const H = headingLevel === 2 ? "h3" : "h4";
  return (
    <div className="cloud-recipe">
      <p className="cloud-lead">{t(l, "recipe.cantRead")}</p>
      <AccountLine l={l} value={account} masked={masked} say={say} write={write} />
      {o.recipe.guides.map((guide) => {
        const steps = rules.guides[guide] ?? [];
        const step = steps[0];
        if (guide === "aws.stack")
          return (
            <section key={guide} className="cloud-guide">
              <H>{t(l, "recipe.stack")}</H>
              <p>{t(l, "recipe.stackNone")}</p>
              {step && <NotSeeing l={l} step={step} />}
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
