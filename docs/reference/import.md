---
description: "How to import CSV, TSV, TXT, OFX, QFX, XLS, XLSX, or PDF statements into Paisa using Smart Ingestion or Handlebars templates"
---

# Import

Tab: **Ledger → Import** (`/ledger?tab=import`)

Paisa lets you import bank, credit card, and broker statements in **CSV**, **TSV**, **TXT**, **OFX**, **QFX**, **XLS**, **XLSX** (including password-protected workbooks), or **PDF** format directly into your journal. The Import tab supports two modes:

1. **Smart Ingestion & Reconciliation** *(default)* — automatic column & header detection (up to 150 leading rows), custom column mapping, reusable presets, rule-based and TF-IDF account categorization, duplicate & transfer detection, review queue (`!`), and direct commit with undo.
2. **Classic Template Editor** — Handlebars template-based conversion with live preview and file export.

!!! example "Experimental"
    PDF support is in an experimental stage and may not accurately detect rows on complex layouts.

---

## Part 1: Smart Ingestion & Reconciliation (Default Mode)

### 1. Upload Statement & Multi-File Batching

Drag and drop one or more `.csv`, `.tsv`, `.txt`, `.ofx`, `.qfx`, `.xls`, `.xlsx`, or `.pdf` files into the upload dropzone. Paisa parses the statement (`POST /api/import/statement`), stitches wrapped multi-line continuation descriptions, extracts candidate transactions (including investment lot fields such as `units`, `price`, `commodity`, and `action` for broker statements), and auto-guesses the **Source / Bank Account** using built-in hints (`kotak`/`811`, `icici`, `axis`, `hdfc`, `sbi`) and your existing chart of accounts.

- **Draft Persistence**: Staged transactions and selections are persisted in `localStorage` (`paisa_smart_import_draft_v1`) so accidental page reloads do not lose in-progress categorization.
- **Ambiguous Date & Number Formats**: Paisa auto-detects European number formatting (`1.234,56`) and warns when a file's date order (`DD/MM` vs. `MM/DD`) is ambiguous so you can confirm it in **Map Columns** or via a preset.
- **Per-Account Date Watermark**: Displays the last-imported date for the selected source account with a quick **Skip ≤ YYYY-MM-DD** filter.

### 2. Custom Column Mapping & Presets (**Map Columns**)

If a CSV, Excel, or PDF statement uses non-standard column headers or multi-row bank banners:

- Click **Map Columns** (this modal also opens automatically if auto-detection finds zero transactions).
- Select the **Header Row**, **Date Column** (required), **Date Format**, **Number Format**, **Description / Payee Column**, **Amount Format** (**Separate Debit & Credit columns** or **Single Amount column + optional Dr/Cr indicator**), and optional **Currency Column**.
- Optionally save the mapping and default account as a reusable **Preset** (`POST /api/import/presets`).

### 3. Visual Rule Studio, Confidence Scores & Suggestions

Paisa categorizes each staged transaction and displays both the suggestion source and a color-coded **confidence score** in the **Rule** column:

1. **User Classification Rules (`Rule Studio`, `100%`)**: Click **Rule Studio** (`GET/POST/DELETE /api/rules`) to define priority-ordered rules matching payee or memo patterns (`contains`, `exact`, or `regex`) and optional transaction direction (`any`, `debit`, `credit`), assigning a target account, tags, and an optional **Flag for Review** marker. Rule Studio includes **live dry-run & overlap checks** against your staged rows. Clicking a `rule: <name>` badge on any row opens that rule directly for editing, and manual category overrides offer a 1-click inline prompt to save a new rule.
2. **Historical Payee (`85%`) & Merchant Taxonomy (`70%`)**: Matches cleaned descriptions (stripping UPI/NEFT/bank hashes and falling back to UPI VPA handles) against past ledger postings and a built-in merchant taxonomy.
3. **Heuristic (`55%`) & TF-IDF Similarity**: Computes cosine similarity in the browser against existing transactions when confidence meets the threshold, leaving unpredictable categories empty for manual review.

### 4. Duplicate & Transfer Detection

During ingestion, staged rows are scored against existing journal postings within a `±7d` statement date window and against other rows in the same batch:

- **Duplicate Column**: Displays **Full Dup**, **Possible**, **In Batch** (`in_batch`), **Transfer** (cross-account transfer / CC-payment pairing), or **New**, along with a **Compare** button for side-by-side inspection against the matched ledger transaction.
- **Bulk Actions, Filters & Keyboard Shortcuts**: Filter rows using **All**, **Ready**, **Unassigned**, **Duplicate**, **Rule**, and **Suggested** pills; run **Accept ≥ 80%**, **Accept All Suggested**, **Skip All Dups**, or **Clear Staged**; or navigate with `j`/`k`, `Enter` (accept), and `s` (skip).

