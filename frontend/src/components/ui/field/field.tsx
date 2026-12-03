import {
  cloneElement,
  isValidElement,
  type ReactElement,
  type ReactNode,
} from "react";
import s from "./field.module.scss";

type Props = {
  label: string;
  htmlFor?: string;
  error?: string;
  hint?: string;
  children: ReactNode;
};
type Describable = {
  "aria-describedby"?: string;
  "aria-errormessage"?: string;
};

/**
 * A labelled control with its hint or error. The hint and the error are linked to
 * the control (aria-describedby / aria-errormessage), so a screen reader returning
 * to the field hears why it is invalid, not only that it is.
 */
export function Field({ label, htmlFor, error, hint, children }: Props) {
  const hintId = htmlFor && hint && !error ? `${htmlFor}-hint` : undefined;
  const errorId = htmlFor && error ? `${htmlFor}-error` : undefined;
  const control =
    isValidElement(children) && (hintId || errorId)
      ? cloneElement(children as ReactElement<Describable>, {
          "aria-describedby": errorId ?? hintId,
          "aria-errormessage": errorId,
        })
      : children;
  return (
    <div className={s.field}>
      <label className={s.field__label} htmlFor={htmlFor}>
        {label}
      </label>
      {control}
      {hint && !error ? (
        <span id={hintId} className={s.field__hint}>
          {hint}
        </span>
      ) : null}
      {error ? (
        <span id={errorId} className={s.field__error} role="alert">
          {error}
        </span>
      ) : null}
    </div>
  );
}
