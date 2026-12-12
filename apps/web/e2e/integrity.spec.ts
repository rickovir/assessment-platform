import { expect, request, test, type APIRequestContext } from "@playwright/test";
import { e2eEnv } from "../playwright.config";

// The M8 done-when checks: events from a test session appear on the
// candidate detail page in order, and the flag count on the results list
// matches the timeline. The candidate uses the real runner UI; leaving the
// tab and losing focus are simulated in the page, since a headless browser
// never hides its only tab.

type Json = Record<string, unknown>;

const run = `i${Date.now().toString(36)}`;
const candidate = `Ida ${run}`;
const pasted = 'print("hello")'; // 14 characters

let api: APIRequestContext;
let testId = "";
let link = "";

async function call<T = Json>(method: string, path: string, data?: unknown): Promise<T> {
  const res = await api.fetch(`/api/v1${path}`, { method, data });
  const body = await res.text();
  expect([200, 201, 202], `${method} ${path}: ${res.status()} ${body}`).toContain(res.status());
  return (body ? JSON.parse(body) : {}) as T;
}

test.beforeAll(async () => {
  const login = await request.newContext({ baseURL: e2eEnv.apiUrl });
  const res = await login.post("/api/v1/auth/login", { data: { email: e2eEnv.email, password: e2eEnv.password } });
  expect(res.status(), await res.text()).toBe(200);
  const { access_token } = (await res.json()) as { access_token: string };
  await login.dispose();
  api = await request.newContext({ baseURL: e2eEnv.apiUrl, extraHTTPHeaders: { Authorization: `Bearer ${access_token}` } });

  const mcq = await call<{ id: string }>("POST", "/modules", { type: "mcq", name: `Quiz ${run}` });
  for (const [body, right] of [["2 + 2?", "4"], ["3 + 3?", "6"]]) {
    const options = ["4", "5", "6"].map((o) => ({ body: o, is_correct: o === right }));
    await call("POST", `/modules/${mcq.id}/questions`, { body, options });
  }
  const t = await call<{ id: string }>("POST", "/tests", {
    name: `Integrity ${run}`,
    deadline_at: new Date(Date.now() + 2 * 3600_000).toISOString(),
    modules: [{ module_id: mcq.id, time_limit_sec: 600 }],
  });
  testId = t.id;
  await call("POST", `/tests/${t.id}/publish`);
  const inv = await call<{ invited: { link: string }[] }>("POST", `/tests/${t.id}/invitations`, {
    emails: `${candidate} <ida-${run}@example.test>`,
  });
  link = new URL(inv.invited[0]!.link).pathname;
});

test.afterAll(async () => {
  await api?.dispose();
});

test("integrity events reach the candidate detail in order and match the flag count", async ({ page, browser }) => {
  // The landing page says what is recorded before the test starts.
  await page.goto(link);
  const notice = page.getByRole("region", { name: "What we record while you answer" });
  await expect(notice).toContainText("only the number of characters, never the text itself");
  await expect(notice).toContainText("UU PDP");
  // Wording is shared with the marketing page (features/integrity/notice.ts); pin it here so a change is deliberate.
  await expect(notice.getByRole("listitem")).toHaveText([
    "When this page is hidden, for example when you switch to another tab or minimise the window.",
    "When the window loses focus while the page stays open, for example when you click another app.",
    "When you paste text: only the number of characters, never the text itself.",
    "The time of each event and the question that was on screen.",
  ]);
  await page.getByRole("link", { name: /I understand, show the modules|Continue/ }).click();
  await page.getByTestId("module-1").getByRole("button", { name: /Start|Continue/ }).click();
  await expect(page.getByTestId("timer")).toBeVisible();

  // 1. A paste on the question screen.
  await page.evaluate((text) => {
    const data = new DataTransfer();
    data.setData("text/plain", text);
    document.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  }, pasted);
  // 2. The window loses focus while the page stays visible.
  await page.evaluate(async () => {
    const hasFocus = document.hasFocus.bind(document);
    document.hasFocus = () => false;
    window.dispatchEvent(new Event("blur"));
    await new Promise((r) => setTimeout(r, 600));
    document.hasFocus = hasFocus;
  });
  // 3. The page is hidden (another tab): recorded and sent at once.
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "hidden" });
    document.dispatchEvent(new Event("visibilitychange"));
    delete (document as unknown as { visibilityState?: string }).visibilityState;
  });

  type Results = { items: { attempt_id: string; flag_count: number }[] };
  type Detail = { integrity: { flag_count: number; events: { type: string; paste_length: number | null }[] } };
  const results = await call<Results>("GET", `/tests/${testId}/results`);
  expect(results.items).toHaveLength(1);
  const attemptId = results.items[0]!.attempt_id;
  await expect
    .poll(async () => (await call<Detail>("GET", `/attempts/${attemptId}`)).integrity.events.map((e) => e.type))
    .toEqual(["paste", "window_blur", "tab_hidden"]);
  const detail = await call<Detail>("GET", `/attempts/${attemptId}`);
  expect(detail.integrity.events[0]!.paste_length).toBe(pasted.length);
  const after = await call<Results>("GET", `/tests/${testId}/results`);
  expect(after.items[0]!.flag_count).toBe(detail.integrity.events.length);
  expect(detail.integrity.flag_count).toBe(3);

  // The recruiter sees them on the candidate detail page, in order.
  const recruiter = await browser.newContext();
  try {
    const r = await recruiter.newPage();
    await r.goto(`/login?next=${encodeURIComponent(`/tests/${testId}/candidates/${attemptId}`)}`);
    await r.getByLabel("Email").fill(e2eEnv.email);
    await r.getByLabel("Password").fill(e2eEnv.password);
    await r.getByRole("button", { name: "Sign in" }).click();
    const panel = r.getByRole("region", { name: "Integrity" });
    await expect(panel).toContainText("3 flagged");
    const items = panel.locator("ol > li");
    await expect(items).toHaveCount(3);
    await expect(items.nth(0)).toContainText("Pasted text");
    await expect(items.nth(0)).toContainText(`${pasted.length} characters`);
    await expect(items.nth(1)).toContainText("Window lost focus");
    await expect(items.nth(2)).toContainText("Left the tab");
  } finally {
    await recruiter.close();
  }
});
