# P23: Landing page, `/auth` and `/dashboard`

> **Status:** Phases 1–4 implemented and locally verified (pending QA review and Phase 5 commit/staging/prod release). This document is the full brief: an agent with no other context can do the job from it.
>
> **Goal:**
> - `https://galla-ai.in` shows a landing page that sells Galla to shop owners.
> - Sign-in moves to `/auth`. The dashboard moves to `/dashboard`.
> - Anyone can open the mobile app from the landing page.

---

## 0. How to use this document

1. Read sections 1–4 before you change anything: context, hard rules, decisions and the URL map.
2. Do the phases in §7 **in order**. Each phase ends with a **test gate** (§8). Do not start the next phase while a gate fails.
3. When a fact here does not match the code, trust the code. Write the difference in your notes (§10) and continue if the intent is clear. Stop and ask the operator only for the items in §2 marked **ASK**.
4. At the end, check every box in §11, the definition of done.

---

## 1. Context

### 1.1 Product

**Galla AI** is a voice khata (credit book) for small Indian shops:
- A phone at the shop counter records the counter conversation.
- Galla finds credit (udhaar), payments, items customers asked for, and complaints.
- The owner approves entries and reads a daily report.

The owner can:
- hear the evidence for each entry;
- ask questions about their records in a chat;
- use the app in 12 languages.

### 1.2 Live system (do not break it)

| Host | Serves | Code |
|---|---|---|
| `https://galla-ai.in`, `https://www.galla-ai.in` | Web dashboard, today at `/` with hash routes `#/khata` and the rest | `frontend/` (Vite, React 19, TypeScript, SCSS modules) |
| `https://m.galla-ai.in` | Mobile web app (record, review, dues) | `mobile/` (Expo). **Out of scope: do not change.** |
| `https://api.galla-ai.in` | API gateway | `backend/`. **Out of scope: do not change.** |
| Staging: `https://app-staging.136.68.87.10.sslip.io` (web), `https://m-staging.136.68.87.10.sslip.io` (mobile) | Staging copies | Same code |

**Hosting:**
- GKE Autopilot cluster `galla`, project `build-with-gemini-516904`, region `asia-south1`.
- Releases go through Cloud Build and then Cloud Deploy: staging first, production after a manual approval.
- Release history and lessons are in `first-deploy.md`; the phase tracker is `execution-plan.md`.

### 1.3 Frontend facts you need

| Topic | Where | Notes |
|---|---|---|
| Router | `frontend/src/lib/router/{routes.ts,use-route.ts,navigate.ts}`, `frontend/src/components/link/link.tsx`, `frontend/src/app/router.tsx` | Hash based. `routeFromHash` maps an unknown hash to `/`. `AppRouter` shows `LoginRoute` when `!isAuthed`, else `AppShell` with the page. |
| Files using routes | `app/app.test.tsx`, `app/routes/dashboard.test.tsx`, `app/routes/device.tsx`, `components/layouts/app-shell/{app-shell.test.tsx,bottom-nav.tsx,nav-items.ts,app-shell.tsx}`, `features/dashboard/components/{customers-said,restock-card}.tsx`, `features/khata/components/today-ledger.tsx`, `features/processing/components/process-now-button.test.tsx`, `lib/router/router.test.tsx` | Search again with `grep -rn "navigate(\|<Link\|to=\"/\|routeFromHash\|location.hash" frontend/src`; the list can grow. |
| Login screen | `frontend/src/app/routes/login.tsx`, `features/auth/components/{sign-in-panel,register-shop-form}.tsx` | Google sign-in uses a **popup** (`lib/identity/firebase-identity.ts`), so no redirect URL is involved. |
| Session | `frontend/src/lib/session/session-context.tsx` (`useSession().isAuthed`) | Identity code is unchanged by this work. |
| Design tokens | `frontend/src/design/{tokens.css,_mixins.scss,fonts.css,base.css}` | Component styles may use **only** semantic `--color-*` tokens; `design/tokens.test.ts` enforces it. Use the existing space, radius, type and motion scales. |
| UI kit | `frontend/src/components/ui/*` | Button, Card, Stamp, Sticker, Ledger, Waveform, Notice, Icon, IconButton, Dialog, Meter and more. Each has a test. The dev gallery is at `#/ui`. |
| i18n | `frontend/src/lib/i18n.tsx`, `lib/pipeline-copy.ts` | `UI_LANGUAGES` has 12 codes: `en-IN`, `bn-IN`, `hi-IN`, `ta-IN`, `te-IN`, `kn-IN`, `ml-IN`, `mr-IN`, `gu-IN`, `pa-IN`, `or-IN`, `as-IN`. `en`, `bn`, `hi` and `ta` are full; the other 8 are `partial(...)` with English fallback. The selected language is stored in `localStorage` key `vbk_lang`. |
| Fonts | `frontend/public/fonts/` | All Indic faces are already bundled. |
| App mark | `mobile/src/design/AppMark.tsx` | Ledger book with a waveform, red spine and haldi bookmark; viewBox 120×120, `BARS = [14,30,44,24,36,18]`. The web has no copy yet. |
| Web server | `frontend/nginx.conf` | `try_files $uri $uri/ /index.html` already serves any path as the app, so `/auth` and `/dashboard/*` need no server change. |
| Page shell | `frontend/index.html` | Title "Galla AI"; no meta description, favicon or Open Graph tags yet. |
| UI design history | `revamp-ui-plan.md` | The design language, motion rules and component API rules. Follow them. |

