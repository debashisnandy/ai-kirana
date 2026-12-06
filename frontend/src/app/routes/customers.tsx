import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "@/components/page-header/page-header";
import { Button } from "@/components/ui/button/button";
import { Input } from "@/components/ui/input/input";
import { Notice } from "@/components/ui/notice/notice";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { customersKey } from "@/lib/customer-actions";
import { CustomerRow, type Customer } from "@/features/customers/customer-row";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import s from "@/features/customers/customers.module.scss";

export function CustomersRoute() {
  const { t } = useLanguage();
  const { shop } = useSession();
  const client = useQueryClient();
  const [name, setName] = useState("");
  const [label, setLabel] = useState("");
  const key = customersKey(shop.id);
  const query = useQuery({
    queryKey: key,
    queryFn: async () =>
      (await gql<{ customers: Customer[] }>(OPS.customers, { shopId: shop.id }))
        .customers,
  });
  const add = useMutation({
    mutationFn: () =>
      gql(OPS.addCustomer, {
        shopId: shop.id,
        name: name.trim(),
        label: label.trim() || null,
      }),
    onSuccess: async () => {
      setName("");
      setLabel("");
      await client.invalidateQueries({ queryKey: key });
    },
  });
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (name.trim() && !add.isPending) add.mutate();
  }
  return (
    <div className={s.customers}>
      <PageHeader title={t("nav.customers")} />
      <form className={s.customers__form} onSubmit={submit}>
        <label>
          {t("customers.name")}{" "}
          <Input
            required
            maxLength={120}
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </label>
        <label>
          {t("customers.optionalLabel")}{" "}
          <Input
            maxLength={120}
            value={label}
            onChange={(event) => setLabel(event.target.value)}
          />
        </label>
        <Button type="submit" loading={add.isPending}>
          {t("customers.add")}
        </Button>
      </form>
      {add.error ? (
        <Notice tone="warning">{t("review.saveFailed")}</Notice>
      ) : null}
      {query.error ? (
        <Notice tone="warning">{t("customers.loadFailed")}</Notice>
      ) : null}
      {query.isPending ? (
        <Skeleton rows={3} label={t("nav.customers")} />
      ) : null}
      {query.data?.length === 0 ? <p>{t("customers.empty")}</p> : null}
      {query.data?.length ? (
        <ul className={s.customers__list} aria-label={t("nav.customers")}>
          {query.data.map((customer) => (
            <CustomerRow key={customer.id} customer={customer} />
          ))}
        </ul>
      ) : null}
    </div>
  );
}
