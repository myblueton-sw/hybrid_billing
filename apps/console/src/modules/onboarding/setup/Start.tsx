import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../shared/types";
import { HidePageChrome } from "../../../shared/page-chrome";
import { cloudHref, hubPath, labelProblem, type LabelProblem } from "./model";
import { t } from "./screen-copy";
import { LiveRegion, ProblemNote } from "./parts";
import type { Saving } from "./use-setup";
import { Button } from "../../../shared/controls/Button";

export const defaultLabel = "AWS";

export function StartView({ l, params, saving, live, onStart, initial = defaultLabel }: {
  l: Locale; params: URLSearchParams; saving: Saving; live: string; onStart: (label: string) => void; initial?: string;
}) {
  const [label, setLabel] = useState(initial);
  const [shown, setShown] = useState<LabelProblem>(labelProblem(initial) === "digits" ? "digits" : "");
  const input = useRef<HTMLInputElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), []);
  const problem = labelProblem(label);
  const submit = () => {
    if (saving.busy) return;
    if (problem) {
      setShown(problem);
      input.current?.focus();
      return;
    }
    onStart(label.trim());
  };
  return (
    <div className="cloud-wizard cloud-start">
      <HidePageChrome />
      <p className="cloud-back">
        <a href={cloudHref(params, hubPath)}>{t(l, "hub.back")}</a>
      </p>
      <form
        className="cloud-wiz-main"
        aria-labelledby="cloud-step-title"
        aria-busy={saving.busy || undefined}
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <h2 id="cloud-step-title" ref={heading} tabIndex={-1}>
          {t(l, "start.title")}
        </h2>
        <dl className="cloud-facts">
          <div>
            <dt>{t(l, "start.cloud")}</dt>
            <dd>{t(l, "cloud.aws")}</dd>
          </div>
        </dl>
        <div className="cloud-field">
          <label htmlFor="cloud-label">{t(l, "start.name")}</label>
          <p id="cloud-label-help" className="cloud-help">
            {t(l, "start.nameHelp")}
          </p>
          <input
            ref={input}
            id="cloud-label"
            className="cloud-label-input"
            value={label}
            maxLength={80}
            aria-invalid={shown ? true : undefined}
            aria-describedby={shown ? "cloud-label-help cloud-label-error" : "cloud-label-help"}
            onChange={(e) => {
              const next = labelProblem(e.target.value);
              setLabel(e.target.value);
              setShown(next === "digits" ? "digits" : shown ? next : "");
            }}
          />
          {shown && (
            <p id="cloud-label-error" className="cloud-error" role="alert">
              {t(l, shown === "digits" ? "start.nameDigits" : "start.nameLength")}
            </p>
          )}
        </div>
        {saving.problem && <ProblemNote l={l} problem={saving.problem} saving onRetry={submit} />}
        <div className="cloud-bar">
          <span />
          <span className="cloud-bar-status">{saving.busy ? t(l, "wiz.saving") : ""}</span>
          <Button variant="primary" type="submit" busy={saving.busy}>
            {t(l, "start.start")}
          </Button>
        </div>
      </form>
      <LiveRegion message={live} />
    </div>
  );
}
