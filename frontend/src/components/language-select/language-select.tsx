import { useId } from "react";
import { Select } from "@/components/ui/select/select";
import { UI_LANGUAGES, useLanguage } from "@/lib/i18n";
import s from "./language-select.module.scss";

type Props = {
  /**
   * `field`: the legacy labelled control (login, until Phase 5).
   * `compact`: the app-shell header control; the label is for screen readers only.
   */
  variant?: "field" | "compact";
};

export function LanguageSelect({ variant = "field" }: Props) {
  const { lang, setLang, t } = useLanguage();
  const id = useId();
  const options = (
    <>
      {UI_LANGUAGES.map((l) => (
        <option key={l.code} value={l.code}>
          {l.label}
        </option>
      ))}
      <option value="unknown">Auto-detect (unknown)</option>
    </>
  );
  if (variant === "compact")
    return (
      <span className={s["language-select"]}>
        <label htmlFor={id} className={s["language-select__label"]}>
          {t("nav.language")}
        </label>
        <Select id={id} value={lang} onChange={(e) => setLang(e.target.value)}>
          {options}
        </Select>
      </span>
    );
  return (
    <label style={{ display: "block", fontWeight: 700, fontSize: 13 }}>
      {t("nav.language")}
      <select
        className="input"
        value={lang}
        onChange={(e) => setLang(e.target.value)}
      >
        {options}
      </select>
    </label>
  );
}
