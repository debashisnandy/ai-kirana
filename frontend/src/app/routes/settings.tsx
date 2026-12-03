import { useEffect, useId, useState, type FormEvent } from "react";
import { PageHeader } from "@/components/page-header/page-header";
import { Button } from "@/components/ui/button/button";
import { Field } from "@/components/ui/field/field";
import { Input } from "@/components/ui/input/input";
import { Notice } from "@/components/ui/notice/notice";
import { Select } from "@/components/ui/select/select";
import { useToast } from "@/components/ui/toast/toast-context";
import { useUpdateSettings } from "@/features/settings/api/update-settings";
import { errorMessage } from "@/lib/errors";
import { UI_LANGUAGES, useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import s from "./settings.module.scss";

/**
 * The zone as typed, trimmed, if Intl can use it; otherwise null. Every date in
 * the app is computed in it. Stray spaces from a phone keyboard are not an error.
 * It is not rewritten to a "canonical" name: ICU builds disagree on it
 * (Asia/Kolkata vs Asia/Calcutta).
 */
function checkedZone(zone: string): string | null {
  const trimmed = zone.trim();
  if (!trimmed) return null;
  try {
    new Intl.DateTimeFormat("en", { timeZone: trimmed });
    return trimmed;
  } catch {
    return null;
  }
}

export function SettingsRoute() {
  const { t, lang, setLang } = useLanguage();
  const toast = useToast();
  const { shop } = useSession();
  const [f, setF] = useState({ ...shop, preferredLanguage: lang });
  // The header's language picker changes the same setting: keep the form in step,
  // so Save never sends back a language the owner just moved away from.
  useEffect(() => {
    setF((old) =>
      old.preferredLanguage === lang
        ? old
        : { ...old, preferredLanguage: lang },
    );
  }, [lang]);
  const [checked, setChecked] = useState(false);
  const [saveError, setSaveError] = useState("");
  const ids = { name: useId(), owner: useId(), lang: useId(), tz: useId() };
  const { mutate, isPending } = useUpdateSettings({
    onSaved: () => toast.success(t("settings.saved")),
    // Inline, beside Save: a toast that stays until dismissed could cover it.
    onError: (e) =>
      setSaveError(`${t("settings.saveFailed")} ${errorMessage(e)}`),
  });
  const nameError = checked && !f.name.trim() ? t("settings.nameRequired") : "";
  const zone = checkedZone(f.timezone);
  const zoneError = checked && !zone ? t("settings.zoneUnknown") : "";
  function save(e: FormEvent) {
    e.preventDefault();
    setChecked(true);
    setSaveError("");
    // Take the owner to the first field that needs fixing.
    if (!f.name.trim()) return document.getElementById(ids.name)?.focus();
    if (!zone) return document.getElementById(ids.tz)?.focus();
    mutate({ ...f, name: f.name.trim(), timezone: zone });
  }
  return (
    <div className={s.settings}>
      <PageHeader title={t("settings.title")} sub={t("settings.sub")} />
      <form onSubmit={save} className={s.settings__form} noValidate>
        <fieldset className={s.settings__group}>
          <legend className={s.settings__legend}>
            {t("settings.shopGroup")}
          </legend>
          <Field
            label={t("settings.shopName")}
            htmlFor={ids.name}
            error={nameError}
          >
            <Input
              id={ids.name}
              value={f.name}
              invalid={!!nameError}
              autoComplete="organization"
              onChange={(e) => setF({ ...f, name: e.target.value })}
            />
          </Field>
          <Field label={t("settings.ownerName")} htmlFor={ids.owner}>
            <Input
              id={ids.owner}
              value={f.ownerName}
              autoComplete="name"
              onChange={(e) => setF({ ...f, ownerName: e.target.value })}
            />
          </Field>
        </fieldset>
        <fieldset className={s.settings__group}>
          <legend className={s.settings__legend}>
            {t("settings.localeGroup")}
          </legend>
          <Field
            label={t("settings.language")}
            htmlFor={ids.lang}
            hint={t("settings.languageHint")}
          >
            <Select
              id={ids.lang}
              value={f.preferredLanguage}
              onChange={(e) => {
                setF({ ...f, preferredLanguage: e.target.value });
                setLang(e.target.value);
              }}
            >
              {UI_LANGUAGES.map((l) => (
                <option key={l.code} value={l.code}>
                  {l.label}
                </option>
              ))}
              <option value="unknown">{t("settings.autoDetectOption")}</option>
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
          <p className={s.settings__note}>
            {t("settings.nightly", { tz: f.timezone })}
          </p>
        </fieldset>
        {saveError ? <Notice tone="error">{saveError}</Notice> : null}
        <div className={s.settings__actions}>
          <Button type="submit" icon="check" loading={isPending}>
            {t("settings.save")}
          </Button>
        </div>
      </form>
    </div>
  );
}
