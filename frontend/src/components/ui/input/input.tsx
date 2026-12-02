import type { InputHTMLAttributes, Ref } from "react";
import s from "./input.module.scss";

type Props = InputHTMLAttributes<HTMLInputElement> & {
  invalid?: boolean;
  ref?: Ref<HTMLInputElement>;
};

export function Input({ invalid, ref, ...rest }: Props) {
  return (
    <input
      ref={ref}
      className={s.input}
      data-invalid={invalid || undefined}
      aria-invalid={invalid || undefined}
      {...rest}
    />
  );
}
