import { useId } from "react";
import { Link } from "@/components/link/link";
import { useLanguage } from "@/lib/i18n";
import { useReveal } from "../hooks/use-reveal";
import shared from "./landing-shared.module.scss";
import s from "./final-cta.module.scss";

/** Section 9: final call to action band before the footer. */
export function FinalCta() {
  const { t } = useLanguage();
  const titleId = useId();
  const { ref, animate, visible } = useReveal<HTMLElement>();

  return (
    <section
      ref={ref}
      aria-labelledby={titleId}
      className={animate ? `${s.final} ${shared.reveal}` : s.final}
      data-visible={animate ? (visible ? "true" : "false") : undefined}
    >
      <div className={s.final__box}>
        <h2 id={titleId} className={s.final__title}>
          {t("landing.final.title")}
        </h2>
        <div className={s.final__action}>
          <Link to="/auth" className={shared.cta} data-on="binding">
            {t("landing.final.cta")}
          </Link>
        </div>
      </div>
    </section>
  );
}
