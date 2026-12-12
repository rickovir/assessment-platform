# Landing page design plan

Status: **approved design**, nothing built yet. How to build it: [docs/landing-page-implementation-plan.md](docs/landing-page-implementation-plan.md).
Scope: a new **public marketing page** for the assessment platform, aimed at recruiters and companies. The recruiter home (`/` today) and the candidate landing (`/t/[token]`) are out of scope, except where this plan touches them (routing, shared tokens).

---

## 1. Goals and audience

### Who reads it

| Reader | What they want in 10 seconds | What convinces them |
|---|---|---|
| **Recruiter / talent lead** at an Indonesian tech company | "Can I screen engineers without a developer's time?" | The flow in three steps, a real results screen, the time saved |
| **Engineering manager** who will review results | "Are the tests real code, graded fairly?" | Real languages, real test cases run on a sandbox, per-case results |
| **HR / legal** reviewing a new vendor | "Is candidate data handled lawfully? Do you spy on people?" | No camera, no screen recording, UU PDP wording, integrity signals that are never an automatic fail |

### What the page must do

1. Say what the product is in one line: **auto-graded coding and multiple-choice tests for hiring engineers**.
2. Show the real product (screenshots of the library, a test, a results table, an attempt with its integrity timeline), not abstract illustrations.
3. Explain the flow: build a module, put it in a test, invite by email, review graded results.
4. Make the **fair-to-candidates** stance a selling point, not fine print. This is the clearest difference from proctoring-heavy competitors.
5. Lead to one action. There is no self-serve sign-up today (companies are seeded with `make seed`), so the primary CTA is **Request access** (a mailto or simple form, see Open questions) and the secondary is **Sign in** for existing recruiters.

### Non-goals (v0)

- Pricing page, blog, docs site, customer logos (we have none yet: no fake logos or fake testimonials).
- Self-serve sign-up and billing.
- A CMS. Copy lives in the component files.

---

## 2. Design references

Open these side by side while reviewing. Borrow the *pattern*, never the brand: no names, logos, illustrations, colours lifted wholesale or copy.

### Clean SaaS product sites

| Reference | Link | What to borrow |
|---|---|---|
| Linear | https://linear.app | **Hero layout and type scale**: a short, heavy headline (≈ 56–72px, tight tracking), one muted sub-line, and a large product screenshot right under it that bleeds off the fold. Dark-mode screenshots framed with a soft glow. Sections introduced by a small label + headline + one sentence. |
| Vercel | https://vercel.com | **Neutral palette with one accent**, Geist type family, thin 1px grid lines and borders as decoration instead of illustrations. Very close to our shadcn neutrals, so the lowest-effort fit. |
| Stripe | https://stripe.com | **Section rhythm** and the "how it works" pattern: step number, short title, one sentence, product fragment. Careful long-form copy that explains rather than hypes. Gradient use: borrow *restraint* (one gradient, behind the hero only). |
| Resend | https://resend.com | **Code as imagery**: a real code snippet as a hero or feature visual, monospace type paired with a sans. Fits our product, where the candidate's code *is* the content. |
| Raycast | https://raycast.com | **Feature grid (bento)** with mixed-size tiles, each tile a cropped UI fragment plus a two-line caption. Keyboard-first details (kbd chips). |
| Cal.com | https://cal.com | **Open, trustworthy tone** and a FAQ that answers objections plainly. Light theme done well with soft greys and real UI. |
| Clerk | https://clerk.com | **Component-level screenshots**: small, crisp UI fragments (a badge, a form row) blown up as feature visuals, instead of full-page screenshots that are unreadable at small sizes. |

### Hiring and assessment products (for content, not looks)

| Reference | Link | What to borrow |
|---|---|---|
| Ashby | https://www.ashbyhq.com | **Data-dense product shots** (tables, timelines) that still look calm. How to present a results table as a hero-worthy image. |
| Greenhouse | https://www.greenhouse.com | **Fair-hiring messaging**: structured, evidence-based hiring framed as fairness to candidates. A model for our trust section's tone. |
| CoderPad | https://coderpad.io | **Language list and the code editor** as proof: show the languages we grade, show the editor with test-case results. |
| HackerRank | https://www.hackerrank.com/work | The **three-step flow** for screening (create → invite → evaluate) and how they explain plagiarism / integrity. We deliberately take a softer, signal-not-verdict line. |
| TestGorilla | https://www.testgorilla.com | **Objection handling for recruiters** who are not engineers: "you don't need to write the test yourself", a clear "how it works" for non-technical buyers. |

