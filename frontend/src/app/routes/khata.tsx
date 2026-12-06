import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Button } from "@/components/ui/button/button";
import { gql, OPS } from "@/lib/api";
import { useCallback, useEffect, useId, useRef } from "react";
import { PageHeader } from "@/components/page-header/page-header";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { Ledger } from "@/components/ui/ledger/ledger";
import { Notice } from "@/components/ui/notice/notice";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { CustomerDues } from "@/features/khata/components/customer-dues";
import { KhataConfirmDialog } from "@/features/khata/components/khata-confirm-dialog";
import { KhataLine } from "@/features/khata/components/khata-line";
import {
  useKhataLedger,
  type AskedAction,
} from "@/features/khata/hooks/use-khata-ledger";
import { shopDayMonth } from "@/lib/dates";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import type { KhataEntry } from "@/lib/types";
import s from "./khata.module.scss";

const rowDomId = (id: string) => `khata-row-${id}`;

export function KhataRoute() {
  const { t } = useLanguage();
  const { shop } = useSession();
  const k = useKhataLedger();
  const client = useQueryClient();
  const approve = useMutation({
    mutationFn: async () =>
      (
        await gql<{ approveAllClear: number }>(OPS.approveAllClear, {
          shopId: shop.id,
        })
      ).approveAllClear,
    onSuccess: () => client.invalidateQueries(),
  });
  const duesId = useId();
  const reviewId = useId();
  const entriesId = useId();
  const entriesHeading = useRef<HTMLHeadingElement>(null);
  const unsure = k.rows.filter((r) => r.needsReview);
  // Newest first: the owner looks for what just happened.
  const entries = k.rows
    .filter((r) => !r.needsReview)
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt));

  // Where focus goes once the server accepts an action, decided when it starts:
  // the button that was used is about to disappear (stamp, moved or removed row).
  const lists = useRef({ unsure, entries });
  lists.current = { unsure, entries };
  const landing = useRef(new Map<string, string | null>());
  const plan = useCallback((id: string, staysInPlace: boolean) => {
    const list = [lists.current.unsure, lists.current.entries].find((l) =>
      l.some((r) => r.id === id),
    );
    if (!list) return;
    const at = list.findIndex((r) => r.id === id);
    const neighbour = list[at + 1] ?? list[at - 1];
    landing.current.set(id, staysInPlace ? id : (neighbour?.id ?? null));
  }, []);
  const { ask: askAction, review } = k;
  const ask = useCallback(
    (action: AskedAction) => {
      plan(action.id, action.kind === "paid");
      askAction(action);
    },
    [plan, askAction],
  );
  const confirm = useCallback(
    (id: string) => {
      plan(id, false);
      review(id, true);
    },
    [plan, review],
  );
  // A failed Confirm gives focus back to its row (the busy button dropped it).
  useEffect(() => {
    if (k.failedConfirm)
      document.getElementById(rowDomId(k.failedConfirm.id))?.focus();
  }, [k.failedConfirm]);
  // A confirmed row with no neighbour is followed to All entries. It is a new
  // element there, so wait until the ledger shows it confirmed, then focus it.
  const following = useRef<string | null>(null);
  useEffect(() => {
    if (!k.settled) return;
    const { id, kind } = k.settled;
    const target = landing.current.get(id);
    landing.current.delete(id);
    if (target === undefined) return; // already handled
    if (!target && kind === "confirm") {
      following.current = id;
      return;
    }
    const row = target ? document.getElementById(rowDomId(target)) : null;
    (row ?? entriesHeading.current)?.focus();
  }, [k.settled]);
  useEffect(() => {
    const id = following.current;
    if (!id || k.rows.find((r) => r.id === id)?.needsReview !== false) return;
    following.current = null;
    (document.getElementById(rowDomId(id)) ?? entriesHeading.current)?.focus();
  }, [k.rows]);

  const line = (r: KhataEntry) => (
    <Ledger.Row
      key={r.id}
      id={rowDomId(r.id)}
      tabIndex={-1}
      entryId={r.id}
      margin={shopDayMonth(r.createdAt, shop.timezone)}
    >
      <KhataLine
        entry={r}
        justPaid={k.justPaid.has(r.id)}
        busy={k.busyIds.has(r.id)}
        readOnly={k.isDemo}
        onAsk={ask}
        onConfirm={confirm}
      />
    </Ledger.Row>
  );
  return (
    <div className={s.khata}>
      <PageHeader title={t("khata.title")} sub={t("khata.sub")} />
      {k.loadError ? (
        <Notice tone="warning">
          {k.loadError}
          {k.isDemo ? ` ${t("boards.demoNote")}` : ""}
        </Notice>
      ) : null}
      {k.isLoading ? (
        <Skeleton rows={4} label={t("khata.loading")} />
      ) : (
        <>
          <section className={s.khata__section} aria-labelledby={duesId}>
            <h2 id={duesId} className={s.khata__title}>
              {t("khata.duesTitle")}
            </h2>
            <CustomerDues dues={k.dues} />
          </section>
          {unsure.length > 0 ? (
            <section
              className={s.khata__section}
              data-tone="review"
              aria-labelledby={reviewId}
            >
              <h2 id={reviewId} className={s.khata__title}>
                {t("khata.reviewTitle")}{" "}
                <span className={s.khata__count}>{unsure.length}</span>
              </h2>
              <p className={s.khata__help}>{t("khata.reviewHelp")}</p>
              {!k.isDemo &&
              unsure.some((row) => row.reviewReasons?.length === 0) ? (
                <Button
                  size="sm"
                  loading={approve.isPending}
                  onClick={() => approve.mutate()}
                >
                  {t("review.approveAll")}
                </Button>
              ) : null}
              {approve.error ? (
                <Notice tone="warning">{t("review.saveFailed")}</Notice>
              ) : null}
              <Ledger label={t("khata.reviewTitle")}>{unsure.map(line)}</Ledger>
            </section>
          ) : null}
          <section className={s.khata__section} aria-labelledby={entriesId}>
            <h2
              id={entriesId}
              ref={entriesHeading}
              tabIndex={-1}
              className={s.khata__title}
            >
              {t("khata.entriesTitle")}
            </h2>
            {entries.length > 0 ? (
              <Ledger label={t("khata.entriesTitle")}>
                {entries.map(line)}
              </Ledger>
            ) : (
              <EmptyState icon="khata" title={t("khata.empty")} />
            )}
          </section>
        </>
      )}
      <KhataConfirmDialog
        asked={k.asked}
        row={k.askedRow}
        busy={k.isActing}
        onCancel={k.cancelAsk}
        onConfirm={k.confirmAsked}
      />
    </div>
  );
}
