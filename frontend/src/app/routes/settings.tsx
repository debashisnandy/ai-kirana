import { useState, type FormEvent } from "react";
import { PageHead } from "@/components/page-head/page-head";
import { useUpdateSettings } from "@/features/settings/api/update-settings";
import { errorMessage } from "@/lib/errors";
import { UI_LANGUAGES, useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";

export function SettingsRoute() {
  const { t, lang, setLang } = useLanguage();
  const { shop } = useSession();
  const [f, setF] = useState({ ...shop, preferredLanguage: lang });
  const [saved, setSaved] = useState("");
  const [err, setErr] = useState("");
  const { mutate } = useUpdateSettings({
    onSaved: () => setSaved(`✅ ${t("settings.saved")}`),
    onError: (e) => setErr(`${t("settings.saveFailed")} ${errorMessage(e)}`),
  });
  function save(e: FormEvent) {
    e.preventDefault();
    setSaved("");
    setErr("");
    mutate(f);
  }
  return (
    <div>
      <PageHead title={t("settings.title")} sub={t("settings.sub")} />
      {err && (
        <p
          className="badge badge--red"
          style={{ display: "block", padding: 10, marginBottom: 12 }}
        >
          ⚠ {err}
        </p>
      )}
      <form onSubmit={save} className="card">
        <label>
          {t("settings.shopName")}
          <input
            className="input"
            value={f.name}
            onChange={(e) => setF({ ...f, name: e.target.value })}
          />
        </label>
        <label>
          {t("settings.ownerName")}
          <input
            className="input"
            value={f.ownerName}
            onChange={(e) => setF({ ...f, ownerName: e.target.value })}
          />
        </label>
        <label>
          {t("settings.language")}
          <select
            className="input"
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
            <option value="unknown">
              Auto-detect {t("settings.autoDetect")}
            </option>
          </select>
        </label>
        <label>
          {t("settings.timezone")}
          <input
            className="input"
            value={f.timezone}
            onChange={(e) => setF({ ...f, timezone: e.target.value })}
          />
        </label>
        <p style={{ color: "#9aa7b4" }}>
          {t("settings.nightly", { tz: f.timezone })}
        </p>
        <button className="btn btn--green">{t("settings.save")}</button>
        {saved && (
          <p
            className="badge badge--green"
            style={{ display: "block", padding: 10, marginTop: 10 }}
          >
            {saved}
          </p>
        )}
      </form>
    </div>
  );
}
