import { useEffect, useRef, useState } from "react";

function prefersReducedMotion(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function")
    return false;
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/**
 * Scroll-in entrance hook for landing sections (P23 §6.1, §8.3).
 * Off under `prefers-reduced-motion: reduce`: returns `animate: false` so no
 * animate class is applied and the section stays immediately visible.
 */
export function useReveal<T extends HTMLElement = HTMLElement>() {
  const ref = useRef<T>(null);
  const reduced = prefersReducedMotion();
  const supported = typeof IntersectionObserver !== "undefined" && !reduced;
  const [visible, setVisible] = useState(!supported);

  useEffect(() => {
    if (!supported) {
      setVisible(true);
      return;
    }
    const el = ref.current;
    if (!el) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setVisible(true);
          observer.disconnect();
        }
      },
      { threshold: 0.08, rootMargin: "0px 0px -24px 0px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [supported]);

  return { ref, animate: supported, visible };
}
