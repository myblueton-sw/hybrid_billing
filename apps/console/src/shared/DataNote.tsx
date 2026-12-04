import { useEffect, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";

export const dataNotesId = "data-source-notes";

export function DataNote({ children, className }: { children: ReactNode; className?: string }) {
  const [target, setTarget] = useState<HTMLElement | null>(null);
  useEffect(() => setTarget(document.getElementById(dataNotesId)), []);
  if (target) return createPortal(<p>{children}</p>, target);
  return <p className={className}>{children}</p>;
}
