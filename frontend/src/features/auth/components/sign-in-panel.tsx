import { useRef, useState, type FormEvent } from "react";
import { GoogleButton } from "@/components/google-button/google-button";
import { Button } from "@/components/ui/button/button";
import { Field } from "@/components/ui/field/field";
import { Input } from "@/components/ui/input/input";
import { Notice } from "@/components/ui/notice/notice";
import { Waveform } from "@/components/ui/waveform/waveform";
import { ApiError } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { IdentityError } from "@/lib/identity/identity";
import { useIdentity } from "@/lib/identity/identity-context";
import { useSessionActions } from "@/lib/session/session-context";
import { useGoogleSignIn, type Registration } from "../api/google-sign-in";
import { signInWithPassword } from "../api/password-sign-in";
import s from "./sign-in-panel.module.scss";

/** i18n key for a failed "Continue with Google", or "" when nothing should be shown. */
export function signInErrorKey(e: unknown): string {
  if (e instanceof IdentityError)
    return {
      CANCELLED: "",
      POPUP_BLOCKED: "login.popupBlocked",
      NOT_CONFIGURED: "login.notConfigured",
      NETWORK: "login.network",
      INVALID_CREDENTIALS: "login.failed",
      FAILED: "login.failed",
    }[e.code];
  if (e instanceof ApiError && e.code === "NETWORK") return "login.network";
  if (e instanceof ApiError && e.code === "UNAUTHENTICATED")
    return "login.refused";
  return e ? "login.failed" : "";
}

function passwordErrorKey(error: unknown): string {
  if (error instanceof IdentityError) {
    if (error.code === "INVALID_CREDENTIALS") return "login.invalidCredentials";
    if (error.code === "NOT_CONFIGURED") return "login.emailNotConfigured";
    if (error.code === "NETWORK") return "login.network";
  }
  if (error instanceof ApiError) {
    if (error.code === "NETWORK") return "login.network";
    if (error.code === "UNAUTHENTICATED" || error.code === "FORBIDDEN")
      return "login.emailRefused";
  }
  return "login.failed";
}

export function SignInPanel({
  onNeedsRegistration,
}: {
  onNeedsRegistration: (registration: Registration) => void;
}) {
  const { t } = useLanguage();
  const identity = useIdentity();
  const session = useSessionActions();
  const google = useGoogleSignIn(onNeedsRegistration);
  const [passwordError, setPasswordError] = useState("");
  const [passwordPending, setPasswordPending] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const passwordInFlight = useRef(false);
  const googleError = signInErrorKey(google.error);

  async function submitPassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (passwordInFlight.current || google.isRunning()) return;

    const form = new FormData(event.currentTarget);
    passwordInFlight.current = true;
    setPasswordPending(true);
    setPasswordError("");
    google.reset();
    try {
      const { token, shop } = await signInWithPassword(
        identity,
        String(form.get("email")).trim(),
        String(form.get("password")),
      );
      session.login(token, shop);
    } catch (error) {
      setPasswordError(passwordErrorKey(error));
    } finally {
      passwordInFlight.current = false;
      setPasswordPending(false);
    }
  }

  return (
    <>
      <p className={s["sign-in__sub"]}>{t("login.subtitle")}</p>
      {/* Static: on this page the microphone is off (§6.3). */}
      <Waveform bars={28} />
      {googleError ? <Notice tone="error">{t(googleError)}</Notice> : null}
      <GoogleButton
        loading={google.isPending}
        disabled={passwordPending}
        aria-disabled={google.isPending || passwordPending || undefined}
        onClick={() => {
          if (passwordInFlight.current) return;
          setPasswordError("");
          google.start();
        }}
        autoFocus
      >
        {t("login.google")}
      </GoogleButton>
      <p className={s["sign-in__note"]}>{t("login.newShopNote")}</p>
      <form
        className={s["sign-in__form"]}
        aria-label={t("login.emailSignIn")}
        method="post"
        onSubmit={submitPassword}
        onInput={() => setPasswordError("")}
      >
        <Field label={t("login.email")} htmlFor="sign-in-email">
          <Input
            id="sign-in-email"
            name="email"
            type="email"
            autoComplete="username"
            autoCorrect="off"
            spellCheck={false}
            enterKeyHint="next"
            required
          />
        </Field>
        <Field label={t("login.password")} htmlFor="sign-in-password">
          <Input
            id="sign-in-password"
            name="password"
            type={showPassword ? "text" : "password"}
            autoComplete="current-password"
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
            enterKeyHint="done"
            required
          />
        </Field>
        <div className={s["sign-in__password-actions"]}>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-pressed={showPassword}
            aria-controls="sign-in-password"
            onClick={() => setShowPassword((visible) => !visible)}
          >
            {t("login.showPassword")}
          </Button>
        </div>
        {passwordError ? (
          <Notice tone="error">{t(passwordError)}</Notice>
        ) : null}
        <Button
          type="submit"
          aria-label={t("login.emailSignIn")}
          loading={passwordPending}
          disabled={google.isPending}
        >
          {t("login.emailSignIn")}
        </Button>
      </form>
    </>
  );
}