### Galleries (for browsing more patterns)

| Gallery | Link | Use it for |
|---|---|---|
| Godly | https://godly.website | Motion and hero ideas (filter for subtle ones; many are too heavy for us). |
| Land-book | https://land-book.com | Section-by-section layouts, filter by "SaaS". |
| Lapa Ninja | https://www.lapa.ninja | Landing pages by category; good for footer and CTA band patterns. |
| SaaS Landing Page | https://saaslandingpage.com | Examples grouped by section type (hero, features, FAQ, CTA). |
| Mobbin | https://mobbin.com | Real product screens, useful when choosing which of *our* screens to show. |

---

## 3. Page structure

Long single page, eight sections, one CTA repeated three times (nav, hero, closing band).

```mermaid
flowchart TD
  N[Nav: wordmark · How it works · Features · Candidates · FAQ · Sign in · Request access]
  H[1 Hero: headline, sub-line, 2 CTAs, product screenshot]
  P[2 Proof strip: languages graded + 3 numbers]
  F[3 How it works: 4 steps]
  B[4 Feature bento: library, Judge0 grading, results, integrity, CSV, offline-safe runner]
  C[5 Fair to candidates: what we record / what we never do / UU PDP]
  R[6 Review in one screen: large results + attempt detail shot]
  Q[7 FAQ]
  X[8 Closing CTA band]
  Ft[Footer]
  N --> H --> P --> F --> B --> C --> R --> Q --> X --> Ft
```

Container: `max-w-6xl mx-auto px-6` (1152px). Section padding: `py-24 md:py-32`. Every section starts with an **eyebrow** (small uppercase label in the accent colour), an `h2` and one sentence of `text-muted-foreground`.

### 0. Navigation

```
┌────────────────────────────────────────────────────────────────────────────┐
│ ▣ Assessment Platform   How it works  Features  Candidates  FAQ   Sign in [Request access] │
└────────────────────────────────────────────────────────────────────────────┘
```

