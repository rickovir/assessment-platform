# Landing page: implementation plan

Companion to [`DESIGN.md`](../DESIGN.md) (merged in #11). DESIGN.md says **what** the page looks like and why; this document says **how to build it**: the order, the files, the code shape, and when each step is done. It is written so a developer (or a Claude session) can pick it up cold and ship it in four PRs.

Status: **ready to implement**, pending the decisions in §1.

---

## 1. Decisions needed before starting

Each has a default, so work can start without waiting; the default is what this plan assumes.

| # | Question (DESIGN.md §9) | Default used here | Blocks |
|---|---|---|---|
| D1 | Where does **Request access** go? | `mailto:` with a subject line, address in `NEXT_PUBLIC_CONTACT_EMAIL` | PR 3 (one constant) |
| D2 | Product name / wordmark | "Assessment Platform" + square glyph, in one constant `SITE.name` | nothing (constant) |
| D3 | Brand accent | Indigo `oklch(0.51 0.21 277)` / dark `oklch(0.68 0.16 277)` | PR 1 (two token values) |
| D4 | Indonesian version | English only; copy kept in one `content.ts` so a `/id` route can be added later | nothing |
| D5 | Signed-in visitor on `/` | Show the page; nav says **Open dashboard** | PR 3 |
| D6 | Data region for the FAQ | FAQ answer omits the region until confirmed | PR 3 (one string) |
| D7 | Privacy / Terms pages | Footer links hidden until the pages exist (`SITE.legal` empty) | launch, not the build |
| D8 | Photos | Implementer shortlists 3 per slot from the DESIGN.md §4.4 searches; user picks | PR 2 |
| D9 | Dark mode in the dashboard | Tokens apply app-wide, but the **toggle shows on marketing pages only**; the dashboard stays light (`.dark` is only set by the marketing toggle and system preference on marketing routes) until audited | PR 1 |

### Correction to DESIGN.md

The platform grades **three languages today: Python 3, JavaScript (Node.js) and Go** (`apps/api/db/migrations/20261211100000_m3_languages.up.sql`). DESIGN.md's proof-strip sketch lists more as placeholders. Build with these three only, and **drop the language marquee** (three chips don't scroll well): show them as static monospace chips (no language logos). When more languages are added, revisit.

---

## 2. Delivery: four PRs

```mermaid
flowchart LR
  P1[PR 1 Foundations<br/>tokens, fonts, dark mode,<br/>routing move, shared notice] --> P2[PR 2 Assets<br/>demo seed, screenshot script,<br/>photos + credits]
  P1 --> P3[PR 3 Page<br/>all sections, motion,<br/>metadata]
  P2 --> P3
  P3 --> P4[PR 4 Quality<br/>e2e, axe, Lighthouse,<br/>copy pass]
```

PR 2 can start in parallel with the first half of PR 3 (sections can be built against placeholder images with the right aspect ratios; swap in real assets at the end).

| PR | Branch | Estimate |
|---|---|---|
| 1 Foundations | `claude/landing-foundations` | 1.25 d |
| 2 Assets | `claude/landing-assets` | 1.5 d |
| 3 Page | `claude/landing-page` | 4 d |
| 4 Quality | `claude/landing-quality` | 1.25 d |
| | **Total** | **≈ 8 d** |

Before writing code in any PR: `apps/web/AGENTS.md` says this Next.js version differs from training data. Read the relevant guides in `apps/web/node_modules/next/dist/docs/` (route groups, `next/font`, `next/image`, metadata / `opengraph-image`, `robots`) and check library APIs with Context7.

---

## 3. PR 1: Foundations

Goal: the design tokens, fonts and dark mode exist; `/` is free for the marketing page; the integrity notice has one source. **No visible change to the dashboard** except the font.

### 3.1 Tokens and dark mode: `apps/web/app/globals.css`

- Add after `@import "tailwindcss";`:
  ```css
  @custom-variant dark (&:where(.dark, .dark *));
  ```
- In `:root` add `--brand` and `--brand-foreground` (values in DESIGN.md §4.1).
- Add a `.dark { … }` block with the dark column of DESIGN.md §4.1 for every existing token plus `--brand*`.
- In `@theme inline` add:
  ```css
  --color-brand: var(--brand);
  --color-brand-foreground: var(--brand-foreground);
  --font-sans: var(--font-geist-sans);
  --font-mono: var(--font-geist-mono);
  ```
