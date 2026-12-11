import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";
import { e2eEnv } from "../playwright.config";

// The M5 done-when checks: a candidate completes a multiple-choice and a
// programming module (fake code runner), a refresh mid-module keeps the
// deadline and answers, and an answer sent after the deadline is rejected.

type Json = Record<string, unknown>;

const run = Date.now().toString(36);
const answers: Record<string, string> = { "2 + 2?": "4", "3 + 3?": "6" };

let api: APIRequestContext;
let links: { full: string; refresh: string; late: string };

async function call<T = Json>(method: string, path: string, data?: unknown, status = [200, 201, 202]): Promise<T> {
  const res = await api.fetch(`/api/v1${path}`, { method, data });
  const body = await res.text();
  expect(status, `${method} ${path}: ${res.status()} ${body}`).toContain(res.status());
  return (body ? JSON.parse(body) : {}) as T;
}

async function mcqModule(name: string): Promise<string> {
  const m = await call<{ id: string }>("POST", "/modules", { type: "mcq", name });
  for (const [body, right] of Object.entries(answers)) {
    const opts = ["3", "4", "5", "6"].map((o) => ({ body: o, is_correct: o === right }));
    await call("POST", `/modules/${m.id}/questions`, { body, options: opts });
  }
  return m.id;
}

async function codeModule(pythonId: number): Promise<string> {
  const m = await call<{ id: string }>("POST", "/modules", { type: "programming", name: `Code ${run}` });
  const q = await call<{ id: string }>("POST", `/modules/${m.id}/questions`, {
    body: "Print the sum of two numbers",
    starter_code: { python: "print(sum(map(int, input().split())))\n" },
    reference_source: "print(sum(map(int, input().split())))\n",
    reference_language_id: pythonId,
  });
  await call("PUT", `/questions/${q.id}/test-cases`, {
    cases: [
      { stdin: "1 2", expected_output: "3", is_sample: true },
      { stdin: "5 5", expected_output: "10" },
    ],
  });
  await call("POST", `/questions/${q.id}/verify`);
  await expect
    .poll(async () => (await call<{ verification: { status: string } }>("GET", `/questions/${q.id}`)).verification.status, {
      timeout: 30_000,
    })
    .toBe("passed");
  return m.id;
}

async function publishedTest(name: string, modules: Json[], emails: string[]): Promise<string[]> {
  const deadline = new Date(Date.now() + 2 * 3600_000).toISOString();
  const t = await call<{ id: string }>("POST", "/tests", { name, deadline_at: deadline, intro: "Good luck.", modules });
  await call("POST", `/tests/${t.id}/publish`);
  const res = await call<{ invited: { link: string; candidate: { email: string } }[] }>("POST", `/tests/${t.id}/invitations`, {
    emails: emails.join("\n"),
  });
  return emails.map((e) => {
    const inv = res.invited.find((i) => i.candidate.email === e);
    expect(inv, `invitation for ${e}`).toBeTruthy();
    return new URL(inv!.link).pathname;
  });
}

test.beforeAll(async () => {
  const login = await request.newContext({ baseURL: e2eEnv.apiUrl });
  const res = await login.post("/api/v1/auth/login", { data: { email: e2eEnv.email, password: e2eEnv.password } });
  expect(res.status(), await res.text()).toBe(200);
  const { access_token } = (await res.json()) as { access_token: string };
  await login.dispose();
  api = await request.newContext({
    baseURL: e2eEnv.apiUrl,
    extraHTTPHeaders: { Authorization: `Bearer ${access_token}` },
  });

  const langs = await call<{ items: { id: number; slug: string }[] }>("GET", "/languages");
  const python = langs.items.find((l) => l.slug === "python");
  expect(python, "python language").toBeTruthy();

  const mcq = await mcqModule(`Arithmetic ${run}`);
  const code = await codeModule(python!.id);
  const [full, refresh] = await publishedTest(
    `E2E ${run}`,
    [
      { module_id: mcq, time_limit_sec: 600 },
      { module_id: code, time_limit_sec: 600, allowed_language_ids: [python!.id] },
    ],
    [`full-${run}@example.test`, `refresh-${run}@example.test`],
  );
  const lateMcq = await mcqModule(`Short ${run}`);
  const [late] = await publishedTest(`E2E short ${run}`, [{ module_id: lateMcq, time_limit_sec: 60 }], [
    `late-${run}@example.test`,
  ]);
  links = { full: full!, refresh: refresh!, late: late! };
});

