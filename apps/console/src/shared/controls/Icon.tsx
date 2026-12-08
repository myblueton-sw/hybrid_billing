import type { CSSProperties } from "react";
import { iconUrls, type IconName } from "./icons";

export function Icon({ name, className }: { name: IconName; className?: string }) {
  const style = { "--icon-url": `url("${iconUrls[name]}")` } as CSSProperties;
  return <span className={className ? `icon-mask ${className}` : "icon-mask"} data-icon={name} style={style} aria-hidden="true" />;
}
