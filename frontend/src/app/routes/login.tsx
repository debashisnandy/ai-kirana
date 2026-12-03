import { useId, useState, type FormEvent } from "react";
import { LanguageSelect } from "@/components/language-select/language-select";
import { Button } from "@/components/ui/button/button";
import { Field } from "@/components/ui/field/field";
import { Input } from "@/components/ui/input/input";
import { Notice } from "@/components/ui/notice/notice";
import { Waveform } from "@/components/ui/waveform/waveform";
import { DECORATIVE } from "@/design/decorative";
import { useLogin } from "@/features/auth/api/login";
import { ApiError } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import s from "./login.module.scss";

export function LoginRoute() {
  const { t } = useLanguage();
  const { shop } = useSession();
  const [email, setEmail] = useState("owner@mondal.store");
  const [pw, setPw] = useState("demo1234");
  const [checked, setChecked] = useState(false);
  const { login, error, isPending: busy } = useLogin();
  const emailId = useId();
  const pwId = useId();
  const isNetworkError = error instanceof ApiError && error.code === "NETWORK";
  const err = error ? t(isNetworkError ? "login.network" : "login.wrong") : "";
  const emailError = checked && !email.trim() ? t("login.emailRequired") : "";
  const pwError = checked && !pw ? t("login.passwordRequired") : "";
  // The app's own messages, in the app's language (not the browser's bubbles).
  function submit(e: FormEvent) {
    e.preventDefault();
    setChecked(true);
    if (!email.trim()) return document.getElementById(emailId)?.focus();
    if (!pw) return document.getElementById(pwId)?.focus();
    login({ email: email.trim(), password: pw });
  }
  return (
    // The same red binding as the app, with the book's first page on it.
    <main className={s.login}>
      <form onSubmit={submit} className={s.login__card} noValidate>
        <div className={s.login__top}>
          <span className={s.login__deco} aria-hidden="true">
            {DECORATIVE.haalKhata}
          </span>
          <LanguageSelect />
        </div>
        <h1 className={s.login__title}>Voice Book Keeper</h1>
        <p className={s.login__sub}>
          <strong>{shop.name}</strong>
          <br />
          {t("login.subtitle")}
        </p>
        {/* Static: on this page the microphone is off (§6.3). */}
        <Waveform bars={28} />
        {err ? <Notice tone="error">{err}</Notice> : null}
        <Field label={t("login.email")} htmlFor={emailId} error={emailError}>
          <Input
            id={emailId}
            name="username"
            invalid={!!emailError}
            // After signing out, the page opens with focus here, not on <body>.
            autoFocus
            value={email}
            autoComplete="username"
            inputMode="email"
            autoCapitalize="off"
            spellCheck={false}
            required
            onChange={(e) => setEmail(e.target.value)}
          />
        </Field>
        <Field label={t("login.password")} htmlFor={pwId} error={pwError}>
          <Input
            id={pwId}
            name="password"
            invalid={!!pwError}
            type="password"
            value={pw}
            autoComplete="current-password"
            required
            onChange={(e) => setPw(e.target.value)}
          />
        </Field>
        <Button type="submit" block loading={busy}>
          {busy ? t("login.loggingIn") : t("login.button")}
        </Button>
      </form>
    </main>
  );
}
