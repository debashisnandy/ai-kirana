/**
 * Mock banner (guide §5.3, contract §11.2 rule 3). Responsibility: warn
 * when the AI is not live. Must never: appear for a live backend.
 */
import React from "react";
import { useLanguage } from "../../lib/i18n";
import { Notice } from "../ui/Notice";

/** True only for mock:true or gemini "fake"/"mock" (§9.2 UI test rule). */
export function isMockHealth(
  health:
    | {
        mock: boolean;
        gemini: string;
      }
    | null
    | undefined,
): boolean {
  if (!health) return false;
  return (
    health.mock === true || health.gemini === "fake" || health.gemini === "mock"
  );
}

/** Info notice shown when isMockHealth(health) is true. */
export function MockBanner({
  health,
}: {
  health: { mock: boolean; gemini: string } | null | undefined;
}): React.JSX.Element | null {
  const { t } = useLanguage();
  if (!isMockHealth(health)) return null;
  return (
    <Notice tone="info" testID="mock-banner">
      {t("health.mockBanner")}
    </Notice>
  );
}
