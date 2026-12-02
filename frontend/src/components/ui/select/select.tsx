import type { Ref, SelectHTMLAttributes } from "react";
import s from "./select.module.scss";

type Props = SelectHTMLAttributes<HTMLSelectElement> & {
  invalid?: boolean;
  ref?: Ref<HTMLSelectElement>;
};

export function Select({ invalid, ref, ...rest }: Props) {
  return (
    <select
      ref={ref}
      className={s.select}
      data-invalid={invalid || undefined}
      aria-invalid={invalid || undefined}
      {...rest}
    />
  );
}