### 5. Review, Commit, Undo & Pending Review Queue (`!`)

1. Select your **Source / Bank Account** (with autocomplete across your accounts).
2. Check or uncheck staged transactions, adjust target accounts, and optionally include any extracted **Statement Closing Balance** assertion.
3. Click **Review & Commit** to inspect or edit the generated entries, choose the **Target File** (defaults to `import.beancount`; Paisa warns if the file is not yet `include`d in your main journal), and toggle **Club debits by date** (for Ledger/hledger; skipped for Beancount) or **Flag for review (`!`)**.
4. Click **Confirm & Append to Ledger** (`POST /api/import/commit`) — Paisa runs pre-commit validation before writing to disk. You can revert the most recent commit anytime via **Undo Last Import** (`POST /api/import/undo`), and approve `!` entries to `*` in the **Pending Review Queue** (`GET /api/import/pending`, `POST /api/import/approve`). Remember to **Sync Journal** afterward so newly committed transactions appear across reports.

---

## Part 2: Classic Template Editor

Switch to **Classic Template Editor** at the top of the Import page if you prefer declarative Handlebars templates for full structural control over generated transactions. The classic interface has three components:

1. **File Preview** – Drag and drop CSV/TXT/XLS/XLSX/PDF files to preview raw tabular rows.
2. **Ledger Preview** – Live rendered ledger output.
3. **Template Editor** – Edit the Handlebars template.

Each row in the file is processed against the template:

```handlebars
{{#if (and (isDate ROW.A "DD/MM/YYYY") (isBlank ROW.G))}}
 {{date ROW.A "DD/MM/YYYY"}} {{ROW.C}}
    {{predictAccount prefix="Expenses"}}		{{ROW.F}} INR
    Assets:Checking
{{/if}}
```

This converts a matching row into a transaction such as:

```ledger
2023/03/28 AMAZON HTTP://WWW.AM IN
    Expenses:Shopping		249.00 INR
    Assets:Checking
```

### Template Management

Paisa ships with built-in templates and lets you create custom ones with **Save As** (stored in `paisa.yaml` under `import_templates`).

### Template Data

1. **ROW** – The current row being processed. Columns are keyed by letters (`ROW.A`, `ROW.B`, …) and `ROW.index` holds the 0-based row index.

<details>
  <summary>Example</summary>

```json
{
  "A": "28/03/2023",
  "B": "7357680821",
  "C": "AMAZON HTTP://WWW.AM IN",
  "D": "12",
  "E": "0",
  "F": "249.00",
  "G": "",
  "index": 6
}
```
</details>

2. **SHEET** – The entire parsed sheet as an array of row objects (e.g., `SHEET.5.A`).

<details>
  <summary>Example</summary>

```json
[
    {
        "A": "Accountno:",
        "B": "49493xxx003030",
        "index": 0
    },
    {
        "A": "Customer Name:",
        "B": "MR John Doe",
        "index": 1
    },
    {
        "A": "Address:",
        "B": "1234, ABC Street, XYZ City, 123456",
        "index": 2
    },
    {
        "A": "Transaction Details:",
        "index": 3
    },
    {
        "A": "Date",
        "B": "Sr.No.",
        "C": "Transaction Details",
        "D": "Reward Point Header",
        "E": "Intl.Amount",
        "F": "Amount(in Rs)",
        "G": "BillingAmountSign",
        "index": 4
    },
    {
        "A": "49493xxx003030",
        "index": 5
    },
    {
        "A": "28/03/2023",
        "B": "7357680821",
        "C": "AMAZON HTTP://WWW.AM IN",
        "D": "12",
        "E": "0",
        "F": "249.00",
        "G": "",
        "index": 6
    },
    {
        "A": "28/03/2023",
        "B": "7357821997",
        "C": "AMAZON HTTP://WWW.AM IN",
        "D": "28",
        "E": "0",
        "F": "575.00",
        "G": "",
        "index": 7
    }
]
```
</details>

### Template Helpers

#### `#!typescript eq(a: any, b: any): boolean`
Checks if the two values are equal.

#### `#!typescript not(value: any): boolean`
Negates the given value.

#### `#!typescript and(...args: any[]): boolean`
Returns true if all the arguments are true.

#### `#!typescript or(...args: any[]): boolean`
Returns true if any of the arguments are true.

#### `#!typescript gte(a: string | number, b: string | number): boolean`
Checks if `a` is greater than or equal to `b`.

#### `#!typescript gt(a: string | number, b: string | number): boolean`
Checks if `a` is greater than `b`.

#### `#!typescript lte(a: string | number, b: string | number): boolean`
Checks if `a` is less than or equal to `b`.

