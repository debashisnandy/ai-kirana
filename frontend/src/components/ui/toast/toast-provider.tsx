import { useMemo, useRef, type ReactNode } from "react";
import { ToastApiContext, type ToastApi } from "./toast-context";
import { createToastStore } from "./toast-store";
import { Toaster } from "./toaster";

export function ToastProvider({ children }: { children: ReactNode }) {
  const storeRef = useRef<ReturnType<typeof createToastStore> | null>(null);
  if (!storeRef.current) storeRef.current = createToastStore();
  const store = storeRef.current;
  const api = useMemo<ToastApi>(
    () => ({
      show: (t) => {
        store.show(t);
      },
      success: (message) => {
        store.show({ tone: "success", message });
      },
      error: (message) => {
        store.show({ tone: "error", message });
      },
      dismiss: (id) => store.dismiss(id),
    }),
    [store],
  );
  return (
    <ToastApiContext.Provider value={api}>
      {children}
      <Toaster store={store} />
    </ToastApiContext.Provider>
  );
}
