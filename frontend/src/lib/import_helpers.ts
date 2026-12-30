import dayjs from "dayjs";
import customParseFormat from "dayjs/plugin/customParseFormat";
import Handlebars from "handlebars";

dayjs.extend(customParseFormat);

export interface ColumnMapping {
  header_row: number;
  date: number;
  description: number;
  debit: number;
  credit: number;
  amount: number;
  dr_cr: number;
  currency: number;
}

export interface DuplicateMatchInfo {
  transaction_id: string;
  date: string;
  account: string;
  amount: number;
  description: string;
  category: string;
}

export interface StagedTransaction {
  date: string;
  payee: string;
  memo?: string;
  amount: number;
  is_debit?: boolean;
  currency?: string;
  units?: number;
  price?: number;
  commodity?: string;
  action?: string;
  selected_account?: string;
  suggested_account?: string;
  matched_rule_id?: number;
  matched_rule_name?: string;
  confidence?: string;
  confidence_score?: number;
  splits?: Array<{ account: string; amount: number }>;
  is_duplicate?: boolean;
  duplicate_status?: "exact" | "possible" | string;
  duplicate_reason?: string;
  duplicate_match?: DuplicateMatchInfo;
  flag_for_review?: boolean;
  tags?: string[];
  [key: string]: unknown;
}

export interface ImportRule {
  id?: number;
  name: string;
  priority: number;
  enabled: boolean;
  payee_pattern: string;
  payee_match_type: string;
  memo_pattern: string;
  memo_match_type: string;
  tx_type: string;
  target_account: string;
  tags: string[];
  flag_for_review: boolean;
}

export interface ImportTemplate {
  id?: string | number;
  name: string;
  content: string;
  template_type?: "builtin" | "custom" | string;
  base_account?: string;
  delimiter?: string;
}

export interface ImportPreset {
  id?: string | number;
  name: string;
  delimiter?: string;
  column_mappings?: Record<string, string>;
  date_format?: string;
  default_accounts?: Record<string, string>;
}

export interface ImportPreviewRow {
  index: number;
  valid: boolean;
  errors?: string[];
  row: Record<string, string>;
}

export interface AccountTfIdfData {
  tf_idf: Record<string, Record<string, number>>;
  index: {
    docs: Record<string, unknown>;
    tokens: Record<string, unknown[]>;
  };
}

const STOP_WORDS = new Set(["", "fof", "growth", "direct", "plan", "the"]);

export function columnName(index: number): string {
  let name = "";
  let i = index;
  while (i >= 0) {
    name = String.fromCharCode(65 + (i % 26)) + name;
    i = Math.floor(i / 26) - 1;
  }
  return name;
}

function nextChar(key: string): string {
  if (key === "Z") return "AA";
  const last = key.slice(-1);
  const butlast = key.slice(0, -1);
  if (last === "Z") return nextChar(butlast) + "A";
  return butlast + String.fromCharCode(last.charCodeAt(0) + 1);
}

export function parseCSVText(text: string, delimiter = ","): string[][] {
  const rows: string[][] = [];
  let currentRow: string[] = [];
  let currentField = "";
  let inQuotes = false;
  const delim = delimiter || ",";

  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (inQuotes) {
      if (ch === '"') {
        if (text[i + 1] === '"') {
          currentField += '"';
          i++;
        } else {
          inQuotes = false;
        }
      } else {
        currentField += ch;
      }
    } else if (ch === '"' && currentField === "") {
      inQuotes = true;
    } else if (ch === delim) {
      currentRow.push(currentField);
      currentField = "";
    } else if (ch === "\r") {
      if (text[i + 1] === "\n") i++;
      currentRow.push(currentField);
      if (currentRow.some((c) => c !== "")) rows.push(currentRow);
      currentRow = [];
      currentField = "";
    } else if (ch === "\n") {
      currentRow.push(currentField);
      if (currentRow.some((c) => c !== "")) rows.push(currentRow);
      currentRow = [];
      currentField = "";
    } else {
      currentField += ch;
    }
  }
  if (currentField !== "" || currentRow.length > 0) {
    currentRow.push(currentField);
    if (currentRow.some((c) => c !== "")) rows.push(currentRow);
  }

  const maxLen = rows.reduce((m, r) => Math.max(m, r.length), 0);
  return rows.map((r) => {
    const padded = [...r];
    while (padded.length < maxLen) padded.push("");
    return padded;
  });
}

