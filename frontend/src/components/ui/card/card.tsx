import type { HTMLAttributes, ReactNode, Ref } from "react";
import s from "./card.module.scss";

type Props = HTMLAttributes<HTMLDivElement> & { ref?: Ref<HTMLDivElement> };
type SubProps = { children?: ReactNode };

function CardRoot({ children, ref, ...rest }: Props) {
  return (
    <div ref={ref} className={s.card} {...rest}>
      {children}
    </div>
  );
}
const header = ({ children }: SubProps) => (
  <div className={s.card__header}>{children}</div>
);
const body = ({ children }: SubProps) => (
  <div className={s.card__body}>{children}</div>
);

/** Ink-boxed card. Compose with Card.Header / Card.Body. */
export const Card = Object.assign(CardRoot, { Header: header, Body: body });
