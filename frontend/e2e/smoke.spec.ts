import { expect, test, type Page } from "@playwright/test";

async function mockPaisaApi(page: Page, capturedPosts?: Array<{ url: string; body: unknown }>) {
  await page.route("**/api/**", async (route) => {
    const req = route.request();
    const url = new URL(req.url());
    const path = url.pathname;

    if (req.method() === "POST") {
      let body: unknown = null;
      try {
        body = req.postDataJSON();
      } catch {
        body = req.postData();
      }
      capturedPosts?.push({ url: path, body });
      if (path === "/api/transaction/add") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({ success: true })
        });
      }
      if (path === "/api/sync") {
        return route.fulfill({
          status: 202,
          contentType: "application/json",
          body: JSON.stringify({ job_id: "job-1" })
        });
      }
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ success: true })
      });
    }

    if (path === "/api/config") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          config: {
            default_currency: "INR",
            locale: "en-IN",
            ledger_cli: "beancount",
            readonly: false,
            features: {}
          },
          accounts: [
            "Assets:Checking:SBI",
            "Assets:Checking:OldClosed",
            "Expenses:Food",
            "Liabilities:CreditCard:HDFC"
          ],
          closed_accounts: ["Assets:Checking:OldClosed"],
          commodities: ["INR", "USD"],
          last_price_update: "2026-12-09T00:00:00Z",
          is_journal_dirty: false,
          schema: {},
          now: null
        })
      });
    }

    if (path === "/api/account/closed") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ closed_accounts: ["Assets:Checking:OldClosed"] })
      });
    }

    if (path === "/api/jobs/job-1") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ id: "job-1", status: "completed" })
      });
    }

    if (path === "/api/jobs") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ jobs: [] })
      });
    }

    if (path === "/api/dashboard") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          networth: {
            xirr: 0.142,
            networth: { balanceAmount: 1500000, netInvestmentAmount: 1200000, gainAmount: 300000 }
          },
          checkingBalances: {
            asset_breakdowns: {
              "Assets:Checking:SBI": {
                group: "Assets:Checking:SBI",
                marketAmount: 85000,
                inactive: false
              },
              "Assets:Checking:OldClosed": {
                group: "Assets:Checking:OldClosed",
                marketAmount: 0,
                inactive: true
              }
            }
          },
          investmentIncome: { ttm_dividend: 12000, ttm_interest: 8000 },
          cashFlows: [
            {
              date: "2026-12-01",
              income: 150000,
              expenses: 45000,
              investment: 50000,
              balance: 55000
            }
          ],
          budget: { budgetsByMonth: {} },
          goals: [],
          recurring: [],
          transactions: [
            {
              id: "tx-1",
              date: "2026-12-08",
              payee: "Blue Tokai",
              narration: "Coffee",
              postings: [
                {
                  date: "2026-12-08",
                  account: "Assets:Checking:SBI",
                  amount: -250,
                  quantity: -250,
                  commodity: "INR"
                },
                {
                  date: "2026-12-08",
                  account: "Expenses:Food",
                  amount: 250,
                  quantity: 250,
                  commodity: "INR"
                }
              ]
            }
          ]
        })
      });
    }

    if (path === "/api/transaction") {
      const account = url.searchParams.get("account") || "";
      const payload: Record<string, unknown> = {
        total_count: 1,
        transactions: [
          {
            id: "tx-1",
            date: "2026-12-08",
            payee: "Blue Tokai",
            narration: "Coffee",
            status: "*",
            postings: [
              {
                date: "2026-12-08",
                account: "Assets:Checking:SBI",
                amount: -250,
                quantity: -250,
                commodity: "INR"
              },
              {
                date: "2026-12-08",
                account: "Expenses:Food",
                amount: 250,
                quantity: 250,
                commodity: "INR"
              }
            ]
          }
        ]
      };
      if (account) {
        payload.running_balances = { "tx-1": 85000 };
        payload.running_balance_by_commodity = { "tx-1": { INR: 85000 } };
        payload.running_balance_commodity = "INR";
        payload.filtered_total = 85000;
        payload.filtered_totals = { INR: 85000 };
        payload.running_balance_mode = "account";
      }
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(payload)
      });
    }

    if (path === "/api/assets/balance") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          asset_breakdowns: {
            "Assets:Checking:SBI": {
              group: "Assets:Checking:SBI",
              marketAmount: 85000,
              inactive: false
            },
            "Assets:Checking:OldClosed": {
              group: "Assets:Checking:OldClosed",
              marketAmount: 500,
              inactive: false
            }
          }
        })
      });
    }

    if (path === "/api/editor/files") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          files: [
            { file_name: "main.beancount", content: 'include "2026/dec.beancount"\n' },
            { file_name: "2026/dec.beancount", content: '2026-12-01 * "Test"\n' }
          ]
        })
      });
    }

    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({})
    });
  });
}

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
  await page.goto("/transactions?account=Assets%3AChecking%3ASBI");

  await expect(page.getByRole("heading", { name: "Transactions & Postings" })).toBeVisible();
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
  const posts: Array<{ url: string; body: unknown }> = [];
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
  await page.goto("/ledger?tab=editor");

  await expect(page.getByRole("button", { name: "main.beancount" })).toBeVisible();
  await expect(page.getByRole("button", { name: "2026" })).toBeVisible();
  await expect(page.getByRole("button", { name: "dec.beancount" })).toHaveCount(0);

  await page.getByRole("button", { name: "2026" }).click();
  await expect(page.getByRole("button", { name: "dec.beancount" })).toBeVisible();
});

