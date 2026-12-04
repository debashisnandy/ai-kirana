import { Stat, type StatTone } from "@/components/ui/stat/stat";
import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import s from "./dashboard-cards.module.scss";

type Props = {
  given: number;
  recovered: number;
  openDues: number;
  review: number;
};

/** The day's four key figures, each on its own sticker colour. */
export function KpiRow({ given, recovered, openDues, review }: Props) {
  const { t } = useLanguage();
  const tiles: [StatTone, string, string, string][] = [
    ["highlight", t("dash.khataGiven"), formatINR(given), t("dash.subToday")],
    ["ok", t("dash.recovered"), formatINR(recovered), t("dash.subToday")],
    ["info", t("dash.openDues"), String(openDues), t("dash.subCustomers")],
    ["attention", t("dash.needsReview"), String(review), t("dash.subCheck")],
  ];
  return (
    // A list, so screen readers hear four separate figures.
    <div className={s.kpi}>
      <ul className={s["kpi-row"]}>
        {tiles.map(([tone, label, value, sub]) => (
          <li key={tone} className={s["kpi-row__item"]}>
            <Stat tone={tone} label={label} value={value} sub={sub} />
          </li>
        ))}
      </ul>
    </div>
  );
}
