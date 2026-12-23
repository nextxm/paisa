import { expect, test } from "@playwright/test";
import { mockPaisaApi, type CapturedPost } from "./helpers/mock-api";

test("login page submits credentials and redirects on success", async ({ page }) => {
  const posts: CapturedPost[] = [];
  await mockPaisaApi(page, posts);
  await page.goto("/login");

  await expect(page.getByRole("heading", { name: "Sign in to Paisa" })).toBeVisible();
  await page.getByLabel("Username").fill("alice");
  await page.getByLabel("Password").fill("secret");
  await page.getByRole("button", { name: /Sign in/i }).click();

  await expect(page).toHaveURL(/\/$/);
  const loginPost = posts.find((p) => p.url === "/api/auth/login");
  expect(loginPost?.body).toEqual({ username: "alice", password: "secret" });
});

test("login page shows error banner on 401", async ({ page }) => {
  await mockPaisaApi(page, undefined, { authError: true });
  await page.goto("/login");

  await page.getByLabel("Username").fill("alice");
  await page.getByLabel("Password").fill("wrong");
  await page.getByRole("button", { name: /Sign in/i }).click();

  await expect(page.getByText("Invalid username or password")).toBeVisible();
});

test("settings page loads config tabs and switches to About", async ({ page }) => {
  await mockPaisaApi(page);
  await page.goto("/settings");

  await expect(page.getByRole("button", { name: "Configuration" })).toBeVisible();
  await page.getByRole("button", { name: "About" }).click();
  await expect(page).toHaveURL(/tab=about/);
});
