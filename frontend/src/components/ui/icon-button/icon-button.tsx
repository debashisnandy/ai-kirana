import type { ButtonHTMLAttributes, Ref } from "react";
import type { IconName } from "../icon/icon";
import { Icon } from "../icon/icon";
import s from "./icon-button.module.scss";

type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
  icon: IconName;
  label: string;
  variant?: "primary" | "secondary" | "danger" | "ghost";
  size?: "md" | "sm";
  ref?: Ref<HTMLButtonElement>;
};

export function IconButton({
  icon,
  label,
  variant = "secondary",
  size = "md",
  ref,
  ...rest
}: Props) {
  return (
    <button
      ref={ref}
      className={s["icon-button"]}
      data-variant={variant}
      data-size={size}
      aria-label={label}
      {...rest}
    >
      <Icon name={icon} size={size === "sm" ? "sm" : "md"} />
    </button>
  );
}
