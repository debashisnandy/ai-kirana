import { useCallback, useState } from "react";

/**
 * Items marked as ordered on this visit. Local only: the app has no operation for
 * it yet, so this must not look like something that was saved.
 */
export function useMarkOrdered() {
  const [ordered, setOrdered] = useState<ReadonlySet<string>>(new Set());
  const markOrdered = useCallback(
    (id: string) => setOrdered((prev) => new Set(prev).add(id)),
    [],
  );
  return { ordered, markOrdered };
}
