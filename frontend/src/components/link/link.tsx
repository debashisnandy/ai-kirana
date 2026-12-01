import type { AnchorHTMLAttributes } from "react";
import type { Route } from "@/lib/router/routes";

type Props = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href"> & {
  to: Route;
};

/** A real anchor, so open-in-new-tab, the keyboard and Back all work natively. */
export function Link({ to, ...rest }: Props) {
  return <a href={`#${to}`} {...rest} />;
}
