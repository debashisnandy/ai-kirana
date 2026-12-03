import { useId } from "react";
import { Select } from "@/components/ui/select/select";
import { UI_LANGUAGES, useLanguage } from "@/lib/i18n";
import s from "./language-select.module.scss";

/** The UI language picker (app header, login). Its label is for screen readers only. */
export function LanguageSelect() {
  const { lang, setLang, t } = useLanguage();
  const id = useId();
  return (
    <span className={s["language-select"]}>
      <label htmlFor={id} className={s["language-select__label"]}>
        {t("nav.language")}
      </label>
      <Select id={id} value={lang} onChange={(e) => setLang(e.target.value)}>
        {UI_LANGUAGES.map((l) => (
          <option key={l.code} value={l.code}>
            {l.label}
          </option>
        ))}
        <option value="unknown">{t("settings.autoDetectOption")}</option>
      </Select>
    </span>
  );
}
