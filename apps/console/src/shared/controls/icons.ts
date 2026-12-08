export const iconUrls = {
  "chevron-down": new URL("../../../../../packages/design-system/assets/icons/chevron-down.svg", import.meta.url).href,
  close: new URL("../../../../../packages/design-system/assets/icons/close.svg", import.meta.url).href,
} as const;

export type IconName = keyof typeof iconUrls;
