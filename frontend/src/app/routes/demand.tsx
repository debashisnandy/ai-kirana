import { useCallback, useEffect, useId, useRef } from "react";
import { PageHeader } from "@/components/page-header/page-header";
import { Button } from "@/components/ui/button/button";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { Ledger } from "@/components/ui/ledger/ledger";
import { Notice } from "@/components/ui/notice/notice";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { useToast } from "@/components/ui/toast/toast-context";
import { useDemandBoard } from "@/features/demand/api/get-demand-board";
import { DemandItem } from "@/features/demand/components/demand-item";
import { useDemandActions } from "@/features/demand/hooks/use-demand-actions";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import type { DemandSignal } from "@/lib/types";
import s from "./boards.module.scss";

const rowDomId = (id: string) => `demand-row-${id}`;

export function DemandRoute() {
  const { t } = useLanguage();
  const toast = useToast();
  const { rows, isDemo, isLoading, loadError } = useDemandBoard();
  const { busyIds, markOrdered, settled } = useDemandActions(rows);
  const toOrderId = useId();
  const orderedId = useId();
  const byCount = (a: DemandSignal, b: DemandSignal) => b.count - a.count;
  const open = rows.filter((r) => r.status === "OPEN").sort(byCount);
  const ordered = rows.filter((r) => r.status === "FULFILLED").sort(byCount);
  // Only what still has to be bought goes on the list.
  // Focus follows the owner's work (WCAG 2.4.3). The used button goes away when its
  // item moves to Already ordered, so decide the landing spot when the action starts:
  // the next open item, else the previous one, else the To order heading. Undo
  // brings the item back, and focus with it.
  const toOrderHeading = useRef<HTMLHeadingElement>(null);
  const openNow = useRef(open);
  openNow.current = open;
  const landing = useRef(new Map<string, string | null>());
  const order = useCallback(
    (id: string) => {
      const list = openNow.current;
      const at = list.findIndex((r) => r.id === id);
      landing.current.set(id, (list[at + 1] ?? list[at - 1])?.id ?? null);
      markOrdered(id);
    },
    [markOrdered],
  );
  useEffect(() => {
    if (!settled) return;
    const target =
      settled.status === "OPEN" ? settled.id : landing.current.get(settled.id);
    landing.current.delete(settled.id);
    if (target === undefined) return;
    (
      (target && document.getElementById(rowDomId(target))) ||
      toOrderHeading.current
    )?.focus();
  }, [settled]);
  const copyOrderList = async () => {
    try {
      await navigator.clipboard.writeText(
        open.map((r) => `${r.itemName} x${r.count}`).join("\n"),
      );
      toast.success(t("demand.copied"));
    } catch {
      toast.error(t("demand.copyFailed"));
    }
  };
  const line = (r: DemandSignal) => (
    <Ledger.Row
      key={r.id}
      id={rowDomId(r.id)}
      tabIndex={-1}
      entryId={r.id}
      margin={<span aria-hidden="true">{r.count}×</span>}
    >
      <DemandItem
        item={r}
        busy={busyIds.has(r.id)}
        readOnly={isDemo}
        onMarkOrdered={order}
      />
    </Ledger.Row>
  );
  return (
    <div className={s.board}>
      <PageHeader title={t("demand.title")} sub={t("demand.sub")}>
        <Button
          variant="secondary"
          icon="copy"
          // Never copy invented items to send to a supplier.
          disabled={isDemo || open.length === 0}
          onClick={copyOrderList}
        >
          {t("demand.copy")}
        </Button>
      </PageHeader>
      {loadError ? (
        <Notice tone="warning">
          {t("demand.loadFailed", { error: errorMessage(loadError) })}
          {isDemo ? ` ${t("boards.demoNote")}` : ""}
        </Notice>
      ) : null}
      {isLoading ? (
        <Skeleton rows={4} label={t("demand.loading")} />
      ) : (
        <>
          <section className={s.board__section} aria-labelledby={toOrderId}>
            <h2
              id={toOrderId}
              ref={toOrderHeading}
              tabIndex={-1}
              className={s.board__title}
            >
              {t("demand.toOrder")}
            </h2>
            {open.length > 0 ? (
              <Ledger label={t("demand.toOrder")}>{open.map(line)}</Ledger>
            ) : (
              <EmptyState icon="demand" title={t("demand.empty")} />
            )}
          </section>
          {ordered.length > 0 ? (
            <section className={s.board__section} aria-labelledby={orderedId}>
              <h2 id={orderedId} className={s.board__title}>
                {t("demand.orderedTitle")}
              </h2>
              <Ledger label={t("demand.orderedTitle")}>
                {ordered.map(line)}
              </Ledger>
            </section>
          ) : null}
        </>
      )}
    </div>
  );
}
