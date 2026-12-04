# UI Revamp Plan: Haal Khata

**Chosen direction:** Option C, *Haal Khata*. The app is bound in red cloth like a khata book, with ruled ledger paper, thick ink borders, hard offset shadows, haldi-yellow highlights, and Bangla type alongside English.
**Reference demo:** https://claude.ai/artifact/H35m79rDi4Lc7kmCwThhxG (option C)
**Scope:** `frontend/` only. No backend or GraphQL contract changes.
**Rule from README:** every build and test runs through Docker. A host `npm` run doesn't count as a pass.

---

## 1. Where we are today

| Area | Current state | Problem |
|---|---|---|
| Styling | `styles/_variables.scss` (SCSS vars), `main.scss` (382 lines, global BEM-ish classes), `demos.scss` (old demo A/B/C) | SCSS variables vanish at build time, so nothing can be themed at runtime. Class names are global, so `.card` and `.badge` collide across pages. |
| Inline styles | 68 inline `style={{…}}` blocks across pages, many with hard-coded colors (`#9aa7b4`) | The design can't be changed in one place. |
| Icons | Emoji (`🏠 🎙️ 📒`) | They render differently on every Android build and look dated. |
| Components | `PageHead` and `ConfBadge` live inside `AppShell.tsx`. Buttons, cards and badges are plain class strings. | No shared component API, and each page re-invents its layout. |
| Errors / feedback | Each page has its own `err` state, rendered as `<p className="badge badge--red">` | Load errors and action results look identical, there's no success feedback, and nothing is announced to screen readers. |
| Navigation | `App` passes a `navigate` prop to `AppShell` and `DashboardPage` | This is prop drilling, and it grows with every page that links somewhere. |
| Shop context | `MOCK_SHOP.id` is imported directly in all five page files | A mock constant is acting as the session. It's hidden coupling. |
| i18n | `LanguageProvider` is mounted in two branches (login and shell), so it remounts at login. Its `t` and context value are re-created every render. | Every `useLanguage()` consumer re-renders on any provider render. |
| Dead code | `DemoDashboards.tsx`, `demos.scss`, `#/demo-a…c` routes | These are no longer needed now that the direction is chosen. |

---

## 2. Target architecture

