import { useState, type FormEvent } from "react";
import { LanguageSelect } from "@/components/language-select/language-select";
import { useLogin } from "@/features/auth/api/login";
import { ApiError } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";

export function LoginRoute() {
  const { t } = useLanguage();
  const { shop } = useSession();
  const [email, setEmail] = useState("owner@mondal.store");
  const [pw, setPw] = useState("demo1234");
  const { login, error, isPending: busy } = useLogin();
  const isNetworkError = error instanceof ApiError && error.code === "NETWORK";
  const err = error ? t(isNetworkError ? "login.network" : "login.wrong") : "";
  function submit(e: FormEvent) {
    e.preventDefault();
    login({ email, password: pw });
  }
  return (
    <div
      style={{
        minHeight: "100vh",
        display: "grid",
        placeItems: "center",
        padding: 18,
      }}
    >
      <form
        onSubmit={submit}
        className="card card--raised"
        style={{ maxWidth: 420, width: "100%", textAlign: "center" }}
      >
        <div className="mic-orb mic-orb--lg" aria-hidden="true">
          🎙️
        </div>
        <div
          className="waveform waveform--live"
          style={{ justifyContent: "center", marginBottom: 8 }}
          aria-hidden="true"
        >
          {Array.from({ length: 24 }, (_, i) => (
            <span
              key={i}
              className="waveform__bar"
              style={{ animationDelay: `${(i % 7) * 90}ms` }}
            />
          ))}
        </div>
        <div style={{ margin: "10px auto", maxWidth: 240 }}>
          <LanguageSelect />
        </div>
        <h1>Voice Book Keeper</h1>
        <p style={{ color: "#9aa7b4" }}>
          {shop.name}
          <br />
          {t("login.subtitle")}
        </p>
        {err && (
          <p
            className="badge badge--red"
            style={{ display: "block", padding: 10 }}
          >
            {err}
          </p>
        )}
        <label style={{ textAlign: "left", display: "block", marginTop: 12 }}>
          {t("login.email")}
          <input
            className="input"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
          />
        </label>
        <label style={{ textAlign: "left", display: "block", marginTop: 10 }}>
          {t("login.password")}
          <input
            className="input"
            type="password"
            value={pw}
            onChange={(e) => setPw(e.target.value)}
            required
          />
        </label>
        <button
          className="btn"
          style={{ width: "100%", marginTop: 16 }}
          disabled={busy}
        >
          {busy ? t("login.loggingIn") : t("login.button")}
        </button>
      </form>
    </div>
  );
}
