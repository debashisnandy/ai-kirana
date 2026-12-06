import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/page-header/page-header";
import { Input } from "@/components/ui/input/input";
import { Notice } from "@/components/ui/notice/notice";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import { todayISO } from "@/lib/types";
import s from "./transcripts.module.scss";

interface Line {
  id: string;
  text: string;
  label: "BUSINESS" | "NOT_BUSINESS" | "NOT_SURE";
  redacted: boolean;
  labeler: "decisions" | "fallback";
}

export function TranscriptsRoute() {
  const { t } = useLanguage();
  const { shop } = useSession();
  const [date, setDate] = useState(() => todayISO(shop.timezone));
  const query = useQuery({
    queryKey: ["transcripts", shop.id, date],
    queryFn: async () =>
      (
        await gql<{ transcripts: { id: string; lines: Line[] }[] }>(
          OPS.transcripts,
          { shopId: shop.id, date },
        )
      ).transcripts,
    enabled: !!date,
  });
  const sessions = query.data?.filter((session) => session.lines?.length) ?? [];
  return (
    <div className={s.transcripts}>
      <PageHeader title={t("nav.transcripts")} />
      <label>
        {t("transcripts.date")}{" "}
        <Input
          type="date"
          value={date}
          onChange={(event) => setDate(event.target.value)}
        />
      </label>
      {query.error ? (
        <Notice tone="warning">{t("transcripts.loadFailed")}</Notice>
      ) : null}
      {query.isLoading ? (
        <Skeleton rows={3} label={t("nav.transcripts")} />
      ) : null}
      {query.data && !sessions.length ? <p>{t("transcripts.empty")}</p> : null}
      {sessions.map((session) => (
        <ol
          key={session.id}
          className={s.transcripts__lines}
          aria-label={t("nav.transcripts")}
        >
          {session.lines.map((line) => {
            const removed = line.redacted || line.label === "NOT_BUSINESS";
            return (
              <li
                key={line.id}
                className={s.transcripts__line}
                data-removed={removed || undefined}
              >
                <small>
                  {line.id} · {t(`transcripts.${line.label}`)} ·{" "}
                  {t(`transcripts.${line.labeler}`)}
                </small>
                <p dir="auto">
                  {removed ? t("transcripts.removed") : line.text}
                </p>
              </li>
            );
          })}
        </ol>
      ))}
    </div>
  );
}
