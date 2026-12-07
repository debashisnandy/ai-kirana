import { useId } from "react";
import { Link } from "@/components/link/link";
import { useLanguage } from "@/lib/i18n";
import { MOBILE_APP_URL } from "../constants";
import { useReveal } from "../hooks/use-reveal";
import shared from "./landing-shared.module.scss";
import s from "./try-on-phone.module.scss";

/** Section 8: always-visible mobile counter explanation, demo note and QR code. */
export function TryOnPhone() {
  const { t } = useLanguage();
  const titleId = useId();
  const { ref, animate, visible } = useReveal<HTMLElement>();

  return (
    <section
      id="try"
      ref={ref}
      aria-labelledby={titleId}
      className={animate ? `${s.try} ${shared.reveal}` : s.try}
      data-visible={animate ? (visible ? "true" : "false") : undefined}
    >
      <div className={s.try__card}>
        <div className={s.try__copy}>
          <h2 id={titleId} className={s.try__title}>
            {t("landing.try.title")}
          </h2>
          <p className={s.try__body}>{t("landing.try.body")}</p>
          <p className={s.try__note}>{t("landing.try.noInstall")}</p>
          <p className={s.try__demo}>{t("landing.try.demo")}</p>
          <div className={s.try__actions}>
            <a href={MOBILE_APP_URL} className={shared.cta}>
              {t("landing.try.mobileCta")}
            </a>
            <Link to="/auth" className={shared.cta} data-variant="secondary">
              {t("landing.try.dashboardCta")}
            </Link>
          </div>
        </div>
        <figure className={s.try__qr}>
          <img
            src="/qr-m-galla-ai-in.svg"
            alt={t("landing.try.qr")}
            width={160}
            height={160}
            loading="lazy"
            className={s.try__qrImg}
          />
          <figcaption className={s.try__qrCaption}>
            {t("landing.try.qr")}
          </figcaption>
        </figure>
      </div>
    </section>
  );
}
