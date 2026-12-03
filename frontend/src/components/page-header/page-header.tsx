import type { ReactNode } from "react";
import s from "./page-header.module.scss";

type Props = {
  title: string;
  sub?: string;
  /** Page-level status beside the title, such as the day-closed stamp. */
  children?: ReactNode;
};

/** The page's h1 and sub line, with an optional aside (a stamp, an action). */
export function PageHeader({ title, sub, children }: Props) {
  return (
    <header className={s["page-header"]}>
      <div className={s["page-header__text"]}>
        <h1 className={s["page-header__title"]}>{title}</h1>
        {sub ? <p className={s["page-header__sub"]}>{sub}</p> : null}
      </div>
      {children ? (
        <div className={s["page-header__aside"]}>{children}</div>
      ) : null}
    </header>
  );
}
