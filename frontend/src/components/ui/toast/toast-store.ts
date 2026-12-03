export type ToastTone = "success" | "error" | "info";
export interface ToastAction {
  label: string;
  onClick: () => void;
}
export interface ToastItem {
  id: string;
  tone: ToastTone;
  message: string;
  action?: ToastAction;
  closing?: boolean;
}
export interface ShowToast {
  tone: ToastTone;
  message: string;
  id?: string;
  action?: ToastAction;
}

const AUTO_MS = 4000;
// A toast with an action (Undo) gives a keyboard or screen-reader user time to reach it.
const ACTION_MS = 10000;
let counter = 0;

/** Toast list outside React state. Only subscribers (the Toaster) re-render. */
export function createToastStore() {
  let toasts: ToastItem[] = [];
  const listeners = new Set<() => void>();
  const timers = new Map<string, ReturnType<typeof setTimeout>>();
  const emit = () => listeners.forEach((l) => l());

  function clearTimer(id: string) {
    const t = timers.get(id);
    if (t) clearTimeout(t);
    timers.delete(id);
  }
  function schedule(item: ToastItem) {
    clearTimer(item.id);
    if (item.tone === "error") return;
    timers.set(
      item.id,
      setTimeout(() => dismiss(item.id), item.action ? ACTION_MS : AUTO_MS),
    );
  }
  const held: ShowToast[] = [];
  let observer: MutationObserver | null = null;
  const dialogOpen = () =>
    typeof document !== "undefined" &&
    document.querySelector("dialog[open]") !== null;
  function flushHeld() {
    if (dialogOpen() || held.length === 0) return;
    if (observer) {
      observer.disconnect();
      observer = null;
    }
    held.splice(0).forEach((h) => show(h));
  }
  function watchDialog() {
    if (
      observer ||
      typeof document === "undefined" ||
      typeof MutationObserver === "undefined"
    )
      return;
    observer = new MutationObserver(flushHeld);
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["open"],
      childList: true,
      subtree: true,
    });
    document
      .querySelectorAll("dialog")
      .forEach((d) => d.addEventListener("close", flushHeld));
  }
  function show(input: ShowToast): string {
    if (dialogOpen()) {
      held.push(input);
      watchDialog();
      return input.id ?? `toast-held-${held.length}`;
    }
    const id = input.id ?? `toast-${++counter}`;
    const item: ToastItem = {
      id,
      tone: input.tone,
      message: input.message,
      action: input.action,
    };
    const existing = toasts.findIndex((t) => t.id === id);
    toasts =
      existing >= 0
        ? toasts.map((t) => (t.id === id ? item : t))
        : [...toasts, item].slice(-3);
    schedule(item);
    emit();
    return id;
  }
  function dismiss(id: string) {
    clearTimer(id);
    if (!toasts.some((t) => t.id === id)) return;
    toasts = toasts.map((t) => (t.id === id ? { ...t, closing: true } : t));
    emit();
  }
  function remove(id: string) {
    clearTimer(id);
    toasts = toasts.filter((t) => t.id !== id);
    emit();
  }
  function pause(id: string) {
    clearTimer(id);
  }
  function resume(id: string) {
    const item = toasts.find((t) => t.id === id);
    if (item && !item.closing) schedule(item);
  }
  return {
    show,
    dismiss,
    remove,
    pause,
    resume,
    getSnapshot: () => toasts,
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
}
export type ToastStore = ReturnType<typeof createToastStore>;