---

## 2. Hard rules

**Scope**
1. Change only `frontend/`, the docs listed in §9, and the web checks in `deploy/skaffold.yaml` and `deploy/k8s_hosts.py` (§7, Phase 5). Do not change `backend/`, `mobile/`, `deploy/terraform/` or the Kubernetes manifests.
2. **No new runtime dependencies** in `frontend/package.json`. The QR code is a static SVG file generated once (§7, task 3.6).

**Copy**

3. **No technology on the landing page.** Do not name or describe the AI model, the cloud, hosting, speech engine, database, queues or any framework. No "powered by". "AI" appears only inside the brand name "Galla AI". The banned-word test (§8.2) enforces this.
4. **No invented claims.** Use only the claims in §5.3: no percentages, prices, user counts, testimonials or logos of other companies.
5. **English copy is final** as written in §5.2. Small fixes (typos, a word that does not fit at 360 px) are allowed; record them in your notes. A change in meaning is an **ASK**.
6. **Translations:** you write all 11 translations yourself, and they go live as written; no human review step. Rules are in §6.3.

**Design**

7. Reuse the existing tokens, fonts and components. No new colours, fonts or shadow styles. Landing-only components go in `frontend/src/features/landing/`.

**Testing**

8. All build and test commands run in **Docker** (see `README.md`, "Docker-only run"). A host `npm` run does not count as a pass.
9. Never weaken a test to make it pass: no `.skip`, `.only` or deleted assertions. When a test asserts old hash URLs, rewrite it to assert the new paths with the same intent.

**Git and secrets**

10. Do not commit or push unless the operator asks. When asked, use a normal commit message and **never add a `Co-Authored-By` trailer**. Never commit secrets, `.env*`, `terraform.tfvars` or plan files.
11. Release `make` targets refuse an unclean tree. To release, the work must be committed: **ASK** the operator before committing.

**Production**

12. Promoting to production needs the operator's explicit approval in this conversation (**U10**). Never approve a production rollout without it. An approval from an earlier release does not count.
13. Do not touch the judge demo shop `shop-c57d64faaf61`: no resets, no uploads, no edits.

**Records**

14. Log what you did, with dates and results, in `first-deploy.md` (journey) and `execution-plan.md` (P23 row). See §9.

---

## 3. Decisions (final)

| Item | Decision |
|---|---|
| Domain | `galla-ai.in` and `www.galla-ai.in`. No new DNS, certificates or Ingress rules. |
| URL style | Real paths (History API). Old `#/…` links redirect. |
| Landing languages | All 12 UI languages, each complete, with no English fallback for `landing.*` keys. |
| Main button | **Get started** → `/auth`. |
| Mobile entry point | Header link, hero button, and an **always-visible "Try it on your phone"** section. That section explains that the phone stays at the shop counter and records, and the results appear on the dashboard. It has a QR code on wide screens. |
| Demo login | The landing page tells visitors with a demo login to use it on both the phone and the dashboard. It **never** shows credentials. |
| Contact | None: no email, phone or WhatsApp. |
| Brand | "Galla AI" with the app mark, final. No extra tagline on the share image beyond the hero headline. |
| Translations | Agent-written, live as written. |
| Mobile web, API, backend | No change. |

---

## 4. URL map

