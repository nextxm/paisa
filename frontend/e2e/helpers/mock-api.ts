import type { Page } from "@playwright/test";

export interface CapturedPost {
  url: string;
  body: unknown;
}

export interface MockApiOptions {
  authError?: boolean;
}

export async function mockPaisaApi(
  page: Page,
  capturedPosts?: CapturedPost[],
  options?: MockApiOptions
) {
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

      if (path === "/api/auth/login") {
        if (options?.authError) {
          return route.fulfill({
            status: 401,
            contentType: "application/json",
            body: JSON.stringify({
              error: { code: "UNAUTHORIZED", message: "Invalid username or password" }
            })
          });
        }
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({ token: "session-token-123" })
        });
      }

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

    if (path === "/api/auth/providers") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          password: true,
          oidc: { enabled: false, name: "OIDC" }
        })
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
          schema: {
            type: "object",
            properties: {
              default_currency: { type: "string", title: "Default Currency" },
              locale: { type: "string", title: "Locale" }
            }
          },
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

    if (path.startsWith("/api/account_notes/")) {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ found: true, account_note: { note: "Salary account" } })
      });
    }

    if (path === "/api/budget") {
      const currentMonth = new Date().toISOString().slice(0, 7);
      const monthBudget = {
        accounts: [
          {
            account: "Expenses:Food",
            forecast: 10000,
            actual: 4500,
            rollover: 0,
            available: 5500
          }
        ]
      };
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          budgetsByMonth: {
            "2026-12": monthBudget,
            [currentMonth]: monthBudget
          },
          availableForBudgeting: 25000,
          targets: [{ account: "Expenses:Food", amount: 10000, cadence: "monthly" }]
        })
      });
    }

    if (path === "/api/logs") {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          logs: [{ time: "2026-12-09T00:00:00Z", level: "info", msg: "Ready" }]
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