test.afterAll(async () => {
  await api?.dispose();
});

test.beforeEach(async ({ page }) => {
  page.on("dialog", (d) => void d.accept());
});

async function openModules(page: Page, link: string) {
  await page.goto(link);
  await page.getByRole("link", { name: /I understand, show the modules|Continue/ }).click();
  await expect(page).toHaveURL(/\/modules$/);
}

async function startModule(page: Page, position: number) {
  await page.getByTestId(`module-${position}`).getByRole("button", { name: /Start|Continue/ }).click();
  await expect(page.getByTestId("timer")).toBeVisible();
}

/** Answers the question on screen correctly; returns its body. */
async function answerShown(page: Page): Promise<string> {
  const section = page.locator("section[aria-labelledby=question-title]");
  const body = (await section.locator("#question-title + div").innerText()).trim();
  const right = answers[body];
  if (!right) throw new Error(`unknown question on screen: ${JSON.stringify(body)}`);
  await section.getByRole("radio", { name: right, exact: true }).check();
  return body;
}

async function waitSaved(page: Page) {
  await expect(page.getByTestId("save-status")).toHaveAttribute("data-status", "saved");
}

test("a candidate completes a multiple-choice and a programming module", async ({ page }) => {
  await openModules(page, links.full);

  await startModule(page, 1);
  await answerShown(page);
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await answerShown(page);
  await waitSaved(page);
  await page.getByRole("button", { name: "Submit module", exact: true }).click();
  await expect(page).toHaveURL(/\/modules(\?.*)?$/);
  await expect(page.getByTestId("module-1")).toContainText("Submitted");

  await startModule(page, 2);
  await expect(page.getByTestId("code-editor")).toBeVisible();
  await page.getByRole("button", { name: "Run", exact: true }).click();
  await expect(page.getByTestId("result-run")).toContainText("passed 1 of 1", { timeout: 30_000 });
  await page.getByRole("button", { name: "Submit code", exact: true }).click();
  await expect(page.getByTestId("result-last-submit")).toContainText("Last submit: passed 2 of 2", { timeout: 30_000 });
  await page.getByRole("button", { name: "Submit module", exact: true }).click();

  // The last submitted module finishes the attempt.
  await expect(page).toHaveURL(/\/done$/);
  await expect(page.getByRole("heading", { name: "Thank you!" })).toBeVisible();
});

test("a refresh mid-module keeps the deadline and the answers", async ({ page }) => {
  await openModules(page, links.refresh);
  await startModule(page, 1);
  const deadline = await page.getByTestId("timer").getAttribute("data-deadline");
  expect(deadline).toBeTruthy();
  const body = await answerShown(page);
  await waitSaved(page);

  await page.reload();
  await expect(page.getByTestId("timer")).toHaveAttribute("data-deadline", deadline!);
  const section = page.locator("section[aria-labelledby=question-title]");
  await page.getByRole("button", { name: /^Question \d, answered$/ }).click();
  await expect(section.locator("#question-title + div")).toHaveText(body);
  await expect(section.getByRole("radio", { name: answers[body], exact: true })).toBeChecked();
  await expect(page.getByRole("button", { name: /, answered$/ })).toHaveCount(1);
});

test("an answer sent after the deadline is rejected", async ({ page }) => {
  test.setTimeout(180_000);
  await openModules(page, links.late);
  await startModule(page, 1);
  const deadline = Date.parse((await page.getByTestId("timer").getAttribute("data-deadline"))!);
  const questionId = await page
    .locator("section[aria-labelledby=question-title] input[type=radio]")
    .first()
    .getAttribute("name")
    .then((n) => n!.replace(/^q-/, ""));

  await expect(page.getByTestId("timer")).toHaveText("Time is up", { timeout: 75_000 });
  // Past the 5 s grace the server refuses the answer.
  await page.waitForTimeout(Math.max(0, deadline + 6_000 - Date.now()));
  const res = await page.request.put(`/api/v1/c/answers/${questionId}`, {
    data: { response: {}, time_spent_sec: 1 },
  });
  expect(res.status()).toBe(409);
  // "time is up", or, once finalize_attempt has run, submitted / finished.
  expect(await res.text()).toMatch(/time is up|has been submitted|finished this test/i);
});
