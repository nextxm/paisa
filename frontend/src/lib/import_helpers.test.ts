import { describe, expect, test } from "bun:test";
import {
  asRows,
  cleanPayee,
  columnName,
  evaluateRuleDryRun,
  extractShortNote,
  findMatch,
  generateLedgerText,
  getConfidenceBadge,
  guessStatementAccount,
  parseCSVText,
  rankStatementAccounts,
  renderTemplatePreview,
  toCSVContent,
  type AccountTfIdfData
} from "./import_helpers";

describe("import_helpers", () => {
  test("columnName converts 0-based indices to spreadsheet letters", () => {
    expect(columnName(0)).toBe("A");
    expect(columnName(25)).toBe("Z");
    expect(columnName(26)).toBe("AA");
    expect(columnName(27)).toBe("AB");
    expect(columnName(701)).toBe("ZZ");
    expect(columnName(702)).toBe("AAA");
  });

  test("parseCSVText handles quotes, escaped quotes, custom delimiters, and padding", () => {
    const csv =
      'Date,Payee,Amount\r\n2026-01-01,"Coffee, ""Shop""",150\r\n\r\n2026-01-02,Bakery\r\n';
    expect(parseCSVText(csv)).toEqual([
      ["Date", "Payee", "Amount"],
      ["2026-01-01", 'Coffee, "Shop"', "150"],
      ["2026-01-02", "Bakery", ""]
    ]);

    expect(parseCSVText("a;b;c\n1;2;3", ";")).toEqual([
      ["a", "b", "c"],
      ["1", "2", "3"]
    ]);
  });

  test("asRows and toCSVContent convert rows cleanly", () => {
    const data = [
      ["2026-01-01", "Cafe, Inc", "100"],
      ["2026-01-02", 'Book "Store"', "200"]
    ];
    expect(asRows(data)).toEqual([
      { index: 0, A: "2026-01-01", B: "Cafe, Inc", C: "100" },
      { index: 1, A: "2026-01-02", B: 'Book "Store"', C: "200" }
    ]);

    expect(toCSVContent(data)).toBe('2026-01-01,"Cafe, Inc",100\n2026-01-02,"Book ""Store""",200');
  });

  test("cleanPayee and extractShortNote normalize bank narration", () => {
    expect(cleanPayee("UPI/Swiggy 123456789")).toBe("Swiggy");
    expect(cleanPayee("IMPS-Rent Transfer   987654")).toBe("Rent Transfer");
    expect(
      cleanPayee(
        "UPI/XX8833@okbizax/NA/AXIS BANK/PTM86938e4ff60f439c950d2deff8a4cfa2/DELE-PaytmUser"
      )
    ).toBe("XX8833@okbizax");
    expect(cleanPayee("")).toBe("");
    expect(extractShortNote("NEFT/Acme Corp 123456", "Fallback")).toBe("Acme Corp");
    expect(extractShortNote("", "POS/Grocery 555666")).toBe("Grocery");
  });

  test("findMatch ranks accounts by TF-IDF similarity", () => {
    const tfIdf: AccountTfIdfData = {
      tf_idf: {
        "Expenses:Food:Coffee": { coffee: 1.5, starbucks: 1.2 },
        "Expenses:Transport": { uber: 1.4, ride: 1.1 }
      },
      index: {
        docs: {
          "Expenses:Food:Coffee": 1,
          "Expenses:Transport": 1
        },
        tokens: {
          coffee: ["Expenses:Food:Coffee"],
          starbucks: ["Expenses:Food:Coffee"],
          uber: ["Expenses:Transport"]
        }
      }
    };

    const matches = findMatch("Starbucks Coffee", tfIdf);
    expect(matches.length).toBe(1);
    expect(matches[0][0]).toBe("Expenses:Food:Coffee");
    expect(matches[0][1]).toBeGreaterThan(0);
    expect(findMatch("", tfIdf)).toEqual([]);
    expect(findMatch("coffee", null)).toEqual([]);
  });

  test("renderTemplatePreview renders Handlebars templates with helpers", () => {
    const rows = asRows([
      ["Date", "Payee", "Amount"],
      ["2026-01-05", "Coffee", "120.50"],
      ["2026-01-06", "Tea", "45.00"]
    ]);
    const tpl =
      '{{#if (isDate ROW.A "YYYY-MM-DD")}}{{ROW.A}} * "{{ROW.B}}"\n  Expenses:Food  {{amount ROW.C "INR"}}\n  Assets:Bank  {{negate ROW.C}} INR\n{{/if}}';

    const out = renderTemplatePreview(tpl, rows, { reverse: true, trim: true }, null);
    expect(out).toContain('2026-01-06 * "Tea"');
    expect(out).toContain('2026-01-05 * "Coffee"');
    expect(out.indexOf("2026-01-06")).toBeLessThan(out.indexOf("2026-01-05"));
    expect(out).toContain("Expenses:Food  120.5");
    expect(out).toContain("-120.5 INR");
  });

  test("generateLedgerText formats single and consolidated entries", () => {
    const txs = [
      {
        date: "2026/02/01",
        payee: "UPI/Coffee 123456",
        amount: 150,
        is_debit: true,
        selected_account: "Expenses:Coffee",
        tags: ["morning"]
      },
      {
        date: "2026/02/01",
        payee: "Bakery",
        amount: 250,
        is_debit: true,
        selected_account: "Expenses:Food"
      },
      {
        date: "2026/02/02",
        payee: "Salary",
        amount: 5000,
        is_debit: false,
        selected_account: "Income:Salary"
      }
    ];

    const single = generateLedgerText(txs, "Assets:Bank", "INR", false);
    expect(single).toContain('2026-02-01 * "Coffee"  ; morning');
    expect(single).toContain("Assets:Bank                               -150.00 INR");
    expect(single).toContain("Expenses:Coffee                            150.00 INR");
    expect(single).toContain('2026-02-02 * "Salary"');
    expect(single).toContain("Income:Salary                             -5000.00 INR");

    const clubbed = generateLedgerText(txs, "Assets:Bank", "INR", true);
    expect(clubbed).toContain('2026-02-01 * "Consolidated Debits (2 items)"');
    expect(clubbed).toContain("Assets:Bank                               -400.00 INR");
    expect(clubbed).toContain('2026-02-02 * "Salary"');

    const flagged = generateLedgerText(txs, "Assets:Bank", "INR", true, true);
    expect(flagged).toContain('2026-02-01 ! "Consolidated Debits (2 items)"');
    expect(flagged).toContain('2026-02-02 ! "Salary"');

    const withExplicitFalseRow = generateLedgerText(
      [{ ...txs[2], flag_for_review: false }],
      "Assets:Bank",
      "INR",
      true,
      true
    );
    expect(withExplicitFalseRow).toContain('2026-02-02 ! "Salary"');

    const invText = generateLedgerText(
      [
        {
          date: "2026-10-15",
          payee: "Buy NIFTY",
          amount: 2577.75,
          is_debit: true,
          units: 10.5,
          price: 245.5,
          commodity: "NIFTY",
          action: "buy",
          selected_account: "Assets:Equity:NIFTY"
        }
      ],
      "Assets:Checking:Zerodha",
      "INR",
      false,
      true
    );
    expect(invText).toContain("Assets:Equity:NIFTY");

    const splitText = generateLedgerText(
      [
        {
          date: "2026-04-10",
          payee: "Supermarket",
          amount: 500,
          is_debit: true,
          splits: [
            { account: "Expenses:Groceries", amount: 350 },
            { account: "Expenses:Household", amount: 150 }
          ]
        }
      ],
      "Assets:Bank",
      "INR",
      false
    );
    expect(splitText).toContain("Expenses:Groceries");
    expect(splitText).toContain("350.00 INR");
    expect(splitText).toContain("Expenses:Household");
    expect(splitText).toContain("150.00 INR");
    expect(splitText).toContain("-500.00 INR");
    expect(invText).toContain('2026-10-15 ! "Buy NIFTY"');
    expect(invText).toContain("10.5000 NIFTY {245.50 INR}");
  });

  test("rankStatementAccounts and guessStatementAccount pick matching bank vs credit card", () => {
    const accounts = [
      "Expenses:Food",
      "Liabilities:CreditCard:ICICI",
      "Assets:Checking:SBI",
      "Assets:Checking:ICICI"
    ];
    const bankHeader = "DETAILED STATEMENT ICICI Bank Withdrawal Amount(INR) Deposit Amount(INR)";
    expect(guessStatementAccount(accounts, bankHeader)).toBe("Assets:Checking:ICICI");
    expect(rankStatementAccounts(accounts, bankHeader)[0]).toBe("Assets:Checking:ICICI");

    const ccHeader = "ICICI Bank Credit Card Statement";
    expect(guessStatementAccount(accounts, ccHeader)).toBe("Liabilities:CreditCard:ICICI");
  });

  test("getConfidenceBadge formats rule and suggestion confidence levels", () => {
    expect(getConfidenceBadge({ confidence: "rule", matched_rule_name: "Swiggy" })).toEqual({
      label: "100%",
      tone: "high"
    });
    expect(
      getConfidenceBadge({ confidence: "taxonomy", suggested_account: "Expenses:Food" })
    ).toEqual({
      label: "70%",
      tone: "med"
    });
    expect(
      getConfidenceBadge({
        confidence: "ai_suggested",
        confidence_score: 42,
        suggested_account: "Expenses:Misc"
      })
    ).toEqual({
      label: "42%",
      tone: "low"
    });
    expect(getConfidenceBadge({ confidence: "manual" })).toBe(null);
  });

  test("evaluateRuleDryRun counts matches and detects overlapping rules", () => {
    const staged = [
      { date: "2026-10-15", payee: "UPI/SWIGGY/123", amount: 250, is_debit: true },
      { date: "2026-10-16", payee: "UPI/ZEPTO/456", amount: 150, is_debit: true }
    ];
    const existingRules = [
      {
        id: 1,
        name: "Swiggy Dining",
        priority: 50,
        enabled: true,
        payee_pattern: "SWIGGY",
        payee_match_type: "contains",
        memo_pattern: "",
        memo_match_type: "contains",
        tx_type: "debit",
        target_account: "Expenses:Food:Dining",
        tags: [],
        flag_for_review: false
      }
    ];
    const draftRule = {
      name: "All UPI Food",
      priority: 100,
      enabled: true,
      payee_pattern: "SWIGGY",
      payee_match_type: "contains",
      memo_pattern: "",
      memo_match_type: "contains",
      tx_type: "debit",
      target_account: "Expenses:Food",
      tags: [],
      flag_for_review: false
    };
    const res = evaluateRuleDryRun(draftRule, staged, existingRules);
    expect(res.matchCount).toBe(1);
    expect(res.overlappingRuleNames).toEqual(["Swiggy Dining"]);
  });

  test("parseCSVText handles mid-field quotes and generateLedgerText avoids double negatives", () => {
    const rows = parseCSVText('12" pizza,100\nCoffee,50');
    expect(rows).toEqual([
      ['12" pizza', "100"],
      ["Coffee", "50"]
    ]);

    const txt = generateLedgerText(
      [
        {
          date: "2026-04-10",
          payee: "Refund",
          amount: -50,
          is_debit: true,
          selected_account: "Expenses:Food"
        }
      ],
      "Assets:Bank",
      "INR",
      false
    );
    expect(txt.includes("--50.00")).toBe(false);
    expect(txt).toContain("-50.00 INR");
  });
});