export function asRows(data: string[][]): Array<Record<string, string | number>> {
  return data.map((row, i) => {
    const obj: Record<string, string | number> = { index: i };
    row.forEach((cell, idx) => {
      obj[columnName(idx)] = cell ?? "";
    });
    return obj;
  });
}

export function toCSVContent(data: string[][]): string {
  return data
    .map((row) =>
      row
        .map((cell) => {
          const s = String(cell ?? "");
          if (s.includes(",") || s.includes('"') || s.includes("\n")) {
            return `"${s.replaceAll('"', '""')}"`;
          }
          return s;
        })
        .join(",")
    )
    .join("\n");
}

const NOISE_PAYEE_WORDS = new Set([
  "upi",
  "neft",
  "imps",
  "rtgs",
  "pos",
  "atm",
  "ach",
  "ecs",
  "bil",
  "mmt",
  "bbps",
  "cms",
  "na",
  "dele",
  "paytmuser",
  "pty",
  "bank",
  "axis",
  "yes",
  "hdfc",
  "icici",
  "sbi",
  "kotak",
  "limite",
  "limited",
  "ltd",
  "pvt",
  "self",
  "attn"
]);

export function cleanPayee(raw?: string): string {
  if (!raw) return "";
  const vpaMatch = raw.match(/\b[^\s/]+@[^\s/]+\b/);
  let s = raw.trim();
  s = s.replace(/^(UPI|IMPS|NEFT|RTGS|POS|ATM|ACH|ECS|BIL|MMT|CMS)[/\-\s]+/i, "");
  // Drop long alphanumeric bank/UPI reference hashes (case-insensitive) and 6+ digit IDs
  s = s.replace(/\b(?=[a-z0-9]*\d)(?=[a-z0-9]*[a-z])[a-z0-9]{10,}\b/gi, "");
  s = s.replace(/\S+@\S+/g, "");
  s = s.replace(/\b\d{6,}\b/g, "");
  s = s.replace(/[/|\-_]+/g, " ");
  const words = s
    .split(/\s+/)
    .map((w) => w.trim())
    .filter((w) => w.length > 0 && !NOISE_PAYEE_WORDS.has(w.toLowerCase()));
  if (words.length > 0) {
    return words.join(" ").slice(0, 36).trim();
  }
  return vpaMatch ? vpaMatch[0] : "";
}

export function extractShortNote(payee?: string, memo?: string): string {
  return cleanPayee(payee) || cleanPayee(memo) || (payee || memo || "").slice(0, 32).trim();
}

function tokenize(s: string): Record<string, number> {
  const counts: Record<string, number> = {};
  const parts = s
    .split(/[ .()/:]+/)
    .map((p) => p.toLowerCase())
    .filter((p) => p.trim() !== "");
  for (const p of parts) {
    counts[p] = (counts[p] || 0) + 1;
  }
  return counts;
}

export function findMatch(
  query: string,
  accountTfIdf: AccountTfIdfData | null
): [string, number][] {
  if (!accountTfIdf?.index?.docs || !accountTfIdf.tf_idf) return [];
  const tokens = tokenize(query);
  const totalTokens = Object.keys(tokens).length;
  if (totalTokens === 0) return [];

  const docCount = Object.keys(accountTfIdf.index.docs).length;
  const queryVector: Record<string, number> = {};
  for (const [token, freq] of Object.entries(tokens)) {
    const tf = freq / totalTokens;
    const postings = accountTfIdf.index.tokens?.[token]?.length || 0;
    const idf = Math.log(docCount / (1 + postings)) + 1;
    queryVector[token] = tf * idf;
  }

  const results: [string, number][] = [];
  for (const account of Object.keys(accountTfIdf.index.docs)) {
    const accVec = accountTfIdf.tf_idf[account] || {};
    const allTokens = new Set([...Object.keys(queryVector), ...Object.keys(accVec)]);
    let dot = 0;
    let normQ = 0;
    let normA = 0;
    for (const t of allTokens) {
      const q = queryVector[t] || 0;
      const a = accVec[t] || 0;
      dot += q * a;
      normQ += q * q;
      normA += a * a;
    }
    const denom = Math.sqrt(normQ) * Math.sqrt(normA);
    const sim = denom > 0 ? dot / denom : 0;
    if (sim > 0) results.push([account, sim]);
  }
  results.sort((a, b) => b[1] - a[1]);
  return results;
}

