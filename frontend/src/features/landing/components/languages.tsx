import { useId } from "react";
import { UI_LANGUAGES, useLanguage } from "@/lib/i18n";
import { useReveal } from "../hooks/use-reveal";
import shared from "./landing-shared.module.scss";
import s from "./languages.module.scss";

/** Section 7: all 12 supported UI languages shown in their own scripts with `lang`. */
export function Languages() {
  const { t } = useLanguage();
  const titleId = useId();
  const { ref, animate, visible } = useReveal<HTMLElement>();

  return (
    <section
      ref={ref}
      aria-labelledby={titleId}
      className={animate ? `${s.languages} ${shared.reveal}` : s.languages}
      data-visible={animate ? (visible ? "true" : "false") : undefined}
    >
      <div className={s.languages__head}>
        <h2 id={titleId} className={s.languages__title}>
          {t("landing.languages.title")}
        </h2>
        <p className={s.languages__body}>{t("landing.languages.body")}</p>
      </div>
      <ul role="list" className={s.languages__list}>
        {UI_LANGUAGES.map((item) => (
          <li key={item.code} lang={item.code} className={s.languages__chip}>
            {item.label}
          </li>
        ))}
      </ul>
    </section>
  );
}
