import AxeBuilder from "@axe-core/playwright";
import { devices, expect, test, type Page } from "@playwright/test";
import { HERO, REQUEST_ACCESS_HREF } from "../features/marketing/content";
import { INTEGRITY_RECORDED } from "../features/integrity/notice";
import { e2eEnv } from "../playwright.config";

// The public landing page (docs/landing-page-implementation-plan.md §6.1–6.2). Needs only the API to be up,
// for the signed-in check.

const SOLID_BADGES = ".bg-success, .bg-destructive";

/**
 * Contrast of text on the solid status badges, from the colours the browser actually renders (WCAG 1.4.3, 4.5:1).
 * Axe misreads the background of some badges under the mobile profile (it measures ~1:1 for a badge that renders
 * at ~7.7:1), so this checks them directly on every run.
 */
async function expectBadgeContrast(page: Page) {
  const low = await page.locator(SOLID_BADGES).evaluateAll((els) => {
    const ctx = document.createElement("canvas").getContext("2d", { willReadFrequently: true })!;
    const rgb = (css: string) => {
      ctx.clearRect(0, 0, 1, 1);
      ctx.fillStyle = css;
      ctx.fillRect(0, 0, 1, 1);
      return [...ctx.getImageData(0, 0, 1, 1).data.slice(0, 3)].map((v) => v / 255);
    };
    const lum = (c: number[]) =>
      c.map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((a, v, i) => a + v * [0.2126, 0.7152, 0.0722][i]!, 0);
    return els
      .filter((el) => el.closest("[data-decorative]") === null && (el as HTMLElement).offsetParent !== null)
      .map((el) => {
        const s = getComputedStyle(el);
        const [a, b] = [lum(rgb(s.color)), lum(rgb(s.backgroundColor))];
        return { text: el.textContent, ratio: (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05) };
      })
      .filter((r) => r.ratio < 4.5);
  });
  expect(low, JSON.stringify(low)).toEqual([]);
}

/** Runs axe (WCAG 2.2 A/AA) on the whole page and fails with a readable list of violations. */
async function expectNoA11yViolations(page: Page, { skipBadges = false } = {}) {
  // Reduced motion: axe measures text mid-fade as low contrast, so check the settled page.
  await page.emulateMedia({ reducedMotion: "reduce" });
  // Scroll through once so every lazy image and on-scroll reveal has run.
  await page.evaluate(async () => {
    for (let y = 0; y < document.body.scrollHeight; y += 600) {
      window.scrollTo(0, y);
      await new Promise((r) => setTimeout(r, 30));
    }
    window.scrollTo(0, 0);
  });
  // [data-decorative]: a faded, aria-hidden copy of a product view used as a backdrop; its text is in the hero too.
  let axe = new AxeBuilder({ page }).exclude("[data-decorative]");
  if (skipBadges) axe = axe.exclude(SOLID_BADGES);
  const { violations } = await axe.withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  const report = violations.map(
    (v) => `${v.id}: ${v.help}\n  ${v.nodes.map((n) => `${n.target.join(" ")}\n    ${n.failureSummary?.split("\n").at(-1)}`).join("\n  ")}`,
  );
  expect(report, report.join("\n")).toEqual([]);
  await expectBadgeContrast(page);
}

async function setTheme(page: Page, theme: "light" | "dark") {
  await page.addInitScript((t) => localStorage.setItem("theme", t), theme);
}

test.describe("signed out, desktop", () => {
  test("hero, calls to action and section links", async ({ page }) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(HERO.title);

    const hero = page.getByRole("region", { name: HERO.title });
    await expect(hero.getByRole("link", { name: "Request access" })).toHaveAttribute("href", REQUEST_ACCESS_HREF);
    await expect(hero.getByRole("link", { name: "Sign in" })).toHaveAttribute("href", "/login");

    // A section link lands its heading below the sticky nav, not under it.
    await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "How it works" }).click();
    await expect(page).toHaveURL(/#how-it-works$/);
    const heading = page.locator("#how-it-works-title");
    await expect(heading).toBeInViewport();
    const navBottom = (await page.locator("header").first().boundingBox())!.height;
    await expect.poll(async () => (await heading.boundingBox())!.y).toBeGreaterThanOrEqual(navBottom);
  });

  test("the integrity notice on the page is the one candidates read", async ({ page }) => {
    await page.goto("/");
    const recorded = page.locator("#candidates").getByRole("list").first().getByRole("listitem");
    await expect(recorded).toHaveText([...INTEGRITY_RECORDED]);
  });

  test("theme toggle: dark persists across a reload", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Dark theme" }).click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await expect(page.getByRole("button", { name: "Dark theme" })).toHaveAttribute("aria-pressed", "true");
  });

  test("reduced motion: the code tile shows its final state at once", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");
    const tile = page.getByText("Large input within 2s");
    await tile.scrollIntoViewIfNeeded();
    await expect(tile).toBeVisible();
    // The tile keeps an invisible copy of the code to hold its size; the visible one is the last.
    await expect(page.getByText("return [seen[target - n], i]").last()).toBeVisible();
  });

  for (const theme of ["light", "dark"] as const) {
    test(`axe: no violations (${theme})`, async ({ page }) => {
      await setTheme(page, theme);
      await page.goto("/");
      await expectNoA11yViolations(page);
    });
  }
});

test.describe("signed in", () => {
  test("sign-in without next lands on the dashboard; the nav offers Open dashboard", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Email").fill(e2eEnv.email);
    await page.getByLabel("Password").fill(e2eEnv.password);
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(page).toHaveURL(/\/dashboard$/);

    await page.goto("/");
    const nav = page.getByRole("banner");
    await expect(nav.getByRole("link", { name: "Open dashboard" })).toHaveAttribute("href", "/dashboard");
    await expect(nav.getByRole("link", { name: "Sign in" })).toHaveCount(0);
  });
});

test.describe("mobile", () => {
  // defaultBrowserType can't be set inside a describe; the rest of the Pixel 7 profile can.
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  const { defaultBrowserType, ...pixel7 } = devices["Pixel 7"];
  test.use(pixel7);

  test("menu: opens, page behind is unreachable by Tab, closes on Escape", async ({ page }) => {
    await page.goto("/");
    const open = page.getByRole("button", { name: "Open menu" });
    await open.click();
    const menu = page.getByRole("dialog", { name: "Menu" });
    await expect(menu).toBeVisible();

    // A modal <dialog> makes the page inert: Tab cycles through the menu and the browser's own UI, never the page.
    for (let i = 0; i < 10; i++) {
      await page.keyboard.press("Tab");
      const where = await menu.evaluate((d) => {
        const a = document.activeElement;
        return !a || a === document.body ? "browser" : d.contains(a) ? "menu" : `page: ${a.outerHTML.slice(0, 80)}`;
      });
      expect(["menu", "browser"]).toContain(where);
    }
    await page.keyboard.press("Escape");
    await expect(menu).toBeHidden();
    await expect(open).toBeFocused();
  });

  test("no horizontal scroll", async ({ page }) => {
    await page.goto("/");
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  });

  for (const theme of ["light", "dark"] as const) {
    test(`axe: no violations (${theme})`, async ({ page }) => {
      await setTheme(page, theme);
      await page.goto("/");
      await expectNoA11yViolations(page, { skipBadges: true });
    });
  }
});
