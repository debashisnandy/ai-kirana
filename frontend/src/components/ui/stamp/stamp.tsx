import type { HTMLAttributes } from "react";
import s from "./stamp.module.scss";
type Props = HTMLAttributes<HTMLSpanElement> & {
  tone?: "paid" | "closed" | "neutral";
  size?: "md" | "lg";
  enter?: boolean;
};
/** PAID / day-closed rubber stamp. Entrance keeps the resting rotate. */
export function Stamp({
  tone = "paid",
  size = "md",
  enter,
  children,
  ...rest
}: Props) {
  return (
    <span
      className={s.stamp}
      data-tone={tone}
      data-size={size}
      data-enter={enter || undefined}
      {...rest}
    >
      {children}
    </span>
  );
}
