import type { ButtonHTMLAttributes, Ref } from "react";
import type { IconName } from "../icon/icon";
import { Icon } from "../icon/icon";
import { Spinner } from "../spinner/spinner";
import s from "./button.module.scss";

export type ButtonVariant = "primary" | "secondary" | "danger" | "ghost";
type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant;
  size?: "md" | "sm";
  icon?: IconName;
  loading?: boolean;
  block?: boolean;
  ref?: Ref<HTMLButtonElement>;
};

export function Button({
  variant = "primary",
  size = "md",
  icon,
  loading,
  block,
  children,
  disabled,
  onClick,
  ref,
  ...rest
}: Props) {
  // While loading the button keeps focus: a disabled button drops it to <body>,
  // which loses a keyboard or screen-reader user's place. It ignores clicks instead.
  return (
    <button
      ref={ref}
      className={s.button}
      data-variant={variant}
      data-size={size}
      data-block={block || undefined}
      aria-busy={loading || undefined}
      aria-disabled={loading || undefined}
      disabled={disabled}
      onClick={(e) => {
        if (loading) {
          e.preventDefault();
          return;
        }
        onClick?.(e);
      }}
      {...rest}
    >
      {loading ? (
        <Spinner size="sm" />
      ) : icon ? (
        <Icon name={icon} size="sm" />
      ) : null}
      <span>{children}</span>
    </button>
  );
}
