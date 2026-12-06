/**
 * Login route. Google sign-in can set up a new shop. Password sign-in opens
 * an existing shop for a provisioned Identity Platform account.
 */
import { useRouter } from "expo-router";
import React, { useRef, useState } from "react";
import { ScrollView, Text, View } from "react-native";
import { DECORATIVE } from "../src/design/decorative";
import { font } from "../src/design/fonts";
import { hardShadow } from "../src/design/shadow";
import { border, color, fs, radius, space } from "../src/design/tokens";
import { LanguageSelect } from "../src/components/language-select/LanguageSelect";
import { GoogleButton } from "../src/components/ui/GoogleButton";
import { Notice } from "../src/components/ui/Notice";
import { Waveform } from "../src/components/ui/Waveform";
import { IdentityError } from "../src/features/auth/identity/identity";
import { useIdentity } from "../src/features/auth/identity/IdentityProvider";
import { PasswordSignInForm } from "../src/features/auth/PasswordSignInForm";
import {
  RegisterShopForm,
  type Registration,
} from "../src/features/auth/RegisterShopForm";
import { useSession } from "../src/features/auth/session";
import {
  passwordSignInErrorKey,
  signInErrorKey,
} from "../src/features/auth/signInErrors";
import type { LoginResult } from "../src/lib/api";
import { api } from "../src/lib/client";
import { useLanguage } from "../src/lib/i18n";
import { asyncStorage, createShopStore } from "../src/lib/storage";

const shopStore = createShopStore(asyncStorage);

/** Sign in with email and password or Google. */
export default function Login(): React.JSX.Element {
  const { t, applyShopLanguage } = useLanguage();
  const { setShop } = useSession();
  const identity = useIdentity();
  const router = useRouter();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState<"google" | "password" | null>(null);
  const signInPending = useRef(false);
  const [registration, setRegistration] = useState<Registration | null>(null);

  /** A session from the server: keep the shop (restart-safe) and open it. */
  const enter = async (r: LoginResult): Promise<void> => {
    setShop(r.shop);
    // Persist the shop so a restart with a valid token restores it
    // (BUG-B3-8). Sign-in already succeeded server-side, so a storage
    // failure must not be reported as a failed sign-in.
    await shopStore.saveShop(r.shop).catch(() => undefined);
    // Shop language is only a default: a language the user already
    // chose (guide §8.1) must survive sign-in.
    if (r.shop.preferredLanguage)
      await applyShopLanguage(r.shop.preferredLanguage);
    router.replace("/(shop)");
  };

  const continueWithGoogle = async (): Promise<void> => {
    if (signInPending.current) return;
    if (!identity) return setError(t("login.notConfigured"));
    signInPending.current = true;
    setError("");
    setBusy("google");
    try {
      const { idToken } = await identity.signIn();
      const r = await api.signInWithGoogle(idToken);
      if (r.status === "NEEDS_REGISTRATION")
        setRegistration({
          idToken,
          email: r.email,
          displayName: r.displayName ?? "",
        });
      else if (r.auth) await enter(r.auth);
    } catch (e) {
      // Google signed in but our server refused: end that Google session too.
      if (!(e instanceof IdentityError)) await identity.signOut();
      const key = signInErrorKey(e);
      // A cancelled sign-in (key "") shows nothing.
      setError(key ? t(key) : "");
    } finally {
      signInPending.current = false;
      setBusy(null);
    }
  };

  const signInWithPassword = async (
    email: string,
    password: string,
  ): Promise<void> => {
    if (signInPending.current) return;
    if (!identity) return setError(t("login.emailNotConfigured"));
    signInPending.current = true;
    setError("");
    setBusy("password");
    try {
      const { idToken } = await identity.signInWithPassword(email, password);
      await enter(await api.signInWithPassword(idToken));
    } catch (e) {
      await identity.signOut();
      setError(t(passwordSignInErrorKey(e)));
    } finally {
      signInPending.current = false;
      setBusy(null);
    }
  };

  return (
    <ScrollView
      style={{ flex: 1, backgroundColor: color.binding }}
      automaticallyAdjustKeyboardInsets
      keyboardShouldPersistTaps="handled"
      contentContainerStyle={{
        flexGrow: 1,
        justifyContent: "center",
        padding: space[4],
      }}
    >
      <View
        style={{
          alignSelf: "center",
          width: "100%",
          maxWidth: 420,
          backgroundColor: color.surfaceRaised,
          borderWidth: border.w,
          borderColor: color.border,
          borderRadius: radius.lg,
          padding: space[5],
          gap: space[4],
          ...hardShadow("lg"),
        }}
      >
        <View
          style={{
            flexDirection: "row",
            justifyContent: "space-between",
            alignItems: "center",
          }}
        >
          <Text
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
            style={{
              fontFamily: font("bangla", 400),
              fontSize: fs[20],
              color: color.credit,
            }}
          >
            {DECORATIVE.haalKhata}
          </Text>
          <LanguageSelect />
        </View>
        <Text
          style={{
            fontFamily: font("body", 800),
            fontSize: fs[32],
            letterSpacing: -0.64,
            color: color.text,
          }}
        >
          Voice Book Keeper
        </Text>
        {registration ? (
          <RegisterShopForm
            registration={registration}
            onDone={enter}
            onBack={() => {
              void identity?.signOut();
              setRegistration(null);
            }}
          />
        ) : (
          <>
            <Text
              style={{
                fontFamily: font("body", 500),
                fontSize: fs[14],
                color: color.textMuted,
              }}
            >
              {t("login.subtitle")}
            </Text>
            <Waveform bars={32} active={false} />
            {error ? <Notice tone="error">{error}</Notice> : null}
            <PasswordSignInForm
              loading={busy === "password"}
              disabled={busy === "google"}
              onSubmit={(email, password) =>
                void signInWithPassword(email, password)
              }
            />
            <GoogleButton
              testID="login-google"
              label={t("login.google")}
              loading={busy === "google"}
              disabled={busy === "password"}
              onPress={() => void continueWithGoogle()}
            />
            <Text
              style={{
                fontFamily: font("body", 500),
                fontSize: fs[13],
                color: color.textMuted,
                textAlign: "center",
              }}
            >
              {t("login.newShopNote")}
            </Text>
          </>
        )}
      </View>
    </ScrollView>
  );
}
