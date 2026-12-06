import { useState } from "react";
import { Button } from "@/components/ui/button/button";
import { Input } from "@/components/ui/input/input";
import { Notice } from "@/components/ui/notice/notice";
import { useAddCustomerLabel } from "@/lib/customer-actions";
import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import s from "./customers.module.scss";

export interface Customer {
  id: string;
  name: string;
  labels: string[];
  totalDue: number;
}

export function CustomerRow({ customer }: { customer: Customer }) {
  const { t } = useLanguage();
  const [editing, setEditing] = useState(false);
  const [label, setLabel] = useState("");
  const addLabel = useAddCustomerLabel();
  return (
    <li className={s.customers__row}>
      <div>
        <strong>{customer.name}</strong> {customer.labels.join(" · ")}
      </div>
      <span>{formatINR(customer.totalDue)}</span>
      {editing ? (
        <form
          className={s.customers__form}
          onSubmit={(event) => {
            event.preventDefault();
            if (label.trim() && !addLabel.isPending)
              addLabel.mutate(
                { customerId: customer.id, label: label.trim() },
                {
                  onSuccess: () => {
                    setLabel("");
                    setEditing(false);
                  },
                },
              );
          }}
        >
          <label>
            {t("customers.label")}{" "}
            <Input
              required
              maxLength={120}
              value={label}
              onChange={(event) => setLabel(event.target.value)}
            />
          </label>
          <Button size="sm" type="submit" loading={addLabel.isPending}>
            {t("review.save")}
          </Button>
        </form>
      ) : (
        <Button size="sm" variant="secondary" onClick={() => setEditing(true)}>
          {t("customers.addLabel")}
        </Button>
      )}
      {addLabel.error ? (
        <Notice tone="warning">{t("review.saveFailed")}</Notice>
      ) : null}
    </li>
  );
}
