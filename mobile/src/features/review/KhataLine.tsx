/**
 * KhataLine (guide §8.4). Responsibility: one khata row — name|amount,
 * items+due hint, quoted excerpt in its own script face, confidence +
 * Confirm/Dismiss actions. Must never: render ₹0 for a null amount,
 * truncate the excerpt, or confirm without the right id+KHATA kind.
 */
import React from "react";
import { Text, View } from "react-native";
import { font, scriptOf } from "../../design/fonts";
import { color, fs, space } from "../../design/tokens";
import { formatAmount } from "../../lib/helpers";
import { translate } from "../../lib/i18n";
import { Button } from "../../components/ui/Button";
import { ConfidenceSticker } from "../../components/ui/ConfidenceSticker";

/** One needs-review / khata entry (contract example 05 shape). */
export interface KhataEntry {
  id: string;
  customer: { id: string; name: string } | string;
  type: "CREDIT" | "PAYMENT" | string;
  amount: number | null;
  items?: { name: string; quantity?: number | null }[];
  dueHint?: string | null;
  excerpt?: string | null;
  confidence: number;
  createdAt?: string;
}

/** Customer display name from either contract shape. */
export function customerName(c: KhataEntry["customer"]): string {
  return typeof c === "string" ? c : c.name;
}

/** Khata row; actions render only when handlers are supplied. */
export function KhataLine({
  entry,
  lang = "en-IN",
  busy = false,
  onConfirm,
  onDismiss,
  testID,
}: {
  entry: KhataEntry;
  lang?: string;
  busy?: boolean;
  onConfirm?: (id: string) => void;
  onDismiss?: (id: string) => void;
  testID?: string;
}): React.JSX.Element {
  const isCredit = entry.type !== "PAYMENT";
  const amountText =
    entry.amount === null || entry.amount === undefined
      ? translate(lang, "amount.unclear")
      : `${entry.type === "PAYMENT" ? "+" : ""}${formatAmount(entry.amount)}`;
  const itemsText = (entry.items ?? [])
    .map((i) =>
      i.quantity !== null && i.quantity !== undefined
        ? `${i.name} ${i.quantity}`
        : i.name,
    )
    .join(", ");
  // Corrupt confidence (NaN, non-numeric) is treated as 0 so the sticker
  // says Needs Review instead of presenting it as a clean low score.
  const safeConfidence =
    typeof entry.confidence === "number" &&
    Number.isFinite(entry.confidence)
      ? entry.confidence
      : 0;
  const excerpt = entry.excerpt ?? "";
  const excerptScript = scriptOf(excerpt);
  return (
    <View testID={testID ?? `khata-line-${entry.id}`} style={{ gap: space[1] }}>
      <View
        style={{
          flexDirection: "row",
          justifyContent: "space-between",
          gap: space[2],
        }}
      >
        <Text
          style={{
            flex: 1,
            fontFamily: font("body", 700),
            fontSize: fs[15],
            color: color.text,
          }}
        >
          {customerName(entry.customer)}
        </Text>
        <Text
          testID="khata-amount"
          style={{
            fontFamily: font("mono", 600),
            fontSize: fs[17],
            color: isCredit ? color.credit : color.payment,
            fontVariant: ["tabular-nums"],
          }}
        >
          {amountText}
        </Text>
      </View>
      {itemsText || entry.dueHint ? (
        <Text
          style={{
            fontFamily: font("body", 500),
            fontSize: fs[14],
            color: color.textMuted,
          }}
        >
          {itemsText}
          {entry.dueHint
            ? `${itemsText ? " · " : ""}${translate(lang, "common.due")}: ${entry.dueHint}`
            : ""}
        </Text>
      ) : null}
      {excerpt ? (
        <Text
          style={{
            fontFamily: font(
              excerptScript === "latin" ? "body" : "indic",
              400,
              excerptScript,
            ),
            fontSize: fs[13],
            fontStyle: "italic",
            color: color.textMuted,
          }}
        >
          {`"${excerpt}"`}
        </Text>
      ) : null}
      <View
        style={{
          flexDirection: "row",
          flexWrap: "wrap",
          alignItems: "center",
          gap: space[2],
          marginTop: space[1],
        }}
      >
        <ConfidenceSticker confidence={safeConfidence} lang={lang} />
        {onConfirm ? (
          <Button
            size="sm"
            icon="check"
            label={translate(lang, "common.confirm")}
            loading={busy}
            onPress={() => onConfirm(entry.id)}
            testID="khata-confirm"
          />
        ) : null}
        {onDismiss ? (
          <Button
            size="sm"
            variant="secondary"
            label={translate(lang, "common.dismiss")}
            onPress={() => onDismiss(entry.id)}
            testID="khata-dismiss"
          />
        ) : null}
      </View>
    </View>
  );
}
