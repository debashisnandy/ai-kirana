/**
 * Identity context for Identity Platform sign-in, shared by the app's screens.
 */
import React, { createContext, useContext, useState } from "react";
import { Platform } from "react-native";
import { config } from "../../../lib/config";
import { createIdentity, type IdentitySignIn } from "./identity";

const Ctx = createContext<IdentitySignIn | null>(null);

/** The app's sign-in provider, from config.identity and Platform.OS. */
export const defaultIdentity = (): IdentitySignIn =>
  createIdentity({ os: Platform.OS, config: config.identity });

/** Provides `identity` (default: the platform's provider, made once). */
export function IdentityProvider({
  identity,
  children,
}: {
  identity?: IdentitySignIn;
  children: React.ReactNode;
}): React.JSX.Element {
  const [value] = useState(() => identity ?? defaultIdentity());
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

/** The sign-in provider in use, or null outside an IdentityProvider. */
export const useIdentity = (): IdentitySignIn | null => useContext(Ctx);