Follows the team standards in the `code-reviewer` agent: [bulletproof-react](https://github.com/alan2207/bulletproof-react) folders, TanStack Query for server state, BEM in SCSS, one component per file, no `any`. File names are kebab-case.

```
frontend/src/
├── app/                      # composition root: may import everything below
│   ├── index.tsx             # <AppProvider><AppRouter/></AppProvider>
│   ├── provider.tsx          # QueryClient → Language → Toast → Session → Router
│   ├── router.tsx            # route → page
│   └── routes/               # one file per page
├── components/               # shared across features
│   ├── ui/                   # global generic components: know NOTHING about khata, api or i18n
│   ├── layouts/              # AppShell: red binding, folder tabs, mobile tab bar (slots, no features)
│   └── language-select/ …    # shared components that do need i18n
├── design/                   # tokens.css, fonts.css, base.css, _mixins.scss (no React)
├── features/<area>/          # api/ (TanStack Query hooks), hooks/, components/
├── lib/                      # api client, i18n, router, session, query-client, helpers, mock
├── testing/                  # test setup and helpers
└── styles/                   # legacy SCSS, deleted in Phase 6
```

**Dependency direction** (one way): `app → features → components, lib, design`.

- `components/ui` never imports from `lib/`, `features/` or `app/`. Text arrives already translated.
- A feature never imports another feature. Routes compose features.
- Import components from their own file (`@/components/ui/button`). There is no barrel file, because barrels defeat Vite's tree-shaking.
- Where a snippet below still says `src/ui`, `data-variant` or `useState` + `gql` for server data, these standards win.

---

## 3. Design tokens

### 3.1 Three tiers

Tokens are **CSS custom properties**, not SCSS variables, so they exist at runtime, can be inspected in DevTools, and can be overridden per subtree (for example, a red binding area versus a paper area).

| Tier | Example | Who may use it |
|---|---|---|
| **1. Primitive**: raw values with no meaning | `--red-600: #c8102e`, `--haldi-400: #ffc928` (palette only; scales such as `--space-4` are used directly) | `tokens.css` only |
| **2. Semantic**: what the value is *for* | `--color-credit`, `--color-surface`, `--shadow-hard-md` | All component styles |
| **3. Component**: local knobs | `--btn-bg`, `--btn-shadow` (declared inside `Button.module.scss`) | That component and its variants |

The rule is that a component stylesheet never contains a raw color or a palette primitive (`--red-600`, `--ink-900` …). The space, radius, type and motion scales are used directly. `design/tokens.test.ts` compiles every stylesheet and checks its syntax tree, and also checks unknown tokens, font files and contrast.

### 3.2 Token sheet (initial)

```css
/* design/tokens.css */
:root {
  /* ---- Tier 1: primitives ---- */
  --red-700: #8f0b21;  --red-600: #c8102e;  --red-100: #ffe3e7;
  --haldi-400: #ffc928; --haldi-100: #fff4cc;
  --leaf-600: #0f8a4b;  --leaf-200: #9be7b9; --leaf-100: #e1f8ea;
  --sky-200: #bfe3ff;   --pink-200: #ffb3c1;
  --ink-900: #121212;   --ink-600: #444;     --ink-500: #555;
  --paper-0: #ffffff;   --paper-50: #fdfdfb; --paper-total: #fff8d6;
  --rule-200: #cfe0f2;

  --space-1: 4px; --space-2: 8px; --space-3: 12px; --space-4: 16px;
  --space-5: 20px; --space-6: 24px; --space-8: 32px;
  --radius-sm: 8px; --radius-md: 12px; --radius-lg: 16px; --radius-pill: 999px;
  --border-w: 2.5px; --border-w-thin: 1.5px;

  --fs-12: 0.75rem; --fs-13: 0.8125rem; --fs-14: 0.875rem; --fs-15: 0.9375rem;
  --fs-17: 1.0625rem; --fs-20: 1.25rem; --fs-24: 1.5rem; --fs-32: 2rem; --fs-40: 2.5rem;

  /* ---- Tier 2: semantic ---- */
  --color-binding: var(--red-600);          /* app chrome / header band */
  --color-binding-tab: var(--red-700);      /* inactive folder tab */
  --color-on-binding: var(--paper-0);
  --color-surface: var(--paper-50);         /* the "page" */
  --color-surface-raised: var(--paper-0);
  --color-text: var(--ink-900);
  --color-text-muted: var(--ink-600);
  --color-border: var(--ink-900);
  --color-rule: var(--rule-200);
  --color-margin-line: var(--red-600);

  --color-credit: var(--red-600);           /* money given on khata */
  --color-payment: var(--leaf-600);         /* money recovered */
  --color-review: var(--haldi-400);         /* confidence < 0.6 */
  --color-ok: var(--leaf-200);
  --color-info: var(--sky-200);
  --color-danger-bg: var(--red-100);
  --color-highlight: var(--haldi-400);      /* primary action */
  --color-focus: var(--ink-900);

  --shadow-hard-sm: 3px 3px 0 var(--color-border);
  --shadow-hard-md: 4px 4px 0 var(--color-border);
  --shadow-hard-lg: 8px 8px 0 var(--color-border);
  --border: var(--border-w) solid var(--color-border);

  /* font stacks: see tokens.css, which orders the Indic faces per language */

  --tap-min: 52px;          /* kept from the current $tap: counter use, thumbs */
  --tap-sm: 40px;

  /* motion (§6). No global reduced-motion zeroing: each component drops its own movement */
  --ease-out: cubic-bezier(0.23, 1, 0.32, 1);
  --motion-press: 100ms;  --motion-state: 160ms;  --motion-enter: 200ms;
  --motion-modal: 250ms;  --motion-toast: 400ms;
}
```

Semantic money colors (`--color-credit`, `--color-payment`, `--color-review`) are deliberately separate from the action color (`--color-highlight`), so "Process now" never reads as a credit entry.

### 3.3 Fonts and languages

- **Self-host** the fonts under `public/fonts/` (woff2, `font-display: swap`, `unicode-range` subsets) rather than linking Google Fonts. Shops often have patchy data, and the nginx image already serves `public/`.
- Tiro Bangla is used only for **decorative Bangla labels** (for example "আজকের খাতা"). Running Bangla UI text uses Hind Siliguri for legibility.
- The app supports 12 UI languages (`UI_LANGUAGES`). For the non-Latin, non-Bengali scripts, the font stack falls back to the matching **Noto Sans** subset (Devanagari, Tamil, Telugu, Kannada, Malayalam, Gujarati, Gurmukhi, Oriya). These load lazily through `unicode-range`, so a Bengali user never downloads Tamil glyphs. Language pickers use `system-ui`, because a `<select>` listing all 12 scripts would download every file.
- All amounts use `--font-mono` with `font-variant-numeric: tabular-nums`, so ₹ columns line up.

### 3.4 Mixins (SCSS, compile-time helpers only)

```scss
// design/_mixins.scss
$bp-tablet: 820px;
@mixin below($bp) { @media (max-width: $bp) { @content; } }
@mixin ink-box($shadow: md) { border: var(--border); border-radius: var(--radius-md); box-shadow: var(--shadow-hard-#{$shadow}); }
@mixin ruled-paper { /* blue rules + double red margin line, as in the demo */ }
@mixin focus-ring { outline: 3px solid var(--color-focus); outline-offset: 2px; }
```

SCSS stays for mixins and breakpoints. **Values** live only in `tokens.css`.

---

## 4. Common components (`src/components/ui`)

### 4.1 API rules every component follows

1. **Extend the native element's props.** `Button` takes `ButtonHTMLAttributes<HTMLButtonElement>`, so `onClick`, `disabled`, `type` and `aria-*` pass through with no wrapper props.
2. **Use a small enum for variants, never style props.** For example `variant="primary" | "secondary" | "danger" | "ghost"` and `size="md" | "sm"`. No `color=` and no `style=` escape hatch in pages.
3. **Compose, don't configure.** `Card` uses `Card.Header` and `Card.Body` children instead of `title`, `subtitle`, `actions` and `footer` props.
4. **Use `ref` as a prop** (React 19), so no `forwardRef` boilerplate is needed.
5. **Text comes in already translated.** `ui/` never calls `useLanguage()`.
6. **Styles are CSS Modules** (`*.module.scss`, built into Vite). Scoped class names end the global `.card` and `.badge` collisions. Class names inside a module use BEM (`.button`, `.button__icon`, `.button--danger`).

### 4.2 Button

```tsx
// ui/Button/Button.tsx
type Variant = "primary" | "secondary" | "danger" | "ghost";
type Props = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: Variant;
  size?: "md" | "sm";
  icon?: IconName;        // leading icon from ui/Icon
  loading?: boolean;      // disables + shows spinner, keeps width stable
  block?: boolean;        // full width on phone
};
export function Button({ variant = "primary", size = "md", icon, loading, block, children, disabled, ...rest }: Props) {
  return (
    <button
      className={s.btn}
      data-variant={variant} data-size={size} data-block={block || undefined}
      aria-busy={loading || undefined}
      disabled={disabled || loading}
      {...rest}
    >
      {loading ? <Spinner /> : icon && <Icon name={icon} />}
      <span>{children}</span>
    </button>
  );
}
```

```scss
// ui/Button/Button.module.scss
.btn {
  --btn-bg: var(--color-highlight); --btn-fg: var(--color-text);
  min-height: var(--tap-min); padding: 0 var(--space-5);
  background: var(--btn-bg); color: var(--btn-fg);
  border: var(--border); border-radius: var(--radius-md); box-shadow: var(--shadow-hard-md);
  font: 800 var(--fs-15)/1 var(--font-body);
  &:active:not(:disabled) { box-shadow: 1px 1px 0 var(--color-border); }   // instant: animating it repaints
  @media (prefers-reduced-motion: no-preference) {
    transition: transform var(--motion-press) var(--ease-out);
    &:active:not(:disabled) { transform: translate(3px, 3px); }
  }
  &:focus-visible { @include focus-ring; }
  &[data-variant="secondary"] { --btn-bg: var(--color-surface-raised); }
  &[data-variant="danger"]    { --btn-bg: var(--color-credit); --btn-fg: var(--color-on-binding); }
  &[data-variant="ghost"]     { --btn-bg: transparent; box-shadow: none; }
  &[data-size="sm"]           { min-height: var(--tap-sm); font-size: var(--fs-13); }
}
```

### 4.3 Toast

Toasts are for **results of actions** ("Marked ₹640 paid", "Process failed: server unreachable"). Load failures stay inline as a `<Notice>`, because they describe the page's state rather than an event.

```tsx
// ui/Toast/ToastProvider.tsx
type Tone = "success" | "error" | "info";
type ToastApi = {
  show(t: { tone: Tone; message: string; id?: string; action?: { label: string; onClick(): void } }): void;
  success(msg: string): void;
  error(msg: string): void;
  dismiss(id: string): void;
};

const ToastApiContext = createContext<ToastApi | null>(null);   // actions only: stable
export const useToast = () => useContext(ToastApiContext)!;

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const store = useRef(createToastStore()).current;          // list lives outside React state
  const api = useMemo<ToastApi>(() => makeApi(store), [store]); // created once → never re-renders callers
  return (
    <ToastApiContext.Provider value={api}>
      {children}
      <Toaster store={store} />   {/* only this subscribes (useSyncExternalStore) and re-renders */}
    </ToastApiContext.Provider>
  );
}
```

Behaviour:
- Success and info toasts auto-dismiss after 4 s, and the timer pauses on hover or focus. **Error toasts stay until dismissed**, which keeps the QA P1-5 rule that errors are never silently swallowed.
- Errors render in `role="alert"`. Everything else uses `role="status"` with `aria-live="polite"`.
- At most 3 toasts are visible. Calling `show` again with the same `id` replaces that toast instead of stacking a new one.
- Position is bottom-center on phone (above the tab bar, so it adds `env(safe-area-inset-bottom)`) and bottom-right on desktop.
- Style: an ink-boxed sticker, with haldi for info, leaf for success and red-100 for error.
- No new dependency. A store plus `useSyncExternalStore` comes to about 80 lines.

### 4.4 Full component list and where each is first used

| Component | Replaces | First used in |
|---|---|---|
| `Button`, `IconButton` | `.btn`, `.btn--green/ghost/danger/sm` | everywhere |
| `Icon` | emoji in nav and cards | shell |
| `Sticker` | `.badge`, `.badge--red/green` | `ConfidenceSticker` |
| `Card` | `.card`, `.card--raised` | dashboard |
| `Stat` | the KPI blocks in `DashboardPage` | dashboard |
| `Notice` | per-page `DemoNote` and `err` badges | all pages |
| `Toast` | inline `job` / `err` messages after actions | khata, dashboard, device |
| `Field` + `Input`/`Select`/`Textarea` | `.input`, `LanguageSelect`'s inline label styles | login, settings, chat |
| `FolderTabs` | `app-shell__nav` | shell |
| `SegmentedTabs` | the Daily/Weekly/Monthly buttons | reports |
| `Ledger` | khata list markup | khata, dashboard |
| `ScoreBadge` | `.score-ring` | dashboard, reports |
| `Waveform` | `.waveform*` (static unless recording) | device, dashboard |
| `Stamp` | (new) paid and day-closed stamps | khata, dashboard |
| `Dialog` | (new) confirm before Dismiss or Mark Paid | khata, demand |
| `EmptyState`, `Skeleton` | (new) | all lists |

Shared domain wrappers in `components/` (outside `ui/`) are where `ui/` meets the app. For example, `ConfidenceSticker` calls `confidenceBand()` and `t()`, then renders a plain `<Sticker tone="check">`.

---

## 5. Avoiding prop drilling: pass only what's needed

### 5.1 The rules

1. **If a prop passes through a component that doesn't use it, it's drilling.** Fix it with context (for app-wide concerns) or composition (for layout).
2. **Cross-cutting concerns live in context; data does not.** Session, language, navigation and toast go in context. Ledger rows, demand items and reports stay local to their feature hook.
3. **Split context by how often it changes.** Stable actions go in one context and changing state in another, so a component that only calls `toast.error()` never re-renders when a toast appears.
4. **Leaf components get the minimal shape**, meaning the item and an id-based callback, never the parent's whole array or a `setRows` setter.
5. **Translate where the text is shown.** Feature components call `useLanguage()` themselves rather than receiving `t` as a prop.
6. **Server state lives in TanStack Query**, one hook per operation in `features/*/api`. No other store library: small contexts cover the rest.

### 5.2 Contexts

| Context | Value | Changes when | Replaces |
|---|---|---|---|
| `SessionContext` | `{ shop: { id, name, ownerName }, logout() }` | login/logout | `MOCK_SHOP` imports in 5 page files, `onLogout` prop |
| `LanguageContext` | `{ lang, setLang, t }`, **memoized** on `lang` | language switch | the same API, but mounted once at the root instead of twice |
| `RouterContext` | `{ route }` + a separate stable `navigate` | route change | `navigate` prop on `AppShell` and `DashboardPage` |
| `ToastApiContext` | `{ show, success, error, dismiss }` | never | per-page `job`/`err` strings |

```tsx
// app/provider.tsx: the single place providers are composed
export function AppProvider({ children }: { children: React.ReactNode }) {
  return (
    <LanguageProvider>
      <ToastProvider>
        <SessionProvider>
          <RouterProvider>{children}</RouterProvider>
        </SessionProvider>
      </ToastProvider>
    </LanguageProvider>
  );
}
```

```tsx
// lib/router.tsx: hash routing kept (no new dependency), exposed via hooks
export const useRoute = () => useContext(RouteContext);           // re-renders on change
export const useNavigate = () => useContext(NavigateContext);     // stable fn, never re-renders
export function Link({ to, ...rest }: { to: Route } & React.AnchorHTMLAttributes<HTMLAnchorElement>) {
  const navigate = useNavigate();
  return <a href={`#${to}`} onClick={(e) => { e.preventDefault(); navigate(to); }} {...rest} />;
}
```

### 5.3 Data hooks: the page doesn't plumb `shopId`

```ts
// features/khata/useKhataLedger.ts
export function useKhataLedger() {
  const { shop } = useSession();
  const toast = useToast();
  const { t } = useLanguage();
  const [rows, setRows] = useState<KhataEntry[] | null>(null);       // null → Skeleton (§6.3)
  const [loadError, setLoadError] = useState<string | null>(null);   // set → MOCK_KHATA + Notice
  const [justPaid, setJustPaid] = useState<ReadonlySet<string>>(new Set());   // drives the stamp

  useEffect(() => { /* gql(OPS.khata, { shopId: shop.id }) → setRows / setLoadError */ }, [shop.id]);

  // Waits for the server: a PAID stamp must never appear and then be taken back.
  const markPaid = useCallback(async (id: string) => {
    try {
      await gql(OPS.markPaid, { khataEntryId: id, amount: null });
      setRows((r) => r && r.map((x) => (x.id === id ? { ...x, paidAmount: x.amount ?? 0 } : x)));
      setJustPaid((p) => new Set(p).add(id));
      toast.success(t("khata.markedPaid"));
    } catch (e) { toast.error(`${t("khata.markPaidFailed")}: ${errMsg(e)}`); }
  }, [toast, t]);   // no `rows` here, so the callback stays stable

  const dues = useMemo(() => computeCustomerDues(rows ?? []), [rows]);
  return { rows, dues, loadError, justPaid, markPaid, confirm, dismiss };
}
```

### 5.4 Before and after

```tsx
// BEFORE: App owns navigate and drills it; page reads a mock constant for shopId
<AppShell route={route} navigate={nav} onLogout={…}><DashboardPage navigate={nav} /></AppShell>
gql(OPS.dashboard, { shopId: MOCK_SHOP.id, … })

