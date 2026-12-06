/**
 * Dues route (guide §8.5). Responsibility: "Who owes what" card grid from
 * customerDues. Must never: recompute dues locally.
 */
import { useQuery } from "@tanstack/react-query";
import React from "react";
import { RefreshControl, ScrollView, Text, View } from "react-native";
import { font } from "../../src/design/fonts";
import { border, color, fs, radius, space } from "../../src/design/tokens";
import { PageHeader } from "../../src/components/page-header/PageHeader";
import { MockBanner } from "../../src/components/mock-banner/MockBanner";
import { EmptyState } from "../../src/components/ui/EmptyState";
import { Notice } from "../../src/components/ui/Notice";
import { Skeleton } from "../../src/components/ui/Skeleton";
import { hardShadow } from "../../src/design/shadow";
import { useSession } from "../../src/features/auth/session";
import { api } from "../../src/lib/client";
import { config } from "../../src/lib/config";
import { formatINR } from "../../src/lib/helpers";
import { useLanguage } from "../../src/lib/i18n";
import { OPS } from "../../src/lib/operations";

interface DuesData {
  customerDues: {
    customer: { id: string; name: string };
    totalDue: number;
    entryCount: number;
    lastEntryAt?: string;
  }[];
}

/** Dues screen (§8.5) with pull-to-refresh. */
export default function Dues(): React.JSX.Element {
  const { t } = useLanguage();
  const { shop } = useSession();
  const shopId = shop?.id ?? config.shopId;
  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => api.healthz(),
  });
  const q = useQuery({
    queryKey: ["dues", shopId],
    queryFn: () => api.gql<DuesData>(OPS.dues, { shopId }),
  });
  const items = q.data?.customerDues ?? [];
  return (
    <ScrollView
      refreshControl={
        <RefreshControl
          refreshing={q.isFetching}
          onRefresh={() => void q.refetch()}
        />
      }
      contentContainerStyle={{ gap: space[5] }}
    >
      <PageHeader title={t("khata.duesTitle")} sub={t("khata.sub")} />
      <MockBanner health={health.data} />
      {q.isError ? (
        <Notice tone="warning" testID="load-failure">
          {t("khata.loadFailed", { error: (q.error as Error).message })}
        </Notice>
      ) : null}
      {q.isLoading ? <Skeleton rows={3} label={t("khata.loading")} /> : null}
      {!q.isLoading && !q.isError && items.length === 0 ? (
        <EmptyState title={t("khata.noDues")} icon="khata" />
      ) : null}
      <View style={{ flexDirection: "row", flexWrap: "wrap", gap: space[3] }}>
        {items.map((d) => (
          <View
            key={d.customer.id}
            testID={`due-${d.customer.id}`}
            style={{
              minWidth: 176,
              flex: 1,
              backgroundColor: color.surfaceRaised,
              borderWidth: border.w,
              borderColor: color.border,
              borderRadius: radius.md,
              paddingVertical: space[3],
              paddingHorizontal: space[4],
              gap: space[1],
              ...hardShadow("sm"),
            }}
          >
            <Text
              style={{
                fontFamily: font("body", 700),
                fontSize: fs[15],
                color: color.text,
              }}
            >
              {d.customer.name}
            </Text>
            {d.totalDue === 0 ? (
              <Text
                style={{
                  fontFamily: font("body", 700),
                  fontSize: fs[13],
                  color: color.payment,
                }}
              >
                {t("dues.settled")}
              </Text>
            ) : (
              <Text
                style={{
                  fontFamily: font("mono", 600),
                  fontSize: fs[20],
                  color: color.credit,
                  fontVariant: ["tabular-nums"],
                }}
              >
                {formatINR(d.totalDue)}{" "}
                <Text
                  style={{
                    fontFamily: font("body", 700),
                    fontSize: fs[13],
                    color: color.credit,
                  }}
                >
                  {t("dues.due")}
                </Text>
              </Text>
            )}
          </View>
        ))}
      </View>
    </ScrollView>
  );
}
