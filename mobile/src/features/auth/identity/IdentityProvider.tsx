/**
 * Identity context. Responsibility: give screens the platform's Google sign-in (Firebase /
 * native in the app, a fake in tests). Must never: create a second sign-in per screen.
 */
import React, { createContext, useContext, useState } from "react";
import { Platform } from "react-native";
import { config } from "../../../lib/config";
import { createIdentity, type IdentitySignIn } from "./identity";

const Ctx = createContext<IdentitySignIn | null>(null);

/** The app's Google sign-in, from config.identity and Platform.OS. */
export const defaultIdentity = (): IdentitySignIn =>
  createIdentity({ os: Platform.OS, config: config.identity });

/** Provides `identity` (default: the platform's Google sign-in, made once). */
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

/** The Google sign-in in use, or null outside an IdentityProvider. */
export const useIdentity = (): IdentitySignIn | null => useContext(Ctx);
