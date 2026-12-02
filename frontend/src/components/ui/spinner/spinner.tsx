import s from "./spinner.module.scss";

type Props = { size?: "sm" | "md" | "lg"; label?: string };

/** Loading indicator. Becomes an opacity pulse under reduced motion. */
export function Spinner({ size = "md", label = "Loading" }: Props) {
  return (
    <span
      className={s.spinner}
      data-size={size}
      role="status"
      aria-label={label}
    >
      <span className={s.spinner__ring} aria-hidden="true" />
    </span>
  );
}
