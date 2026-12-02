import { useSyncExternalStore } from "react";
import type { ToastStore } from "./toast-store";
import { ToastRow } from "./toast-row";
import s from "./toast.module.scss";

/** The only component subscribed to the toast store. */
export function Toaster({ store }: { store: ToastStore }) {
  const toasts = useSyncExternalStore(store.subscribe, store.getSnapshot);
  return (
    <div
      className={s.toaster}
      role="region"
      aria-label="Notifications"
      popover="manual"
    >
      {toasts.map((t) => (
        <ToastRow key={t.id} item={t} store={store} />
      ))}
    </div>
  );
}
