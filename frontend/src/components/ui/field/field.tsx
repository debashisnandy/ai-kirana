import type { ReactNode } from "react";
import s from "./field.module.scss";
type Props = {
  label: string;
  htmlFor?: string;
  error?: string;
  hint?: string;
  children: ReactNode;
};
export function Field({ label, htmlFor, error, hint, children }: Props) {
  return (
    <div className={s.field}>
      <label className={s.field__label} htmlFor={htmlFor}>
        {label}
      </label>
      {children}
      {hint && !error ? <span className={s.field__hint}>{hint}</span> : null}
      {error ? (
        <span className={s.field__error} role="alert">
          {error}
        </span>
      ) : null}
    </div>
  );
}