- Add the motion keyframes used later (`fade-up`, `scale-in`, `border-spin` with `@property --angle`) and a global
  ```css
  @media (prefers-reduced-motion: reduce) { *, *::before, *::after { animation-duration: 0.01ms !important; animation-iteration-count: 1 !important; transition-duration: 0.01ms !important; scroll-behavior: auto !important; } }
  ```

### 3.2 Fonts: `apps/web/app/layout.tsx`

- `import { Geist, Geist_Mono } from "next/font/google"` with `variable: "--font-geist-sans"` / `"--font-geist-mono"`, `subsets: ["latin"]`, `display: "swap"`.
- `<html lang="en" className={`${geist.variable} ${geistMono.variable}`} suppressHydrationWarning>`.
- `next/font` self-hosts at build time: no runtime request to Google (matches the page's privacy stance).

### 3.3 Theme handling

- `apps/web/features/marketing/theme-script.tsx`: a tiny inline `<script>` (rendered in the **marketing layout** only, D9) that reads `localStorage.theme` (`"light" | "dark" | absent`) and falls back to `matchMedia("(prefers-color-scheme: dark)")`, then sets `document.documentElement.classList`. Runs before paint, so no flash.
- `apps/web/features/marketing/theme-toggle.tsx` (client): three-state button (System / Light / Dark), writes `localStorage.theme`, updates the class. `aria-label` and `aria-pressed`.
- Leaving a marketing page for the dashboard: the dashboard layout removes `.dark` on mount (one `useEffect` in a tiny client component) until the dashboard dark audit is done. Alternative: `next-themes` with `forcedTheme="light"` on dashboard routes; choose whichever reads simpler after checking the docs.

### 3.4 Routing move

| File | Change |
|---|---|
| `app/(dashboard)/page.tsx` | **Move** to `app/(dashboard)/dashboard/page.tsx` (same content for now) |
| `components/layout/dashboard-nav.tsx` | `{ href: "/dashboard", label: "Overview" }`; active check becomes `pathname === "/dashboard"` |
| `lib/session.ts` | `safeNextPath` fallback `"/"` → `"/dashboard"` |
| `app/not-found.tsx` | "Go home" stays `/` (now the public page): fine |
| `app/(marketing)/layout.tsx`, `app/(marketing)/page.tsx` | Create; page is a stub `<h1>` until PR 3 |

Check: `grep -rn '"/"' apps/web --include=*.ts --include=*.tsx` for any other redirect to `/` that meant "dashboard" (login form uses `next`, which now defaults to `/dashboard`).

### 3.5 Shared integrity notice

- New `apps/web/features/integrity/notice.ts` exporting `INTEGRITY_RECORDED: readonly string[]` (the four bullet texts) and the closing paragraph as **segments** so the runner can keep its JSX (the `&apos;` and any `<strong>`).
- `features/runner/landing.tsx` maps over `INTEGRITY_RECORDED`. **The rendered text must stay byte-for-byte identical**: assert it with the existing e2e (`e2e/candidate.spec.ts` / `integrity.spec.ts` already check the notice; if not, add a `toHaveText` on the list).

### 3.6 Button size

`components/ui/button.tsx`: add `size: { xl: "h-12 px-8 text-base" }` and `focus-visible:ring-offset-2 focus-visible:ring-offset-background` to the base classes.

### 3.7 Dependencies

`corepack pnpm --filter web add lucide-react` (and `next-themes` only if chosen in 3.3).

### Done when

- `corepack pnpm --filter web typecheck` and `lint` pass; `make test` green.
- Dashboard at `/dashboard` looks as before (Geist font aside); sign-in lands on `/dashboard`.
- `/` renders the stub signed-out and signed-in, no redirect.
- Candidate landing text unchanged (e2e green).

---

## 4. PR 2: Assets

Goal: every image the page needs exists, is current, legal and light.

### 4.1 Demo data seed

- New script `scripts/seed-demo.sh` (or a Go `app seed demo` subcommand if preferred) that, against a local stack, creates company **"Nusantara Labs"** (fictional), recruiter, two modules (a Go programming module "Rate limiter", an MCQ "HTTP & REST basics"), a test "Backend Engineer – Go", and six fictional candidates with finished attempts: mixed scores, some integrity events, ratings and notes.
- Uses the public API (login → create module → … → invitations → runner endpoints), so it exercises real flows and can't drift from the schema. Run against the tutorial stack (`:8090`, Judge0 public or fake).
- Names: plausible Indonesian names, clearly fictional; no real people.

### 4.2 Screenshot capture

- `apps/web/e2e/marketing-shots.spec.ts`, tagged `@shots` and **excluded from the normal e2e run** (`grep: /@shots/`, `grepInvert` in the default project).
- Viewport 1440×900, `deviceScaleFactor: 2`, both `colorScheme: "light"` and `"dark"` (dark only once the dashboard dark audit is done; until then, capture light and apply a dark frame).
- Shots, saved to `apps/web/public/marketing/shots/{name}-{light|dark}.png`, then converted to AVIF/WebP by `next/image` at request time:

| Name | Screen | Crop |
|---|---|---|
| `results` | Test → Results table | full content area (hero) |
| `attempt` | Attempt detail with code answer, per-case results, integrity timeline, rating | full (section 6) |
| `module-verify` | Module editor after Verify passes | editor + results panel (step 1) |
| `test-form` | Test form with modules and time limits | form (step 2) |
| `invite-email` | Mailpit message for an invitation | message body (step 3) |
| `timeline` | Integrity timeline fragment | tight (section 5 / bento) |
| `case-results` | Per-case ✓/✗ badges fragment | tight (bento) |

- Run: `corepack pnpm --filter web exec playwright test --grep @shots`. Document it in `apps/web/public/marketing/README.md`.

### 4.3 Photos (Unsplash)

- Shortlist 3 candidates per slot (hero, candidate portrait, optional review, CTA band) from the DESIGN.md §4.4 searches, **browsing unsplash.com by hand** (it blocks headless browsers; do not scrape its private API). Present the shortlist to the user (links), user picks.
- Only Unsplash License photos, not Unsplash+.
- Download the original, crop to the slot's ratio (hero 16:9 at 2400w, portrait 4:5 at 1200w, band 21:9 at 2400w), apply the grade (`saturate .85`, `contrast 1.05`) at export, save as high-quality JPEG/WebP to `apps/web/public/marketing/photos/{slot}.jpg`. `next/image` handles AVIF and sizes.
- `apps/web/public/marketing/photos/CREDITS.md`: slot, photographer, Unsplash URL, date.
- Budget: hero ≤ 180 KB, others ≤ 120 KB at the largest served size (check in the Network panel after PR 3).

### Done when

- Seed script runs twice without errors (idempotent or "already exists" safe).
- `@shots` produces all files; images look right at 2×.
- Photos chosen by the user, credited, under budget.

---

## 5. PR 3: The page

Goal: the full page from DESIGN.md §3, responsive, with motion and metadata.

### 5.1 File layout

```
apps/web/
  app/(marketing)/
    layout.tsx              # ThemeScript, MarketingNav, <main id="content">, MarketingFooter, skip link
    page.tsx                # composes the sections; server component; reads getMe() for D5
    opengraph-image.tsx     # next/og, 1200×630: headline + results shot crop
  app/robots.ts             # allow "/", disallow "/t/", "/dashboard", "/library", "/tests", "/login"
  app/sitemap.ts            # just "/"
  features/marketing/
    content.ts              # ALL copy: SITE, NAV, HERO, FACTS, LANGUAGES, STEPS, FEATURES, TRUST, FAQ, CTA
    section.tsx             # <Section id eyebrow title lead> with scroll-mt-20, aria-labelledby
    marketing-nav.tsx       # client: scroll state, mobile sheet (dialog), signed-in variant
    hero.tsx
    browser-frame.tsx       # chrome + <ThemedImage>
    themed-image.tsx        # light/dark pair via dark: classes, both next/image with width/height
    proof-strip.tsx
    steps.tsx
    bento.tsx               # grid + <BentoTile span>
    spotlight.tsx           # client: pointer-follow highlight wrapper
    code-result-tile.tsx    # client: typed snippet + ✓/✗ cases, runs once in view
    trust.tsx               # uses features/integrity/notice.ts
    timeline-draw.tsx       # client: animated timeline fragment
    review-showcase.tsx
    faq.tsx                 # <details>/<summary>
    cta-band.tsx
    marketing-footer.tsx    # includes ThemeToggle, photo credit line
    reveal.tsx              # client: IntersectionObserver fade-up
    theme-script.tsx, theme-toggle.tsx   # from PR 1
```

Server components by default; `"use client"` only on `marketing-nav`, `reveal`, `spotlight`, `code-result-tile`, `timeline-draw`, `theme-toggle`. Keep each client island small so the page ships little JS.

### 5.2 Content

`content.ts` holds every string and link, typed, e.g.

```ts
export const SITE = { name: "Assessment Platform", contactEmail: process.env.NEXT_PUBLIC_CONTACT_EMAIL ?? "", legal: [] as { label: string; href: string }[] };
export const REQUEST_ACCESS_HREF = `mailto:${SITE.contactEmail}?subject=${encodeURIComponent("Access to Assessment Platform")}`;
export const LANGUAGES = ["Python 3", "JavaScript (Node.js)", "Go"] as const; // keep in sync with the m3_languages migration
export const HERO = { title: "Hire engineers on the code they actually write.", lead: "…" };
```

The trust section's "What we record" list comes from `features/integrity/notice.ts`, **not** `content.ts`.

### 5.3 Build order inside the PR

1. `Section`, `content.ts`, layout with nav + footer + skip link (≈ 0.5 d)
2. Hero + `BrowserFrame` + `ThemedImage` + hero photo background (≈ 0.75 d)
3. Proof strip, Steps (≈ 0.5 d)
4. Bento with `Spotlight` and `CodeResultTile` (≈ 0.75 d)
5. Trust with `TimelineDraw` and portrait photo (≈ 0.5 d)
6. Review showcase, FAQ, CTA band (duotone photo) (≈ 0.5 d)
7. `Reveal`, gradient border, grain, hero parallax; reduced-motion check (≈ 0.25 d)
8. Metadata, OG image, robots, sitemap (≈ 0.25 d)

### 5.4 Implementation notes per piece

- **Nav scroll state**: one `IntersectionObserver` on a 1px sentinel at the top of `<main>`, not a scroll listener. Mobile sheet: a native `<dialog>` (`showModal()`), focus returns to the trigger on close, `Esc` closes.
- **Signed-in nav (D5)**: `page.tsx` calls `getMe()` (already used by the dashboard layout) and passes `signedIn` to the nav. This makes `/` dynamic; acceptable. If static rendering matters later, move the check to a small client fetch of `/api/v1/me`.
- **Hero photo**: `next/image` `fill`, `priority`, `sizes="100vw"`, `className="object-cover"`; overlay is a sibling `div` with the gradient; whole layer `aria-hidden`. Parallax in `reveal`-style client island, only when `matchMedia("(prefers-reduced-motion: no-preference) and (min-width: 768px)")`.
- **Duotone CTA**: container `bg-brand`, image `mix-blend-luminosity opacity-60`, overlay `bg-black/40`; check white text contrast on the darkest and lightest parts.
- **Spotlight**: set `--x`/`--y` on `pointermove` via `style.setProperty` (no React state, no re-render), throttled by `requestAnimationFrame`. No effect on touch devices (`pointerType !== "mouse"`).
- **Gradient border**: `@property --angle { syntax: "<angle>"; initial-value: 0deg; inherits: false; }`, `background: conic-gradient(from var(--angle), …) border-box` with a mask, `animation: border-spin 8s linear infinite`.
- **CodeResultTile**: snippet is a hard-coded short Go or Python solution; types at ~40 chars/s, then reveals cases every 250 ms using `Badge variant="success" | "destructive"` with ✓/✗ icons and text ("Passed", "Wrong answer"). Under reduced motion it renders the final state immediately. Static final state is the server-rendered HTML (no layout shift; the typing animates a `clip-path`/width, not content).
- **Reveal**: renders children visible by default; on mount (if motion allowed) adds `data-reveal="pending"` then `"in"` when intersecting. CSS: `[data-reveal=pending]{opacity:0;transform:translateY(8px)}` → transition. No JS = visible content.
- **FAQ**: `<details name="faq">` (exclusive accordion where supported); style the marker with a rotating chevron icon; `summary` is focusable and ≥ 44px tall.
- **Images**: every `next/image` gets `width`/`height` or `fill` + sized parent; meaningful `alt` from `content.ts`.
- **Metadata**: `export const metadata` in `app/(marketing)/page.tsx` with `title: { absolute: "Assessment Platform: auto-graded coding tests for hiring engineers" }`, description, `openGraph`, `twitter: { card: "summary_large_image" }`.

### Done when

- Every section of DESIGN.md §3 is present and matches the wireframes at 360, 768, 1024, 1440 widths.
- Light and dark both correct; toggle persists; no flash on reload.
- Reduced motion: nothing animates, everything visible.
- No horizontal scroll at 320px.
- `typecheck`, `lint` pass; `next build` succeeds.

---

## 6. PR 4: Quality

### 6.1 Playwright: `apps/web/e2e/marketing.spec.ts`

No backend data needed beyond the API being up (for `getMe()`).

- Signed out: `/` shows the h1, **Request access** has the `mailto:` href, **Sign in** links to `/login`.
- Signed in (log in via API as the other specs do, set cookies): nav shows **Open dashboard** → `/dashboard`.
- After sign-in from `/login` with no `next`, URL is `/dashboard`.
- Anchor links scroll to sections (`#how-it-works` etc.) and the heading is not under the sticky nav.
- Theme toggle: choose Dark → `html.dark`; reload → still dark.
- Reduced motion (`page.emulateMedia({ reducedMotion: "reduce" })`): code tile shows final state at once.
- Trust section's "What we record" items equal the candidate landing's list (same constant, but assert the rendered text too).
- Mobile project (`devices["Pixel 7"]`): menu opens, focus trapped, `Esc` closes.

### 6.2 Accessibility

- `corepack pnpm --filter web add -D @axe-core/playwright`; run axe on `/` in light and dark, desktop and mobile; zero violations.
- Manual: keyboard-only pass (skip link, nav, menu, FAQ, toggle, CTAs); screen reader skim (NVDA) of headings and image alts.

### 6.3 Performance

- Lighthouse (mobile, production build `next build && next start`): Performance ≥ 95, Accessibility 100, Best Practices 100, SEO 100; LCP < 2.5 s, CLS < 0.05.
- Check served image weights against the budget in §4.3.
- JS: marketing route client JS ≤ ~90 KB gzipped beyond the framework baseline (check `next build` output).

### 6.4 Copy pass

- User reviews `content.ts` and the screenshots; fix wording; confirm D1–D8 resolved or consciously deferred.

### Done when

- `marketing.spec.ts` green locally and in CI; axe zero violations; Lighthouse targets met (numbers pasted in the PR).

---

## 7. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Moving `/` breaks bookmarks or links in emails to the recruiter home | None known (invitation emails link to `/t/…`). Optionally redirect signed-in visits of `/` only from the old nav; not needed. |
| Dark tokens change dashboard look unexpectedly | D9: dashboard forced light until audited; visual check of each dashboard page in PR 1. |
| Integrity wording drifts between runner and marketing | Single constant + e2e assertion (§3.5, §6.1). |
| Claims on the page outrun the product (languages, features) | Language list tied to the migration; feature list reviewed against the spec in PR 4. |
| Screenshots go stale as the UI changes | `@shots` script + seed; re-run before each marketing update. |
| Unsplash photo licence issues | Only Unsplash License photos, credits file, no identifiable people in sensitive contexts. |
| Heavy page from photos and animations | Budgets in §4.3 and §6.3; CSS-first motion; small client islands. |

## 8. Out of scope (follow-ups)

- Dashboard dark mode audit and toggle.
- Request-access form with an API endpoint and spam protection (if D1 changes from `mailto:`).
- Indonesian (`/id`) version.
- Privacy policy and Terms pages.
- Replacing the recruiter Overview placeholder at `/dashboard` with a real home.
