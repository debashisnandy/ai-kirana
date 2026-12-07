import type { AnchorHTMLAttributes, MouseEvent } from "react";
import { navigate } from "@/lib/router/navigate";
import type { Route } from "@/lib/router/routes";

type Props = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href"> & {
  to: Route;
};

/**
 * Real anchor with History API navigation on plain left-clicks.
 * Modifier clicks, middle clicks and `target` links fall through to the browser.
 */
export function Link({ to, onClick, target, ...rest }: Props) {
  function handleClick(e: MouseEvent<HTMLAnchorElement>) {
    onClick?.(e);
    if (
      e.defaultPrevented ||
      e.button !== 0 ||
      e.ctrlKey ||
      e.metaKey ||
      e.shiftKey ||
      e.altKey ||
      target
    ) {
      return;
    }
    e.preventDefault();
    navigate(to);
  }
  return <a href={to} target={target} onClick={handleClick} {...rest} />;
}
