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

/** Login screen (§8.1). */
export default function Login(): React.JSX.Element {
  const { t, applyShopLanguage } = useLanguage();
  const { setShop } = useSession();
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = () => {
    if (!email.trim()) return setError(t("login.emailRequired"));
    if (!password) return setError(t("login.passwordRequired"));
    setError("");
    setBusy(true);
    api
      .login(email.trim(), password)
      .then(async (r) => {
        setShop(r.shop);
        // Shop language is only a default: a language the user already
        // chose (guide §8.1) must survive login.
        if (r.shop.preferredLanguage)
          await applyShopLanguage(r.shop.preferredLanguage);
        router.replace("/(shop)");
      })
      .catch((e: Error) => setError(e.message || t("login.wrong")))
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
        <Field label={t("login.email")} error={undefined}>
          <Input
            testID="login-email"
            value={email}
            onChangeText={setEmail}
            autoCapitalize="none"
            keyboardType="email-address"
            placeholder={t("login.email")}
          />
        </Field>
        <Field label={t("login.password")}>
          <Input
            testID="login-password"
            value={password}
            onChangeText={setPassword}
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
