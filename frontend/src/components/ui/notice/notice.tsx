import type { HTMLAttributes } from "react";
import s from "./notice.module.scss";

export type NoticeTone = "warning" | "error" | "info";
type Props = HTMLAttributes<HTMLDivElement> & { tone?: NoticeTone };

/** Inline load-failure / page-state notice. Action results use Toast instead. */
export function Notice({ tone = "warning", children, ...rest }: Props) {
  return (
    <div
      className={s.notice}
      data-tone={tone}
      role={tone === "error" ? "alert" : "status"}
      {...rest}
    >
      {children}
    </div>
  );
}
