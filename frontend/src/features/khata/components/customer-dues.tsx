import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";

export function CustomerDues({ dues }: { dues: Record<string, number> }) {
  const { t } = useLanguage();
  return (
    <div className="grid grid--3">
      {Object.entries(dues).map(([n, v]) => (
        <div key={n} className="card">
          <div style={{ color: "#9aa7b4" }}>{n}</div>
          <div
            style={{
              fontSize: 24,
              fontWeight: 900,
              color: v > 0 ? "#c0392b" : "#1a7a4c",
            }}
          >
            {formatINR(Math.max(0, v))} {t("khata.dueSuffix")}
          </div>
        </div>
      ))}
    </div>
  );
}
