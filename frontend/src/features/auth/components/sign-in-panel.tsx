import { GoogleButton } from "@/components/google-button/google-button";
import { Notice } from "@/components/ui/notice/notice";
import { Waveform } from "@/components/ui/waveform/waveform";
import { ApiError } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { IdentityError } from "@/lib/identity/identity";
import { useGoogleSignIn, type Registration } from "../api/google-sign-in";
import s from "./sign-in-panel.module.scss";

/** i18n key for a failed "Continue with Google", or "" when nothing should be shown. */
export function signInErrorKey(e: unknown): string {
  if (e instanceof IdentityError)
    return {
      CANCELLED: "",
      POPUP_BLOCKED: "login.popupBlocked",
      NOT_CONFIGURED: "login.notConfigured",
      NETWORK: "login.network",
      FAILED: "login.failed",
    }[e.code];
  if (e instanceof ApiError && e.code === "NETWORK") return "login.network";
  if (e instanceof ApiError && e.code === "UNAUTHENTICATED")
    return "login.refused";
  return e ? "login.failed" : "";
}

/** The login page's only action: "Continue with Google" (sign-in and sign-up). */
export function SignInPanel({
  onNeedsRegistration,
}: {
  onNeedsRegistration: (registration: Registration) => void;
}) {
  const { t } = useLanguage();
  const { start, error, isPending } = useGoogleSignIn(onNeedsRegistration);
  const errorKey = signInErrorKey(error);
  return (
    <>
      <p className={s["sign-in__sub"]}>{t("login.subtitle")}</p>
      {/* Static: on this page the microphone is off (§6.3). */}
      <Waveform bars={28} />
      {errorKey ? <Notice tone="error">{t(errorKey)}</Notice> : null}
      <GoogleButton loading={isPending} onClick={start} autoFocus>
        {t("login.google")}
      </GoogleButton>
      <p className={s["sign-in__note"]}>{t("login.newShopNote")}</p>
    </>
  );
}
