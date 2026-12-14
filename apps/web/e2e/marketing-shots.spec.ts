import { randomUUID } from "node:crypto";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";
import { e2eEnv } from "../playwright.config";

// Landing page screenshots (docs/landing-page-implementation-plan.md, PR 2). Not part of the normal
// e2e run: it only runs with SHOTS=1 (the "shots" project). It seeds a fictional company's test
// through the public API (recruiter and candidate endpoints, like results.spec.ts), then captures the
// real screens at 2x into public/marketing/shots/. How to run: public/marketing/README.md.
//
// All names are fictional. With the fake code runner every test case passes, so scores vary through
// the multiple-choice module; run against a real Judge0 for failing cases.

type Json = Record<string, unknown>;
type Run = { questions: { id: string; body: string; options?: { id: string; body: string }[] }[] };

const OUT = path.join(__dirname, "..", "public", "marketing", "shots");

const mcq: { body: string; right: string; wrong: string[] }[] = [
  { body: "Which HTTP status means the resource was created?", right: "201", wrong: ["200", "204", "302"] },
  { body: "Which method should be idempotent?", right: "PUT", wrong: ["POST", "PATCH", "CONNECT"] },
  { body: "Where does a bearer token usually go?", right: "Authorization header", wrong: ["Query string", "Cookie name", "Request body"] },
  { body: "What does 429 tell a client?", right: "Too many requests", wrong: ["Not found", "Conflict", "Server error"] },
];

const GO_SOLUTION = `package main

import (
\t"bufio"
\t"fmt"
\t"os"
)

// Prints how many distinct visitor IDs appear in the log, one per line.
func main() {
\tseen := map[string]struct{}{}
\tsc := bufio.NewScanner(os.Stdin)
\tfor sc.Scan() {
\t\tif id := sc.Text(); id != "" {
\t\t\tseen[id] = struct{}{}
\t\t}
\t}
\tfmt.Println(len(seen))
}
`;

/** Fictional candidates: how many MCQ answers they get right, their integrity events and a review. */
const people = [
  { name: "Rina Wijaya", email: "rina.wijaya", right: 4, events: ["tab_hidden", "paste"], rating: 5, notes: "Clean, idiomatic Go and a quick, correct quiz. Strong yes for the panel." },
  { name: "Budi Santoso", email: "budi.santoso", right: 3, events: [], rating: 4, notes: "Solid. Ask about rate limiting in the panel." },
  { name: "Ayu Lestari", email: "ayu.lestari", right: 3, events: ["window_blur"], rating: 4, notes: "" },
  { name: "Dimas Pratama", email: "dimas.pratama", right: 1, events: ["tab_hidden", "window_blur", "paste", "tab_hidden", "paste"], rating: null, notes: "" },
  { name: "Sari Kusuma", email: "sari.kusuma", right: 0, events: ["window_blur"], rating: 2, notes: "Code passed but the HTTP basics need work." },
  { name: "Eko Nugroho", email: "eko.nugroho", right: 2, events: [], rating: 3, notes: "" },
] as const;

let api: APIRequestContext;
const ids = { test: "", codeModule: "", codeQuestion: "", topAttempt: "" };

async function call<T = Json>(ctx: APIRequestContext, method: string, p: string, data?: unknown): Promise<T> {
  const res = await ctx.fetch(`/api/v1${p}`, { method, data });
  const body = await res.text();
  expect([200, 201, 202], `${method} ${p}: ${res.status()} ${body}`).toContain(res.status());
  return (body ? JSON.parse(body) : {}) as T;
}

async function takeTest(link: string, person: (typeof people)[number], goId: number) {
  const c = await request.newContext({ baseURL: e2eEnv.apiUrl });
  try {
    await call(c, "GET", `/c/${link.split("/t/")[1]}`);
    const st = await call<{ modules: { id: string; position: number }[] }>(c, "GET", "/c/attempt");
    const [quiz, code] = [...st.modules].sort((a, b) => a.position - b.position);

    const m = await call<Run>(c, "POST", `/c/modules/${quiz!.id}/start`);
    let rightLeft: number = person.right;
    for (const q of m.questions) {
      const spec = mcq.find((x) => x.body === q.body)!;
      const want = rightLeft-- > 0 ? spec.right : spec.wrong[0];
      const opt = q.options!.find((o) => o.body === want)!;
      await call(c, "PUT", `/c/answers/${q.id}`, { response: { option_id: opt.id }, time_spent_sec: 25 });
    }
    if (person.events.length) {
      const now = Date.now();
      await call(c, "POST", "/c/integrity-events", {
        events: person.events.map((type, i) => ({
          client_id: randomUUID(),
          type,
          occurred_at: new Date(now + i).toISOString(),
          question_id: m.questions[i % m.questions.length]!.id,
          ...(type === "paste" ? { paste_length: 48 + i * 31 } : {}),
        })),
      });
    }
    await call(c, "POST", `/c/modules/${quiz!.id}/submit`);

    const p = await call<Run>(c, "POST", `/c/modules/${code!.id}/start`);
    const sub = await call<{ id: string }>(c, "POST", `/c/questions/${p.questions[0]!.id}/submit-code`, {
      language_id: goId,
      source: GO_SOLUTION,
    });
    await expect
      .poll(async () => (await call<{ status: string }>(c, "GET", `/c/submissions/${sub.id}`)).status, { timeout: 60_000 })
      .toBe("graded");
    await call(c, "POST", `/c/modules/${code!.id}/submit`);
  } finally {
    await c.dispose();
  }
}

