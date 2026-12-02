import type { Ref, TextareaHTMLAttributes } from "react";
import s from "./textarea.module.scss";

type Props = TextareaHTMLAttributes<HTMLTextAreaElement> & {
  invalid?: boolean;
  ref?: Ref<HTMLTextAreaElement>;
};

export function Textarea({ invalid, ref, ...rest }: Props) {
  return (
    <textarea
      ref={ref}
      className={s.textarea}
      data-invalid={invalid || undefined}
      aria-invalid={invalid || undefined}
      {...rest}
    />
  );
}