function parseNumericAmount(value: unknown): number | null {
  if (typeof value === "number") return Number.isFinite(value) ? value : null;
  if (typeof value !== "string") return null;
  const cleaned = value.replace(/[^0-9.\-+]/g, "");
  if (!cleaned || cleaned === "-" || cleaned === "+") return null;
  const n = Number(cleaned);
  return Number.isFinite(n) ? n : null;
}

export function renderTemplatePreview(
  templateContent: string,
  rows: Array<Record<string, string | number>>,
  options: { reverse?: boolean; trim?: boolean },
  accountTfIdf: AccountTfIdfData | null
): string {
  if (!templateContent.trim() || rows.length === 0) return "";
  const hb = Handlebars.create();

  hb.registerHelper("eq", (a: unknown, b: unknown) => a === b);
  hb.registerHelper("ne", (a: unknown, b: unknown) => a !== b);
  hb.registerHelper("not", (v: unknown) => !v);
  hb.registerHelper("gte", (a: unknown, b: unknown) => {
    const la = parseNumericAmount(a);
    const rb = parseNumericAmount(b);
    return la !== null && rb !== null && la >= rb;
  });
  hb.registerHelper("gt", (a: unknown, b: unknown) => {
    const la = parseNumericAmount(a);
    const rb = parseNumericAmount(b);
    return la !== null && rb !== null && la > rb;
  });
  hb.registerHelper("lte", (a: unknown, b: unknown) => {
    const la = parseNumericAmount(a);
    const rb = parseNumericAmount(b);
    return la !== null && rb !== null && la <= rb;
  });
  hb.registerHelper("lt", (a: unknown, b: unknown) => {
    const la = parseNumericAmount(a);
    const rb = parseNumericAmount(b);
    return la !== null && rb !== null && la < rb;
  });
  hb.registerHelper("negate", (v: unknown) => {
    const n = parseNumericAmount(v);
    return n !== null ? String(-n) : "";
  });
  hb.registerHelper("round", (v: unknown, opts: Handlebars.HelperOptions) => {
    const n = parseNumericAmount(v);
    if (n === null) return "";
    const rawPrecision = Number(opts?.hash?.precision ?? 0);
    const p = Number.isFinite(rawPrecision)
      ? Math.min(Math.max(Math.trunc(rawPrecision), 0), 20)
      : 0;
    return n.toFixed(p);
  });
  hb.registerHelper("and", (...args: unknown[]) => args.slice(0, -1).every(Boolean));
  hb.registerHelper("or", (...args: unknown[]) => {
    for (const arg of args.slice(0, -1)) {
      if (arg) return arg;
    }
    return false;
  });
  hb.registerHelper("isDate", (str: unknown, fmt: string) => {
    if (typeof str !== "string") return false;
    return dayjs(str.trim(), fmt).isValid();
  });
  hb.registerHelper("predictAccount", (...args: unknown[]) => {
    const opts = args.pop() as Handlebars.HelperOptions;
    const query =
      args.length === 0
        ? Object.values((opts.data?.root?.ROW as Record<string, unknown>) || {}).join(" ")
        : args
            .map((a) =>
              typeof a === "object" && a !== null ? Object.values(a).join(" ") : String(a ?? "")
            )
            .join(" ");
    const prefix = String(opts?.hash?.prefix || "");
    const matches = findMatch(query, accountTfIdf);
    const found = matches.find(([acc]) => acc.startsWith(prefix));
    if (found) return found[0];
    return prefix.endsWith(":") ? `${prefix}Unknown` : `${prefix}:Unknown`;
  });
  hb.registerHelper("isBlank", (str: unknown) => !str || String(str).trim() === "");
  hb.registerHelper("amount", (v: unknown, opts: Handlebars.HelperOptions) => {
    const n = parseNumericAmount(v);
    return n !== null ? String(n) : (opts?.hash?.default ?? "");
  });
  hb.registerHelper("date", (str: unknown, fmt?: string) => {
    const raw = String(str ?? "").trim();
    const d = typeof fmt === "string" && fmt ? dayjs(raw, fmt) : dayjs(raw);
    if (d.isValid()) return d.format("YYYY/MM/DD");
    const fallback = dayjs(raw);
    return fallback.isValid() ? fallback.format("YYYY/MM/DD") : String(str ?? "");
  });
  hb.registerHelper("trim", (str: unknown) => String(str ?? "").trim());
  hb.registerHelper("replace", (str: unknown, search: string, rep: string) =>
    typeof str === "string" ? str.replaceAll(search, rep) : str
  );
  hb.registerHelper(
    "textRange",
    (fromCol: string, toCol: string, opts: Handlebars.HelperOptions) => {
      const row = (opts.data?.root?.ROW as Record<string, string>) || {};
      const start = String(fromCol || "").toUpperCase();
      const end = String(toCol || "").toUpperCase();
      if (!/^[A-Z]+$/.test(start) || !/^[A-Z]+$/.test(end)) {
        return "";
      }
      if (start.length > end.length || (start.length === end.length && start > end)) {
        return "";
      }
      const cells: string[] = [];
      let current = start;
      for (let i = 0; i < 1000; i++) {
        cells.push(row[current] || "");
        if (current === end) break;
        current = nextChar(current);
      }
      return cells.join(String(opts?.hash?.separator || " "));
    }
  );
  hb.registerHelper("regexpTest", (str: unknown, re: string) => {
    if (typeof str !== "string") return false;
    try {
      return new RegExp(re).test(str);
    } catch {
      return false;
    }
  });
  hb.registerHelper("regexpMatch", (str: unknown, re: string, opts: Handlebars.HelperOptions) => {
    if (typeof str !== "string") return "";
    const group = Number(opts?.hash?.group ?? 0);
    try {
      const m = new RegExp(re).exec(str);
      return m ? (m[group] ?? "") : "";
    } catch {
      return "";
    }
  });
  hb.registerHelper("match", (str: unknown, opts: Handlebars.HelperOptions) => {
    const text = String(str ?? "");
    for (const [val, re] of Object.entries((opts?.hash || {}) as Record<string, string>)) {
      try {
        if (new RegExp(re).test(text)) return val;
      } catch {
        continue;
      }
    }
    return null;
  });
  hb.registerHelper("findAbove", (col: string, opts: Handlebars.HelperOptions) => {
    let re: RegExp;
    try {
      re = new RegExp(String(opts?.hash?.regexp || ".+"));
    } catch {
      return null;
    }
    const sheet = (opts.data?.root?.SHEET as Array<Record<string, string>>) || [];
    let i = Number(opts.data?.root?.ROW?.index ?? 0) - 1;
    while (i >= 0) {
      const cell = sheet[i]?.[col] || "";
      const m = cell.match(re);
      if (m) {
        return opts?.hash?.group !== undefined ? (m[Number(opts.hash.group)] ?? "") : cell;
      }
      i--;
    }
    return null;
  });
  hb.registerHelper("findBelow", (col: string, opts: Handlebars.HelperOptions) => {
    let re: RegExp;
    try {
      re = new RegExp(String(opts?.hash?.regexp || ".+"));
    } catch {
      return null;
    }
    const sheet = (opts.data?.root?.SHEET as Array<Record<string, string>>) || [];
    let i = Number(opts.data?.root?.ROW?.index ?? 0) + 1;
    while (i < sheet.length) {
      const cell = sheet[i]?.[col] || "";
      const m = cell.match(re);
      if (m) {
        return opts?.hash?.group !== undefined ? (m[Number(opts.hash.group)] ?? "") : cell;
      }
      i++;
    }
    return null;
  });
  hb.registerHelper("acronym", (str: unknown) =>
    String(str ?? "")
      .replaceAll(/[^a-zA-Z ]/g, "")
      .split(" ")
      .filter((s) => s && !STOP_WORDS.has(s.toLowerCase()))
      .map((s) => s[0].toUpperCase())
      .join("")
  );
  hb.registerHelper("toLowerCase", (str: unknown) => String(str ?? "").toLowerCase());
  hb.registerHelper("toUpperCase", (str: unknown) => String(str ?? "").toUpperCase());
  hb.registerHelper("capitalize", (str: unknown) => {
    const s = String(str ?? "");
    return s ? s[0].toUpperCase() + s.slice(1).toLowerCase() : "";
  });

  const compiled = hb.compile(templateContent);
  const widest = rows.reduce((m, r) => Math.max(m, Object.keys(r).length - 1), 0);
  const cols = Array.from({ length: Math.max(26, widest) }, (_, i) => columnName(i));
  const colRefs = Object.fromEntries(cols.map((c) => [c, c]));

  const output: string[] = [];
  for (const row of rows) {
    let rendered = compiled({ ROW: row, SHEET: rows, ...colRefs });
    if (options.trim) rendered = rendered.trim();
    if (rendered) output.push(rendered);
  }
  if (options.reverse) output.reverse();
  return options.trim ? output.join("\n\n") : output.join("");
}

