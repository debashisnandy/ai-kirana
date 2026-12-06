/**
 * Login route (guide §8.1, execution-plan v3 §3.5). Responsibility: the
 * only way in is "Continue with Google"; a Google account without a shop
 * gets "Set up your shop" here, then lands in its new shop.
 * Must never: show a password form or a default account, fake a login, or
 * store a token the server did not return.
 */
import { useRouter } from "expo-router";
import React, { useState } from "react";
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
import {
  RegisterShopForm,
  type Registration,
} from "../src/features/auth/RegisterShopForm";
import { useSession } from "../src/features/auth/session";
import { signInErrorKey } from "../src/features/auth/signInErrors";
import type { LoginResult } from "../src/lib/api";
import { api } from "../src/lib/client";
import { useLanguage } from "../src/lib/i18n";
import { asyncStorage, createShopStore } from "../src/lib/storage";

const shopStore = createShopStore(asyncStorage);

/** Login screen (§8.1): Continue with Google, then Set up your shop if new. */
export default function Login(): React.JSX.Element {
  const { t, applyShopLanguage } = useLanguage();
  const { setShop } = useSession();
  const identity = useIdentity();
  const router = useRouter();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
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
    if (busy) return;
    if (!identity) return setError(t("login.notConfigured"));
    setError("");
    setBusy(true);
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
      if (!(e instanceof IdentityError)) void identity.signOut();
      const key = signInErrorKey(e);
      // A cancelled sign-in (key "") shows nothing.
      setError(key ? t(key) : "");
    } finally {
      setBusy(false);
    }
  };

  return (
    <ScrollView
      style={{ flex: 1, backgroundColor: color.binding }}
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
            <GoogleButton
              testID="login-google"
              label={t("login.google")}
              loading={busy}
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
