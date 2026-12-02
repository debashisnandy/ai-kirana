import { createContext, useContext } from "react";
import type { ShowToast } from "./toast-store";

export interface ToastApi {
  show: (t: ShowToast) => void;
  success: (message: string) => void;
  error: (message: string) => void;
  dismiss: (id: string) => void;
}

export const ToastApiContext = createContext<ToastApi | null>(null);

/** Stable toast actions: calling this never re-renders the caller. */
export function useToast(): ToastApi {
  const api = useContext(ToastApiContext);
  if (!api) throw new Error("useToast needs a <ToastProvider>");
  return api;
}
