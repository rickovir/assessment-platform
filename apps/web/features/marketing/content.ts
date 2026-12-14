// Every string and link on the public landing page, in one place for copy review (and a future /id version).
// The "What we record" list is NOT here: it comes from features/integrity/notice.ts, shared with the runner.

export const SITE = {
  name: "Assessment Platform",
  /** Public origin, for the sitemap and absolute share-image URLs. Set NEXT_PUBLIC_SITE_URL in production. */
  url: (process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000").replace(/\/$/, ""),
  /** Where "Request access" goes. Empty until NEXT_PUBLIC_CONTACT_EMAIL is set: the button then falls back to Sign in. */
  contactEmail: process.env.NEXT_PUBLIC_CONTACT_EMAIL ?? "",
  /** Footer legal links; hidden while empty (Privacy and Terms pages don't exist yet). */
  legal: [] as { label: string; href: string }[],
};

export const REQUEST_ACCESS_HREF = SITE.contactEmail
  ? `mailto:${SITE.contactEmail}?subject=${encodeURIComponent(`Access to ${SITE.name}`)}`
  : "/login";

export const NAV = [
  { href: "#how-it-works", label: "How it works" },
  { href: "#features", label: "Features" },
  { href: "#candidates", label: "Candidates" },
  { href: "#faq", label: "FAQ" },
] as const;

export const HERO = {
  pill: "Integrity signals, not verdicts",
  title: "Hire engineers on the code they actually write.",
  lead: "Build coding and multiple-choice tests, invite candidates by email, and review answers graded against real test cases, in minutes, not sprints.",
};

/** Keep in sync with apps/api/db/migrations/*_m3_languages.up.sql: never claim a language we don't grade. */
export const LANGUAGES = ["Python 3", "JavaScript (Node.js)", "Go"] as const;

export const FACTS = [
  { value: "Seconds", label: "to grade a code submission against every test case" },
  { value: "0", label: "cameras, microphones or screen recordings" },
  { value: "1 link", label: "per candidate: no account, no install" },
] as const;

export const STEPS = [
  {
    title: "Build modules",
    body: "Write multiple-choice or programming questions with test cases. Verify runs a reference solution on the sandbox before anyone sees it.",
  },
  {
    title: "Assemble a test",
    body: "Pick modules from your library, set the order, time limits, passing grades and a deadline.",
  },
  {
    title: "Invite by email",
    body: "Each candidate gets one private link. No account to create, nothing to install.",
  },
  {
    title: "Review graded results",
    body: "Scores, per-case output, integrity events, ratings and notes, side by side. Export to CSV.",
  },
] as const;

export const FEATURES = {
  code: {
    title: "Real code, really run",
    body: "Candidates write in a full editor. Every submission runs on an isolated sandbox against your test cases, with a result for each one.",
  },
  library: {
    title: "A question library you reuse",
    body: "Modules live in your company's library, tagged and searchable, ready for the next role.",
  },
  results: {
    title: "Results you can act on",
    body: "Sort by score, open any attempt, rate it, write notes for the hiring panel and export the lot.",
  },
  autosave: {
    title: "Autosave, offline-safe",
    body: "Answers save as candidates type and queue up if the connection drops.",
  },
  timers: {
    title: "Per-module timers",
    body: "Each module has its own clock, submitted automatically when time runs out.",
  },
  tenancy: {
    title: "Your data stays yours",
    body: "Every test, candidate and result is scoped to your company.",
  },
  integrity: {
    title: "Integrity signals",
    body: "Tab switches, focus changes and paste sizes on a timeline, next to the answers.",
  },
} as const;

export const TRUST = {
  eyebrow: "Fair to candidates",
  title: "Signals to review, never an automatic fail.",
  lead: "Candidates see exactly what is recorded before they start. Nothing else is collected.",
  never: [
    "Use the camera or microphone",
    "Record the screen",
    "Store the text a candidate pastes",
    "Fail anyone automatically",
  ],
};

export const REVIEW = {
  eyebrow: "Review",
  title: "Everything about an attempt, on one screen.",
  lead: "The code, how it did on every case, what happened while it was written, and what your team thinks of it.",
  callouts: [
    { title: "Per-case results", body: "See which test cases passed and why the others didn't." },
    { title: "Integrity timeline", body: "Events in order, tied to the question that was on screen." },
    { title: "Rating and notes", body: "A shared verdict for the hiring panel, saved with the attempt." },
  ],
};

export const FAQ = [
  {
    q: "Do candidates need an account?",
    a: "No. Each candidate gets a private link by email and takes the test in the browser.",
  },
  {
    q: "Which languages are graded?",
    a: `${LANGUAGES.slice(0, -1).join(", ")} and ${LANGUAGES[LANGUAGES.length - 1]} today, with more to come.`,
  },
  {
    q: "How is code graded?",
    a: "Against the test cases you write, on an isolated code-execution sandbox. Each case passes or fails on its own, so partial solutions get partial credit.",
  },
  {
    q: "Do you use webcam or screen proctoring?",
    a: "No. We record a few browser events (tab switches, focus changes and the size of pastes) and show them to the recruiter as signals to review, never as an automatic fail.",
  },
  {
    q: "Who can see our tests and candidates?",
    a: "Only recruiters in your company. Every test, candidate and result is scoped to your company, and candidate data is processed under Indonesia's Personal Data Protection Law (UU PDP) only to assess the application.",
  },
  {
    q: "How do we get access?",
    a: "Request access and we'll set up your company and your first recruiter account.",
  },
] as const;

export const CTA = {
  title: "Run your next technical screen here.",
  lead: "Set up a test this afternoon and have graded results by tomorrow.",
};

/**
 * Unsplash photos per slot (DESIGN.md §4.4), self-hosted under public/marketing/photos/ and credited in
 * CREDITS.md there. Set a slot to null to fall back to the gradient placeholder.
 */
export const PHOTOS: Record<"hero" | "candidate" | "cta", { src: string; alt: string; by: string } | null> = {
  hero: { src: "/marketing/photos/hero.jpg", alt: "A desk with a keyboard and lamp in front of a window over city lights at night", by: "JC Gellidon" },
  candidate: { src: "/marketing/photos/candidate.jpg", alt: "A developer working calmly on a laptop in a café", by: "Arun K" },
  cta: { src: "/marketing/photos/cta.jpg", alt: "The Jakarta skyline reflected in a lake at dawn", by: "Ache Dipro" },
};
