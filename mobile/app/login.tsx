/**
 * Login route (guide §8.1). Responsibility: compose the login card on the
 * red binding. Must never: fake a login or store a token the server did
 * not return.
 */
import { useRouter } from "expo-router";
import React, { useState } from "react";
import { ScrollView, Text, View } from "react-native";
import { DECORATIVE } from "../src/design/decorative";
import { font } from "../src/design/fonts";
import { hardShadow } from "../src/design/shadow";
import { border, color, fs, radius, space } from "../src/design/tokens";
import { LanguageSelect } from "../src/components/language-select/LanguageSelect";
import { Button } from "../src/components/ui/Button";
import { Field, Input } from "../src/components/ui/Field";
import { Notice } from "../src/components/ui/Notice";
import { Waveform } from "../src/components/ui/Waveform";
import { useSession } from "../src/features/auth/session";
import { api } from "../src/lib/client";
import { useLanguage } from "../src/lib/i18n";
import { asyncStorage, createShopStore } from "../src/lib/storage";

const shopStore = createShopStore(asyncStorage);

/** Login screen (§8.1). */
export default function Login(): React.JSX.Element {
  const { t, applyShopLanguage } = useLanguage();
  const { setShop } = useSession();
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [emailError, setEmailError] = useState("");
  const [passwordError, setPasswordError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = () => {
    if (!email.trim()) {
      setError(t("login.emailRequired"));
      setEmailError(t("login.emailRequired"));
      return;
    }
    if (!password) {
      setError(t("login.passwordRequired"));
      setPasswordError(t("login.passwordRequired"));
      return;
    }
    setError("");
    setEmailError("");
    setPasswordError("");
    setBusy(true);
    api
      .login(email.trim(), password)
      .then(async (r) => {
        setShop(r.shop);
        // Persist the shop so a restart with a valid token restores it
        // (BUG-B3-8). Login already succeeded server-side, so a storage
        // failure must not be reported as a failed login.
        await shopStore.saveShop(r.shop).catch(() => undefined);
        // Shop language is only a default: a language the user already
        // chose (guide §8.1) must survive login.
        if (r.shop.preferredLanguage)
          await applyShopLanguage(r.shop.preferredLanguage);
        router.replace("/(shop)");
      })
      .catch((e: Error) => {
        const message = e.message || t("login.wrong");
        setError(message);
        setPasswordError(message);
      })
      .finally(() => setBusy(false));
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
        <Field label={t("login.email")} error={emailError || undefined}>
          <Input
            testID="login-email"
            value={email}
            invalid={!!emailError}
            onChangeText={(v) => {
              setEmail(v);
              setEmailError("");
            }}
            autoCapitalize="none"
            keyboardType="email-address"
            placeholder={t("login.email")}
          />
        </Field>
        <Field label={t("login.password")} error={passwordError || undefined}>
          <Input
            testID="login-password"
            value={password}
            invalid={!!passwordError}
            onChangeText={(v) => {
              setPassword(v);
              setPasswordError("");
            }}
            secureTextEntry
            placeholder={t("login.password")}
          />
        </Field>
        <Button
          label={busy ? t("login.loggingIn") : t("login.button")}
          loading={busy}
          block
          onPress={submit}
          testID="login-submit"
        />
      </View>
    </ScrollView>
  );
}
