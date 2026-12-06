import { createContext, useContext } from "react";
import type { IdentitySignIn } from "./identity";

/** The identity service in use (Firebase in the app, a fake in tests). */
export const IdentityContext = createContext<IdentitySignIn | null>(null);

export function useIdentity(): IdentitySignIn {
  const value = useContext(IdentityContext);
  if (!value)
    throw new Error("useIdentity needs an <IdentityContext.Provider>");
  return value;
}
