import type { ReactNode } from "react";

export const badgeTones = ["success", "warning", "danger", "info", "neutral"] as const;

export type BadgeTone = (typeof badgeTones)[number];

export function StatusBadge({ tone = "neutral", className, children }: { tone?: BadgeTone; className?: string; children: ReactNode }) {
  return (
    <span className={className ? `status-badge ${className}` : "status-badge"} data-tone={tone}>
      <span className="status-badge-dot" aria-hidden="true" />
      <span className="status-badge-text">{children}</span>
    </span>
  );
}
