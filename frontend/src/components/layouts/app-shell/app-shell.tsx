import type { ReactNode } from "react";
import { LanguageSelect } from "@/components/language-select/language-select";
import { Link } from "@/components/link/link";
import { useLanguage } from "@/lib/i18n";
import { useRoute } from "@/lib/router/use-route";
import { useSessionActions } from "@/lib/session/session-context";

const LINKS = [
  ["/", "🏠", "nav.dashboard"],
  ["/device", "🎙️", "nav.device"],
  ["/khata", "📒", "nav.khata"],
  ["/demand", "🛒", "nav.demand"],
  ["/feedback", "💬", "nav.feedback"],
  ["/reports", "📊", "nav.reports"],
  ["/chat", "🤖", "nav.chat"],
  ["/settings", "⚙️", "nav.settings"],
] as const;

export function AppShell({ children }: { children: ReactNode }) {
  const { t } = useLanguage();
  const route = useRoute();
  const { logout } = useSessionActions();
  return (
    <div className="app-shell">
      <aside className="app-shell__sidebar">
        <div className="app-shell__brand">
          <span className="waveform waveform--mini" aria-hidden="true">
            {[10, 18, 8, 20, 12].map((h, i) => (
              <span key={i} className="waveform__bar" style={{ height: h }} />
            ))}
          </span>
          Voice Book Keeper
        </div>
        <div className="app-shell__shop">Mondal Store • Nadia</div>
        <div style={{ margin: "10px 0" }}>
          <LanguageSelect />
        </div>
        <nav className="app-shell__nav">
          {LINKS.map(([r, icon, key]) => (
            <Link
              key={r}
              to={r}
              className={
                "app-shell__link" +
                (route === r ? " app-shell__link--active" : "")
              }
            >
              {icon} {t(key)}
            </Link>
          ))}
        </nav>
        <button className="btn btn--ghost app-shell__logout" onClick={logout}>
          {t("nav.logout")}
        </button>
      </aside>
      <main className="app-shell__main">{children}</main>
    </div>
  );
}
