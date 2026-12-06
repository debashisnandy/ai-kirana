import { useId, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button/button";
import { Field } from "@/components/ui/field/field";
import { Input } from "@/components/ui/input/input";
import { Notice } from "@/components/ui/notice/notice";
import { Select } from "@/components/ui/select/select";
import { ApiError } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import { checkedZone, DEFAULT_TIMEZONE } from "@/lib/timezone";
import { useRegisterShop, type Registration } from "../api/google-sign-in";
import s from "./register-shop-form.module.scss";

/** Shop languages the backend accepts (contract RegisterShopInput.preferredLanguage). */
export const SHOP_LANGUAGES = [
  { code: "bn-IN", label: "বাংলা (Bengali)" },
  { code: "hi-IN", label: "हिन्दी (Hindi)" },
  { code: "en-IN", label: "English (India)" },
] as const;
const MAX_NAME = 80;

/** Error text for a name field: required, at most 80 characters (counted as the server does). */
function nameErrorKey(value: string): string {
  const v = value.trim();
  if (!v) return "register.required";
  return [...v].length > MAX_NAME ? "register.tooLong" : "";
}

/** Text for a failed registerShop. */
function registerError(e: unknown, t: (k: string) => string): string {
  if (e instanceof ApiError && e.code === "NETWORK") return t("login.network");
  if (e instanceof ApiError && e.code === "UNAUTHENTICATED")
    return t("register.expired");
  if (e instanceof ApiError && e.code === "BAD_USER_INPUT")
    return `${t("register.invalid")} ${errorMessage(e)}`;
  return `${t("register.failed")} ${errorMessage(e)}`;
}

/**
 * "Set up your shop" for a new Google account: shop name, owner name (prefilled from Google),
 * language and timezone → registerShop. Values are trimmed; nothing is sent while a field is
 * wrong. `onBack` returns to the login page (another Google account).
 */
export function RegisterShopForm({
  registration,
  onBack,
}: {
  registration: Registration;
  onBack: () => void;
}) {
  const { t, lang } = useLanguage();
  const [f, setF] = useState({
    shopName: "",
    ownerName: registration.displayName,
    preferredLanguage: SHOP_LANGUAGES.some((l) => l.code === lang)
      ? lang
      : "en-IN",
    timezone: DEFAULT_TIMEZONE,
  });
  const [checked, setChecked] = useState(false);
  const ids = { shop: useId(), owner: useId(), lang: useId(), tz: useId() };
  const { register, error, isPending } = useRegisterShop();
  const shopKey = checked ? nameErrorKey(f.shopName) : "";
  const ownerKey = checked ? nameErrorKey(f.ownerName) : "";
  const zone = checkedZone(f.timezone);
  const zoneError = checked && !zone ? t("settings.zoneUnknown") : "";

  function submit(e: FormEvent) {
    e.preventDefault();
    setChecked(true);
    // Take the owner to the first field that needs fixing.
    if (nameErrorKey(f.shopName))
      return document.getElementById(ids.shop)?.focus();
    if (nameErrorKey(f.ownerName))
      return document.getElementById(ids.owner)?.focus();
    if (!zone) return document.getElementById(ids.tz)?.focus();
    register(registration.idToken, {
      shopName: f.shopName.trim(),
      ownerName: f.ownerName.trim(),
      preferredLanguage: f.preferredLanguage,
      timezone: zone,
    });
  }

  return (
    <form onSubmit={submit} className={s.register} noValidate>
      <h2 className={s.register__heading}>{t("register.title")}</h2>
      <p className={s.register__sub}>
        {t("register.signedInAs", { email: registration.email })}
      </p>
      {error ? <Notice tone="error">{registerError(error, t)}</Notice> : null}
      <Field
        label={t("settings.shopName")}
        htmlFor={ids.shop}
        error={shopKey ? t(shopKey) : ""}
      >
        <Input
          id={ids.shop}
          value={f.shopName}
          invalid={!!shopKey}
          autoComplete="organization"
          autoFocus
          onChange={(e) => setF({ ...f, shopName: e.target.value })}
        />
      </Field>
      <Field
        label={t("settings.ownerName")}
        htmlFor={ids.owner}
        error={ownerKey ? t(ownerKey) : ""}
      >
        <Input
          id={ids.owner}
          value={f.ownerName}
          invalid={!!ownerKey}
          autoComplete="name"
          onChange={(e) => setF({ ...f, ownerName: e.target.value })}
        />
      </Field>
      <Field
        label={t("settings.language")}
        htmlFor={ids.lang}
        hint={t("settings.languageHint")}
      >
        <Select
          id={ids.lang}
          value={f.preferredLanguage}
          onChange={(e) => setF({ ...f, preferredLanguage: e.target.value })}
        >
          {SHOP_LANGUAGES.map((l) => (
            <option key={l.code} value={l.code}>
              {l.label}
            </option>
          ))}
        </Select>
      </Field>
      <Field
        label={t("settings.timezone")}
        htmlFor={ids.tz}
        error={zoneError}
        hint={t("settings.zoneHint")}
      >
        <Input
          id={ids.tz}
          value={f.timezone}
          invalid={!!zoneError}
          spellCheck={false}
          autoCapitalize="off"
          onChange={(e) => setF({ ...f, timezone: e.target.value })}
        />
      </Field>
      <Button type="submit" block loading={isPending}>
        {t("register.submit")}
      </Button>
      <Button type="button" variant="ghost" block onClick={onBack}>
        {t("register.back")}
      </Button>
    </form>
  );
}
