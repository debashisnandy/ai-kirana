import { useState, type FormEvent } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Button } from "@/components/ui/button/button";
import { Input } from "@/components/ui/input/input";
import { Sticker } from "@/components/ui/sticker/sticker";
import { gql, OPS } from "@/lib/api";
import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import type { EvidenceSpan, KhataEntry } from "@/lib/types";
import { useAddCustomerLabel } from "@/lib/customer-actions";
import { ledgerKey } from "../api/get-ledger";
import { EvidenceCard } from "./evidence-card";
import s from "./review-details.module.scss";

export function ReviewDetails({ entry }: { entry: KhataEntry }) {
  const { t } = useLanguage();
  const { shop } = useSession();
  const client = useQueryClient();
  const [labelCustomer, setLabelCustomer] = useState<string>();
  const [label, setLabel] = useState("");
  const [amount, setAmount] = useState("");
  const addLabel = useAddCustomerLabel();
  const change = useMutation({
    mutationFn: (action: { customerId: string } | { amount: number }) =>
      "customerId" in action
        ? gql(OPS.selectCustomer, {
            entryId: entry.id,
            customerId: action.customerId,
          })
        : gql(OPS.updateKhata, { id: entry.id, amount: action.amount }),
    onSuccess: () => client.invalidateQueries({ queryKey: ledgerKey(shop.id) }),
  });
  const reasons = entry.reviewReasons ?? [];
  const busy = change.isPending || addLabel.isPending;
  function saveLabel(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!labelCustomer || !label.trim() || busy) return;
    addLabel.mutate(
      { customerId: labelCustomer, label: label.trim() },
      {
        onSuccess: () => {
          setLabelCustomer(undefined);
          setLabel("");
        },
      },
    );
  }
  return (
    <div className={s["review-details"]}>
      {reasons.length ? (
        <div className={s["review-details__badges"]}>
          {reasons.map((reason) => (
            <Sticker key={reason} tone="review">
              {t(`review.${reason}`)}
            </Sticker>
          ))}
        </div>
      ) : null}
      {entry.needsReview && reasons.includes("SAME_NAME") ? (
        <fieldset className={s["review-details__choices"]} disabled={busy}>
          <legend>{t("review.which", { name: entry.customerName })}</legend>
          {entry.candidates?.map(({ customer, balance }) => (
            <div key={customer.id} className={s["review-details__candidate"]}>
              <Button
                size="sm"
                variant="secondary"
                type="button"
                onClick={() => change.mutate({ customerId: customer.id })}
              >
                {customer.name}
                {customer.labels.length
                  ? ` · ${customer.labels.join(", ")}`
                  : ""}{" "}
                · {formatINR(balance)}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                type="button"
                onClick={() => {
                  setLabelCustomer(customer.id);
                  setLabel("");
                }}
              >
                {t("customers.addLabel")}
              </Button>
            </div>
          ))}
          {labelCustomer ? (
            <form className={s["review-details__form"]} onSubmit={saveLabel}>
              <label>
                {t("customers.label")}{" "}
                <Input
                  value={label}
                  required
                  maxLength={120}
                  onChange={(event) => setLabel(event.target.value)}
                />
              </label>
              <Button size="sm" type="submit">
                {t("review.save")}
              </Button>
            </form>
          ) : null}
        </fieldset>
      ) : null}
      {entry.needsReview && reasons.includes("UNCLEAR_AMOUNT") ? (
        <form
          className={s["review-details__form"]}
          onSubmit={(event) => {
            event.preventDefault();
            if (
              !busy &&
              amount !== "" &&
              Number.isFinite(Number(amount)) &&
              Number(amount) >= 0
            )
              change.mutate({ amount: Number(amount) });
          }}
        >
          <label>
            {t("review.amount")}{" "}
            <Input
              type="number"
              inputMode="decimal"
              min="0"
              step="0.01"
              required
              value={amount}
              onChange={(event) => setAmount(event.target.value)}
            />
          </label>
          <Button size="sm" type="submit" loading={busy}>
            {t("review.save")}
          </Button>
        </form>
      ) : null}
      {change.error || addLabel.error ? (
        <small role="alert">{t("review.saveFailed")}</small>
      ) : null}
      {entry.evidence ? (
        <EvidenceCard
          evidence={entry.evidence}
          refresh={async () => {
            const { khataLedger } = await gql<{
              khataLedger: { id: string; evidence: EvidenceSpan }[];
            }>(OPS.khata, { shopId: shop.id });
            return khataLedger.find(({ id }) => id === entry.id)?.evidence;
          }}
        />
      ) : null}
    </div>
  );
}
