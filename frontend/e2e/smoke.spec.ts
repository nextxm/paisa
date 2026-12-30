import { expect, test } from "@playwright/test";
import { mockPaisaApi, type CapturedPost } from "./helpers/mock-api";

test("dashboard renders KPIs, hides closed checking accounts, and labels actual cashflow month", async ({
  page
}) => {
  const errors: string[] = [];
  page.on("pageerror", (err) => errors.push(err.message));

  await mockPaisaApi(page);
  await page.goto("/");

  await expect(page.getByText("Checking:SBI", { exact: true })).toBeVisible();
  await expect(page.getByTitle("Assets:Checking:OldClosed")).toHaveCount(0);
  await expect(page.getByText("Dec 2026 In")).toBeVisible();
  await expect(page.getByText("Dec 2026 Out")).toBeVisible();
  expect(errors).toEqual([]);
});

test("transactions page shows account-filtered running balance and Include closed toggle", async ({
  page
}) => {
  await mockPaisaApi(page);
  await page.goto("/spend?tab=activity&account=Assets%3AChecking%3ASBI");

  await expect(page.getByRole("heading", { name: "Spend & Budget" })).toBeVisible();
  await expect(page.getByText("Blue Tokai")).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Balance" })).toBeVisible();
  await expect(page.getByText("Include closed (1)")).toBeVisible();
});

test("wealth page syncs tabs and toggles closed accounts", async ({ page }) => {
  await mockPaisaApi(page);
  await page.goto("/wealth?tab=assets");

  await expect(page.getByRole("heading", { name: "Wealth" })).toBeVisible();
  await expect(page.getByText("Assets:Checking:SBI")).toBeVisible();
  await expect(page.getByText("Assets:Checking:OldClosed")).toHaveCount(0);

  await page.getByLabel("Include closed (1)").check();
  await expect(page.getByText("Assets:Checking:OldClosed")).toBeVisible();
});

test("quick capture submits snake_case AddTransactionRequest payload", async ({ page }) => {
  const posts: CapturedPost[] = [];
  await mockPaisaApi(page, posts);
  await page.goto("/capture");

  await expect(page.getByRole("button", { name: "SBI" })).toBeVisible();
  await page.getByPlaceholder("0.00").fill("250");
  await page.getByRole("button", { name: "Food" }).click();
  await page.getByPlaceholder("Merchant or description").fill("Blue Tokai");
  await page.getByRole("button", { name: "Save Transaction" }).click();

  await expect(page.getByText(/Saved/)).toBeVisible();
  const addPost = posts.find((p) => p.url === "/api/transaction/add");
  expect(addPost).toBeDefined();
  expect(addPost?.body).toMatchObject({
    from_account: "Assets:Checking:SBI",
    to_account: "Expenses:Food",
    amount: "250",
    payee: "Blue Tokai"
  });
});

test("journal editor starts with folders collapsed and expands on click", async ({ page }) => {
  await mockPaisaApi(page);
  await page.goto("/data?tab=editor");

  await expect(page.getByRole("button", { name: "main.beancount" })).toBeVisible();
  await expect(page.getByRole("button", { name: "2026" })).toBeVisible();
  await expect(page.getByRole("button", { name: "dec.beancount" })).toHaveCount(0);

  await page.getByRole("button", { name: "2026" }).click();
  await expect(page.getByRole("button", { name: "dec.beancount" })).toBeVisible();
});

test("5-Pillar layout navigates /spend, /plan, /data, and mobile bottom nav", async ({ page }) => {
  await mockPaisaApi(page);
  await page.goto("/");
  await expect(page.getByText("Net Worth", { exact: true })).toBeVisible();

  const primaryNav = page.getByRole("navigation", { name: "Primary" });
  await expect(primaryNav.getByRole("link", { name: "Dashboard" })).toBeVisible();
  await expect(primaryNav.getByRole("link", { name: "Spend & Budget" })).toBeVisible();
  await expect(primaryNav.getByRole("link", { name: "Wealth" })).toBeVisible();
  await expect(primaryNav.getByRole("link", { name: "Plan & Tax" })).toBeVisible();
  await expect(primaryNav.getByRole("link", { name: "Data & Ledger" })).toBeVisible();

  await primaryNav.getByRole("link", { name: "Spend & Budget" }).click();
  await expect(page.getByRole("heading", { name: "Spend & Budget" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Income", exact: true })).toBeVisible();

  await primaryNav.getByRole("link", { name: "Wealth" }).click();
  await expect(page.getByRole("button", { name: "Overview" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Inv. Timeline" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Investment Income" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Debt & Credit" })).toBeVisible();

  await primaryNav.getByRole("link", { name: "Plan & Tax" }).click();
  await expect(page.getByRole("heading", { name: "Plan & Tax" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Projection", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Goals", exact: true })).toBeVisible();

  await primaryNav.getByRole("link", { name: "Data & Ledger" }).click();
  await expect(page.getByRole("heading", { name: "Data & Ledger" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Import", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Sheets", exact: true })).toBeVisible();

  await page.setViewportSize({ width: 390, height: 844 });
  const mobileNav = page.getByRole("navigation", { name: "Mobile navigation" });
  await expect(mobileNav).toBeVisible();
  await expect(mobileNav.getByRole("link", { name: "Spend" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Quick Capture" })).toBeVisible();
  const settingsLink = page.getByRole("link", { name: "Settings" });
  await expect(settingsLink).toBeVisible();
  await expect(settingsLink).toBeInViewport();

  // Verify Settings remains accessible on mobile even when desktop navPosition is set to "left".
  await page.evaluate(() => localStorage.setItem("paisa-nav-position", "left"));
  await page.reload();
  await expect(page.getByRole("link", { name: "Settings" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Settings" })).toBeInViewport();
});
