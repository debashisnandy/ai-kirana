import { useId } from "react";
import { Card } from "@/components/ui/card/card";
import { useLanguage } from "@/lib/i18n";
import { useReveal } from "../hooks/use-reveal";
import shared from "./landing-shared.module.scss";
import s from "./problem.module.scss";

const PROBLEMS = [
  { key: "credit", tone: "danger" },
  { key: "demand", tone: "review" },
  { key: "feedback", tone: "info" },
] as const;

/** Section 3: three ways a busy shop counter loses money. */
export function Problem() {
  const { t } = useLanguage();
  const titleId = useId();
  const { ref, animate, visible } = useReveal<HTMLElement>();

  return (
    <section
      ref={ref}
      aria-labelledby={titleId}
      className={animate ? `${s.problem} ${shared.reveal}` : s.problem}
      data-visible={animate ? (visible ? "true" : "false") : undefined}
    >
      <h2 id={titleId} className={s.problem__title}>
        {t("landing.problem.title")}
      </h2>
      <ul role="list" className={s.problem__grid}>
        {PROBLEMS.map((item) => (
          <li key={item.key} className={s.problem__item}>
            <Card className={s.problem__card}>
              <div className={s.problem__bar} data-tone={item.tone} />
              <div className={s.problem__content}>
                <h3 className={s.problem__cardTitle}>
                  {t(`landing.problem.${item.key}.title`)}
                </h3>
                <p className={s.problem__cardBody}>
                  {t(`landing.problem.${item.key}.body`)}
                </p>
              </div>
            </Card>
          </li>
        ))}
      </ul>
    </section>
  );
}
