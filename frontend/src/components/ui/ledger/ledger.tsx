import { useRef, type LiHTMLAttributes, type ReactNode, type Ref } from "react";
import s from "./ledger.module.scss";

type ListProps = {
  children?: ReactNode;
  label?: string;
  /** `boxed`: its own ink box. `inset`: framed by the card around it. */
  variant?: "boxed" | "inset";
};
type RowProps = LiHTMLAttributes<HTMLLIElement> & {
  entryId: string;
  /** Written in the ledger margin, left of the red rule (a time, a number). */
  margin?: ReactNode;
  children?: ReactNode;
  ref?: Ref<HTMLLIElement>;
};
type HeadProps = { margin?: ReactNode; children?: ReactNode };

function LedgerRoot({ children, label, variant = "boxed" }: ListProps) {
  return (
    <ul className={s.ledger} data-variant={variant} aria-label={label}>
      {children}
    </ul>
  );
}

const row = ({ entryId, margin, children, ref, ...rest }: RowProps) => {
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
      <span className={s.ledger__margin}>{margin}</span>
      <div className={s.ledger__body}>{children}</div>
    </li>
  );
};

/** Column titles. Decorative: each row already says what it holds. */
const head = ({ margin, children }: HeadProps) => (
  <li className={s.ledger__head} aria-hidden="true">
    <span className={s.ledger__margin}>{margin}</span>
    <div className={s.ledger__body}>{children}</div>
  </li>
);

/**
 * Ruled ledger paper: one ink box, a rule under each row and the double red
 * margin line. Ledger.Row names itself for view transitions.
 */
export const Ledger = Object.assign(LedgerRoot, { Row: row, Head: head });
