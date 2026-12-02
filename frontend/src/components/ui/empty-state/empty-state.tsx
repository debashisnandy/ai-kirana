import type { ReactNode } from "react";
import type { IconName } from "../icon/icon";
import { Icon } from "../icon/icon";
import s from "./empty-state.module.scss";
type Props = { title: string; icon?: IconName; children?: ReactNode };
export function EmptyState({ title, icon = "info", children }: Props) {
  return (
    <div className={s["empty-state"]}>
      <Icon name={icon} size="lg" />
      <strong>{title}</strong>
      {children}
    </div>
  );
}
