import type { ButtonHTMLAttributes } from "react";
import { Spinner } from "@/components/ui/spinner/spinner";
import s from "./google-button.module.scss";

type Props = Omit<ButtonHTMLAttributes<HTMLButtonElement>, "type"> & {
  loading?: boolean;
};

/**
 * "Continue with Google" (Google brand guidelines: white button, outline, the "G" logo on
 * the left, the label beside it). While loading it keeps focus and ignores clicks, like Button.
 */
export function GoogleButton({ loading, children, onClick, ...rest }: Props) {
  return (
    <button
      type="button"
      className={s["google-button"]}
      aria-busy={loading || undefined}
      aria-disabled={loading || undefined}
      onClick={(e) => {
        if (loading) return e.preventDefault();
        onClick?.(e);
      }}
      {...rest}
    >
      {loading ? (
        <Spinner size="sm" />
      ) : (
        <img
          className={s["google-button__logo"]}
          src="/google-g.svg"
          alt=""
          width={18}
          height={18}
        />
      )}
      <span>{children}</span>
    </button>
  );
}