test("mobile bottom nav exposes More menu with Settings and Ledger plus Quick Capture FAB in Classic mode", async ({
  page
}) => {
  await page.addInitScript(() => {
    localStorage.setItem("paisa-ui-layout", "classic");
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await mockPaisaApi(page);
  await page.goto("/");

  const mobileNav = page.getByRole("navigation", { name: "Mobile navigation" });
  await expect(page.getByText("Dec 2026 In")).toBeVisible();
  await expect(mobileNav).toBeVisible();
  await expect(page.getByRole("link", { name: "Quick Capture" })).toBeVisible();

  await mobileNav.getByRole("button", { name: "More navigation items" }).click();
  await expect(page.getByRole("button", { name: "Close mobile menu" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Ledger" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Settings" })).toBeVisible();
});

test("5-Pillar layout is default, navigates /spend, /plan, /data, and Config General switches to Classic", async ({
  page
}) => {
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

  await primaryNav.getByRole("link", { name: "Wealth" }).click();
  await expect(page.getByRole("button", { name: "Overview & Assets" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Debt & Credit" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Inv. Timeline" })).toHaveCount(0);

  await primaryNav.getByRole("link", { name: "Plan & Tax" }).click();
  await expect(page.getByRole("heading", { name: "Plan & Tax" })).toBeVisible();

  await primaryNav.getByRole("link", { name: "Data & Ledger" }).click();
  await expect(page.getByRole("heading", { name: "Data & Ledger" })).toBeVisible();

  await page.getByRole("link", { name: "Settings" }).click();
  await page.getByRole("button", { name: "Display & Format" }).click();
  await page
    .getByRole("group", { name: "Navigation Layout" })
    .getByRole("button", { name: "Classic" })
    .click();
  await expect(primaryNav.getByRole("link", { name: "Transactions" })).toBeVisible();

  await page.setViewportSize({ width: 390, height: 844 });
  const mobileNav = page.getByRole("navigation", { name: "Mobile navigation" });
  await expect(mobileNav.getByRole("link", { name: "Transactions" })).toBeVisible();
  await expect(mobileNav.getByRole("button", { name: "More navigation items" })).toBeVisible();
});
