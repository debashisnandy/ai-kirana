import { useEffect, useRef } from "react";
import { afterExit } from "../motion";
import type { ToastItem, ToastStore } from "./toast-store";
import s from "./toast.module.scss";

export function ToastRow({
  item,
  store,
}: {
  item: ToastItem;
  store: ToastStore;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!item.closing || !ref.current) return;
    let live = true;
    void afterExit(ref.current).then(() => {
      if (live) store.remove(item.id);
    });
    return () => {
      live = false;
    };
  }, [item.closing, item.id, store]);
  return (
    <div
      ref={ref}
      className={s.toast}
      data-tone={item.tone}
      data-closing={item.closing || undefined}
      role={item.tone === "error" ? "alert" : "status"}
      aria-live={item.tone === "error" ? undefined : "polite"}
      onMouseEnter={() => store.pause(item.id)}
      onMouseLeave={() => store.resume(item.id)}
      onFocus={() => store.pause(item.id)}
      onBlur={() => store.resume(item.id)}
    >
      <span className={s.toast__message}>{item.message}</span>
      {item.action ? (
        <button
          type="button"
          className={s.toast__action}
          onClick={item.action.onClick}
        >
          {item.action.label}
        </button>
      ) : null}
      <button
        type="button"
        className={s.toast__close}
        aria-label="Dismiss"
        onClick={() => store.dismiss(item.id)}
      >
        ×
      </button>
    </div>
  );
}
