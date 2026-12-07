import { useId } from "react";
import { Link } from "@/components/link/link";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { useLanguage } from "@/lib/i18n";
import type { DemandSignal } from "@/lib/types";
import s from "./dashboard-cards.module.scss";

/** Items customers asked for that the shop did not have, most asked first. */
export function RestockCard({ items }: { items: DemandSignal[] }) {
  const { t } = useLanguage();
  const titleId = useId();
  // One line per item: the board can hold one signal per recording session.
  const open = Object.values(
    items
      .filter((i) => i.status !== "FULFILLED" && i.status !== "DISMISSED")
      .reduce<Record<string, DemandSignal>>((byName, i) => {
        const key = i.itemName.trim().toLowerCase();
        const seen = byName[key];
        byName[key] = seen ? { ...seen, count: seen.count + i.count } : i;
        return byName;
      }, {}),
  ).sort((a, b) => b.count - a.count);
  return (
    <section className={s["dash-card"]} aria-labelledby={titleId}>
      <div className={s["dash-card__head"]}>
        <h2 id={titleId} className={s["dash-card__title"]}>
          {t("dash.toRestock")}
        </h2>
        <Link to="/dashboard/demand" className={s["dash-card__link"]}>
          {t("dash.viewDemand")}
        </Link>
      </div>
      {open.length === 0 ? (
        <EmptyState icon="demand" title={t("dash.noDemand")} />
      ) : (
        <ul className={s["restock-list"]}>
          {open.map((item) => (
            <li key={item.id} className={s["restock-list__item"]}>
              <span className={s["restock-list__name"]}>{item.itemName}</span>
              <span className={s["restock-list__count"]} aria-hidden="true">
                {item.count}×
              </span>
              <span className={s["visually-hidden"]}>
                {item.count === 1
                  ? t("dash.askedOnce")
                  : t("dash.asked", { count: item.count })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
