import { useEffect, useRef, type ReactNode, type MouseEvent } from "react";
import { IconButton } from "../icon-button/icon-button";
import s from "./dialog.module.scss";

type Props = {
  open: boolean;
  onClose: () => void;
  title: string;
  /** Translated name of the close button. */
  closeLabel?: string;
  children?: ReactNode;
};

/** Native <dialog>: Escape and backdrop click close it. */
export function Dialog({
  open,
  onClose,
  title,
  closeLabel = "Close dialog",
  children,
}: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (open && !el.open) {
      if (typeof el.showModal === "function") el.showModal();
      else el.setAttribute("open", "");
    }
    if (!open && el.open) {
      if (typeof el.close === "function") el.close();
      else el.removeAttribute("open");
    }
  }, [open]);
  function onBackdrop(e: MouseEvent<HTMLDialogElement>) {
    if (e.target === ref.current) onClose();
  }
  return (
    <dialog
      ref={ref}
      className={s.dialog}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClose={onClose}
      onClick={onBackdrop}
    >
      <div className={s.dialog__head}>
        <strong>{title}</strong>
        <IconButton icon="close" label={closeLabel} onClick={onClose} />
      </div>
      <div className={s.dialog__body}>{children}</div>
    </dialog>
  );
}
