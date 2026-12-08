export const iconUrls = {
  "chevron-down": new URL("../../../../../packages/design-system/assets/icons/chevron-down.svg", import.meta.url).href,
  close: new URL("../../../../../packages/design-system/assets/icons/close.svg", import.meta.url).href,
  "menu": new URL("../../../../../packages/design-system/assets/icons/menu.svg", import.meta.url).href,
  "search": new URL("../../../../../packages/design-system/assets/icons/search.svg", import.meta.url).href,
  "status-success": new URL("../../../../../packages/design-system/assets/icons/status-success.svg", import.meta.url).href,
  "status-warning": new URL("../../../../../packages/design-system/assets/icons/status-warning.svg", import.meta.url).href,
  "status-error": new URL("../../../../../packages/design-system/assets/icons/status-error.svg", import.meta.url).href,
  "status-info": new URL("../../../../../packages/design-system/assets/icons/status-info.svg", import.meta.url).href,
  "status-pending": new URL("../../../../../packages/design-system/assets/icons/status-pending.svg", import.meta.url).href,
} as const;

export type IconName = keyof typeof iconUrls;