test.beforeAll(async () => {
  test.setTimeout(300_000);
  const login = await request.newContext({ baseURL: e2eEnv.apiUrl });
  const res = await login.post("/api/v1/auth/login", { data: { email: e2eEnv.email, password: e2eEnv.password } });
  expect(res.status(), await res.text()).toBe(200);
  const { access_token } = (await res.json()) as { access_token: string };
  await login.dispose();
  api = await request.newContext({ baseURL: e2eEnv.apiUrl, extraHTTPHeaders: { Authorization: `Bearer ${access_token}` } });

  const langs = await call<{ items: { id: number; slug: string }[] }>(api, "GET", "/languages");
  const go = langs.items.find((l) => l.slug === "go")!;

  const quiz = await call<{ id: string }>(api, "POST", "/modules", {
    type: "mcq",
    name: "HTTP & REST basics",
    tags: ["backend", "http"],
  });
  for (const q of mcq) {
    const options = [q.right, ...q.wrong].sort().map((body) => ({ body, is_correct: body === q.right }));
    await call(api, "POST", `/modules/${quiz.id}/questions`, { body: q.body, options });
  }

  const code = await call<{ id: string }>(api, "POST", "/modules", {
    type: "programming",
    name: "Unique visitors",
    tags: ["go", "backend", "algorithms"],
  });
  const q = await call<{ id: string }>(api, "POST", `/modules/${code.id}/questions`, {
    body: "Read visitor IDs from standard input, one per line, and print how many distinct IDs there are.",
    starter_code: { go: "package main\n\nfunc main() {\n\t// Read IDs from stdin and print the distinct count.\n}\n" },
    reference_source: GO_SOLUTION,
    reference_language_id: go.id,
  });
  await call(api, "PUT", `/questions/${q.id}/test-cases`, {
    cases: [
      { stdin: "u1\nu2\nu1\n", expected_output: "2", is_sample: true },
      { stdin: "a\n", expected_output: "1" },
      { stdin: "x\ny\nz\nx\ny\n", expected_output: "3" },
      { stdin: "", expected_output: "0" },
    ],
  });
  await call(api, "POST", `/questions/${q.id}/verify`);
  await expect
    .poll(async () => (await call<{ verification: { status: string } }>(api, "GET", `/questions/${q.id}`)).verification.status, {
      timeout: 60_000,
    })
    .toBe("passed");

  const t = await call<{ id: string }>(api, "POST", "/tests", {
    name: "Backend Engineer – Go",
    intro: "Two short modules: an HTTP quiz and a small Go program. Take your time and read each question carefully.",
    deadline_at: new Date(Date.now() + 7 * 24 * 3600_000).toISOString(),
    modules: [
      { module_id: quiz.id, time_limit_sec: 900 },
      { module_id: code.id, time_limit_sec: 2700, allowed_language_ids: [go.id] },
    ],
  });
  await call(api, "POST", `/tests/${t.id}/publish`);
  const inv = await call<{ invited: { link: string; candidate: { name: string } }[] }>(api, "POST", `/tests/${t.id}/invitations`, {
    emails: people.map((p) => `${p.name} <${p.email}@example.com>`).join("\n"),
  });
  for (const person of people) {
    await takeTest(inv.invited.find((i) => i.candidate.name === person.name)!.link, person, go.id);
  }

  const results = await call<{ items: { attempt_id: string; candidate: { name: string } }[] }>(api, "GET", `/tests/${t.id}/results`);
  for (const person of people) {
    const row = results.items.find((r) => r.candidate.name === person.name)!;
    if (person.rating !== null || person.notes) {
      await call(api, "PUT", `/attempts/${row.attempt_id}/review`, { rating: person.rating, notes: person.notes });
    }
    if (person === people[0]) ids.topAttempt = row.attempt_id;
  }
  Object.assign(ids, { test: t.id, codeModule: code.id, codeQuestion: q.id });
});

test.afterAll(async () => {
  await api?.dispose();
});

async function shot(page: Page, name: string, target = page.locator("main")) {
  await page.evaluate(() => document.fonts.ready);
  await target.screenshot({ path: path.join(OUT, `${name}-light.png`), animations: "disabled" });
}

test("@shots capture the product screens for the landing page", async ({ page }) => {
  test.setTimeout(180_000);
  await mkdir(OUT, { recursive: true });

  await page.goto(`/login?next=${encodeURIComponent(`/tests/${ids.test}?tab=results`)}`);
  await page.getByLabel("Email").fill(e2eEnv.email);
  await page.getByLabel("Password").fill(e2eEnv.password);
  await page.getByRole("button", { name: "Sign in" }).click();

  // Results table (hero).
  await expect(page.locator("tbody tr")).toHaveCount(people.length);
  await shot(page, "results");

  // Test overview.
  await page.goto(`/tests/${ids.test}`);
  await expect(page.getByRole("tab", { name: "Overview" })).toBeVisible();
  await shot(page, "test-overview");

  // Attempt detail with its integrity timeline and review (section 6), plus fragments.
  await page.goto(`/tests/${ids.test}/candidates/${ids.topAttempt}`);
  const integrity = page.getByRole("region", { name: "Integrity" });
  await expect(integrity).toContainText("Pasted text");
  await shot(page, "attempt");
  await shot(page, "timeline", integrity);
  await shot(page, "scores", page.getByRole("region", { name: "Scores" }));

  // Question editor after Verify passed (step 1).
  await page.goto(`/library/${ids.codeModule}/questions/${ids.codeQuestion}`);
  await expect(page.getByText("Verify", { exact: true }).first()).toBeVisible();
  await shot(page, "module-verify");
});
