import { readFile } from "node:fs/promises";
import { expect, request, test, type APIRequestContext } from "@playwright/test";
import { e2eEnv } from "../playwright.config";

// The M7 done-when check: a recruiter sorts the results by score, opens a
// candidate, sees a code case's input, expected output and output, rates
// them and exports a CSV that matches the list. Two candidates take the test
// through the /c/ API (the UI flow is candidate.spec.ts); the fake code
// runner passes every case, so the failing-case view is covered by the Go
// integration test.

type Json = Record<string, unknown>;

const run = `r${Date.now().toString(36)}`;
const answers: Record<string, string> = { "2 + 2?": "4", "3 + 3?": "6" };

let api: APIRequestContext;
let testId = "";
const people = { top: `Ada ${run}`, low: `Bea ${run}` };

async function call<T = Json>(ctx: APIRequestContext, method: string, path: string, data?: unknown): Promise<T> {
  const res = await ctx.fetch(`/api/v1${path}`, { method, data });
  const body = await res.text();
  expect([200, 201, 202], `${method} ${path}: ${res.status()} ${body}`).toContain(res.status());
  return (body ? JSON.parse(body) : {}) as T;
}

type Slot = { id: string; position: number };
type Run = { questions: { id: string; body: string; options?: { id: string; body: string }[] }[] };

/** Takes the test through the candidate API: rightMCQ correct options, then a code submit. */
async function takeTest(link: string, rightMCQ: number, pythonId: number) {
  const c = await request.newContext({ baseURL: e2eEnv.apiUrl });
  try {
    await call(c, "GET", `/c/${link.split("/t/")[1]}`);
    const st = await call<{ modules: Slot[] }>(c, "GET", "/c/attempt");
    const [mcq, code] = [...st.modules].sort((a, b) => a.position - b.position);

    const m = await call<Run>(c, "POST", `/c/modules/${mcq!.id}/start`);
    for (const [i, q] of m.questions.entries()) {
      const want = i < rightMCQ ? answers[q.body] : "5";
      const opt = q.options!.find((o) => o.body === want)!;
      await call(c, "PUT", `/c/answers/${q.id}`, { response: { option_id: opt.id }, time_spent_sec: 20 });
    }
    await call(c, "POST", `/c/modules/${mcq!.id}/submit`);

    const p = await call<Run>(c, "POST", `/c/modules/${code!.id}/start`);
    const sub = await call<{ id: string }>(c, "POST", `/c/questions/${p.questions[0]!.id}/submit-code`, {
      language_id: pythonId,
      source: "print(sum(map(int, input().split())))\n",
    });
    await expect
      .poll(async () => (await call<{ status: string }>(c, "GET", `/c/submissions/${sub.id}`)).status, { timeout: 30_000 })
      .toBe("graded");
    await call(c, "POST", `/c/modules/${code!.id}/submit`);
  } finally {
    await c.dispose();
  }
}

test.beforeAll(async () => {
  test.setTimeout(120_000);
  const login = await request.newContext({ baseURL: e2eEnv.apiUrl });
  const res = await login.post("/api/v1/auth/login", { data: { email: e2eEnv.email, password: e2eEnv.password } });
  expect(res.status(), await res.text()).toBe(200);
  const { access_token } = (await res.json()) as { access_token: string };
  await login.dispose();
  api = await request.newContext({ baseURL: e2eEnv.apiUrl, extraHTTPHeaders: { Authorization: `Bearer ${access_token}` } });

  const langs = await call<{ items: { id: number; slug: string }[] }>(api, "GET", "/languages");
  const python = langs.items.find((l) => l.slug === "python")!;

  const mcq = await call<{ id: string }>(api, "POST", "/modules", { type: "mcq", name: `Quiz ${run}` });
  for (const [body, right] of Object.entries(answers)) {
    const options = ["4", "5", "6"].map((o) => ({ body: o, is_correct: o === right }));
    await call(api, "POST", `/modules/${mcq.id}/questions`, { body, options });
  }
  const code = await call<{ id: string }>(api, "POST", "/modules", { type: "programming", name: `Code ${run}` });
  const q = await call<{ id: string }>(api, "POST", `/modules/${code.id}/questions`, {
    body: "Print the sum of two numbers",
    reference_source: "print(sum(map(int, input().split())))\n",
    reference_language_id: python.id,
  });
  await call(api, "PUT", `/questions/${q.id}/test-cases`, {
    cases: [
      { stdin: "1 2", expected_output: "3", is_sample: true },
      { stdin: "5 5", expected_output: "10" },
    ],
  });
  await call(api, "POST", `/questions/${q.id}/verify`);
  await expect
    .poll(async () => (await call<{ verification: { status: string } }>(api, "GET", `/questions/${q.id}`)).verification.status, {
      timeout: 30_000,
    })
    .toBe("passed");

  const t = await call<{ id: string }>(api, "POST", "/tests", {
    name: `Results ${run}`,
    deadline_at: new Date(Date.now() + 2 * 3600_000).toISOString(),
    modules: [
      { module_id: mcq.id, time_limit_sec: 600 },
      { module_id: code.id, time_limit_sec: 600, allowed_language_ids: [python.id] },
    ],
  });
  testId = t.id;
  await call(api, "POST", `/tests/${t.id}/publish`);
  const inv = await call<{ invited: { link: string; candidate: { name: string } }[] }>(api, "POST", `/tests/${t.id}/invitations`, {
    emails: `${people.low} <bea-${run}@example.test>\n${people.top} <ada-${run}@example.test>`,
  });
  const link = (name: string) => inv.invited.find((i) => i.candidate.name === name)!.link;
  await takeTest(link(people.low), 0, python.id);
  await takeTest(link(people.top), 2, python.id);
});

