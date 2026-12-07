import { useId } from "react";
import { Card } from "@/components/ui/card/card";
import { Icon, type IconName } from "@/components/ui/icon/icon";
import { useLanguage } from "@/lib/i18n";
import { useReveal } from "../hooks/use-reveal";
import shared from "./landing-shared.module.scss";
import s from "./benefits.module.scss";

const BENEFITS: readonly { key: string; icon: IconName }[] = [
  { key: "khata", icon: "khata" },
  { key: "restock", icon: "demand" },
  { key: "feedback", icon: "chat" },
  { key: "report", icon: "reports" },
  { key: "ask", icon: "spark" },
  { key: "proof", icon: "mic" },
];

/** Section 5: six concrete benefits, each paired with an existing Icon. */
export function Benefits() {
  const { t } = useLanguage();
  const titleId = useId();
  const { ref, animate, visible } = useReveal<HTMLElement>();

  return (
    <section
      ref={ref}
      aria-labelledby={titleId}
      className={animate ? `${s.benefits} ${shared.reveal}` : s.benefits}
      data-visible={animate ? (visible ? "true" : "false") : undefined}
    >
      <h2 id={titleId} className={s.benefits__title}>
        {t("landing.benefits.title")}
      </h2>
      <ul role="list" className={s.benefits__grid}>
        {BENEFITS.map((item) => (
          <li key={item.key} className={s.benefits__item}>
            <Card className={s.benefits__card}>
              <div className={s.benefits__iconWrap}>
                <Icon name={item.icon} size="md" />
              </div>
              <h3 className={s.benefits__cardTitle}>
                {t(`landing.benefits.${item.key}.title`)}
              </h3>
              <p className={s.benefits__cardBody}>
                {t(`landing.benefits.${item.key}.body`)}
              </p>
            </Card>
          </li>
        ))}
      </ul>
    </section>
  );
}
