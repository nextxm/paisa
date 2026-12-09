export interface StructuredPostingInput {
  account: string;
  amount: string;
  commodity: string;
  comment?: string;
}

export interface StructuredTransactionInput {
  dialect: string;
  date: string;
  status?: string; // "*", "!", or ""
  payee: string;
  narration: string;
  tags?: string; // space-separated tags/links e.g. "#trip ^inv-1"
  postings: StructuredPostingInput[];
}

function escapeQuotes(s: string): string {
  return s.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
}

function normalizeStatusFlag(status: string | undefined, isBeancount: boolean): string {
  const s = (status || "").trim().toLowerCase();
  if (s === "!" || s === "pending") return "!";
  if (s === "*" || s === "cleared") return "*";
  return isBeancount ? "*" : "";
}

function normalizeTagTokens(tags: string | undefined, isBeancount: boolean): string[] {
  const raw = (tags || "").trim();
  if (!raw) return [];
  return raw
    .split(/[\s,]+/)
    .map((t) => t.trim())
    .filter(Boolean)
    .map((t) => {
      if (t.startsWith("#") || t.startsWith("^")) return t;
      return isBeancount ? `#${t}` : `#${t}`;
    });
}

/**
 * Serializes a structured transaction into valid Beancount or Ledger/hledger syntax,
 * preserving status flags, payee/narration quotes, #tags/^links, and posting comments.
 */
export function serializeStructuredTransaction(input: StructuredTransactionInput): string {
  const isBeancount = (input.dialect || "").trim().toLowerCase() === "beancount";
  const date = (input.date || "").trim();
  const flag = normalizeStatusFlag(input.status, isBeancount);
  const payee = (input.payee || "").trim();
  const narration = (input.narration || "").trim();
  const tagTokens = normalizeTagTokens(input.tags, isBeancount);

  let header: string;
  if (isBeancount) {
    const parts = [date, flag];
    if (payee && narration) {
      parts.push(`"${escapeQuotes(payee)}"`, `"${escapeQuotes(narration)}"`);
    } else {
      parts.push(`"${escapeQuotes(payee || narration || "Transaction")}"`);
    }
    if (tagTokens.length > 0) {
      parts.push(...tagTokens);
    }
    header = parts.filter(Boolean).join(" ");
  } else {
    const desc =
      payee && narration ? `${payee} | ${narration}` : payee || narration || "Transaction";
    const parts = [date];
    if (flag) parts.push(flag);
    parts.push(desc);
    if (tagTokens.length > 0) {
      parts.push(`; ${tagTokens.join(" ")}`);
    }
    header = parts.filter(Boolean).join(" ");
  }

  const indent = isBeancount ? "  " : "    ";
  const sep = isBeancount ? "  " : "    ";
  const lines = input.postings
    .filter((p) => p.account.trim())
    .map((p) => {
      const acct = p.account.trim();
      const amt = p.amount.trim();
      const comm = p.commodity.trim();
      const comment = (p.comment || "").trim();
      let line = `${indent}${acct}`;
      if (amt) {
        line += `${sep}${amt}${comm ? ` ${comm}` : ""}`;
      }
      if (comment) {
        line += `  ; ${comment.replace(/^;\s*/, "")}`;
      }
      return line;
    });

  return [header, ...lines].join("\n");
}