test.afterAll(async () => {
  await api?.dispose();
});

test("a recruiter sorts by score, opens a candidate, rates them and exports CSV", async ({ page }) => {
  await page.goto(`/login?next=${encodeURIComponent(`/tests/${testId}?tab=results`)}`);
  await page.getByLabel("Email").fill(e2eEnv.email);
  await page.getByLabel("Password").fill(e2eEnv.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(new RegExp(`/tests/${testId}`));
  if (!(await page.getByRole("button", { name: "Export CSV" }).isVisible())) {
    await page.getByRole("tab", { name: "Results" }).click();
  }

  const rows = page.locator("table tbody tr");
  await expect(rows).toHaveCount(2);
  // Score, highest first by default; one click on the header flips it.
  await expect(rows.nth(0)).toContainText(people.top);
  await page.getByRole("button", { name: /^Score/ }).click();
  await expect(rows.nth(0)).toContainText(people.low);
  await page.getByRole("button", { name: /^Score/ }).click();
  await expect(rows.nth(0)).toContainText(people.top);
  await expect(rows.nth(0)).toContainText("100%");

  // Open the lower-scoring candidate.
  await page.getByRole("link", { name: people.low }).click();
  await expect(page.getByRole("heading", { name: people.low })).toBeVisible();
  // Modules are numbered from 1, as the candidate saw them (position is 0-based).
  await expect(page.getByRole("heading", { name: `1. Quiz ${run}` })).toBeVisible();
  await expect(page.getByRole("heading", { name: `2. Code ${run}` })).toBeVisible();
  await expect(page.getByText("2 of 2 cases passed")).toBeVisible();
  const hidden = page.locator("details", { hasText: "Case 2 (hidden)" });
  await hidden.locator("summary").click();
  await expect(hidden.getByText("Expected output")).toBeVisible();
  await expect(hidden.locator("pre").first()).toHaveText("5 5");
  await expect(page.getByText("Chosen").first()).toBeVisible();

  // Rate them.
  await page.getByRole("radio", { name: "2 of 5" }).click();
  await page.getByLabel("Notes").fill("Weak on arithmetic");
  await page.getByRole("button", { name: "Save review" }).click();
  await expect(page.getByText(/^Saved /)).toBeVisible();

  // Back on the list the rating shows, and the CSV has the same rows in the same order.
  await page.getByRole("link", { name: new RegExp(`Results ${run}`) }).click();
  await expect(rows.nth(1)).toContainText(people.low);
  await expect(rows.nth(1).getByLabel("2 of 5")).toBeVisible();
  const [download] = await Promise.all([
    page.waitForEvent("download"),
    page.getByRole("button", { name: "Export CSV" }).click(),
  ]);
  expect(download.suggestedFilename()).toBe(`results-${run}-results.csv`);
  const csv = (await readFile((await download.path())!, "utf8")).trim().split(/\r?\n/);
  expect(csv).toHaveLength(3);
  expect(csv[0]).toMatch(/^Candidate,Email,Status/);
  expect(csv[1]).toContain(people.top);
  expect(csv[1]).toContain(",100.00,");
  expect(csv[2]).toContain(people.low);
  expect(csv[2]).toMatch(/,2,Weak on arithmetic$/);

  // The overview numbers modules from 1 and says "1 question", not "1 questions".
  await page.getByRole("tab", { name: "Overview" }).click();
  const overview = page.locator("ol > li");
  await expect(overview.nth(0)).toContainText(/^1\.\s*Quiz/);
  await expect(overview.nth(0)).toContainText("Multiple choice · 2 questions");
  await expect(overview.nth(1)).toContainText(/^2\.\s*Code/);
  await expect(overview.nth(1)).toContainText("Programming · 1 question");
  await expect(overview.nth(1)).not.toContainText("1 questions");
});
