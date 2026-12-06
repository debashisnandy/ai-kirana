import { useId } from "react";
import { useQuery } from "@tanstack/react-query";
import { Notice } from "@/components/ui/notice/notice";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import type { RecordingHour } from "@/lib/types";
import s from "./busy-hours.module.scss";

interface HeatmapRow {
  dayOfWeek: number;
  hour: number;
  item: string;
  requests: number;
  refused: number;
}

const DAYS = [1, 2, 3, 4, 5, 6, 0];
const HOURS = Array.from({ length: 24 }, (_, hour) => hour);

function lastSevenShopDates(date: string) {
  const [year, month, day] = date.split("-").map(Number);
  const first = new Date(0);
  first.setUTCFullYear(year, month - 1, day - 6);
  return {
    from: first.toISOString().slice(0, 10),
    to: date,
  };
}

export function BusyHours({
  date,
  recordingHours,
}: {
  date: string;
  recordingHours?: RecordingHour[];
}) {
  const { t, lang } = useLanguage();
  const { shop } = useSession();
  const title = useId();
  const { from, to } = lastSevenShopDates(date);
  const { data, error, isPending } = useQuery({
    queryKey: ["heatmap", shop.id, from, to],
    queryFn: async () =>
      (
        await gql<{ heatmap: HeatmapRow[] }>(OPS.heatmap, {
          shopId: shop.id,
          from,
          to,
        })
      ).heatmap,
  });
  const counts = new Map(
    recordingHours?.map(({ dayOfWeek, hour, count }) => [
      dayOfWeek * 24 + hour,
      count,
    ]),
  );
  const refused = new Map<string, number>();
  for (const row of data ?? []) {
    if (recordingHours === undefined) {
      const key = row.dayOfWeek * 24 + row.hour;
      counts.set(key, (counts.get(key) ?? 0) + row.requests);
    }
    refused.set(row.item, (refused.get(row.item) ?? 0) + row.refused);
  }
  const top = [...refused.entries()]
    .filter(([, total]) => total > 0)
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))[0];
  const peak = Math.max(1, ...counts.values());
  const weekday = new Intl.DateTimeFormat(lang, {
    weekday: "short",
    timeZone: "UTC",
  });
  const hourText = new Intl.DateTimeFormat(lang, {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZone: "UTC",
  });
  const number = new Intl.NumberFormat(lang);
  return (
    <section className={s["busy-hours"]} aria-labelledby={title}>
      <h2 id={title}>{t("reports.busyHours")}</h2>
      {error ? (
        <Notice tone="warning">{t("reports.heatmapFailed")}</Notice>
      ) : null}
      {isPending ? <Skeleton rows={2} label={t("reports.busyHours")} /> : null}
      {data?.length === 0 && counts.size === 0 ? (
        <p>{t("reports.heatmapEmpty")}</p>
      ) : null}
      {counts.size ? (
        <>
          <div
            className={s["busy-hours__scroll"]}
            tabIndex={0}
            role="region"
            aria-labelledby={title}
          >
            <table
              className={s["busy-hours__table"]}
              aria-label={t("reports.busyHours")}
            >
              <thead>
                <tr>
                  <th scope="col">{t("transcripts.date")}</th>
                  {HOURS.map((hour) => (
                    <th scope="col" key={hour}>
                      {hourText.format(Date.UTC(2024, 0, 7, hour))}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {DAYS.map((day) => (
                  <tr key={day}>
                    <th scope="row">
                      {weekday.format(Date.UTC(2024, 0, 7 + day))}
                    </th>
                    {HOURS.map((hour) => {
                      const count = counts.get(day * 24 + hour) ?? 0;
                      return (
                        <td
                          key={hour}
                          data-level={Math.ceil((4 * count) / peak)}
                        >
                          {number.format(count)}
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      ) : null}
      {top ? (
        <p>
          {t("reports.unmet", {
            item: top[0],
            count: number.format(top[1]),
          })}
        </p>
      ) : null}
    </section>
  );
}
