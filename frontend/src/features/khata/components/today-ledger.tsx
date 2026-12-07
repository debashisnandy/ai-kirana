import { showLocalExamples } from "@/lib/api-config";
import { useId } from "react";
import { ConfidenceSticker } from "@/components/confidence-sticker/confidence-sticker";
import { Link } from "@/components/link/link";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { Ledger } from "@/components/ui/ledger/ledger";
import { Notice } from "@/components/ui/notice/notice";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { DECORATIVE } from "@/design/decorative";
import { isoDateIn, shopTime, useShopDate } from "@/lib/dates";
import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import { MOCK_KHATA } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import type { KhataEntry } from "@/lib/types";
import { useLedger } from "../api/get-ledger";
import s from "./today-ledger.module.scss";

const itemsText = (e: KhataEntry) =>
  e.items
    .map((i) => (i.quantity ? `${i.name} ${i.quantity}` : i.name))
    .join(", ");

/**
 * Today's page of the khata book: entries made today in the shop's time zone,
 * oldest first, with the day's credit and payment totals. Demo entries appear
 * only when the ledger failed to load, and say so.
 */
export function TodayLedger() {
  const { t, lang } = useLanguage();
  const { shop } = useSession();
  const today = useShopDate(shop.timezone);
  const { data, error, isPending } = useLedger();
  const titleId = useId();
  const failed = !!error && !data;
  // An empty live ledger comes back flagged as demo (get-ledger.ts): show it empty.
  const rows =
    failed && showLocalExamples
      ? MOCK_KHATA
      : !data || data.isDemo
        ? []
        : data.rows
            .filter((e) => isoDateIn(e.createdAt, shop.timezone) === today.iso)
            .sort((a, b) => a.createdAt.localeCompare(b.createdAt));
  const sum = (type: KhataEntry["type"]) =>
    rows
      .filter((e) => e.type === type)
      .reduce((total, e) => total + (e.amount ?? 0), 0);
  return (
    <section className={s["today-ledger"]} aria-labelledby={titleId}>
      <div className={s["today-ledger__head"]}>
        <h2 id={titleId} className={s["today-ledger__title"]}>
          {t("dash.todayKhata")}
        </h2>
        {lang.startsWith("bn") ? null : (
          // Ornament beside a translated title; in Bengali it would repeat it.
          <span className={s["today-ledger__deco"]} aria-hidden="true">
            {DECORATIVE.todaysKhata}
          </span>
        )}
        <Link to="/dashboard/khata" className={s["today-ledger__link"]}>
          {t("dash.openKhata")}
        </Link>
      </div>
      {error ? (
        <div className={s["today-ledger__state"]}>
          <Notice tone="warning">
            {failed ? t("dash.khataLoadFailed") : t("dash.khataStale")}
          </Notice>
        </div>
      ) : null}
      {isPending ? (
        <div className={s["today-ledger__state"]}>
          <Skeleton rows={3} label={t("dash.todayKhata")} />
        </div>
      ) : rows.length === 0 ? (
        <div className={s["today-ledger__state"]}>
          <EmptyState icon="khata" title={t("dash.noKhataToday")} />
        </div>
      ) : (
        <>
          <Ledger label={t("dash.todayKhata")} variant="inset">
            <Ledger.Head margin={t("ledger.time")}>
              <div className={s["today-ledger__line"]}>
                <span>{t("ledger.customer")}</span>
                <span>{t("ledger.items")}</span>
                <span className={s["today-ledger__amount-head"]}>
                  {t("ledger.amount")}
                </span>
                <span>{t("ledger.sure")}</span>
              </div>
            </Ledger.Head>
            {rows.map((e) => (
              <Ledger.Row
                key={e.id}
                entryId={e.id}
                margin={shopTime(e.createdAt, shop.timezone, lang)}
              >
                <div className={s["today-ledger__line"]}>
                  <span className={s["today-ledger__who"]}>
                    {e.customerName}
                  </span>
                  <span className={s["today-ledger__what"]}>
                    {e.type === "PAYMENT" ? t("common.payment") : itemsText(e)}
                    {e.dueHint ? ` · ${t("common.due")}: ${e.dueHint}` : ""}
                  </span>
                  <span
                    className={s["today-ledger__amount"]}
                    data-type={e.type}
                  >
                    {e.type === "PAYMENT" ? "+" : ""}
                    {formatINR(e.amount)}
                  </span>
                  <span className={s["today-ledger__sure"]}>
                    <ConfidenceSticker c={e.confidence} />
                  </span>
                </div>
              </Ledger.Row>
            ))}
          </Ledger>
          <p className={s["today-ledger__total"]}>
            <span>
              {t("dash.creditTotal", { amount: formatINR(sum("CREDIT")) })}
            </span>
            <span data-type="PAYMENT">
              {t("dash.paidTotal", { amount: formatINR(sum("PAYMENT")) })}
            </span>
          </p>
        </>
      )}
    </section>
  );
}