// AFTER: no props at the page boundary
<AppShell>{page}</AppShell>                     // page chosen from useRoute(); shell reads useRoute(), useSession()
export function DashboardPage() {
  const { t } = useLanguage();
  const { data, loadError } = useDashboard();   // shopId resolved inside the hook
  if (!data) return <Skeleton />;
  return (
    <>
      {loadError && <Notice tone="warning">{loadError}</Notice>}
      <Stats given={data.totalKhataGivenToday} recovered={data.totalRecoveredToday}
             openDues={data.openDuesCount} review={data.needsReviewCount} />
      <TopDemand items={data.topDemand} />        // gets the array it renders
      <Link to="/demand">{t("common.view")}</Link>
    </>
  );
}

// Leaf: the item plus an id-based callback; never `rows` or `setRows`
<KhataRow entry={k} justPaid={justPaid.has(k.id)} onMarkPaid={markPaid} />
```

`KhataRow` is wrapped in `memo`. Since `markPaid` is a stable `useCallback` and `entry` keeps its identity unless that row changed, marking one row paid re-renders only that row.

---

## 6. Motion

Audited with `.agents/skills/find-animation-opportunities`. Every candidate had to pass four gates: frequency, named purpose, time budget, and whether motion helps someone reading or acting on money. Seven passed. Values come from that skill's tokens (§3.2). **No motion library is needed.**

Frequencies are estimates from how the screens are used, since there are no analytics. File references are to today's code.

### 6.1 Opportunities, by leverage

| # | Location | Today | Purpose | Frequency | Suggested motion |
|---|---|---|---|---|---|
| 1 | Mark Paid: `BoardsPage.tsx`, `paid()` | Nothing visible changes. `paidAmount` isn't rendered, the button stays, and the dues card doesn't move. | State indication | Tens/day, so subtle | A "PAID / জমা" stamp replaces the button: `opacity 0→1`, `scale(1.08)→1`, 160ms `--ease-out`. Only after the server confirms, and never on rows already paid at load. **Blocked on §6.4.** |
| 2 | Dismiss: `BoardsPage.tsx`, `act()` | The row vanishes and the list jumps | Preventing a jarring change | Occasional | View transition: the row fades over 160ms while the rows below close the gap *at the same time* over 200ms, both `--ease-out` |
| 3 | `ui/Toast` (new; replaces inline `job`/`err`/`saved` text) | Messages pop in and push the page down | Preventing a jarring change, spatial consistency | Occasional | Enter and exit by the same edge: `opacity`, `translateY(100%)→0`, 400ms `ease` |
| 4 | Chat reply: `ReportsChatSettings.tsx`, `send()` | Nothing on screen while waiting, then the reply appears | State indication | Occasional | A pending bubble with `Spinner`, then the reply in its place. New bubbles only: `opacity`, `translateY(8px)→0`, 200ms `--ease-out`. History doesn't animate. |
| 5 | `ui/Dialog` (new) | n/a | Preventing a jarring change | Occasional | Centered: `opacity`, `scale(0.96)→1`, 250ms `--ease-out`, with the backdrop fading alongside |
| 6 | `Button` and pressable cards (`DashboardPage.tsx`, `button.card`) | `.btn` snaps with no transition. Cards have no press state. | Feedback | Tens/day, so subtle | `translate(3px, 3px)` on `:active`, 100ms `--ease-out`. The hard shadow changes instantly, because animating `box-shadow` repaints every frame. |
| 7 | Process Now finishing: `DashboardPage.tsx`, `processNow()` | A line of text appears | Delight (rare tier) | About once/day | When `state === "DONE"`, a dated "আজকের হিসাব" rubber stamp lands: `opacity`, `scale(1.08)→1`, 250ms `--ease-out`. Nothing on failure, and it doesn't replay on revisit. |

### 6.2 Rejected

- **Folder tabs, bottom tabs and route changes.** Frequency: core navigation, used all day. They switch instantly.
- **₹ count-ups, score sweeps, animated bars and chart lines** (dashboard, reports). Function: the owner is reading these numbers, and a moving figure can be misread. This also removes today's `.progress__bar` width transition.
- **Stepped "Transcribe → Extract → Report" progress.** Function: `triggerProcessing` is one blocking call, so timed steps would be fake progress. (The option B demo faked this, and all three demos cycled fake status text.) Use `Button loading`.
- **An "Ordered" stamp on Demand.** Function: Mark Ordered changes local state only and never calls `setDemandStatus`, so a stamp would confirm something that wasn't saved. Reconsider once it saves.
- **New rows in the Device chunk list.** Frequency: one every 45 s for as long as the shop records, usually unwatched.

### 6.3 Existing motion to change

- **`wave-bounce` animates `height`** on up to 32 bars forever, which forces layout every frame on cheap phones. Use `transform: scaleY()`.
- **The Dashboard and Login waveforms always move, though nothing is recording.** Make them static. Motion there should mean "the mic is on", so only the Device page moves, and its Stop button doubles as the pause control.
- **Reduced motion is a fixed list of selectors**, so anything new is missed. Each component handles its own (§6.5).
- **Mock rows swap to live rows after load.** Don't animate this. Render `Skeleton` until the request settles, so invented debts never flash up as real ones. Use mock data only on failure, under a `Notice`.

### 6.4 Prerequisite for #1: dues must actually change

`computeCustomerDues` in `lib/helpers.ts` ignores `paidAmount` on CREDIT entries, while the backend's `CustomerDues` subtracts it. The stamp would say PAID while the customer's due stayed the same. Before building #1:

1. Subtract `paidAmount ?? 0` on CREDIT entries, and add a test for it.
2. Hide Mark Paid once `paidAmount` covers `amount`.

### 6.5 Implementation

```scss
// ui/Stamp/Stamp.module.scss (#1, #7): plain by default, moves only when just earned
.stamp[data-enter] {
  transition: opacity var(--dur, var(--motion-state)) var(--ease-out);
  @starting-style { opacity: 0; }
  @media (prefers-reduced-motion: no-preference) {
    transition-property: opacity, scale;
    @starting-style { scale: 1.08; }
  }
}
.stamp[data-size="lg"] { --dur: var(--motion-modal); }