export function generateLedgerText(
  selected: StagedTransaction[],
  baseAccount: string,
  defaultCurrency: string,
  clubByDate: boolean,
  flagForReview = false
): string {
  const lines: string[] = [];

  const writeSingleTx = (tx: StagedTransaction) => {
    const dateFormatted = tx.date.replaceAll("/", "-");
    const shortNote = extractShortNote(tx.payee, tx.memo) || "Transaction";
    const curr = (tx.currency || defaultCurrency || "INR").trim();
    const rawAmt = Number(tx.amount || 0);
    const absAmt = Math.abs(rawAmt);
    const effectiveDebit = rawAmt < 0 ? !tx.is_debit : Boolean(tx.is_debit);
    const amtStr = `${absAmt.toFixed(2)} ${curr}`;
    const tagStr = tx.tags && tx.tags.length > 0 ? `  ; ${tx.tags.join(" ")}` : "";
    const flag = flagForReview || tx.flag_for_review ? "!" : "*";

    lines.push(`${dateFormatted} ${flag} ${JSON.stringify(shortNote)}${tagStr}`);
    if (tx.units && tx.units > 0 && tx.commodity) {
      const unitPrice = tx.price && tx.price > 0 ? tx.price : absAmt / tx.units;
      const isSell = tx.action === "sell" || !effectiveDebit;
      const acc = (tx.selected_account || "Assets:Investments").padEnd(40);
      if (isSell) {
        lines.push(
          `    ${acc}  -${tx.units.toFixed(4)} ${tx.commodity} {} @ ${unitPrice.toFixed(2)} ${curr}`
        );
        lines.push(`    ${baseAccount.padEnd(40)}   ${amtStr}`);
      } else {
        lines.push(
          `    ${acc}   ${tx.units.toFixed(4)} ${tx.commodity} {${unitPrice.toFixed(2)} ${curr}}`
        );
        lines.push(`    ${baseAccount.padEnd(40)}  -${amtStr}`);
      }
      lines.push("");
      return;
    }
    if (tx.splits && tx.splits.length > 0) {
      for (const sp of tx.splits) {
        if (!sp.account?.trim()) continue;
        const rawSp = Number(sp.amount || 0);
        const signedSp = effectiveDebit ? rawSp : -rawSp;
        const spAmt =
          signedSp < 0
            ? `-${Math.abs(signedSp).toFixed(2)} ${curr}`
            : `${signedSp.toFixed(2)} ${curr}`;
        lines.push(`    ${sp.account.trim().padEnd(40)}  ${spAmt}`);
      }
      lines.push(`    ${baseAccount.padEnd(40)}  ${effectiveDebit ? "-" : ""}${amtStr}`);
      lines.push("");
      return;
    }
    if (effectiveDebit) {
      lines.push(`    ${baseAccount.padEnd(40)}  -${amtStr}`);
      lines.push(`    ${(tx.selected_account || "Expenses:Unknown").padEnd(40)}   ${amtStr}`);
    } else {
      lines.push(`    ${baseAccount.padEnd(40)}   ${amtStr}`);
      lines.push(`    ${(tx.selected_account || "Income:Unknown").padEnd(40)}  -${amtStr}`);
    }
    lines.push("");
  };

  if (clubByDate) {
    const dateGroups = new Map<string, StagedTransaction[]>();

    for (const tx of selected) {
      const curr = (tx.currency || defaultCurrency || "INR").trim();
      const key = `${tx.date}__${curr}`;
      if (!dateGroups.has(key)) dateGroups.set(key, []);
      dateGroups.get(key)!.push(tx);
    }

    for (const [key, txs] of dateGroups.entries()) {
      if (txs.length === 1) {
        writeSingleTx(txs[0]);
        continue;
      }
      const [date, curr] = key.split("__");
      const allDebits = txs.every((t) =>
        Number(t.amount || 0) < 0 ? !t.is_debit : Boolean(t.is_debit)
      );
      const allCredits = txs.every((t) =>
        Number(t.amount || 0) < 0 ? Boolean(t.is_debit) : !t.is_debit
      );
      const anyFlagged = flagForReview || txs.some((t) => Boolean(t.flag_for_review));
      const flag = anyFlagged ? "!" : "*";
      const desc = allDebits
        ? `Consolidated Debits (${txs.length} items)`
        : allCredits
          ? `Consolidated Credits (${txs.length} items)`
          : `Consolidated Entries (${txs.length} items)`;

      lines.push(`${date.replaceAll("/", "-")} ${flag} ${JSON.stringify(desc)}`);
      let netDebitCents = 0;
      for (const tx of txs) {
        const rawAmt = Number(tx.amount || 0);
        const absCents = Math.round(Math.abs(rawAmt) * 100);
        const isDebit = rawAmt < 0 ? !tx.is_debit : Boolean(tx.is_debit);
        netDebitCents += isDebit ? absCents : -absCents;
        const fallbackAcc = isDebit ? "Expenses:Unknown" : "Income:Unknown";
        const acc = (tx.selected_account || fallbackAcc).padEnd(40);
        const absStr = (absCents / 100).toFixed(2);
        const amtStr = isDebit ? `${absStr} ${curr}` : `-${absStr} ${curr}`;
        let note = extractShortNote(tx.payee, tx.memo);
        if (tx.tags && tx.tags.length > 0) {
          note = note ? `${note} (${tx.tags.join(" ")})` : tx.tags.join(" ");
        }
        lines.push(`    ${acc}   ${amtStr}${note ? `  ; ${note}` : ""}`);
      }
      if (netDebitCents !== 0) {
        const netAbsStr = (Math.abs(netDebitCents) / 100).toFixed(2);
        const baseAmt = netDebitCents > 0 ? `-${netAbsStr} ${curr}` : `${netAbsStr} ${curr}`;
        lines.push(`    ${baseAccount.padEnd(40)}  ${baseAmt}`);
      }
      lines.push("");
    }
  } else {
    for (const tx of selected) writeSingleTx(tx);
  }

  return lines.join("\n");
}

