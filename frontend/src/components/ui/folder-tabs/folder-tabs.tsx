import { useRef, type KeyboardEvent } from "react";
import type { IconName } from "../icon/icon";
import { Icon } from "../icon/icon";
import s from "./folder-tabs.module.scss";

export type FolderTabsItem = { id: string; label: string; icon?: IconName };
type Props = {
  items: FolderTabsItem[];
  value: string;
  onChange: (id: string) => void;
  label: string;
};

export function FolderTabs({ items, value, onChange, label }: Props) {
  const refs = useRef<(HTMLButtonElement | null)[]>([]);
  function onKey(e: KeyboardEvent, i: number) {
    let next: number | null = null;
    if (e.key === "ArrowRight") next = (i + 1) % items.length;
    if (e.key === "ArrowLeft") next = (i - 1 + items.length) % items.length;
    if (next === null) return;
    e.preventDefault();
    onChange(items[next].id);
    refs.current[next]?.focus();
  }
  return (
    <div className={s["folder-tabs"]} role="tablist" aria-label={label}>
      {items.map((item, i) => (
        <button
          key={item.id}
          ref={(el) => {
            refs.current[i] = el;
          }}
          role="tab"
          aria-selected={item.id === value}
          tabIndex={item.id === value ? 0 : -1}
          className={s["folder-tabs__tab"]}
          data-active={item.id === value || undefined}
          onClick={() => onChange(item.id)}
          onKeyDown={(e) => onKey(e, i)}
        >
          {item.icon ? <Icon name={item.icon} size="sm" /> : null}
          {item.label}
        </button>
      ))}
    </div>
  );
}