| Path | Signed out | Signed in |
|---|---|---|
| `/` | Landing page | Landing page; the header button reads **Open dashboard** (→ `/dashboard`) |
| `/auth` | Sign-in and shop registration (today's `LoginRoute`) | Redirect (replace) to `next` when it is a valid dashboard path, else `/dashboard` |
| `/auth?next=/dashboard/khata` | Same; after sign-in or registration, go to `next` | As above |
| `/dashboard` | Redirect (replace) to `/auth?next=%2Fdashboard` | Dashboard home (today's `/`) |
| `/dashboard/device`, `/dashboard/khata`, `/dashboard/customers`, `/dashboard/transcripts`, `/dashboard/demand`, `/dashboard/feedback`, `/dashboard/reports`, `/dashboard/chat`, `/dashboard/settings` | Redirect to `/auth?next=<path>` | The same page as today's `#/device` … `#/settings` |
| Any URL with hash `#/x`, where `/x` is an old route | Replace with `/dashboard/x` (`#/` → `/dashboard`), then apply this table | Same |
| `#/ui` (development build only) | UI gallery, unchanged | Same |
| Any other path, including a trailing slash such as `/dashboard/` | Not-found page with links **Home** (`/`) and **Dashboard** (`/dashboard`) | Same |

**Rules:**
- **Valid `next`:** an exact path from the `/dashboard…` rows above. Anything else, such as `//evil.com`, `https://…`, `/auth` or an unknown path, is ignored and `/dashboard` is used.
- **Sign-out:** goes to `/auth` (replace).
- **Query strings and hashes** other than legacy routes are kept on navigation; no page uses them today.
- **Page title** (`document.title`): landing `landing.meta.title`; auth "Sign in · Galla AI"; dashboard pages "<nav label> · Galla AI"; not-found "Page not found · Galla AI". The labels come from i18n.

---

## 5. Landing page content

### 5.1 Sections, top to bottom

| # | Section | Contents |
|---|---|---|
| 1 | **Header** (red binding band, sticky) | Left: app mark (32 px) and the wordmark "Galla AI", linking to `/`. Right: language selector (existing `LanguageSelect`), **Mobile app** link (`https://m.galla-ai.in`, same tab), **Sign in** button (→ `/auth`) or **Open dashboard** when signed in. Under 720 px: the language selector and Mobile app link move into a menu (existing `Dialog` as a sheet, opened by an `IconButton` labelled `landing.nav.menu`); the Sign in button stays visible. |
| 2 | **Hero** | `h1` from `landing.hero.title`, the body text, **Get started** (primary yellow, → `/auth`) and **Open the mobile app** (secondary, → `https://m.galla-ai.in`). A static ledger card titled `landing.hero.card.title` with 3 rows: Ramesh credit ₹500, Mishra ji paid ₹100, Pepsodent asked/not in stock. The last row has a "Needs review" stamp, plus a small waveform decoration. It uses `Ledger`, `Stamp` and `Waveform`; the data is hard-coded, with no API call. Amounts use the mono font and the credit and payment colours. |
| 3 | **Problem** | `h2` `landing.problem.title`, then 3 cards: credit, demand, feedback. |
| 4 | **How it works** | `h2` and 3 numbered steps. |
| 5 | **What you get** | `h2` and 6 benefit cards, each with an existing `Icon`: `khata`, `demand`, `chat`, `reports`, `spark`, `mic`. If one of these names is missing, pick the nearest existing icon. |
| 6 | **You stay in control** | `h2` and 4 short points, each with a check icon. |
| 7 | **Languages** | `h2`, body text, then the 12 language names from `UI_LANGUAGES` labels, each shown in its own script with `lang` set on the element so the right font loads. |
| 8 | **Try it on your phone** (always visible, `id="try"`) | `h2`, body text (the phone stays at the counter and records; results appear on the dashboard), the no-install note, and the demo-login note. Buttons: **Open the mobile app** (primary, → `https://m.galla-ai.in`) and **Open the dashboard** (secondary, → `/auth`). On screens ≥ 720 px a QR code of `https://m.galla-ai.in` (about 160 px, captioned `landing.try.qr`). |
| 9 | **Final call** | `h2` `landing.final.title` and the **Get started** button. |
| 10 | **Footer** | Wordmark, links: Sign in (`/auth`), Mobile app (`m.galla-ai.in`), and `landing.footer.rights`. |

Use one `h1` and keep headings in order. Each section is a `<section aria-labelledby>`.

### 5.2 English copy (final): `landing.*` keys

Use these keys exactly. The `{amount}` and `{n}` placeholders use the existing i18n interpolation; check `i18n.tsx` for its syntax.

```text
landing.meta.title            Galla AI: the khata that writes itself
landing.meta.description      Talk to customers as usual. Galla notes every udhaar, payment, request and complaint, and gives you a clear report every morning.
landing.nav.home              Galla AI home
landing.nav.menu              Menu
landing.nav.mobile            Mobile app
landing.nav.signIn            Sign in
landing.nav.openDashboard     Open dashboard
landing.hero.title            You talk to customers. Galla writes the khata.
landing.hero.body             Every udhaar, every payment, every “do you have…?” is noted while you serve. You check it and approve it.
landing.hero.cta              Get started
landing.hero.mobileCta        Open the mobile app
landing.hero.card.title       Today’s khata
landing.hero.card.credit      Ramesh · credit
landing.hero.card.paid        Mishra ji · paid
landing.hero.card.asked       Pepsodent · asked, not in stock
landing.hero.card.review      Needs review
landing.problem.title         A busy counter loses money in three ways
landing.problem.credit.title  Forgotten udhaar
landing.problem.credit.body   Credit given in a rush and never written down.
landing.problem.demand.title  Missed sales
landing.problem.demand.body   A customer asked for it. You didn’t have it. Nobody noted it.
landing.problem.feedback.title Unheard complaints
landing.problem.feedback.body “The milk was bad.” Next week, that customer shops somewhere else.
landing.steps.title           How it works
landing.steps.one.title       Keep your phone at the counter
landing.steps.one.body        Open the Galla mobile app, start recording and leave the phone near the till.
landing.steps.two.title       Serve as usual
landing.steps.two.body        Talk to customers the way you always do, in your own language.
landing.steps.three.title     Approve in the morning
landing.steps.three.body      Check yesterday’s entries on your dashboard, approve them, and your book is up to date.
landing.benefits.title        What you get
landing.benefits.khata.title  Never forget an udhaar
landing.benefits.khata.body   Who owes you what, always up to date.
landing.benefits.restock.title Know what to restock
landing.benefits.restock.body See what customers asked for, and when.
landing.benefits.feedback.title Hear complaints early
landing.benefits.feedback.body Spot quality problems before customers leave.
landing.benefits.report.title A report every morning
landing.benefits.report.body  Yesterday’s dues, payments and requests on one page.
landing.benefits.ask.title    Ask your khata
landing.benefits.ask.body     “Who owes me more than ₹500?” Get the answer from your own records.
landing.benefits.proof.title  Proof for every entry
landing.benefits.proof.body   Read the exact words, and listen to that moment again.
landing.trust.title           You stay in control
landing.trust.approve         Nothing goes into your book until you approve it.
landing.trust.review          Entries Galla is not sure about are marked for you to check.
landing.trust.private         Personal conversations are removed automatically. Only shop talk is kept.
landing.trust.india           Your shop’s data is stored in India.
landing.languages.title       Speak the way you speak
landing.languages.body        Talk in your own language, even when you mix it with Hindi or English. Use Galla in any of these 12 languages:
landing.try.title             Try it on your phone
landing.try.body              Open the Galla mobile app on a phone, start recording and keep the phone at your shop counter. It records while you serve, and your khata, customer requests and reports appear on your dashboard.
landing.try.noInstall         It opens in the phone’s browser. No install needed.
landing.try.demo              Have a demo login? Use the same login on the phone and on the dashboard.
landing.try.mobileCta         Open the mobile app
landing.try.dashboardCta      Open the dashboard
landing.try.qr                Scan to open on your phone
landing.final.title           Start your khata today
landing.final.cta             Get started
landing.footer.rights         © 2026 Galla AI
landing.notFound.title        This page does not exist
landing.notFound.body         Go to the home page or to your dashboard.
landing.notFound.home         Home
landing.notFound.dashboard    Dashboard
auth.meta.title               Sign in · Galla AI
common.pageTitle              {page} · Galla AI
```

The amounts ₹500 and ₹100 in the hero card are data, not copy. Format them with the existing money formatter.

### 5.3 Allowed claims

Every claim must map to a feature that exists. Do not add claims outside this table.

| Claim | Feature that proves it |
|---|---|
| Credit and payments are noted from the conversation | Khata extraction and confirmed balances |
| Items customers asked for | Demand board and heatmap |
| Complaints | Feedback board |
| A report every morning | Reports page, daily report |
| Ask your khata | Chat, answered from the shop's records |
| Read the words, hear the moment | Excerpt and evidence audio on each khata entry |
| Nothing enters the book until approved; unsure entries are marked | Confirm flow and Needs review |
| Personal conversations removed | Transcript redaction and audio cut (ADR-013) |
| Data stored in India | All storage in Mumbai (`asia-south1`) |
| Use Galla in 12 languages; mixed speech | `UI_LANGUAGES`; multilingual transcripts |
| Opens in the phone's browser, no install | `https://m.galla-ai.in` |

---

## 6. Design and translation rules

### 6.1 Visual

- **Look:** the red binding band for the header; the paper surface for the page; ruled-paper lines inside the hero card; 2.5 px ink borders and hard offset shadows on cards; yellow (`--color-highlight`) for primary buttons. It must look like the dashboard (`frontend/src/app/routes/dashboard.tsx`) and the login card (`login.module.scss`).
- **Layout:**
  - phone first: one column under 720 px;
  - 2 columns for problem and steps at 720 px and up, 3 columns at 1024 px and up;
  - benefits use 2 columns, then 3;
  - maximum content width 1120 px, centred;
  - use the breakpoint mixins in `_mixins.scss`.
- **Motion:** sections fade and rise once when they first scroll into view (`IntersectionObserver`, `--motion-enter`, `--ease-out`). This is off under `prefers-reduced-motion`. No carousels, no auto-play, no parallax.
- **Accessibility:**
  - skip link (reuse `nav.skip`); `header`, `main` and `footer` landmarks;
  - visible focus (`--color-focus`, `--color-focus-on-binding` on red);
  - every target at least `--tap-sm`, and primary buttons `--tap-min`;
  - colour contrast of at least 4.5:1 for text;
  - the QR image has `alt` from `landing.try.qr`, and a text link to the same URL sits next to it.

### 6.2 App mark, favicon, metadata

- **App mark:** create `frontend/src/components/app-mark/app-mark.tsx`, an inline SVG with the same geometry as `mobile/src/design/AppMark.tsx`, using `currentColor` and CSS tokens rather than hex values. Add a test that its bar heights and viewBox equal the mobile file's values (read the mobile file as text in the test, as `mobile/src/design/parity.test.ts` does the other way).
- **Favicon:** `frontend/public/favicon.svg`, the same mark with the hex values from `tokens.css` primitives. Public files are not covered by the token test.
- **`frontend/index.html`:**
  - `<meta name="description">`;
  - `<meta name="theme-color" content="#c8102e">`;
  - `<link rel="icon" href="/favicon.svg" type="image/svg+xml">`;
  - Open Graph tags: `og:title`, `og:description`, `og:type=website`, `og:url=https://galla-ai.in/`, `og:image=https://galla-ai.in/og-image.png`;
  - `twitter:card=summary_large_image`.
  - Use the English meta strings here; the app updates `document.title` and `<html lang>` at runtime.
- **Share image:** `frontend/public/og-image.png`, 1200×630, red binding band, app mark, "Galla AI" and the hero headline in the dashboard style. Make it as an SVG first, then convert it to PNG in Docker, for example `docker run --rm -v "$PWD/frontend/public:/w" -w /w node:20-alpine sh -c "npx --yes @resvg/resvg-js-cli@2 og-image.svg og-image.png"`. Commit only the PNG. If the converter is not available, **ASK** before using another tool.

### 6.3 Translations

- **Where:** new file `frontend/src/lib/landing-copy.ts` exports one `landing.*` dictionary per language code, for all 12. `i18n.tsx` merges it into each language's dictionary, the same way it uses `pipeline-copy.ts`. The `auth.meta.title` and `common.pageTitle` keys follow the same rule.
- **Style:**
  - Short, plain sentences, as a shopkeeper speaks.
  - Use the word shopkeepers use: *khata* and *udhaar* in Hindi, Marathi, Gujarati and Punjabi; *বাকি* / *ধার* / *খাতা* in Bengali and Assamese; the normal local words in Tamil, Telugu, Kannada, Malayalam and Odia.
  - Keep the brand "Galla AI" / "Galla" in Latin letters in every language.
  - Keep ₹ amounts and "Pepsodent" as they are.
  - Keep the meaning of §5.2 exactly; no new claims.
  - Read each Indic headline at 360 px and shorten the wording if it overflows. Never shrink the font.
- **Completeness:** every key in §5.2 exists and is non-empty in all 12 dictionaries; a test enforces it (§8.2).

---

## 7. Implementation steps

All paths are relative to the repo root. Each step lists its **done when** condition.

### Phase 1: Path router (dashboard keeps working, at new URLs) — DONE

- [x] 1.1 **`frontend/src/lib/router/routes.ts`**
- `APP_PAGES = ["", "/device", "/khata", "/customers", "/transcripts", "/demand", "/feedback", "/reports", "/chat", "/settings"]`;
- `APP_ROUTES` = `"/dashboard" + page`;
- `PUBLIC_ROUTES = ["/", "/auth"]`;
- type `Route` is the union of both;
- `routeFromPath(pathname): Route | "not-found"` (exact match only);
- `legacyHashTarget(hash): Route | null` (`#/khata` → `/dashboard/khata`, `#/` and `#` → `/dashboard`; `#/ui` → `null`);
- `safeNext(value): AppRoute` (§4 rules).

*Done when:* router unit tests (§8.1) pass.

- [x] 1.2 **`use-route.ts`:** subscribe to `popstate` and a custom `galla:navigate` event, and read `window.location.pathname` through `routeFromPath`.

- [x] 1.3 **`navigate.ts`:** `navigate(to, { replace?: boolean })` uses `history.pushState` or `replaceState`, does nothing when already at `to`, then dispatches `galla:navigate`.

- [x] 1.4 **`link.tsx`:**
- `href={to}`;
- on click, when it is a plain left-click with no Ctrl, Meta, Shift or Alt and no `target`, call `preventDefault()` and `navigate(to)`;
- otherwise let the browser handle it;
- also allow external `href` links with a separate `ExternalLink`, or reuse a plain `<a>` for `m.galla-ai.in`.

- [x] 1.5 **Legacy redirect:** in `frontend/src/main.tsx`, before the first render, if `legacyHashTarget(location.hash)` returns a route, call `history.replaceState(null, "", target)`.

- [x] 1.6 **`frontend/src/app/router.tsx`:**
- `/` → `LandingRoute` (in Phase 1 a placeholder with a heading and a **Get started** link; the real page comes in Phase 3);
- `/auth` → `AuthRoute`: rename `routes/login.tsx` to `routes/auth.tsx`, with its test and SCSS. When signed in, redirect to `safeNext(next)`;
- `/dashboard*` → today's `AppShell` and page, or a redirect to `/auth?next=…` when signed out;
- `not-found` → `NotFoundRoute`.

Do redirects in an effect with `replace`, and render nothing or a spinner for that frame.

- [x] 1.7 **Dashboard links:** update `nav-items.ts`, `bottom-nav.tsx`, `app-shell.tsx` and every `<Link to>` or `navigate()` call to `/dashboard/…`. Find them with `grep -rn "navigate(\|<Link\|to=\"/" frontend/src`.

- [x] 1.8 **Sign-in and sign-out flow:**
- after sign-in or shop registration, `navigate(safeNext(query.next), { replace: true })`;
- sign-out (the `nav.logout` action) → `navigate("/auth", { replace: true })`.

Find these in `features/auth` and `components/layouts/app-shell`.

- [x] 1.9 **Code splitting:**
- `AuthRoute`, `AppShell` and all dashboard pages are loaded with `React.lazy` from `router.tsx`, so Firebase and React Query code is not in the landing entry chunk;
- `NotFoundRoute` and `LandingRoute` stay eager;
- if the session or identity providers in `app/provider.tsx` import Firebase eagerly, make the identity module load lazily, or keep the providers but make sure the Firebase SDK is dynamically imported. Record what you did.

- [x] 1.10 **`document.title`:** set per route (§4).

- [x] **Gate 1:** §8.1 commands are green. Locally, `/dashboard/khata` works; `/#/khata` lands on `/dashboard/khata`; Back and Forward work; a signed-out visit to `/dashboard/reports` goes to `/auth?next=%2Fdashboard%2Freports` and returns there after sign-in.

### Phase 2: Copy and translations — DONE

- [x] 2.1 Create `frontend/src/lib/landing-copy.ts` with the English dictionary from §5.2.

- [x] 2.2 Write the 11 translations (§6.3) in the same file.

- [x] 2.3 Merge into `i18n.tsx` and add the tests from §8.2.

- [x] **Gate 2:** §8.2 copy tests are green.

### Phase 3: Landing page UI — DONE

- [x] 3.1 `frontend/src/app/routes/landing.tsx` and `landing.module.scss`: page layout, sections and section ids (`id="try"` for section 8).

- [x] 3.2 `frontend/src/features/landing/components/`: `site-header.tsx`, `hero.tsx` (with `hero-ledger-card.tsx`), `problem.tsx`, `steps.tsx`, `benefits.tsx`, `trust.tsx`, `languages.tsx`, `try-on-phone.tsx`, `final-cta.tsx` and `site-footer.tsx`, each with a `.module.scss`. Keep each component small and prop-light (`revamp-ui-plan.md` §5).

- [x] 3.3 `frontend/src/app/routes/not-found.tsx`.

- [x] 3.4 App mark component and its parity test (§6.2).

- [x] 3.5 Favicon, metadata and share image (§6.2).

- [x] 3.6 **QR code:** generate once, in Docker, and commit the SVG:
```sh
docker run --rm -v "$PWD/frontend/public:/out" node:20-alpine \
  npx --yes qrcode@1.5.4 -t svg -o /out/qr-m-galla-ai-in.svg "https://m.galla-ai.in"
```
Show it with `<img src="/qr-m-galla-ai-in.svg">` on a white card (it needs a light background to scan).

**Done when:** a phone camera, or a QR decoder, reads `https://m.galla-ai.in`. If you cannot scan it, decode it in Docker, for example with `zbarimg` from an Alpine package, and record the output.

- [x] 3.7 Scroll-in motion (§6.1), with a reduced-motion test.

- [x] **Gate 3:** §8.1–§8.3 are green, and the visual check (§8.4) is done at 360, 768 and 1280 px in English, Hindi, Bengali and Tamil.

### Phase 4: Checks for deploy — DONE

- [x] 4.1 **`deploy/skaffold.yaml` verify jobs (staging and prod):** keep the curls to `/`, and add the same curl for `/auth` and `/dashboard`. They must return 200 through the SPA fallback.

- [x] 4.2 **`deploy/k8s_hosts.py smoke`:** add `https://<web>/auth` and `https://<web>/dashboard` for the sslip hosts and the domain hosts. Keep its existing tests passing; if it has tests, add a case.

- [x] 4.3 **`deploy/smoke.sh`:** if its web check looks for page text, keep that text available on `/` or point it at `/auth`. Run `bash -n deploy/smoke.sh`.

- [x] 4.4 Run `make -C deploy k8s-check`; it must stay green.

### Phase 5: Release (needs the operator)

- [x] 5.1 **ASK** the operator to approve a commit, then commit (rule 10).

5.2 Build and release to staging. The `gcloud` binary is in `~/google-cloud-sdk/bin`; add it to `PATH`.
```sh
export PATH="$HOME/google-cloud-sdk/bin:$PATH"
make -C deploy release PROJECT=build-with-gemini-516904
```
This runs Cloud Build (`deploy/cloudbuild-gke.yaml`: test gates, 9 images, vulnerability scan) and creates Cloud Deploy release `rel-<tag>`. Staging deploys on its own. Watch it:
```sh
gcloud deploy rollouts list --release=rel-<tag> --delivery-pipeline=galla \
  --region=asia-south1 --project=build-with-gemini-516904
```
- Release and rollout IDs must be at most 63 characters.
- In zsh, write gcloud flags out in full. Do not keep several flags in one shell variable: zsh does not split it (a lesson from P22).

5.3 Do the **staging browser check** (§8.5) on `https://app-staging.136.68.87.10.sslip.io`.

5.4 **ASK the operator for U10** with a short summary of the staging results. Only after an explicit "approve":
```sh
make -C deploy promote PROJECT=build-with-gemini-516904 TAG=<tag>
gcloud deploy rollouts approve rel-<tag>-to-galla-prod-0001 --release=rel-<tag> \
  --delivery-pipeline=galla --region=asia-south1 --project=build-with-gemini-516904
```
Production is a canary. After `canary-25` succeeds, advance each phase yourself:
```sh
gcloud deploy rollouts advance rel-<tag>-to-galla-prod-0001 --release=rel-<tag> \
  --delivery-pipeline=galla --region=asia-south1 --project=build-with-gemini-516904 --phase-id=canary-50
```
Then run the same command with `--phase-id=stable`. Wait for `SUCCEEDED`.

5.5 Production checks:
```sh
make -C deploy gke-smoke PROJECT=build-with-gemini-516904 GKE_ENV=prod
```
Then run §8.5 on `https://galla-ai.in`.

5.6 Docs (§9) and the definition of done (§11).

---

## 8. Testing rules

**General rules:**
- Every phase ends with the full frontend gate, not only the new tests.
- Tests do not call the network.
- Existing tests are updated, never deleted, unless the feature they test is removed; write the reason in your notes.
- When a gate fails, fix the cause and re-run the whole gate. Report failures with the exact output.

### 8.1 Frontend gate (every phase)

From the repo root:
```sh
docker run --rm -v "$PWD/frontend:/app" -w /app node:20-alpine \
  sh -c "npm ci && npm test && npm run build && npm run format:check"
```
All must pass: `vitest run`, `tsc -b && vite build`, and Prettier.

Then check the landing bundle. The entry chunk must not contain Firebase:
```sh
docker run --rm -v "$PWD/frontend:/app" -w /app node:20-alpine \
  sh -c 'f=$(ls dist/assets/index-*.js); ! grep -l "firebase" $f && ls -l dist/assets/*.js'
```
Record the entry chunk size before Phase 1 and after Phase 3 in your notes.

**Required tests by Phase 1:**

| Test file | Cases |
|---|---|
| `lib/router/router.test.tsx` (rewrite) | `routeFromPath` knows every route; `/dashboard/`, `/DASHBOARD`, `/x` → not-found. `legacyHashTarget` for every old route, `#/` and `#`, `#/ui` → null, `#/nope` → `/dashboard`. `safeNext` accepts every app route and rejects `//evil.com`, `https://x`, `/auth`, `/`, `/dashboard/nope` and empty. `navigate` push vs replace, and no-op when already there. `useRoute` follows push, replace and `popstate`, and unsubscribes on unmount. |
| `components/link/link.test.tsx` (new) | `href` is the path; a plain click navigates without reload (`preventDefault` called); Ctrl, Meta, Shift and middle clicks are not intercepted. |
| `app/app.test.tsx` (update) | Signed out at `/dashboard/khata` → `/auth?next=…`; signed in at `/auth` → `/dashboard`; signed in at `/auth?next=/dashboard/reports` → `/dashboard/reports`; sign-out → `/auth`; `/` renders the landing page whether signed in or out; unknown path → not-found. |
| `app-shell.test.tsx`, `dashboard.test.tsx`, `process-now-button.test.tsx`, `auth.test.tsx` (renamed from `login.test.tsx`) | Same intent, new paths. |

### 8.2 Copy tests (from Phase 2): `frontend/src/lib/landing-copy.test.ts`

1. **Complete:** for each of the 12 codes in `UI_LANGUAGES`, every key in the English landing dictionary exists and is non-empty, and there are no extra keys.
2. **Placeholders kept:** each translation has the same `{…}` placeholders as English.
3. **Translated, not copied:** for every non-English language, at least 90% of the values differ from English. Brand, ₹ amounts, "Pepsodent", "Galla AI" and the footer may match.
4. **No technology words.** For all 12 languages, match case-insensitively on word boundaries against this list:

   `gemini, google, vertex, cloud, gke, kubernetes, k8s, docker, llm, gpt, openai, sarvam, firebase, pub/sub, pubsub, graphql, api, sdk, machine learning, neural, speech-to-text, stt, transcription engine, model, algorithm, server, database, postgres, sql, powered by`

   Also, the token `ai` / `AI` must appear only inside "Galla AI". This covers Latin text in every language. Also check the 12 translations by reading them for transliterations such as "जेमिनी" or "क्लाउड", and record that you did.
5. **Claims guard:** no digit appears in English copy except in `₹500` (benefits ask), `12` (languages body) and `2026` (footer). This catches invented numbers.

### 8.3 Component tests (from Phase 3)

- **Landing:**
  - renders one `h1` and all 10 sections, in order;
  - **Get started** buttons link to `/auth`;
  - every mobile link is exactly `https://m.galla-ai.in`;
  - `#try` contains the try body, no-install, demo and QR texts;
  - signed in → header shows **Open dashboard** → `/dashboard`;
  - no element contains an `@` or the word "password", so no credentials appear.
- **Header menu:** under 720 px (mock `matchMedia`), the menu button opens a dialog with the language selector and the Mobile app link; Escape closes it and focus returns to the button.
- **Language switch:** choosing `hi-IN` renders the Hindi hero title, sets `<html lang="hi-IN">` (or the existing behaviour) and stores `vbk_lang`.
- **Languages section:** all 12 labels are shown, each element has its own `lang` attribute.
- **Motion:** with `prefers-reduced-motion: reduce`, no section has the animate class.
- **App mark parity:** viewBox and bar heights equal `mobile/src/design/AppMark.tsx`.
- **Not found:** links to `/` and `/dashboard`.
- **Tokens:** `design/tokens.test.ts` must pass. The new SCSS uses only semantic tokens.

### 8.4 Local visual check (Phase 3)

Run the stack locally:
```sh
docker compose build frontend && docker compose up -d frontend
```
Open `http://localhost:5173/`. With a browser tool (or manually), check widths **360, 768 and 1280 px** in **en-IN, hi-IN, bn-IN and ta-IN**:
- no horizontal scroll;
- no clipped or overlapping text;
- headings wrap cleanly;
- buttons are full-width on phones;
- the QR code shows only at 720 px and up;
- the header menu works on 360 px;
- keyboard-only: Tab from the skip link through every link and button in order, with focus visible on the red band;
- the page looks like the dashboard (same band, borders, shadows, fonts).

Save screenshots to the session scratch folder, list their paths in your notes, and run `docker compose down` after.

### 8.5 Deployed checks (staging, then production)

For each host (staging web host; then `galla-ai.in` and `www.galla-ai.in`):

1. `curl -s -o /dev/null -w '%{http_code}'` returns 200 for `/`, `/auth`, `/dashboard`, `/dashboard/khata` and `/nope`. They are all 200 because the app renders not-found itself.
2. In a browser:
   - the landing page renders;
   - **Get started** → `/auth`;
   - **Open the mobile app** → `m.galla-ai.in` (staging: the staging mobile host is acceptable as the same app; production must be `https://m.galla-ai.in`);
   - `/dashboard/khata` signed out → `/auth?next=…`;
   - `/#/khata` → `/dashboard/khata`.
3. **Sign-in (production):** the operator signs in with the demo login, or you do so only if the operator gives you the session method used in P22 (`scripts/judge-session.py` is API-only and does not test the web flow). The dashboard opens at `/dashboard` and all 10 pages load from the nav. Do not change any data in the demo shop.
4. `https://m.galla-ai.in` and `https://api.galla-ai.in/health` are unchanged (200; health `status: ok`).

---

## 9. Docs to update

| File | Change |
|---|---|
| `README.md`, "For judges" | Landing page: `https://galla-ai.in`. Sign in: `https://galla-ai.in/auth`. Mobile: `https://m.galla-ai.in`. One line: "Keep the phone at the counter and record; results appear on the dashboard." |
| `docs/judge-test-cases.md` | Dashboard links → `https://galla-ai.in/auth`; any page path → `/dashboard/<page>`. |
| `docs/demo-runbook.md` | Same URL changes. |
| `execution-plan.md` | Add a **P23 Landing page, `/auth`, `/dashboard`** row (status, release name, link to this file) and a short status paragraph. |
| `first-deploy.md` | Journey: dated entries for each phase's gate result, the release name, the staging and prod rollout results, the checks with their output, and any problem and its fix. |
| `landing-page-plan.md` | Change the status line at the top to done, with the release name. |

---

## 10. Notes the agent keeps

Keep a running list, for example `p23-dev.md` at the repo root (the repo's convention is `pNN-dev.md`), with:
- each gate's command and result;
- bundle sizes before and after;
- facts in this plan that did not match the code;
- copy fixes;
- screenshot paths;
- release and rollout IDs.

---

## 11. Definition of done

- [ ] `/` shows the landing page on `galla-ai.in` and `www.galla-ai.in`, in all 12 languages, with no technology words.
- [ ] **Get started** → `/auth`. The sign-in and shop registration flows work there.
- [ ] Dashboard pages live at `/dashboard` and `/dashboard/<page>`. Signed-out visits go to `/auth?next=…` and come back after sign-in. Sign-out goes to `/auth`.
- [ ] Old `#/…` links redirect. Unknown paths show not-found.
- [ ] "Try it on your phone" is always visible. It explains that the phone stays at the counter and records, and that results appear on the dashboard. It links to `https://m.galla-ai.in` and shows a working QR code on wide screens. No credentials appear anywhere.
- [ ] The design matches the dashboard and mobile app (tokens test green; visual check done).
- [ ] The landing entry chunk does not contain Firebase.
- [ ] Every gate in §8 is green, with output recorded. Staging and production checks (§8.5) passed.
- [ ] Production released with the operator's U10 approval; rollout `SUCCEEDED`; `gke-smoke GKE_ENV=prod` green.
- [ ] `m.galla-ai.in`, `api.galla-ai.in` and the demo shop data are unchanged.
- [ ] Docs in §9 updated; journey logged; nothing committed or pushed without the operator's request, and no co-author trailer.

---

## 12. Risks

| Risk | Mitigation |
|---|---|
| Old bookmarks and shared `#/…` links break | Legacy redirect (1.5), with tests |
| Sign-in or registration loses its place | `next` handling, with tests; identity code unchanged; staging sign-in check |
| Open redirect through `next` | `safeNext` allows only exact dashboard paths, with tests |
| Landing page slow on phones | Dashboard and Firebase load lazily; entry chunk check (§8.1) |
| Machine-like translations | Short, plain source sentences; the 360 px reading pass; operator accepted agent drafts as final |
| Copy promises more than the product does | §5.3 claim table and the digit and claim tests |
| New Google users cannot register | The OAuth consent screen is in Testing mode, so only listed test users can use Google sign-in; email and password sign-in is unaffected. Not in scope; tell the operator if seen. |
| Search engines see little content (client-rendered) | Static meta and Open Graph tags in `index.html`. Build-time pre-rendering is out of scope. |