export function rankStatementAccounts(
  accounts: ReadonlyArray<string>,
  headerContext: string,
  accountTfIdf: AccountTfIdfData | null = null
): string[] {
  const sourceCandidates = accounts.filter(
    (a) => a.startsWith("Assets:") || a.startsWith("Liabilities:")
  );
  const otherAccounts = accounts.filter(
    (a) => !a.startsWith("Assets:") && !a.startsWith("Liabilities:")
  );
  const all = [...sourceCandidates, ...otherAccounts];
  const header = headerContext.toLowerCase();
  if (!header.trim()) return all;

  const isCreditCardStmt =
    header.includes("credit card") ||
    header.includes("card statement") ||
    header.includes("statement of credit");
  const isBankStmt =
    header.includes("detailed statement") ||
    header.includes("withdrawal") ||
    header.includes("savings") ||
    header.includes("checking");

  const tfIdfScores = new Map<string, number>();
  if (accountTfIdf) {
    for (const [acc, score] of findMatch(header.slice(0, 1500), accountTfIdf)) {
      tfIdfScores.set(acc, score);
    }
  }

  const scoreAccount = (acc: string) => {
    let score = 0;
    const lower = acc.toLowerCase();
    const tokens = lower
      .split(/[:\s_-]+/)
      .filter((t) => t.length >= 3 && t !== "assets" && t !== "liabilities");
    for (const tok of tokens) {
      if (header.includes(tok)) score += 10;
    }
    const leaf = acc.split(":").pop()?.toLowerCase();
    if (leaf && leaf.length >= 3 && header.includes(leaf)) score += 25;

    if (isCreditCardStmt && lower.includes("creditcard")) score += 15;
    if (isBankStmt && (lower.includes("checking") || lower.includes("savings"))) score += 15;
    if (isBankStmt && lower.includes("creditcard")) score -= 10;

    score += (tfIdfScores.get(acc) || 0) * 20;
    return score;
  };

  return [...all].sort((a, b) => scoreAccount(b) - scoreAccount(a));
}