// ui/Toast/Toast.module.scss (#3)
.toast {
  transition: opacity var(--motion-toast) ease;
  @starting-style { opacity: 0; }
  &[data-closing] { opacity: 0; }
  @media (prefers-reduced-motion: no-preference) {
    transition-property: opacity, translate;
    @starting-style { translate: 0 100%; }
    &[data-closing] { translate: 0 100%; }
  }
}

// ui/Dialog/Dialog.module.scss (#5): native <dialog>; ::backdrop fades the same way
.dialog {
  opacity: 0;
  transition-property: opacity, scale, display, overlay;
  transition-duration: var(--motion-modal);
  transition-timing-function: var(--ease-out);
  transition-behavior: allow-discrete;   // separate line, never in the shorthand
  @media (prefers-reduced-motion: no-preference) { scale: 0.96; }
  &[open] {
    opacity: 1; scale: 1;
    @starting-style {
      opacity: 0;
      @media (prefers-reduced-motion: no-preference) { scale: 0.96; }
    }
  }
}
```

`.stamp` uses the separate `scale` property, so the entrance doesn't overwrite the stamp's resting `rotate`.

```ts
// ui/motion.ts (#2)
const reduced = () => matchMedia("(prefers-reduced-motion: reduce)").matches;
export function withListTransition(update: () => void) {
  if (!document.startViewTransition || reduced()) return update();
  document.startViewTransition(() => flushSync(update));
}
// #3: wait for the exit, then unmount. Reduced motion or no support → resolves at once.
export const afterExit = (el: Element) =>
  Promise.race([
    Promise.allSettled(el.getAnimations().map((a) => a.finished)),
    new Promise((r) => setTimeout(r, 2000)),
  ]);
```

```css
/* design/base.css (#2) */
:root { view-transition-name: none; }            /* only rows move, not the page */
::view-transition { pointer-events: none; }      /* never blocks the next tap */
::view-transition-group(.row) { animation-duration: 200ms; animation-timing-function: var(--ease-out); }
::view-transition-old(.row):only-child { animation-duration: var(--motion-state); animation-timing-function: var(--ease-out); }
```

- **Row names:** `Ledger.Row` sets `view-transition-name: row-${id}` and `view-transition-class: row` through a ref, so `features/` stays free of inline styles.
- **Dismiss order:** server confirms, dialog closes, then the row leaves. On failure the row never moves.
- **Toast container:** one `role="region"` with `popover="manual"`. Toasts inside it are ordinary elements, so they exit through `data-closing` and don't depend on `display` transitions, which Firefox lacks. Hold toasts until any open dialog closes. A toast is never the only record: the row or page also shows the result.
- **Browser support:** older browsers get the same UI without the motion. Dialog exit is the weakest case, since `overlay` is Chromium-only, so Safari and Firefox may close it instantly. That's acceptable.
- **Reduced motion:** movement and scaling are dropped and short fades stay. `Spinner` becomes an opacity pulse.
- **Never blocking:** no action waits for an animation to finish. Space can trigger `:active` too, so #6 stays at 100ms.

### 6.6 Verdict

This is an all-day counter tool, so it needs little motion, and most of the gain is feedback that's missing today. **#1 has the highest leverage**, because Mark Paid currently looks as if it did nothing. Feel can't be judged from code: check the stamps and the row exit at 0.25× speed in DevTools, then on a real mid-range Android phone.

---

## 7. Phases

**Status:** ✅ Done = implemented and passed by the QA agent.

Each phase is one PR. It must pass `docker compose build` and the Docker test commands from the README before merge.

### ✅ Phase 0: Prep (½ day)
> **QA: PASS** (1 Dec 2026). 39 tests pass in Docker. Against the original: 18/18 viewports pixel-identical in Chromium (English); bn/ta/hi in Chromium and WebKit show no rendering unique to the new build.
> **Not covered:** Firefox, which won't launch on this Mac (it fails before loading a page).
> **Carried into Phase 1 (QA minor):** `testing/setup.ts` should also restore spies and timers.

- Delete `DemoDashboards.tsx`, `demos.scss` and the `#/demo-*` routes.
- Capture "before" screenshots of all 9 screens at 390 px and 1280 px for the PR descriptions.
- Add `jsdom` and `@testing-library/react` (dev only) and allow `environment: "jsdom"` for `*.test.tsx`, so components and hooks can be tested. Existing `.test.ts` files stay on `node`.

### ✅ Phase 1: Foundations (1 day)
> **QA: PASS on round 2** (1 Dec 2026). Round 1 failed: the token lint missed some raw colors. 117 tests pass in Docker. Old screens match the original in every viewport and language tested, and all 12 languages load only their own font. Not covered: Firefox, real phones.

- Add `design/tokens.css`, `fonts.css`, `base.css` and `_mixins.scss`, and self-host the fonts.
- Don't repoint the old `$color-*` variables at the tokens. `btn3d` passes them to `color.adjust()`, which can't take `var()`, so the build fails (checked). `main.scss` also hard-codes dark panels that would end up under dark text. Old and new styles coexist, and each page switches when it's rebuilt in Phase 5.
- Add the token-lint test (§3.1).
- **Done when:** the app builds, every screen looks the same as before, and the tokens and fonts are available.

