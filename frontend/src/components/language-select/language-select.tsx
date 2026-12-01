import { UI_LANGUAGES, useLanguage } from "@/lib/i18n";

export function LanguageSelect() {
  const { lang, setLang, t } = useLanguage();
  return (
    <label style={{ display: "block", fontWeight: 700, fontSize: 13 }}>
      {t("nav.language")}
      <select
        className="input"
        value={lang}
        onChange={(e) => setLang(e.target.value)}
      >
        {UI_LANGUAGES.map((l) => (
          <option key={l.code} value={l.code}>
            {l.label}
          </option>
        ))}
        <option value="unknown">Auto-detect (unknown)</option>
      </select>
    </label>
  );
}
