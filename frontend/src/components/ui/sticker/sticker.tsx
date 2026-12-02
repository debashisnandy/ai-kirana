import type { HTMLAttributes } from "react";
import s from "./sticker.module.scss";

export type StickerTone =
  "check" | "ok" | "review" | "danger" | "info" | "neutral";
type Props = HTMLAttributes<HTMLSpanElement> & { tone?: StickerTone };

export function Sticker({ tone = "neutral", children, ...rest }: Props) {
  return (
    <span className={s.sticker} data-tone={tone} {...rest}>
      {children}
    </span>
  );
}
