export const toastTones = ["success", "info", "warning", "error"] as const;

export type ToastTone = (typeof toastTones)[number];

export type ToastInput = { tone: ToastTone; message: string; detail?: string };

export type ToastItem = ToastInput & { id: number };

export type ToastState = { items: ToastItem[]; next: number };

export type ToastAction = { type: "show"; toast: ToastInput } | { type: "dismiss"; id: number } | { type: "clear" };

export const toastLimit = 5;

export const emptyToasts: ToastState = { items: [], next: 1 };

export function toastReducer(state: ToastState, action: ToastAction): ToastState {
  switch (action.type) {
    case "show": {
      const item = { ...action.toast, id: state.next };
      return { items: [...state.items, item].slice(-toastLimit), next: state.next + 1 };
    }
    case "dismiss":
      return state.items.some((t) => t.id === action.id) ? { ...state, items: state.items.filter((t) => t.id !== action.id) } : state;
    case "clear":
      return state.items.length === 0 ? state : { ...state, items: [] };
  }
}

export function autoDismissMs(tone: ToastTone): number | null {
  return tone === "success" || tone === "info" ? 8000 : null;
}
