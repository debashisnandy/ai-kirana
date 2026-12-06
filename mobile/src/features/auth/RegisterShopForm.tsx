/**
 * RegisterShopForm (execution-plan v3 §3.5, same rules as the dashboard). Responsibility:
 * "Set up your shop" for a Google account the backend does not know: shop name, owner name
 * (prefilled from Google), language (bn/hi/en) and timezone → api.registerShop.
 * Must never: send while a field is wrong, send untrimmed values, or store a session the
 * server did not return.
 */
import React, { useState } from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import { color, fs, space } from "../../design/tokens";
import { Button } from "../../components/ui/Button";
import { Field, Input } from "../../components/ui/Field";
import { Notice } from "../../components/ui/Notice";
import { SegmentedTabs } from "../../components/ui/SegmentedTabs";
import type { LoginResult } from "../../lib/api";
import { api } from "../../lib/client";
import { useLanguage } from "../../lib/i18n";
import { checkedZone, nameErrorKey, registerErrorKey } from "./signInErrors";

/** A Google account that has no shop yet (signInWithGoogle NEEDS_REGISTRATION). */
export interface Registration {
  idToken: string;
  email: string;
  displayName: string;
}

/** Shop languages the backend accepts (RegisterShopInput.preferredLanguage). */
export const SHOP_LANGUAGES = [
  { id: "bn-IN", label: "বাংলা" },
  { id: "hi-IN", label: "हिन्दी" },
  { id: "en-IN", label: "English" },
];
const DEFAULT_TIMEZONE = "Asia/Kolkata";

/** "Set up your shop"; `onDone` gets the new shop's session (token already stored). */
export function RegisterShopForm({
  registration,
  onDone,
  onBack,
}: {
  registration: Registration;
  onDone: (r: LoginResult) => void | Promise<void>;
  onBack: () => void;
}): React.JSX.Element {
  const { t, lang } = useLanguage();
  const [shopName, setShopName] = useState("");
  const [ownerName, setOwnerName] = useState(registration.displayName);
  const [language, setLanguage] = useState(
    SHOP_LANGUAGES.some((l) => l.id === lang) ? lang : "en-IN",
  );
  const [timezone, setTimezone] = useState(DEFAULT_TIMEZONE);
  const [checked, setChecked] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const shopKey = checked ? nameErrorKey(shopName) : "";
  const ownerKey = checked ? nameErrorKey(ownerName) : "";
  const zoneError =
    checked && !checkedZone(timezone) ? t("settings.zoneUnknown") : "";

  const submit = () => {
    if (busy) return;
    setChecked(true);
    const zone = checkedZone(timezone);
    if (nameErrorKey(shopName) || nameErrorKey(ownerName) || !zone) return;
    setError("");
    setBusy(true);
    api
      .registerShop(registration.idToken, {
        shopName: shopName.trim(),
        ownerName: ownerName.trim(),
        preferredLanguage: language,
        timezone: zone,
      })
      .then((r) => onDone(r))
      .catch((e: unknown) => {
        const { key, detail } = registerErrorKey(e);
        const extra = detail && e instanceof Error ? ` ${e.message}` : "";
        setError(`${t(key)}${extra}`);
      })
      .finally(() => setBusy(false));
  };

  return (
    <View style={{ gap: space[4] }}>
      <Text
        accessibilityRole="header"
        style={{
          fontFamily: font("body", 800),
          fontSize: fs[24],
          color: color.text,
        }}
      >
        {t("register.title")}
      </Text>
      <Text
        style={{
          fontFamily: font("body", 500),
          fontSize: fs[14],
          color: color.textMuted,
        }}
      >
        {t("register.signedInAs", { email: registration.email })}
      </Text>
      {error ? <Notice tone="error">{error}</Notice> : null}
      <Field
        label={t("settings.shopName")}
        error={shopKey ? t(shopKey) : undefined}
      >
        <Input
          testID="register-shop-name"
          value={shopName}
          invalid={!!shopKey}
          onChangeText={setShopName}
          autoFocus
        />
      </Field>
      <Field
        label={t("settings.ownerName")}
        error={ownerKey ? t(ownerKey) : undefined}
      >
        <Input
          testID="register-owner-name"
          value={ownerName}
          invalid={!!ownerKey}
          onChangeText={setOwnerName}
        />
      </Field>
      <Field label={t("settings.language")} hint={t("settings.languageHint")}>
        <SegmentedTabs
          testID="register-language"
          label={t("settings.language")}
          items={SHOP_LANGUAGES}
          value={language}
          onChange={setLanguage}
        />
      </Field>
      <Field
        label={t("settings.timezone")}
        error={zoneError || undefined}
        hint={t("settings.zoneHint")}
      >
        <Input
          testID="register-timezone"
          value={timezone}
          invalid={!!zoneError}
          autoCapitalize="none"
          autoCorrect={false}
          onChangeText={setTimezone}
        />
      </Field>
      <Button
        testID="register-submit"
        label={t("register.submit")}
        loading={busy}
        block
        onPress={submit}
      />
      <Button
        testID="register-back"
        variant="ghost"
        label={t("register.back")}
        block
        onPress={onBack}
      />
    </View>
  );
}
