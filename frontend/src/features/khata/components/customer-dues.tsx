import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import s from "./customer-dues.module.scss";

/** Who owes what, most first. A customer at or below zero is settled. */
export function CustomerDues({ dues }: { dues: Record<string, number> }) {
  const { t } = useLanguage();
  const list = Object.entries(dues).sort(([, a], [, b]) => b - a);
  if (list.length === 0)
    return <p className={s["customer-dues__none"]}>{t("khata.noDues")}</p>;
  return (
    <ul className={s["customer-dues"]}>
      {list.map(([name, due]) => (
        <li key={name} className={s["customer-dues__card"]}>
          <span className={s["customer-dues__name"]}>{name}</span>
          {due > 0 ? (
            <span className={s["customer-dues__amount"]}>
              {formatINR(due)}{" "}
              <span className={s["customer-dues__suffix"]}>
                {t("khata.dueSuffix")}
              </span>
            </span>
          ) : (
            <span className={s["customer-dues__settled"]}>
              {t("khata.settled")}
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}
