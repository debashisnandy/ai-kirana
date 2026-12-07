import { useId } from "react";
import { useLanguage } from "@/lib/i18n";
import { useReveal } from "../hooks/use-reveal";
import shared from "./landing-shared.module.scss";
import s from "./steps.module.scss";

const STEPS = [
  { num: 1, key: "one" },
  { num: 2, key: "two" },
  { num: 3, key: "three" },
] as const;

/** Section 4: how Galla works in three numbered steps. */
export function Steps() {
  const { t } = useLanguage();
  const titleId = useId();
  const { ref, animate, visible } = useReveal<HTMLElement>();

  return (
    <section
      ref={ref}
      aria-labelledby={titleId}
      className={animate ? `${s.steps} ${shared.reveal}` : s.steps}
      data-visible={animate ? (visible ? "true" : "false") : undefined}
    >
      <h2 id={titleId} className={s.steps__title}>
        {t("landing.steps.title")}
      </h2>
      <ol role="list" className={s.steps__grid}>
        {STEPS.map((step) => (
          <li key={step.key} className={s.steps__card}>
            <span className={s.steps__num} aria-hidden="true">
              {step.num}
            </span>
            <h3 className={s.steps__cardTitle}>
              {t(`landing.steps.${step.key}.title`)}
            </h3>
            <p className={s.steps__cardBody}>
              {t(`landing.steps.${step.key}.body`)}
            </p>
          </li>
        ))}
      </ol>
    </section>
  );
}
