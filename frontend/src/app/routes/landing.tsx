import { useRef } from "react";
import { Benefits } from "@/features/landing/components/benefits";
import { FinalCta } from "@/features/landing/components/final-cta";
import { Hero } from "@/features/landing/components/hero";
import { Languages } from "@/features/landing/components/languages";
import { Problem } from "@/features/landing/components/problem";
import { SiteFooter } from "@/features/landing/components/site-footer";
import { SiteHeader } from "@/features/landing/components/site-header";
import { Steps } from "@/features/landing/components/steps";
import { Trust } from "@/features/landing/components/trust";
import { TryOnPhone } from "@/features/landing/components/try-on-phone";
import { useLanguage } from "@/lib/i18n";
import s from "./landing.module.scss";

/** Public landing page at `/` (P23 §5.1). */
export function LandingRoute() {
  const { t } = useLanguage();
  const mainRef = useRef<HTMLElement>(null);

  return (
    <div className={s.landing}>
      <a
        href="#main-content"
        className={s.landing__skip}
        onClick={(e) => {
          e.preventDefault();
          mainRef.current?.focus();
        }}
      >
        {t("nav.skip")}
      </a>
      <SiteHeader />
      <main
        id="main-content"
        ref={mainRef}
        tabIndex={-1}
        className={s.landing__main}
      >
        <Hero />
        <Problem />
        <Steps />
        <Benefits />
        <Trust />
        <Languages />
        <TryOnPhone />
        <FinalCta />
      </main>
      <SiteFooter />
    </div>
  );
}