- Sticky, `h-14`, transparent over the hero, then `bg-background/80 backdrop-blur border-b` once scrolled.
- Anchor links scroll to sections (`scroll-mt-20` on sections so the sticky bar doesn't cover headings).
- Mobile: wordmark + **Request access** + a menu button opening a sheet with the anchors and **Sign in**.
- If the visitor is already signed in (`getMe()` succeeds), **Sign in** becomes **Open dashboard**.

### 1. Hero

```
┌────────────────────────────────────────────────────────────────────────────┐
│                     ( New · Integrity signals, not verdicts → )            │
│                                                                            │
│              Hire engineers on the code                                    │
│              they actually write.                                          │
│                                                                            │
│     Build coding and multiple-choice tests, invite candidates by email,    │
│     and review answers graded against real test cases. In minutes.         │
│                                                                            │
│              [ Request access ]   [ Sign in → ]                            │
│                                                                            │
│   ┌──────────────────────────────────────────────────────────────────┐     │
│   │ ● ● ●   results                                                   │     │
│   │ ┌───────┐  Candidate   Score   Cases   Integrity   Rating        │     │
│   │ │sidebar│  Rina S.     92%    11/12   2 events    ★★★★           │     │
│   │ │       │  Budi P.     67%     8/12   0           –              │     │
│   │ └───────┘  ...                                                    │     │
│   └──────────────────────────────────────────────────────────────────┘     │
│        (screenshot bleeds past the fold; soft accent glow behind it)       │
└────────────────────────────────────────────────────────────────────────────┘
```

- Centred layout (Linear / Vercel). Headline `text-5xl md:text-7xl font-semibold tracking-tight`, max two lines, `text-balance`.
- **Announcement pill** above the headline (optional): links to the Candidates section.
- **Screenshot**: the M7 results table for a realistic test ("Backend Engineer – Go"), inside a `BrowserFrame` component. Light screenshot in light mode, dark screenshot in dark mode (`<picture>` with `prefers-color-scheme`, or two `<Image>`s toggled by `dark:`).
- Background: an Unsplash workspace photo under a strong gradient overlay (see 4.4, Photography), then a radial `--brand` glow at ~12% opacity behind the screenshot and a faint 1px grid masked to fade out (Vercel). No blobs, no 3D.

Copy direction (pick one headline in review):

- "Hire engineers on the code they actually write." *(recommended: concrete, about the product's core)*
- "Coding tests that grade themselves, and treat candidates fairly."
- "Screen engineers in an afternoon, not a sprint."

### 2. Proof strip

```
┌────────────────────────────────────────────────────────────────────────────┐
│  Graded in   [Python 3] [JavaScript (Node.js)] [Go]                         │
│  ─────────────────────────────────────────────────────────────────────     │
│  Seconds            0                       1 link                         │
│  to grade a         cameras or screen       per candidate,                 │
│  submission         recordings              no account needed              │
└────────────────────────────────────────────────────────────────────────────┘
```

- Replaces the usual customer-logo strip, which we can't fill honestly yet.
- Language chips come from the same list M3 offers (pull it from the API contract's language enum or a shared constant, so the page never claims a language we don't grade).
- Numbers are **product facts**, not invented metrics. No "10,000+ companies".

### 3. How it works

```
┌────────────────────────────────────────────────────────────────────────────┐
│  HOW IT WORKS                                                              │
│  From question to shortlist in four steps.                                 │
│                                                                            │
│  ①──────────────②──────────────③──────────────④                            │
│  Build modules   Assemble a     Invite by      Review graded               │
│  MCQ or code,    test           email          results                     │
│  verified on     order, time    one secure     scores, per-case            │
│  a sandbox       limits,        link each      output, integrity           │
│                  deadline                      timeline, notes             │
│  [module shot]   [test shot]    [email shot]   [attempt shot]              │
└────────────────────────────────────────────────────────────────────────────┘
```

- Desktop: four columns joined by a thin line with numbered nodes (Stripe). Mobile: vertical list, line on the left.
- Each step has a small cropped screenshot (Clerk-style fragment): module editor with "Verify" passing, test form, the invitation email (from Mailpit, with the test name), attempt detail.
- Maps 1:1 to M3, M4, M4 invitations, M6/M7.

### 4. Feature bento

```
┌─────────────────────────────────┬──────────────────┐
│ Real code, really run           │ Question library │
│ Monaco editor + per-test-case   │ reuse modules    │
│ pass/fail (code snippet visual) │ across tests     │
├──────────────────┬──────────────┴──────────────────┤
│ Autosave &       │ Results you can act on          │
│ offline-safe     │ sort, rate, note, export CSV    │
│ runner           │ (results table fragment)        │
├──────────────────┼─────────────────┬───────────────┤
│ Per-module timers│ Company-scoped  │ Integrity     │
│                  │ data            │ signals       │
└──────────────────┴─────────────────┴───────────────┘
```

- CSS grid `grid-cols-1 md:grid-cols-6`, tiles span 2, 3 or 4 columns (Raycast).
- Tile = `Card` with a `bg-muted/40` visual area on top and a title + one sentence below.
- The large tile uses a **real code snippet** (a short Python `two_sum` solution) rendered with monospace text and a results list `✓ case 1 · ✓ case 2 · ✗ case 3`, using the existing `success` / `destructive` colours (Resend).
- Every claim must match shipped behaviour (M3–M8). Review this list against the spec before launch.

### 5. Fair to candidates (trust section)

```
┌────────────────────────────────────────────────────────────────────────────┐
│  FAIR TO CANDIDATES                                                        │
│  Signals to review, never an automatic fail.                               │
│                                                                            │
│  ┌ What we record ─────────────┐  ┌ What we never do ──────────────┐       │
│  │ ◦ page hidden (tab switch)  │  │ ✕ use the camera               │       │
│  │ ◦ window loses focus        │  │ ✕ record the screen            │       │
│  │ ◦ paste: character count,   │  │ ✕ store pasted text            │       │
│  │   never the text            │  │ ✕ fail anyone automatically    │       │
│  │ ◦ time + question on screen │  │                                │       │
│  └─────────────────────────────┘  └────────────────────────────────┘       │
│                                                                            │
│  [integrity timeline screenshot]   Candidates see exactly this list        │
│                                    before they start. Data is processed    │
│                                    under Indonesia's UU PDP only to        │
│                                    assess the application.                 │
└────────────────────────────────────────────────────────────────────────────┘
```

- **Wording must match the candidate notice** in `apps/web/features/runner/landing.tsx` (the M8 "What we record while you answer" list and the UU PDP sentence). Do not paraphrase those facts differently on the marketing page; ideally move the list items into a shared constant (`features/integrity/notice.ts`) used by both pages so they can't drift.
- Keep both lists neutral (`text-muted-foreground` icons), not green and red: colour in a trust section reads as marketing; plain reads as honest.
- Pair the lists with a portrait photo of a relaxed candidate (see 4.4, Photography).
- Optional small link: "See what candidates see" → a static, non-interactive preview image of the candidate landing.

### 6. Review in one screen

- Full-width section, slightly tinted background (`bg-muted/40`, or `bg-card` in dark).
- Two overlapping screenshots: the results table behind, the attempt detail (code answer, per-case results, integrity timeline, rating and notes) in front, offset 10% (Ashby).
- Three short callouts pinned to the screenshot with thin leader lines on desktop; on mobile they become a list under the image.

### 7. FAQ

Accordion (native `<details>`/`<summary>`, styled; no new dependency). Draft questions:

1. Do candidates need an account? *No. Each gets a private link by email.*
2. Which languages are graded? *(list from the same constant as the proof strip)*
3. How is code graded? *Against the test cases you write, on an isolated Judge0 sandbox.*
4. Do you use webcam or screen proctoring? *No. See "Fair to candidates".*
5. Where is our data, and who can see it? *Company-scoped: recruiters only see their own company's tests and candidates. Data processed under UU PDP.* (Confirm hosting region before publishing.)
6. How do we get access? *Request access; we set up your company and first recruiter.*

### 8. Closing CTA band and footer

```
┌────────────────────────────────────────────────────────────────────────────┐
│        Run your next technical screen here.                                │
│        [ Request access ]   [ Sign in ]                                    │
└────────────────────────────────────────────────────────────────────────────┘
 ▣ Assessment Platform · © 2026 · Privacy · Terms · Contact      [◐ theme]
```

- Band: `rounded-2xl` card with the brand gradient at low opacity and a 1px border, inside the container (not full-bleed).
- Footer: one row on desktop, stacked on mobile. Privacy and Terms pages are needed before a public launch (see Open questions). The theme toggle lives here.

---

## 4. Visual system

Principle: **keep the shadcn neutral base the app already uses, add one brand accent, a real type family and dark mode.** The marketing page and the app then share one system, and the app gets the font and dark mode for free.

### 4.1 Colour

Existing tokens stay as they are (`apps/web/app/globals.css`). Additions in **bold**.

| Token | Light | Dark | Use |
|---|---|---|---|
| `--background` | `oklch(1 0 0)` | **`oklch(0.145 0 0)`** | page |
| `--foreground` | `oklch(0.145 0 0)` | **`oklch(0.985 0 0)`** | text |
| `--card` | `oklch(1 0 0)` | **`oklch(0.205 0 0)`** | cards, bento tiles |
| `--muted` | `oklch(0.97 0 0)` | **`oklch(0.269 0 0)`** | tinted sections |
| `--muted-foreground` | `oklch(0.556 0 0)` | **`oklch(0.708 0 0)`** | secondary text |
| `--primary` | `oklch(0.205 0 0)` | **`oklch(0.922 0 0)`** | primary button (stays neutral) |
| `--border` | `oklch(0.922 0 0)` | **`oklch(1 0 0 / 10%)`** | hairlines, grid |
| `--success` | `oklch(0.6 0.15 150)` | **`oklch(0.7 0.15 150)`** | passed cases |
| `--destructive` | `oklch(0.577 0.245 27.325)` | **`oklch(0.704 0.191 22.216)`** | failed cases |
| **`--brand`** | **`oklch(0.51 0.21 277)`** (indigo) | **`oklch(0.68 0.16 277)`** | eyebrows, links, focus ring, hero glow, step nodes |
| **`--brand-foreground`** | **`oklch(0.985 0 0)`** | **`oklch(0.145 0 0)`** | text on brand |

Rules:

- **One accent.** `--brand` appears in small doses: eyebrow labels, the step numbers, link underlines, the hero glow, the focus ring. Buttons stay `primary` (near-black / near-white), as in the app; this keeps the page calm and matches the dashboard (Vercel / Linear approach).
- `success` and `destructive` keep their meaning: only test-case results, never decoration.
- Contrast targets: body text ≥ 4.5:1, large text and UI ≥ 3:1. `--brand` light on white ≈ 6:1, so it can be used for small text (eyebrows). Check every pair with a contrast checker during build; adjust lightness, not hue.
- The indigo hue is a proposal (see Open questions). Alternatives that also avoid clashing with success-green and destructive-red: teal `oklch(0.55 0.11 195)`, amber `oklch(0.7 0.16 70)` (amber fails contrast on white for small text; use it only for decoration).

### 4.2 Typography

- **Geist Sans** for everything, **Geist Mono** for code, kbd chips and numbers in tables. Loaded with `next/font/google` (self-hosted at build, no request to Google at runtime), exposed as `--font-geist-sans` / `--font-geist-mono` and mapped in `@theme inline` to `--font-sans` / `--font-mono`. Today the app falls back to the system font, so this also improves the dashboard.
- Scale (marketing page only; the app keeps its current sizes):

| Role | Class | Size / line height | Weight / tracking |
|---|---|---|---|
| Hero h1 | `text-5xl md:text-7xl` | 48→72px / 1.05 | 600, `tracking-tight` (−0.025em) |
| Section h2 | `text-3xl md:text-5xl` | 30→48px / 1.1 | 600, `tracking-tight` |
| h3 (tiles, steps) | `text-lg` | 18px / 1.4 | 600 |
| Lead | `text-lg md:text-xl` | 18→20px / 1.6 | 400, `text-muted-foreground` |
| Body | `text-base` | 16px / 1.6 | 400 |
| Eyebrow | `text-xs uppercase` | 12px | 600, `tracking-widest`, `text-brand` |
| Code | `font-mono text-sm` | 14px / 1.6 | 400 |

- Use `text-balance` on headings and `text-pretty` on leads; measure ≤ 65ch.

### 4.3 Spacing, layout, radius, elevation

- Tailwind's 4px scale, no custom spacing. Section `py-24 md:py-32`; heading block to content `mt-12 md:mt-16`; grid gaps `gap-4` (bento) and `gap-8` (steps).
- Container `max-w-6xl px-6`; text blocks `max-w-2xl`; hero text `max-w-3xl`.
- Radius: keep `--radius: 0.625rem` (cards `rounded-lg`). Add `rounded-xl` for screenshot frames and `rounded-2xl` for the CTA band. Pills `rounded-full`.
- Elevation: borders first, shadows rarely. Screenshot frames get `shadow-2xl shadow-black/10` (light) and a 1px `ring-white/10` (dark). Cards keep `shadow-sm`.

### 4.4 Imagery and screenshots

- **Real product screenshots only**, taken from the tutorial stack with realistic seed data (company "Acme Hiring" → use a neutral demo company name and plausible Indonesian candidate names; no real people's data).
- Capture each at 2× (device scale factor 2) in **light and dark**, export as WebP/AVIF via `next/image`, store in `apps/web/public/marketing/`.
- Full screens go in a `BrowserFrame` (three dots, a fake URL bar with the path only). Fragments (a badge row, test-case results, the integrity timeline) are cropped tightly and shown larger than life.
- A capture script (`apps/web/e2e/marketing-shots.spec.ts` or an agent-browser script) re-takes them, so screenshots stay current as the UI changes.

#### Photography (Unsplash)

Screenshots prove the product; **photography gives the page warmth and a human side**: real people hiring and being hired. Use free photos from [Unsplash](https://unsplash.com), in four places only, so the page stays a product page and not a stock-photo collage:

| Where | Subject | Treatment | Starting searches |
|---|---|---|---|
| **Hero background** (behind the screenshot, top 60vh) | A calm workspace at dusk: desk, laptop with code, city window. No faces. | Full-bleed, `object-cover`, a dark gradient overlay (`from-background via-background/80 to-background/40`), so the headline sits on near-solid colour and contrast holds. In light mode, swap for a bright, airy desk shot with a white overlay. | [developer desk night](https://unsplash.com/s/photos/developer-desk-night) · [laptop code dark](https://unsplash.com/s/photos/laptop-code-dark) · [minimal workspace](https://unsplash.com/s/photos/minimal-workspace) |
| **Section 5, Fair to candidates** | A candidate focused on their laptop at home or a café; relaxed, not surveilled. Prefer Southeast Asian subjects to match the audience. | Portrait crop (`aspect-[4/5]`), `rounded-2xl`, beside the two lists; a small floating card on top of the photo shows the "What we record" chips (glass card: `bg-background/70 backdrop-blur ring-1 ring-border`). | [indonesian woman laptop](https://unsplash.com/s/photos/indonesian-woman-laptop) · [asian programmer](https://unsplash.com/s/photos/asian-programmer) · [student studying laptop](https://unsplash.com/s/photos/student-laptop) |
| **Section 6, Review in one screen** (optional) | Two people reviewing a screen together: the recruiter and the engineering manager. | Small circular avatars or a narrow side photo next to the callouts; or skip if the screenshots are strong enough. | [team reviewing laptop](https://unsplash.com/s/photos/team-reviewing-laptop) · [office collaboration](https://unsplash.com/s/photos/office-collaboration) |
| **Closing CTA band** | A bright, modern Jakarta office or team handshake; wide. | Full-bleed inside the rounded band, **duotone** in the brand colour (CSS `mix-blend-mode: luminosity` on the image over a `--brand` background, plus `bg-black/40`), so any photo matches the palette. White text on top, contrast checked. | [jakarta office](https://unsplash.com/s/photos/jakarta-office) · [modern office team](https://unsplash.com/s/photos/modern-office-team) · [handshake office](https://unsplash.com/s/photos/handshake-office) |

Rules for photos:

- **Licence**: only photos under the [Unsplash License](https://unsplash.com/license) (free for commercial use, no permission needed). Skip anything marked **Unsplash+** (paid). The licence forbids selling photos unaltered and using them to build a competing image service, neither of which applies. Credit the photographer in a small `Photos: Unsplash` line in the footer (not required, but good practice). Avoid photos with visible brand logos, recognisable screens of other products, or identifiable people in sensitive contexts.
- **Self-host** the chosen files: download, crop and save under `apps/web/public/marketing/photos/` with the photographer's name and Unsplash URL recorded in `apps/web/public/marketing/photos/CREDITS.md`. Serve through `next/image` (AVIF/WebP, `sizes`, `placeholder="blur"`). No hot-linking to `images.unsplash.com` at runtime: it adds a third-party request (privacy, and the page claims to respect candidates' data) and depends on Unsplash staying up. If hot-linking is wanted during prototyping, add `images.unsplash.com` to `images.remotePatterns` in `next.config.ts` and remove it before launch.
- **Consistency**: same colour temperature across photos (cool, slightly desaturated), apply the same grade (`saturate-[.85] contrast-[1.05]`), and the brand duotone where text sits on top.
- **Weight budget**: hero photo ≤ 180 KB at 1920w AVIF, others ≤ 120 KB. The hero photo gets `priority`; the rest lazy-load.
- Still no 3D illustrations or clip-art people.

### 4.5 Iconography

- **lucide-react** (the shadcn default; not installed yet). 16px in text, 20px in tiles, `stroke-width 1.75`, `text-muted-foreground` or `text-brand`.
- Candidate icons: `Code2`, `ListChecks`, `Mail`, `BarChart3`, `ShieldCheck`, `EyeOff`, `CameraOff`, `Timer`, `WifiOff`, `Building2`, `Download`.

### 4.6 Motion

- Subtle and CSS-only: no animation library.
  - Sections fade up 8px on first view (`IntersectionObserver` adding a `data-inview` attribute; 400ms, `ease-out`, 60ms stagger in grids).
  - Hero screenshot: one-time 600ms fade + `scale(0.98 → 1)`.
  - Nav background transition on scroll; button hover colour transitions (already in `Button`).
  - Optional: the code tile types out its test-case results once (✓ ✓ ✗) when in view.
- **`prefers-reduced-motion: reduce`**: all of the above off; content is visible without JS (the `data-inview` default state is *visible*; the hidden start state is only applied when JS runs and motion is allowed).
- No scroll-jacking, no auto-playing video.

#### Delight layer (the "awesome" details)

Small touches that make the page feel crafted. Each is CSS-first, cheap, and switched off under reduced motion:

- **Spotlight cards**: bento tiles get a soft radial highlight that follows the pointer (`--x`/`--y` custom properties set on `pointermove`, `background: radial-gradient(400px at var(--x) var(--y), color-mix(in oklch, var(--brand) 12%, transparent), transparent)`). Raycast / Linear feel.
- **Animated gradient border** on the hero screenshot frame and the primary CTA band: a slow (8s) conic-gradient rotation using `@property --angle`, at low opacity.
- **Language marquee** in the proof strip: chips scroll slowly left in an infinite loop (duplicated list, `animation: marquee 40s linear infinite`, pauses on hover and focus); static wrapped list under reduced motion.
- **Live code tile**: in the bento's large tile, a short solution types in, then the test cases tick ✓ ✓ ✗ ✓ with the real `success` / `destructive` badges, once, when scrolled into view.
- **Integrity timeline draw**: in the trust section, the timeline's vertical line draws down and events pop in one by one, with the "never an automatic fail" caption landing last.
- **Count-up facts** in the proof strip ("seconds to grade", "0 cameras") when in view.
- **Subtle hero photo parallax**: the background photo moves at 0.9× scroll speed (`transform` only, in `requestAnimationFrame`), off under reduced motion and on mobile.
- **Grain**: a 2–3% SVG noise overlay on the hero and CTA band, so gradients don't band on cheap screens.

### 4.7 Dark mode

- Add the dark token set above under `.dark` and `@custom-variant dark (&:where(.dark, .dark *));` in `globals.css` (Tailwind v4 class-based dark mode).
- Default to the system preference, toggle in the footer, persisted in `localStorage`; a small inline script in `<head>` sets the class before paint to avoid a flash. (Or add `next-themes`, about 1 KB, which does exactly this.)
- Screenshots swap per theme. The hero looks best in dark (Linear), so the dark set gets the most care.
- Dark mode will also apply to the dashboard once tokens exist; audit hard-coded colours there (for example `text-white` on badges) as a follow-up.

---

## 5. Responsive behaviour

| Breakpoint | Layout |
|---|---|
| < 640 (mobile) | Single column. Hero headline 48px, CTAs full width and stacked. Screenshot cropped to the left 70% of the results table (the readable part) rather than shrunk. Steps vertical. Bento one column. Trust lists stacked. Nav collapses to a sheet. |
| 640–1023 (tablet) | Hero centred, CTAs inline. Steps in a 2×2 grid. Bento 2 columns. |
| ≥ 1024 (desktop) | As in the wireframes. Bento 6-column grid. Screenshot overlap in section 6. |
| ≥ 1440 | Container stays 1152px; hero glow and grid fill the extra width. |

- Test at 360, 390, 768, 1024, 1280, 1440 widths. No horizontal scroll at 320.
- Tap targets ≥ 44×44px (the nav menu button, FAQ summaries, footer links).

## 6. Accessibility

- One `h1`; sections are `<section aria-labelledby>` with `h2`; landmarks `header`, `nav`, `main`, `footer`. A **Skip to content** link as the first focusable element.
- Contrast as in 4.1 (WCAG 2.2 AA). Never put text on the hero gradient without checking it.
- Focus: visible `focus-visible:ring-2 ring-brand ring-offset-2 ring-offset-background` on every interactive element, including anchor links and `<summary>`.
- Screenshots: meaningful `alt` describing what the screen shows ("Results table for a Backend Engineer test: candidates, scores, passed test cases and integrity events"); purely decorative frames and glows `aria-hidden`.
- Reduced motion as in 4.6. No information conveyed only by colour: test-case results use ✓/✗ icons plus colour.
- `lang="en"` today; if an Indonesian version is added (see Open questions), set `lang="id"` per route.
- Lighthouse targets: Accessibility 100, Performance ≥ 95 on mobile, CLS < 0.05 (give all images width/height).

---

## 7. Mapping to the existing code

### Routing

Today `app/(dashboard)/page.tsx` owns `/` and redirects signed-out visitors to `/login`. The marketing page needs `/`. Proposal:

- New route group `app/(marketing)/` with `layout.tsx` (marketing nav + footer) and `page.tsx` at `/`.
- Move the recruiter Overview to **`/dashboard`** (`app/(dashboard)/dashboard/page.tsx`), update `DashboardNav` (`{ href: "/dashboard", label: "Overview" }`) and the default in `safeNextPath` (`lib/session.ts`) from `/` to `/dashboard`.
- Signed-in recruiters who open `/` still see the marketing page, with **Open dashboard** in the nav (no surprise redirect). Alternative in Open questions.
- `/t/[token]` and `/login` are untouched. The login page can optionally adopt the new wordmark and font.
- Metadata: page `title`, `description`, Open Graph image (`app/(marketing)/opengraph-image.tsx` with `next/og`), `robots` allowing `/` but disallowing `/t/` and the dashboard.

### Reused as is

`Button` (`default`, `outline`, `ghost`, sizes `lg`), `Card*`, `Badge` (`success`, `destructive`, `outline`), `cn()`, tokens `success`, `destructive`, `muted`, `border`.

### Small changes to existing files

| File | Change |
|---|---|
| `app/globals.css` | Add `--brand`, `--brand-foreground`, the `.dark` block, `@custom-variant dark`, `--font-sans` / `--font-mono` mapping |
| `app/layout.tsx` | Load Geist / Geist Mono via `next/font/google`, add the variables to `<html>`, `suppressHydrationWarning` for the theme class |
| `components/ui/button.tsx` | Add size `xl` (`h-12 px-8 text-base`) for hero CTAs; add `focus-visible:ring-offset-2` |
| `features/runner/landing.tsx` | Read the integrity list from a shared constant (wording unchanged) |
| `components/layout/dashboard-nav.tsx`, `lib/session.ts` | `/` → `/dashboard` |

### New components (`apps/web/features/marketing/`)

| Component | Purpose |
|---|---|
| `marketing-nav.tsx` | Sticky nav, scroll state, mobile sheet |
| `section.tsx` | `Section` wrapper: id, eyebrow, h2, lead, `scroll-mt` |
| `hero.tsx` | Headline, CTAs, pill, framed screenshot, glow |
| `browser-frame.tsx` | Window chrome around a screenshot; themed images |
| `proof-strip.tsx` | Language chips + three facts |
| `steps.tsx` | Four-step "How it works" |
| `bento.tsx` / `bento-tile.tsx` | Feature grid |
| `code-result-tile.tsx` | Code snippet + ✓/✗ case list visual |
| `trust.tsx` | Record / never lists, UU PDP note, timeline shot |
| `review-showcase.tsx` | Overlapping screenshots with callouts |
| `faq.tsx` | `<details>` accordion |
| `cta-band.tsx`, `marketing-footer.tsx`, `theme-toggle.tsx` | Closing band, footer, theme switch |
| `reveal.tsx` | Client component for in-view fade (respects reduced motion) |
| `features/integrity/notice.ts` | Shared integrity notice items, used by the runner and the trust section |

### New dependencies

- `lucide-react` (icons). Optional: `next-themes`. Nothing else; no animation or carousel libraries.

---

## 8. Implementation tasks

Estimates are for one developer familiar with the repo; "d" = focused day.

| # | Task | Estimate |
|---|---|---|
| 1 | Tokens: brand, dark set, `@custom-variant dark`, Geist fonts, theme toggle script; check the dashboard still looks right in light | 0.5 d |
| 2 | Routing: `(marketing)` group, move Overview to `/dashboard`, update nav, `safeNextPath`, e2e specs that assume `/` | 0.5 d |
| 3 | Shared integrity notice constant; runner landing reads it (wording byte-for-byte identical) | 0.25 d |
| 4 | Seed a demo company with realistic data; screenshot capture script (light + dark, 2×); first set of images | 1 d |
| 4b | Choose Unsplash photos (shortlist from the searches in 4.4, user picks), crop, grade, self-host, `CREDITS.md` | 0.5 d |
| 5 | Nav, hero (with photo background), browser frame, proof strip | 1 d |
| 6 | How it works, feature bento, code result tile | 1 d |
| 7 | Trust section, review showcase, FAQ, CTA band, footer | 1 d |
| 8 | Motion (`reveal`) and the delight layer (spotlight, gradient border, marquee, live code tile, timeline draw), reduced motion, responsive pass at all widths | 1 d |
| 9 | Metadata, OG image, robots, Lighthouse and axe pass, contrast fixes | 0.5 d |
| 10 | Playwright: page renders signed-out, CTAs link correctly, Sign in vs Open dashboard, no a11y violations (`@axe-core/playwright`) | 0.5 d |
| 11 | Copy review with the user; Request-access destination wired | 0.25 d |
| | **Total** | **≈ 8 days** |

Suggested PR split: (1–3) foundations, (4) screenshots, (5–9) page, (10–11) tests and copy.

---

## 9. Open questions

1. **Request access**: where does it go? Options: `mailto:` to a sales address (zero work), a small form that posts to a new API endpoint and emails the team (≈ 0.5 d more, plus spam protection), or an external form/calendar link.
2. **Product name**: the app calls itself "Assessment Platform". A real name and wordmark would help the page a lot. Until then the wordmark is a neutral square glyph + the text.
3. **Brand accent**: indigo (proposed), teal or another hue? One decision, everything else follows.
4. **Language**: English only, or Indonesian too (`/id`)? The audience is Indonesian companies and the trust section cites UU PDP; a Bahasa Indonesia version may convert better.
5. **Signed-in visitors on `/`**: show the marketing page with "Open dashboard" (proposed), or redirect straight to `/dashboard`?
6. **Hosting and data region** for the FAQ answer on data location.
7. **Privacy policy and Terms** pages: needed before public launch; who writes them?
8. **Demo data**: OK to show seeded, fictional candidates in screenshots? (Proposed: yes, clearly fictional names.)
9. **Photos**: pick from the Unsplash searches in 4.4 (send the photo links), or let the implementer shortlist 3 per slot for you to choose. People in photos: Southeast Asian subjects preferred?
10. **Dark mode in the dashboard**: ship it at the same time (tokens make it nearly free, but each screen needs a check), or keep the dashboard light-only for now?