export function guessStatementAccount(
  accounts: ReadonlyArray<string>,
  headerContext: string,
  accountTfIdf: AccountTfIdfData | null = null
): string {
  const header = headerContext.toLowerCase();
  if (!header.trim()) return "";

  const ranked = rankStatementAccounts(accounts, headerContext, accountTfIdf);
  if (ranked.length > 0) {
    const first = ranked[0];
    const tokens = first
      .toLowerCase()
      .split(/[:\s_-]+/)
      .filter((t) => t.length >= 3 && t !== "assets" && t !== "liabilities");
    if (tokens.some((t) => header.includes(t))) return first;
  }

  if (header.includes("kotak") || header.includes("811")) return "Assets:Checking:Kotak";
  if (header.includes("icici")) {
    return header.includes("credit card")
      ? "Liabilities:CreditCard:ICICI"
      : "Assets:Checking:ICICI";
  }
  if (header.includes("axis")) return "Assets:Checking:Axis";
  if (header.includes("hdfc")) return "Assets:Checking:HDFC";
  if (header.includes("sbi")) return "Assets:Checking:SBI";
  return "";
}

export function getConfidenceBadge(
  tx: Pick<
    StagedTransaction,
    "confidence" | "confidence_score" | "matched_rule_name" | "suggested_account"
  >
): { label: string; tone: "high" | "med" | "low" } | null {
  const conf = tx.confidence || (tx.matched_rule_name ? "rule" : "");
  if (!conf && !tx.suggested_account) return null;

  let score = tx.confidence_score;
  if (score === undefined || score <= 0) {
    if (conf === "rule") score = 100;
    else if (conf === "historical") score = 85;
    else if (conf === "taxonomy") score = 70;
    else if (conf === "heuristic") score = 55;
    else if (conf === "manual") return null;
  }
  if (score === undefined || score <= 0) return null;

  const tone: "high" | "med" | "low" = score >= 80 ? "high" : score >= 55 ? "med" : "low";
  return { label: `${Math.min(100, Math.round(score))}%`, tone };
}

