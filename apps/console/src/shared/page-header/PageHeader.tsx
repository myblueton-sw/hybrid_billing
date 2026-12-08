import { Fragment, type ReactNode } from "react";
import type { Locale } from "../types";

export type Crumb = { label: string; href?: string };

export type PageActions = readonly [ReactNode] | readonly [ReactNode, ReactNode] | readonly [ReactNode, ReactNode, ReactNode];

export type HeaderTag = { label: string; cue: "confirm" | "stale" | "code" | "plain" };

const breadcrumb = (l: Locale) => (l === "ko" ? "이동 경로" : l === "ar" ? "مسار التنقل" : "Breadcrumb");

export function PageHeader({ l, crumbs, title, status, tags = [], description, review, actions, devId }: {
  l: Locale;
  crumbs: Crumb[];
  title: ReactNode;
  status?: HeaderTag;
  tags?: HeaderTag[];
  description?: ReactNode;
  review?: ReactNode;
  actions?: PageActions;
  devId?: string;
}) {
  const kept = crumbs.filter((c, i) => crumbs[i + 1]?.label !== c.label);
  const shown = kept.length === 1 && kept[0].label === title ? [] : kept;
  const last = shown.length - 1;
  return (
    <header className="page-header">
      {shown.length > 0 && (
        <nav className="crumb page-header-crumbs" aria-label={breadcrumb(l)}>
          <ol>
            {shown.map((c, i) => (
              <li key={i}>
                {i === last ? (
                  <span aria-current="page">{c.label}</span>
                ) : c.href ? (
                  <a href={c.href}>{c.label}</a>
                ) : (
                  <span className="page-header-plain">{c.label}</span>
                )}
              </li>
            ))}
          </ol>
          {devId && (
            <bdi dir="ltr" className="crumb-id">
              {devId}
            </bdi>
          )}
        </nav>
      )}
      <div className="page-header-title">
        <div className="page-header-heading">
          <h1>{title}</h1>
          {status && (
            <span className="tag page-header-tag" data-cue={status.cue}>
              {status.cue === "code" ? <bdi dir="ltr">{status.label}</bdi> : status.label}
            </span>
          )}
          {tags.map((t) => (
            <span key={t.label} className="tag page-header-tag" data-cue={t.cue}>
              {t.label}
            </span>
          ))}
        </div>
        {actions && <div className="page-header-actions">{actions.map((a, i) => <Fragment key={i}>{a}</Fragment>)}</div>}
      </div>
      {review && <div className="page-header-review">{review}</div>}
      {description && <p className="page-header-description">{description}</p>}
    </header>
  );
}
