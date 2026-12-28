import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../shared/types";
import { Icon } from "../../../shared/controls/Icon";
import { cloudHref, hubPath, labelProblem, type LabelProblem } from "./model";
import { OperatorLink, StackGuide, useLocalOperator } from "./Recipe";
import { t } from "./screen-copy";
import { LiveRegion, ProblemNote } from "./parts";
import type { Saving } from "./use-setup";
import { Button } from "../../../shared/controls/Button";

export const defaultLabel = "AWS";

export function StartView({ l, params, saving, live, onStart, initial = defaultLabel }: {
  l: Locale; params: URLSearchParams; saving: Saving; live: string; onStart: (label: string) => void; initial?: string;
}) {
  const available = useLocalOperator();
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
      const editor = input.current?.closest("details");
      if (editor) editor.open = true;
      input.current?.focus();
      return;
    }
    onStart(label.trim());
  };
  const manual = (
      <div className="cloud-entry">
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
          <div className="cloud-format">
            <span className="cloud-source-mark" aria-hidden="true" />
            <div><span className="sr-only">{t(l, "start.cloud")} </span><strong dir="ltr">AWS · FOCUS 1.2</strong><span className="cloud-note">{t(l, "start.format")}</span></div>
          </div>
          <details className="cloud-fold cloud-name-editor" open={labelProblem(initial) === "digits" || undefined}>
            <summary><span>{t(l, "start.rename")} · <bdi>{problem ? defaultLabel : label.trim()}</bdi></span><Icon name="chevron-down" /></summary>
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
          </details>
          {saving.problem && <ProblemNote l={l} problem={saving.problem} saving onRetry={submit} />}
          <div className="cloud-bar">
            <span />
            <span className="cloud-bar-status">{saving.busy ? t(l, "wiz.saving") : ""}</span>
            <Button variant="primary" type="submit" busy={saving.busy}>
              {t(l, "start.start")}
            </Button>
          </div>
        </form>
        <aside className="cloud-prep">
          <h3>{t(l, "start.prep")}</h3>
          <ol>
            <li>{t(l, "start.payer")}</li>
            <li>{t(l, "start.export")}</li>
            <li>{t(l, "start.storage")}</li>
          </ol>
          <p className="cloud-note">{t(l, "start.boundary")}</p>
          <StackGuide l={l} />
        </aside>
      </div>
  );
  return (
    <div className="cloud-wizard cloud-start">
      <p className="cloud-back cloud-detail-back">
        <a href={cloudHref(params, hubPath)}><Icon name="chevron-down" />{t(l, "hub.back")}</a>
      </p>
      {available ? (
        <>
          <OperatorLink l={l} />
          <details className="cloud-fold">
            <summary>{t(l, "auto.manual")}<Icon name="chevron-down" /></summary>
            {manual}
          </details>
        </>
      ) : manual}
      <LiveRegion message={live} />
    </div>
  );
}