function matchPattern(pattern: string, matchType: string, text: string): boolean {
  const p = pattern.trim();
  if (!p) return true;
  const t = text.trim();
  if (matchType === "exact") return t.toLowerCase() === p.toLowerCase();
  if (matchType === "regex") {
    try {
      return new RegExp(p, "i").test(t);
    } catch {
      return false;
    }
  }
  return t.toLowerCase().includes(p.toLowerCase());
}

export function ruleMatchesCandidate(rule: ImportRule, tx: StagedTransaction): boolean {
  if (!rule.payee_pattern?.trim() && !rule.memo_pattern?.trim()) return false;
  if (rule.tx_type === "debit" && !tx.is_debit) return false;
  if (rule.tx_type === "credit" && tx.is_debit) return false;
  if (
    !matchPattern(rule.payee_pattern || "", rule.payee_match_type || "contains", tx.payee || "")
  ) {
    return false;
  }
  if (!matchPattern(rule.memo_pattern || "", rule.memo_match_type || "contains", tx.memo || "")) {
    return false;
  }
  return true;
}

export function evaluateRuleDryRun(
  rule: ImportRule,
  staged: ReadonlyArray<StagedTransaction>,
  existingRules: ReadonlyArray<ImportRule>
): { matchCount: number; overlappingRuleNames: string[] } {
  const matchedRows = staged.filter((tx) => ruleMatchesCandidate(rule, tx));
  const overlaps = new Set<string>();
  for (const existing of existingRules) {
    if (!existing.enabled || (rule.id && existing.id === rule.id)) continue;
    if (existing.priority <= rule.priority) {
      if (matchedRows.some((tx) => ruleMatchesCandidate(existing, tx))) {
        overlaps.add(existing.name);
      }
    }
  }
  return {
    matchCount: matchedRows.length,
    overlappingRuleNames: Array.from(overlaps)
  };
}
