/**
 * Review route (guide §8.4). Responsibility: "Needs your check" ledger with
 * Confirm/Dismiss. Must never: drop a row on failure or dismiss without
 * asking first.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import React, { useState } from "react";
import { Text, View } from "react-native";
import { font } from "../../src/design/fonts";
import { border, color, fs, radius, space } from "../../src/design/tokens";
import { PageHeader } from "../../src/components/page-header/PageHeader";
import { MockBanner } from "../../src/components/mock-banner/MockBanner";
import { Button } from "../../src/components/ui/Button";
import { Dialog } from "../../src/components/ui/Dialog";
import { EmptyState } from "../../src/components/ui/EmptyState";
import { Ledger } from "../../src/components/ui/Ledger";
import { Notice } from "../../src/components/ui/Notice";
import { Skeleton } from "../../src/components/ui/Skeleton";
import { useToast } from "../../src/components/ui/Toast";
import { useSession } from "../../src/features/auth/session";
import {
  confirmExtraction,
  dismissExtraction,
} from "../../src/features/review/actions";
import {
  KhataLine,
  customerName,
  type KhataEntry,
} from "../../src/features/review/KhataLine";
import { api } from "../../src/lib/client";
import { shopDayMonth } from "../../src/lib/dates";
import { useLanguage } from "../../src/lib/i18n";
import { OPS } from "../../src/lib/operations";

interface ReviewData {
  needsReview: KhataEntry[];
}

/** Review screen (§8.4). */
export default function Review(): React.JSX.Element {
  const { t, lang } = useLanguage();
  const { shop } = useSession();
  const toast = useToast();
  const qc = useQueryClient();
  const shopId = shop?.id ?? "";
  const tz = shop?.timezone ?? "Asia/Kolkata";
  const [dismissId, setDismissId] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => api.healthz(),
  });
  const q = useQuery({
    queryKey: ["review", shopId],
    queryFn: () => api.gql<ReviewData>(OPS.needsReview, { shopId }),
    enabled: shopId !== "",
  });
  const confirm = useMutation({
    mutationFn: (id: string) => confirmExtraction(api, id),
    onMutate: (id) => setBusyId(id),
    onSuccess: () => {
      toast.success(t("khata.confirmed"));
      void qc.invalidateQueries({ queryKey: ["review"] });
      void qc.invalidateQueries({ queryKey: ["dashboard"] });
      void qc.invalidateQueries({ queryKey: ["dues"] });
    },
    onError: (e: Error) =>
      toast.error(t("khata.confirmFailed", { error: e.message })),
    onSettled: () => setBusyId(null),
  });
  const dismiss = useMutation({
    mutationFn: (id: string) => dismissExtraction(api, id),
    onSuccess: () => {
      toast.success(t("khata.dismissed"));
      setDismissId(null);
      void qc.invalidateQueries({ queryKey: ["review"] });
      void qc.invalidateQueries({ queryKey: ["dashboard"] });
      void qc.invalidateQueries({ queryKey: ["dues"] });
    },
    onError: (e: Error) =>
      toast.error(t("khata.dismissFailed", { error: e.message })),
  });
  const refreshReview = async () => {
    await Promise.all(
      ["review", "dashboard", "dues"].map((key) =>
        qc.invalidateQueries({ queryKey: [key] }),
      ),
    );
  };
  const amend = useMutation({
    mutationFn: (
      action: { id: string } & ({ customerId: string } | { amount: number }),
    ) =>
      "customerId" in action
        ? api.gql(OPS.selectCustomer, {
            entryId: action.id,
            customerId: action.customerId,
          })
        : api.gql(OPS.updateKhata, { id: action.id, amount: action.amount }),
    onSuccess: refreshReview,
    onError: () => toast.error(t("review.saveFailed")),
  });
  const approve = useMutation({
    mutationFn: () => api.gql(OPS.approveAllClear, { shopId }),
    onSuccess: refreshReview,
    onError: () => toast.error(t("review.saveFailed")),
  });
  const items = q.data?.needsReview ?? [];
  const dismissEntry = items.find((x) => x.id === dismissId);
  return (
    <View style={{ gap: space[5] }}>
      <PageHeader title={t("khata.title")} sub={t("khata.sub")} />
      <MockBanner health={health.data} />
      {q.isError ? (
        <Notice tone="warning" testID="load-failure">
          {t("khata.loadFailed", { error: (q.error as Error).message })}
        </Notice>
      ) : null}
      <View
        style={{
          backgroundColor: color.reviewBg,
          borderWidth: border.w,
          borderColor: color.border,
          borderRadius: radius.md,
          padding: space[4],
          gap: space[2],
        }}
      >
        <View
          style={{
            flexDirection: "row",
            alignItems: "center",
            gap: space[2],
          }}
        >
          <Text
            style={{
              fontFamily: font("body", 800),
              fontSize: fs[20],
              color: color.text,
            }}
          >
            {t("khata.reviewTitle")}
          </Text>
          <View
            style={{
              backgroundColor: color.text,
              borderRadius: radius.sm,
              paddingVertical: space[1],
              paddingHorizontal: space[2],
            }}
          >
            <Text
              style={{
                fontFamily: font("mono", 600),
                fontSize: fs[14],
                color: color.surfaceRaised,
              }}
            >
              {items.length}
            </Text>
          </View>
        </View>
        <Text
          style={{
            fontFamily: font("body", 500),
            fontSize: fs[14],
            color: color.textMuted,
          }}
        >
          {t("khata.reviewHelp")}
        </Text>
      </View>
      {q.isLoading ? <Skeleton rows={3} label={t("khata.loading")} /> : null}
      {!q.isLoading && !q.isError && items.length === 0 ? (
        <EmptyState title={t("khata.empty")} icon="check" />
      ) : null}
      {items.some((entry) => entry.reviewReasons?.length === 0) ? (
        <Button
          label={t("review.approveAll")}
          loading={approve.isPending}
          onPress={() => approve.mutate()}
        />
      ) : null}
      {items.length > 0 ? (
        <Ledger label={t("khata.reviewTitle")}>
          {items.map((entry) => (
            <Ledger.Row
              key={entry.id}
              margin={entry.createdAt ? shopDayMonth(entry.createdAt, tz) : ""}
            >
              <KhataLine
                entry={entry}
                lang={lang}
                busy={
                  busyId === entry.id || approve.isPending || amend.isPending
                }
                onSelect={(id, customerId) => amend.mutate({ id, customerId })}
                onAmount={(id, amount) => amend.mutate({ id, amount })}
                refreshEvidence={async () => {
                  const result = await api.gql<ReviewData>(OPS.needsReview, {
                    shopId,
                  });
                  return (
                    result.needsReview.find(({ id }) => id === entry.id)
                      ?.evidence ?? undefined
                  );
                }}
                onConfirm={(id) => confirm.mutate(id)}
                onDismiss={(id) => setDismissId(id)}
              />
            </Ledger.Row>
          ))}
        </Ledger>
      ) : null}
      <Dialog
        open={dismissId !== null}
        onClose={() => setDismissId(null)}
        title={t("khata.askDismissTitle")}
        testID="dismiss-dialog"
      >
        <View style={{ gap: space[3] }}>
          <Text
            style={{
              fontFamily: font("body", 500),
              fontSize: fs[14],
              color: color.text,
            }}
          >
            {dismissEntry
              ? t("khata.askDismissBody", {
                  customer:
                    customerName(dismissEntry.customer) ||
                    dismissEntry.spokenName ||
                    t("review.unknownCustomer"),
                  amount:
                    dismissEntry.amount === null ||
                    dismissEntry.amount === undefined ||
                    !Number.isFinite(dismissEntry.amount)
                      ? t("amount.unclear")
                      : String(dismissEntry.amount),
                })
              : ""}
          </Text>
          <Button
            variant="danger"
            label={t("common.dismiss")}
            onPress={() => {
              if (dismissId) dismiss.mutate(dismissId);
            }}
            testID="dismiss-confirm"
          />
          <Button
            variant="secondary"
            label={t("common.cancel")}
            onPress={() => setDismissId(null)}
          />
        </View>
      </Dialog>
    </View>
  );
}
