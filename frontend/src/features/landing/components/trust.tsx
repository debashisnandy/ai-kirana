import { useId } from "react";
import { Icon } from "@/components/ui/icon/icon";
import { useLanguage } from "@/lib/i18n";
import { useReveal } from "../hooks/use-reveal";
import shared from "./landing-shared.module.scss";
import s from "./trust.module.scss";

const TRUST_KEYS = ["approve", "review", "private", "india"] as const;

/** Section 6: four control and privacy assurances with check icons. */
export function Trust() {
  const { t } = useLanguage();
  const titleId = useId();
  const { ref, animate, visible } = useReveal<HTMLElement>();

  return (
    <section
      ref={ref}
      aria-labelledby={titleId}
      className={animate ? `${s.trust} ${shared.reveal}` : s.trust}
      data-visible={animate ? (visible ? "true" : "false") : undefined}
    >
      <div className={s.trust__box}>
        <h2 id={titleId} className={s.trust__title}>
          {t("landing.trust.title")}
        </h2>
        <ul role="list" className={s.trust__list}>
          {TRUST_KEYS.map((key) => (
            <li key={key} className={s.trust__item}>
              <span className={s.trust__check}>
                <Icon name="check" size="sm" />
              </span>
              <span className={s.trust__text}>{t(`landing.trust.${key}`)}</span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