### ✅ Phase 2: Plumbing, behavior-neutral (1–1.5 days)
> **QA: PASS on round 3** (1 Dec 2026). Rounds 1 and 2 failed with 7 and 2 majors, all fixed. 459 frontend tests and the backend tests pass in Docker. QA's mutation check kills 216 of 233 planted bugs (33 of 136 in round 1). Not covered: Firefox, real phones, a real microphone, and ledger actions against a real backend with rows.
>
> **Left for later (QA minors):**
> - Before Phase 3: the architecture test wrongly rejects `lazy(() => import())` next to a component, `createContext(() => {})`, `useMemo` values with a capital name, `export type … from`, and an error-boundary class.
> - Phase 5: a Process Now result can disappear 5 minutes after the page was left (raise the mutation's `gcTime`). Empty dashboard lists are filled with demo items that carry no label after a failed reload.
> - Phase 5, found on the way: the dashboard lists and most report figures are always demo, because their queries don't ask for them. Mark Ordered is never saved. `todayISO` uses UTC, so between midnight and 5:30 am in India the app shows yesterday. An empty ledger shows demo rows.
> - Backend: `/graphql` doesn't check that the token belongs to the requested shop for `khataLedger`, so one account can read another's ledger.

> **As built:** the URL hash is the route store (`useRoute`, `navigate`, `<Link>`), so no router provider is needed. The provider order is Query → Language → Toast (Phase 3) → Session. The shop comes from the login response. Mutation callbacks belong to the hook, never to `mutate()`, because TanStack Query drops per-call callbacks when another call starts.
> **Deliberate behavior changes:**
> - Recorder: timers no longer stack, it can be stopped between chunks, the microphone is released when the page is left, and a recorder that fails says so. The last chunk is uploaded even when signing out. An upload error stays visible across chunks.
> - Session: the shop comes from the login and saved settings survive a reload (a `vbk_shop` left by the old build is read too). Signing out clears cached data. A slow settings save can't touch a later session.
> - Errors: a load error stays until the load succeeds, and follows a language switch. Rows from an earlier load are no longer called demo data.

- Add `SessionProvider`, hash routing (`useRoute`, `navigate`, `Link`), and a memoized `LanguageProvider` mounted once.
- Move each page's data loading into TanStack Query hooks in `features/*/api`. Remove every `MOCK_SHOP.id` import from pages and the `navigate` and `onLogout` props.
- Hooks keep today's inline error text in this phase. Toasts and skeletons (as in the §5.3 sample) arrive in Phases 3 and 5.
- QA P0-1 (Mark Paid NOT_FOUND) needs no work: `docs/qa-feedback.md` records it as fixed and verified.
- **Done when:** no page imports `MOCK_SHOP`, no page takes props, all existing tests pass, and there are new hook tests for the khata and dashboard hooks.

### ✅ Phase 3: UI kit (2 days)
> **QA: PASS** (1 Dec 2026). 581 frontend tests (51 files, including 101 token tests and 187 architecture tests) pass in Docker; no backend changes, and the frontend and backend images both build. Verified: the dev-only gallery at `#/ui` shows every component and variant with Replay for stamp, dialog, toast and button, with no horizontal overflow at 390 px and 1280 px in headless Chrome (inner, scroll and body widths all matched the viewport), and the token tests pass. Not covered: Firefox, real phones.
- Build the components in §4.4 with CSS Modules and one test file each (render, variants, a11y role, keyboard).
- Add `ToastProvider` to `AppProvider` and move action results from inline text to toasts.
- Build motion #3, #5 and #6 into `Toast`, `Dialog` and `Button`, plus `Stamp` and `motion.ts`. The gallery gets a replay button for each.
- Add a dev-only gallery at `#/ui`, behind `import.meta.env.DEV`, that shows every component and variant on one page for design review.
- **Done when:** the gallery renders every component at 390 px and 1280 px, and the token lint passes.

### ✅ Phase 4: Shell (1 day)
> **QA: PASS on round 4** (2 Dec 2026). Rounds 1 to 3 each failed with one major, all fixed: toasts sat at the top of the screen over the header (the popover UA style `inset: 0` beat the module's `bottom`); a keyboard-focused folder tab could stay almost fully outside the scrolling strip; and the fix for that scrolled the strip on mousedown, so a tap on a half-visible tab never landed. 620 frontend tests and the backend tests pass in Docker. Checked in Chromium at 13 viewports (320 to 1920, plus 667×375 and 844×390 landscape) on 5 routes: no horizontal overflow, the current tab joins the book, the bottom bar shows only below 768 px and not on short landscape, toasts sit above it, tap targets are at least 44 px (52 px for primary controls), and keyboard, Enter, Shift+Tab, the More dialog, scroll-to-top and 200% text all work in en, bn, ta and ml. Not covered: WebKit, Firefox, real phones and screen readers.
>
> **As built:** the shell composes Process Now through an `actions` slot (`features/processing/components/process-now-button.tsx`, moved from the dashboard). `FolderTabs` is now a `<nav>` of links with `aria-current="page"`, not a tablist. Logout sits in the header from 768 px up and on short landscape phones, and in the More dialog otherwise. The date stamp uses the shop's time zone (`lib/dates.ts`). New tokens: `--inset-bottom-nav` (set by the bottom bar so fixed layers stay above it) and `--color-on-binding-tab`.
> **Deliberate deviations (QA agreed):**
> - The folder tab says "Dashboard", to match the page title in all 12 languages. The bottom bar says "Today" (`nav.today`).
> - The Bangla beside the shop name is the decorative app name হালখাতা, because the API has no Bangla shop name.
> - Pages not yet rebuilt are dark with light text, so `app/router.tsx` wraps them in `.legacy-page` to keep them legible on the paper book. Phase 5 drops the wrapper as each page is rebuilt.
>
> **Left for later:**
> - Phase 5: the header shows the shop's date, while Process Now still sends `todayISO()` (UTC), so they disagree between midnight and 5:30 am in India. The dashboard copy "AI ready — process today's audio" points at a button that is now in the header.
> - Phase 6: bottom-bar labels end in an ellipsis at 150–200% text and in Tamil at 320 px (icons and accessible names stay whole); consider two-line labels. The desktop strip hides its scrollbar, so long-language tabs at 768–1024 px give no hint that they scroll.
> - Repo: `prettier --check` fails on 19 files that are already unformatted at HEAD. None of them is a Phase 4 file.

- Red binding header with the shop name in English and Bangla, the date stamp, the language select and the Process Now action.
- Folder tabs on desktop. On phone they become a horizontally scrolling tab strip at the top and a 5-item bottom tab bar (Today, Device, Khata, Demand, More).
- Paper "book" surface with hard shadow for page content.

### ✅ Phase 5: Pages, one PR each (4–5 days total)
In order of value: **Dashboard → Khata → Demand + Feedback → Device → Reports → Chat → Settings → Login.**

Progress: ✅ Dashboard · ✅ Khata · ✅ Demand + Feedback · ✅ Device · ✅ Reports · ✅ Chat · ✅ Settings · ✅ Login

#### ✅ Dashboard
> **QA: PASS on round 2** (2 Dec 2026). Round 1 failed with one major: KPI amounts split mid-number ("₹12,34,5 / 67") at most widths. Now a figure never wraps and its size fits its tile (`Stat` passes its length to a container-query `clamp`). 651 frontend tests and the backend tests pass in Docker. Checked in Chromium at 13 viewports in en, bn, ta and ml: no overflow, the loading / failed / empty / live / stale states, motion #7, the keyboard path and the accessibility tree.
>
> **As built:**
> - The page follows the reference's Today screen: four sticker KPI tiles (`Stat tone`), today's khata on ruled ledger paper (`features/khata/components/today-ledger.tsx`: shop-zone date, oldest first, 24-hour margin time, Credit and Paid totals), the score badge, To restock and Customers said.
> - Process Now lives in the shell. A run that finishes DONE while the page is open lands the আজকের হিসাব stamp (motion #7) and refreshes every query.
> - Loading shows skeletons. Demo figures appear only after a failure, under a Notice. Empty live lists stay empty. The dashboard query now asks for `topDemand` and `latestFeedback`, and the ledger query for `createdAt`.
> - UI kit additions: `Ledger` `margin`, `Ledger.Head` and `variant="inset"`; `Stat` `tone`; `ScoreBadge` shows "/ 100"; `PageHeader`; token `--color-attention`.
>
> **Deliberate deviations:** a "Dashboard" h1 (the reference has none); no Balance in the totals and no checkboxes on To restock (Mark Ordered isn't saved); invented figures dropped ("44% back", "▲ 4 this week").
>
> **Left for later:**
> - Device PR: `todayISO()` is still UTC. The backend dates chunks from the upload's UTC `startedAt`, so the fix goes in with the upload.
> - Phase 6: at 150–200% text the KPI tiles and the score card overflow, and the page scrolls sideways at 320–360 px. Try an auto-fit KPI grid and wrapping labels. `Stat` passes `--stat-chars` as an inline style (`ui/` only); a `data-` bucket could replace it.
> - Backend: the "today" totals are all-time totals.

#### ✅ Khata
> **QA: PASS on round 2** (3 Dec 2026). Round 1 failed with one major: after Mark Paid, Dismiss or Confirm succeeded, keyboard focus fell to `<body>`, because the button used was replaced or its row moved. Now the route decides where focus lands when the action starts, and moves it when the server accepts:
> - Mark Paid → the same row;
> - Dismiss / Confirm → the next row in that list;
> - the last unsure row confirmed → that row in All entries;
> - nothing left → the All entries heading.
>
> 675 frontend tests and the backend tests pass in Docker. Checked in Chromium with /graphql routing (no real mutations): 13 viewports in en plus bn and ta, every state, both dialogs, double clicks, overlapping requests, motion #1 and #2 (with reduced motion), and the accessibility tree.
>
> **As built:**
> - Sections: "Who owes what" (most owed first; "Settled" at zero or below), "Needs your check" (a haldi panel, only while there are unsure rows), and "All entries" (newest first, dd/mm in the ledger margin, the customer's spoken words on each row).
> - Mark Paid and Dismiss are confirmed in a Dialog first (Cancel sends nothing). The dialog cannot be closed while its request runs.
> - The PAID / জমা stamp lands only for rows paid in this visit. Rows paid at load show it still.
> - A dismissed row leaves in a view transition after the dialog closes (`withAsyncListTransition`). On failure the row stays.
> - One request per row at a time; busy buttons. Demo rows have no actions.
> - Dues follow the backend rule: credit minus `paidAmount`, payment minus its amount (§6.4).
> - An empty live ledger is empty. Demo rows appear only after a failed load.
>
> **After the PASS:** a failed keyboard Confirm left focus on `<body>` (QA minor). Focus now returns to the row. It is unit-tested and goes to QA again with the next PR.
>
> **Left for later:** the dialog's X button is not marked disabled while busy (it does nothing then); rows are stacked cards rather than the Dashboard's table columns.

#### ✅ Demand + Feedback
> **QA: PASS on round 2** (3 Dec 2026). Round 1 failed with one major: Mark Ordered dropped keyboard focus to `<body>`.
> - **Root cause, fixed in the UI kit:** a loading `Button` is now `aria-disabled` + `aria-busy` and ignores clicks, instead of `disabled`, so it keeps focus. This also covers Process Now and every Khata action, re-checked with no regression.
> - **On the page:** after Mark Ordered, focus moves to the next open item, else the previous one, else the "To order" heading. Undo focuses the restored item.
>
> 686 frontend tests and the backend tests pass in Docker. Checked in Chromium with /graphql routing: 13 viewports in en and bn plus ta and ml, all states, Mark Ordered and Undo, Copy, the filter, and the accessibility tree.
>
> **As built:**
> - **Mark Ordered is saved:** `setDemandStatus` already existed in the API, so the contract did not change. The board changes only after the server agrees.
>   - The toast offers Undo (status OPEN) and lasts 10s; toasts with an action live longer.
>   - One request per item at a time.
>   - Demo rows have no actions, and Copy is disabled on demo data.
> - **Demand page:** "To order" (most asked first) and "Already ordered", as ruled Ledgers with "N×" in the margin.
> - **Copy Order List:** copies open items only.
> - **Feedback page:**
>   - three sentiment tiles, then a SegmentedTabs filter with counts;
>   - the filter is a real tab set (`panelId`, Home/End) over a focusable tabpanel holding the speech bubbles (1/2/3 columns).
> - **Both boards:** an empty board is empty. Demo rows appear only after a failed load, under a Notice.
> - **UI kit:** `SegmentedTabs` wraps whole tabs onto a second row on narrow screens; new icon `copy`.
> - **Removed:** demand-card, use-mark-ordered, feedback-card, demo-note, confidence-badge.
>
> **After the PASS:** the feedback tabpanel now takes Tab focus (`tabIndex=0`, focus ring), because nothing inside it is focusable (QA minor). It goes to QA again with the next PR.
>
> **Left for later:** an unknown sentiment counts in All but in no tile. The toast timer restarts after hover instead of resuming. Phase 6 deletes the old `.demand-card` / `.feedback-card` CSS.

#### ✅ Device (+ shop-local dates)
> **QA: PASS on round 1** (3 Dec 2026). No blockers or majors. 692 frontend tests and the backend tests pass in Docker. Checked in Chromium with a fake microphone and real uploads:
> - 13 viewports in en and bn plus ml;
> - start / stop / upload, and the shop-closed toggle stopping a recording;
> - mic release on leaving the page, mic denied, upload failure, slow upload;
> - reduced motion, keyboard use, and the accessibility tree.
>
> **The date fix, end to end:** with the browser clock faked to 00:30, 05:29 and 23:50 IST (browser zone Los Angeles), the header stamp, every query date, and the uploaded chunk's day all agreed on the shop's date.
>
> **As built:**
> - **Dates:**
>   - `todayISO(shop.timezone)` is the shop's date, not UTC. The dashboard, demand, feedback and Process Now pass it.
>   - The recorder sends `startedAt` with the shop's offset (`lib/dates isoWithOffset`, e.g. `…T00:30:00+05:30`). The backend's RFC 3339 parse keeps it, so chunks are filed under the shop's day with no backend change.
>   - This closes the Phase 2 "todayISO uses UTC" note and the header-vs-Process-Now mismatch from Phase 4.
> - **Page:**
>   - The status Sticker is in `role="status"`.
>   - Mic panel: the Waveform moves only while recording (§6.3); a 52px switch row; Start / Stop.
>   - The chunk list is a Ledger with "#seq" in the margin, the shop-zone time, duration and size, and a translated status sticker.
>
> **After the PASS (QA minors):**
> - bn idle status is now "মাইক বন্ধ";
> - a chunk shows "Uploading" while its request runs;
> - the upload-failure toast is one translated sentence;
> - the switch label is "Shop open".
>
> **Left for later:**
> - A duplicate upload (backend `duplicate: true`) shows as "Stored".
> - The chunk list and `#seq` restart every visit (predates this PR).
> - The audio note shows API internals.
> - The boards don't refetch at shop midnight until something triggers them.

#### ✅ Reports
> **QA: PASS on round 1** (3 Dec 2026). No blockers or majors. 701 frontend tests and the backend tests pass in Docker. Checked in Chromium with routed fixtures:
> - 68 viewport × language checks (en, bn, ta, ml);
> - every state, and fast period switching (no other period's figures ever shown);
> - the accessibility tree and the keyboard;
> - no running animations.
>
> **As built:**
> - **Live data:** the report query asks for every field it shows (range, score, breakdown, payload). This closes the Phase 2 note that report figures were always demo.
> - **States:** live data is shown as sent (missing fields become 0 or empty). The period's demo report appears only after a failure, under a Notice. A skeleton shows while loading; `keepPreviousData` was dropped.
> - **Removed:** the invented score-trend line.
> - **Layout:** period tabs over a focusable tabpanel. The score card has the badge, the period range, and the translated factors with static `Meter` bars (new UI kit component; `scaleX`, no motion). Khata Given / Recovered tiles. Top Demand and Feedback Themes as chips (repeats as "×n").
>
> **After the PASS (QA minors):**
> - The page now uses `report(shopId, period, date: todayISO(shop.timezone))`, which the schema already had, instead of `reports(shopId, period)`, which made the server pick a UTC date. Checked live: Daily is 3 Dec, Weekly 30 Nov – 6 Dec.
> - Top Demand and Feedback Themes are h2s.
> - `Meter` sets `aria-valuetext` to the real value.
> - The range uses Latin digits; the bn Device switch reads "দোকান খোলা".
>
> **Left for later:** demo breakdown labels repeat the weight; an empty breakdown shows nothing under the score.

#### ✅ Chat
> **QA: PASS on round 2** (3 Dec 2026). Round 1 failed with one major: on laptop widths, error toasts piled up over the Send button, just when the owner wanted to try again. Chat now uses no toasts:
> - a failure is one inline `Notice` (role alert) above the form, replaced by the next send, and the question is marked "No answer";
> - a reply is announced by the log, not a toast.
>
> 711 frontend tests and the backend tests pass in Docker. Checked in Chromium with routed fixtures plus one real round trip: 13 viewports in en and bn plus ml, every history and send state, overlapping questions, revisits, motion #4 (with reduced motion), scrolling, the accessibility tree and the keyboard.
>
> **As built:**
> - **History:** the page starts from the stored `chatHistory` (no invented MOCK_CHAT). It is loaded once per visit, so it never reloads under the visit's messages.
> - **Thread:** `role="log"` with polite announcements.
>   - New bubbles enter (motion #4); history doesn't move.
>   - A pending "Thinking…" Spinner bubble shows while answers are on the way.
>   - Each reply is placed right after its own question.
>   - Auto-scroll only happens when the owner is already at the bottom.
> - **Form:** a labelled ui Input and a Send Button. On phones the form sticks above the bottom bar, and the thread is capped so the box is on screen at open.
> - **Suggestions:** they fill and focus the box.
>
> **Deliberate deviation:** no success or error toasts on this page (§8 asks for toasts on every action), because a toast there sits on the Send button. The inline alert and the log carry the same information.
>
> **Left for later (Phase 6 small-screen pass):**
> - On 320x568 and short-landscape phones the sticky form covers the newest message until the page is scrolled once.
> - Sources show raw session ids.
> - A question asked while the history loads is hidden behind the skeleton.

#### ✅ Settings
> **QA: PASS on round 1** (3 Dec 2026). No blockers or majors. 714 frontend tests and the backend tests pass in Docker. Checked in Chromium with routed saves (shop-1 unchanged):
> - 13 viewports in en and bn plus ta, with errors showing;
> - success, validation and failure;
> - signing out during a slow save;
> - a time-zone change moving the header date and query dates at once;
> - the accessibility tree and the keyboard.
>
> **As built:**
> - Two fieldset cards ("Shop", "Language and time") built from ui Field + Input / Select.
> - Checks on submit: shop name required; the time zone must be one Intl knows. On failure nothing is sent.
> - A busy Save Button. Success is a toast. A failure is an inline error Notice above Save, so nothing persistent covers the button (same reasoning as Chat).
>
> **After the PASS (QA minors):**
> - `Field` links its hint and error to the control (`aria-describedby`, `aria-errormessage`).
> - A failed check moves focus to the first field to fix.
> - The zone is trimmed before the check and saved trimmed. It is not rewritten to a "canonical" name, because ICU builds disagree (Asia/Kolkata vs Asia/Calcutta).
> - The session stores the shop the server answered with, not the typed values.
> - The form's language follows the header picker.
> - "Auto-detect" no longer repeats itself; fieldsets are named by their legends only.

#### ✅ Login (and the end of Phase 5)
> **QA: PASS on round 1** (3 Dec 2026). No blockers or majors. 718 frontend tests and the backend tests pass in Docker. Checked in Chromium:
> - 13 viewports in en and bn plus ml;
> - real login, wrong password, unreachable server, double tap, language carried into the app, the logout round trip;
> - password-manager attributes, keyboard and the accessibility tree;
> - a whole-app sweep: 8 routes × 390 / 1280 × en / bn on live data, with no dark legacy panel, no legacy class, no overflow, and no text below 4.5:1 contrast.
>
> **As built:**
> - The page is a paper card on the red binding (safe-area padding): হালখাতা + language picker, h1, shop name, a static Waveform (§6.3), labelled Email / Password fields (`autocomplete` username / current-password), an error Notice, and a busy Login Button.
> - Cleanup: every page is rebuilt, so the router's `.legacy-page` wrapper, `components/page-head`, and LanguageSelect's old `field` variant are gone.
>
> **After the PASS (QA minors):**
> - Focus goes to the page after login, and to Email after logout (not `<body>`).
> - Login uses `noValidate` with the app's own translated "Enter…" messages; the inputs have `name`s.
> - The Dashboard's To restock merges repeat signals for one item into one line.
>
> **Phase 5 sign-off: the app against reference demo option C.**
> - **Matches:**
>   - **Shell:** red binding, shop name + হালখাতা, rotated date stamp, folder tabs merging into the paper book.
>   - **Dashboard:** sticker KPIs, the ruled "Today's khata" ledger with margin times and a totals strip, the haldi score badge, To restock chips, Customers said bubbles.
>   - **Other pages:** the same ledger language on Khata, Demand and Device; the green PAID জমা stamp; sentiment bubbles on Feedback; paper cards on Settings and Login.
>   - **Type:** Tiro Bangla accents and Hind Siliguri for Bangla.
> - **Deliberate differences:** an h1 on every page; a full language select instead of the বাং toggle; "Dashboard" / "AI Chat" tab labels; the phone bottom bar; invented figures dropped (44% back, ▲ 4 this week, trend line, Balance); restock as a saved ledger instead of a checklist.
>
> **Carried into Phase 6:**
> - delete `main.scss`, `_variables.scss` and the legacy classes, including the `.legacy-page` rule;
> - the ui-gallery's inline styles;
> - the 14 files prettier flagged before this work;
> - the large-text pass (KPI tiles and the score card at 150–200%, small-phone chat);
> - real devices, WebKit / Firefox and real screen readers;
> - the demo credentials on Login, which must be removed before real use.
For each page:
- Remove every inline `style={{}}` (68 today, 66 without the old demos; target 0 in `features/` and `app/`) and every emoji icon.
- Use `Notice` for load failures and `Toast` for action results.
- Use `Ledger` for any list of money entries.
- Add that page's motion from §6.1 in the same PR: Dashboard #7, Khata #1 and #2 (after §6.4), Chat #4. Apply the §6.3 fixes as each page is rebuilt.
- Show only data the API returns. The demo invented some of its figures ("+4 this week", clip counts, "44% back" labels, the ledger balance), so drop or derive them.
- Add any new strings to `en` and `bn` in `i18n.tsx`. Other languages fall back to English, as they do today through `partial()`.

### ✅ Phase 6: Cleanup and QA (1 day)
> **QA: PASS on round 4** (4 Dec 2026). Round 1 stopped before a verdict. Round 2 failed with two majors, and rounds 3 and 4 passed; every major and every minor that touched the app was fixed (the remaining minors are under "Left for later").
> - **Docker:** 732 frontend tests (58 files) and the backend tests pass. `tsc` and `format:check` are clean, and both images build.
> - **Browser checks:** Chromium, as parallel Playwright containers (8–10 at once, 1–3½ min per run):
>   - 9 routes × 13 viewports (320×568 to 1920×1080, plus 667×375 and 844×390) × en, bn, ta, ml (hi spot checks) × 100/150/200 % text, and the browser's own font size at 16–32 px;
>   - no page overflow, clipped text, or bottom-bar label ellipsis, measured in fractional px;
>   - axe WCAG 2.1 AA: 0 violations;
>   - keyboard: every Tab stop visible and never under the bottom bar;
>   - tap targets ≥ 44 px (≥ 52 px for primary controls);
>   - nothing animates at rest;
>   - fonts: en 45–147 KB, bn 186–220 KB (budgets 150 / 250 KB);
>   - live actions pass: overlapping Dismiss, Mark Paid, Mark Ordered/Undo, Process Now, Chat, Settings, logout/login, language switch.
> - **Reference demo:** consistent with option C at phone and desktop sizes. Deviations are only those signed off in Phase 5, plus actions that drop below the title start at the gutter.
> - **Not covered:** WebKit, Firefox, real phones, screen readers, a throttled Android CPU.
>
> **Left for later (QA minors):**
> - Tamil at 820 px / 844×390 with 200 % text: Process Now wraps while the 11rem language select still has spare room. Let the select shrink first (`max-width` instead of `width`).
> - The Malayalam language select clips "മലയാളം (Malayalam)" on phones (390 px at 100 %). Show only the native name in the closed select.
> - The token lint doesn't reject raw `animation` / `transition` durations; add a rule.
> - Tamil and Malayalam bottom-bar labels sit at the 10 px floor at 320 px (by design: whole, one line, icons and accessible names intact).
> - Chat: when large text is simulated by forcing `html { font-size }`, the box still sticks on phones, because media-query `rem` ignores it. The browser's real text-size setting is correct.
> - Out of scope, already existing: the backend cuts Tamil excerpts mid-character (byte slicing); the Malayalam translation is partial.
>
> **QA round 1 (4 Dec 2026): stopped before a verdict.** Interim findings, all fixed below: one major (bottom-bar labels clipped or broken mid-word at 200 % text on 320–360 px, every Tamil label clipped) and three minors (keyboard focus hidden under the bottom bar; the current folder tab partly under the edge fade on load; the gallery's Stat tiles one letter wide). The fix check also found Tamil / Malayalam Settings scrolling sideways at 200 % (the Save button), now fixed.
>
> **QA round 2 (4 Dec 2026): FAIL**, two majors and four minors, all fixed:
> - Bottom-bar labels still ellipsised by a fraction of a pixel. Labels are now measured in fractional px with 3 % spare.
> - Tamil at 768 px / 200 %: the header actions pushed the page sideways. They now wrap from tablet up too.
> - Minors: an oversized current tab now shows its start; Chat's box is sticky on phones only (it covered the newest message on desktops); the evidence doc was stale. Tamil and Malayalam labels at 320 px sit at the 10 px floor, by design, with icons and accessible names whole.
>
> **QA round 3 (4 Dec 2026): PASS**, no blockers or majors. Two minors fixed afterwards:
> - The header actions sat 18 px in from the gutter on tablets, and at large text Logout ended up alone on a row. Process Now and Logout are now one group. The actions start at the gutter, stay on one row, and Process Now wraps its own label. The language select uses `width: 11rem`, so Chrome's sizing of the row agrees with its items.
> - Loop durations are now tokens (`--motion-loop-pulse`, `--motion-loop-wave`), and §8 lists the Skeleton pulse.
>
> **As built:**
> - **Legacy gone:** `styles/main.scss` and `styles/_variables.scss` are deleted, with the `.legacy-page` rule and every legacy class. The four global rules still in use (`a`, `button`, body `min-height`) moved to `design/base.css`. The architecture test no longer knows a `styles` area, and the token lint covers every stylesheet.
> - **No inline styles in `app/` or `features/`:** the ui-gallery uses `ui-gallery.module.scss`. Only `ui/` keeps two CSS-variable inline styles (`Stat --stat-chars`, `Meter --meter-fill`).
> - **Login:** no demo credentials, neither prefilled nor in the "wrong password" message (en, bn, hi).
> - **Prettier:** the whole of `src/` is formatted, and `format` / `format:check` now cover `.css` too.
> - **Large text and small screens:**
>   - KPI tiles: 1, 2 or 4 columns by container width in rem (never 3 + 1).
>   - The score cards (Dashboard, Reports) wrap their text under the badge.
>   - Headings, paragraphs and Stat labels break long words.
>   - The ledger margin is the `--ledger-margin` token, so "21:06" stays on one line at 200 %.
>   - Reports money tiles stack.
>   - The Login card's track never exceeds the screen.
>   - Bottom-bar labels stay on one line and are never broken mid-word. When one doesn't fit, `use-fit-labels` measures the real text and shrinks all five by the same factor (down to 10 px), re-measuring for shaped scripts; ellipsis is only a last resort below that.
>   - The header actions wrap from tablet up as well, so a long "Process Now" (Tamil, 200 %) never pushes the page sideways.
>   - Buttons never exceed their container; a long label (Tamil "Save settings" at 200 %) wraps inside the button.
>   - `html` has `scroll-padding-block-end` equal to the bottom bar, so keyboard focus never lands under it.
>   - The ui-gallery's Stat tiles sit in a sized grid (Stat is a size container).
>   - The folder-tab strip shows a binding-coloured fade with ‹ › at any end that hides tabs (`data-more`). The current tab is kept 36 px clear of the edges, on load as well as on keyboard focus; a tab wider than the strip shows its start.
>   - Chat's question box sticks only on phones at least 40rem tall, so on 320×568, landscape, large text, tablets and desktops it no longer covers the newest message.
> - **Motion:** the Dialog backdrop now fades in and out with the dialog; the recording waveform's bars are staggered. Otherwise the review found nothing to change.
> - **Evidence:** `docs/qa-feedback.md` § "UI revamp — Phase 6", screenshots in `docs/ui-revamp/after/`.

- Delete `main.scss`, `_variables.scss` and the legacy classes.
- Accessibility pass: contrast (white on `--red-600` is about 5.9:1, ink on haldi passes AA), keyboard-only run through every page, visible focus, `prefers-reduced-motion`, and 52 px tap targets.
- Motion pass: run `.agents/skills/review-animations`, check at 0.25× speed, with reduced motion on, and with a row dismissed while another is still leaving.
- Performance pass on a throttled mid-range Android profile: no `backdrop-filter`, fonts under 150 KB for an English user and 250 KB for a Bengali one (Hind Siliguri alone is 144 KB for two weights).
- Update `docs/qa-feedback.md` with after screenshots and the Docker evidence.

**Total: about 11–13 working days**, including ½–1 day for motion.

---

## 8. Definition of done (whole revamp)

- [x] Zero hex colors outside `design/tokens.css` (enforced by test).
- [x] Zero `style={{}}` in `features/` and `app/`.
- [x] Zero emoji used as icons.
- [x] No page component takes props (architecture test). No component forwards a prop it doesn't use (spot-checked by QA, not audited exhaustively).
- [x] `ui/` has no imports from `lib/`, `features/` or `app/`.
- [x] Every action shows a toast for both success and failure, except the agreed deviations: Chat and the Settings failure use an inline alert, because a toast would sit on the Send / Save button. Load errors appear inline and persist.
- [x] Every screen works at 360 px with no horizontal scroll, and Bangla text renders in Hind Siliguri or Tiro Bangla rather than a fallback font.
- [x] Motion is limited to the seven items in §6.1 plus `Spinner`, the `Skeleton` loading pulse (§6.3) and the recording waveform, and all of it uses motion tokens.
- [x] Nothing animates `width`, `height` or `box-shadow`. Every animation has a reduced-motion variant.
- [x] `docker compose build` passes, and backend and frontend tests pass in Docker.

---

## 9. Decisions needed before Phase 0

1. **Delete the old demo routes** (`#/demo-a…c`, `DemoDashboards.tsx`, `demos.scss`)? *Recommended: yes.*
2. **Self-host fonts** in `public/fonts/` instead of using Google Fonts? *Recommended: yes, for offline and patchy networks.*
3. **Add `jsdom` and `@testing-library/react`** as dev dependencies for component tests? *Recommended: yes. The only runtime dependency is TanStack Query, required by the team standards.*
4. **Dark mode:** out of scope for this revamp. The token tiers make it a later change to `tokens.css` only. *Recommended: defer.*
5. **Fix `computeCustomerDues`** in `lib/helpers.ts` (§6.4)? It changes displayed balances to match the backend. *Recommended: yes. Motion #1 depends on it.*