#### `#!typescript lt(a: string | number, b: string | number): boolean`
Checks if `a` is less than `b`.

#### `#!typescript negate(value: string | number): number`
Negates the given value. For example, `negate("123.45")` returns `-123.45`.

#### `#!typescript amount(str: string, {default?: string}): string`
Converts the given string to a valid amount. If blank, uses `default`. Examples: `(0.9534)` → `-0.9534`, `₹ 1,234.56` → `1234.56`.

#### `#!typescript round(str: string, {precision?: number}): number`
Rounds the given value to `precision` decimal places (defaults to `0`).

#### `#!typescript isDate(str: string, format: string): boolean`
Checks if `str` is a valid date in `format` (see [Day.js format tokens](https://day.js.org/docs/en/parse/string-format#list-of-all-available-parsing-tokens)).

#### `#!typescript predictAccount(...terms: string[], {prefix?: string}): string`
Finds transactions in your journal with similar descriptions and picks the top matching account. If `terms` are omitted, the entire `ROW` is used. `prefix` filters candidate accounts; returns `Unknown` if no match is found.

```handlebars
{{predictAccount prefix="Income"}}
{{predictAccount ROW.C ROW.F prefix="Income"}}
```

#### `#!typescript isBlank(str: string): boolean`
Checks if the given string is blank.

#### `#!typescript date(str: string, format: string): string`
Parses `str` using `format` and returns `YYYY/MM/DD`.

#### `#!typescript findAbove(column: string, {regexp?: string}): string`
Finds the first non-empty cell above the current row in `column` (optionally matching `regexp`).

```handlebars
{{findAbove B regexp="LIMITED"}}
```

#### `#!typescript findBelow(column: string, {regexp?: string}): string`
Finds the first non-empty cell below the current row in `column` (optionally matching `regexp`).

```handlebars
{{findBelow B regexp="LIMITED"}}
```

#### `#!typescript acronym(str: string): string`
Returns an acronym suitable for a commodity symbol (e.g., `UTI Nifty Next 50 Index Growth Direct Plan` → `UNNI`).

#### `#!typescript trim(str: string): string`
Trims leading and trailing whitespace.

#### `#!typescript replace(str: string, search: string, replace: string): string`
Replaces `search` with `replace` inside `str`.

#### `#!typescript regexpTest(str: string, regexp: string): boolean`
Tests whether `str` matches `regexp`.

#### `#!typescript regexpMatch(str: string, regexp: string, {group?: number}): string`
Extracts a capture group (default `0`): `#!handlebars {{regexpMatch ROW.C "(.*) Growth Direct Plan" group=1}}`.

#### `#!typescript textRange(fromColumn: string, toColumn: string, {separator?: string}): string`
Joins columns from `fromColumn` through `toColumn` with `separator` (defaults to `" "`).

```handlebars
{{textRange A C separator=" "}}
```

#### `#!typescript toLowerCase(str: string): string`
Converts `str` to lowercase.

#### `#!typescript toUpperCase(str: string): string`
Converts `str` to uppercase.

#### `#!typescript capitalize(str: string): string`
Capitalizes `str`.

#### `#!typescript match(str: string, {[string]: string}): string`
Matches `str` against a map of `Account="regex"` pairs:

```handlebars
{{or (match ROW.C Expenses:Shopping="Amazon|Flipkart" Expenses:Groceries="BigBasket")
     "Expenses:Unknown"}}
```

### Import Preview (Template Mode)

Click **Preview** to run `POST /api/import/preview` in dry-run mode. Paisa shows a row-by-row validation table with **valid/invalid** badges, error messages, and per-row selection checkboxes before saving output to a journal file.

### Import Presets

Frequently used delimiter/column configurations can be saved as named presets (`GET/POST/DELETE /api/import/presets`) in Paisa's SQLite database. Built-in presets cannot be deleted:

| Preset Name | Format description |
|---|---|
| `Generic Bank CSV` | Simple date / description / amount CSV |
| `Chase Credit Card CSV` | Chase card statement CSV export |
| `SBI Account Statement CSV` | State Bank of India account statement |
| `ICICI Credit Card CSV` | ICICI Bank credit card statement |
| `Kotak Bank Statement CSV` | Kotak Mahindra Bank account statement |

Custom Handlebars templates can also be configured in `paisa.yaml`:

```yaml
import_templates:
  - name: My Bank Statement
    content: |
      {{#if (isDate ROW.A "DD/MM/YYYY")}}
        {{date ROW.A "DD/MM/YYYY"}} {{ROW.C}}
          {{predictAccount prefix="Expenses"}}    {{amount ROW.F}} INR
          Assets:Checking
      {{/if}}
```
