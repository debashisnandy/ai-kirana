import { useLanguage } from "@/lib/i18n";

interface Props {
  error: string;
  /** The rows below are demo data, not the owner's own rows from an earlier load. */
  isDemo: boolean;
}

/** Error above a board. */
export function DemoNote({ error, isDemo }: Props) {
  const { t } = useLanguage();
  if (!error) return null;
  return (
    <p
      className="badge badge--red"
      style={{ display: "block", padding: 10, marginBottom: 12 }}
    >
      ⚠ {error} {isDemo && t("boards.demoNote")}
    </p>
  );
}
