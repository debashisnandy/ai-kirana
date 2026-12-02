import { dateStamp, longDate, useShopDate } from "@/lib/dates";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import s from "./date-stamp.module.scss";

/** Today's date in the shop's time zone, drawn as a rubber stamp. */
export function DateStamp() {
  const { shop } = useSession();
  const { lang } = useLanguage();
  const today = useShopDate(shop.timezone);
  return (
    <time dateTime={today.iso} className={s["date-stamp"]}>
      <span aria-hidden="true">{dateStamp(today)}</span>
      <span className={s["date-stamp__spoken"]}>{longDate(today, lang)}</span>
    </time>
  );
}
