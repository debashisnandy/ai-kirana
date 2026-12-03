import { useRef, type KeyboardEvent } from "react";
import type { IconName } from "../icon/icon";
import { Icon } from "../icon/icon";
import s from "./segmented-tabs.module.scss";

export type SegmentedTabsItem = { id: string; label: string; icon?: IconName };
type Props = {
  items: SegmentedTabsItem[];
  value: string;
  onChange: (id: string) => void;
  label: string;
  /** Id of the element the tabs filter: makes it their tabpanel. */
  panelId?: string;
};

/** Id of one tab, so its panel can be labelled by it. */
export const tabId = (panelId: string, id: string) => `${panelId}-tab-${id}`;

export function SegmentedTabs({
  items,
  value,
  onChange,
  label,
  panelId,
}: Props) {
  const refs = useRef<(HTMLButtonElement | null)[]>([]);
  function onKey(e: KeyboardEvent, i: number) {
    let next: number | null = null;
    if (e.key === "ArrowRight") next = (i + 1) % items.length;
    if (e.key === "ArrowLeft") next = (i - 1 + items.length) % items.length;
    if (e.key === "Home") next = 0;
    if (e.key === "End") next = items.length - 1;
    if (next === null) return;
    e.preventDefault();
    onChange(items[next].id);
    refs.current[next]?.focus();
  }
  return (
    <div className={s["segmented-tabs"]} role="tablist" aria-label={label}>
      {items.map((item, i) => (
        <button
          key={item.id}
          ref={(el) => {
            refs.current[i] = el;
          }}
          role="tab"
          id={panelId ? tabId(panelId, item.id) : undefined}
          aria-controls={panelId}
          aria-selected={item.id === value}
          tabIndex={item.id === value ? 0 : -1}
          className={s["segmented-tabs__tab"]}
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
