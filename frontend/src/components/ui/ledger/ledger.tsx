import { useRef, type LiHTMLAttributes, type ReactNode, type Ref } from "react";
import s from "./ledger.module.scss";

type ListProps = { children?: ReactNode; label?: string };
type RowProps = LiHTMLAttributes<HTMLLIElement> & {
  entryId: string;
  children?: ReactNode;
  ref?: Ref<HTMLLIElement>;
};

function LedgerRoot({ children, label }: ListProps) {
  return (
    <ul className={s.ledger} aria-label={label}>
      {children}
    </ul>
  );
}

const row = ({ entryId, children, ref, ...rest }: RowProps) => {
  const inner = useRef<HTMLLIElement | null>(null);
  const setRef = (el: HTMLLIElement | null) => {
    inner.current = el;
    if (el) {
      el.style.setProperty("view-transition-name", `row-${entryId}`);
      el.style.setProperty("view-transition-class", "row");
    }
    if (typeof ref === "function") ref(el);
    else if (ref) (ref as { current: HTMLLIElement | null }).current = el;
  };
  return (
    <li ref={setRef} className={s.ledger__row} {...rest}>
      {children}
    </li>
  );
};

/** List of money entries. Ledger.Row names itself for view transitions. */
export const Ledger = Object.assign(LedgerRoot, { Row: row });
