import { expect, test } from "@playwright/test";
import { mockPaisaApi } from "./helpers/mock-api";

test("account register page renders postings and running balance", async ({ page }) => {
  await mockPaisaApi(page);
  await page.goto("/accounts/Assets%3AChecking%3ASBI");

  await expect(page.getByText("Assets:Checking:SBI")).toBeVisible();
  await expect(page.getByText("Blue Tokai")).toBeVisible();
});

test("spend budget tab renders budget category data", async ({ page }) => {
  await mockPaisaApi(page);
  await page.goto("/spend?tab=budget");

  await expect(page.getByRole("heading", { name: "Spend & Budget" })).toBeVisible();
  await expect(page.getByText("₹25,000")).toBeVisible();
  await expect(page.getByText("Food", { exact: true })).toBeVisible();
});
