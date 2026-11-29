<script lang="ts">
  import { onMount } from "svelte";
  import {
    Check,
    Code2,
    Columns3,
    Copy,
    FilePlus2,
    Save,
    SlidersHorizontal,
    Sparkles,
    Trash2,
    Upload,
    WandSparkles
  } from "lucide-svelte";
  import {
    apiGet,
    authHeaders,
    formatMoney,
    loadRuntimeConfig,
    runtime,
    triggerSync
  } from "$lib/api";
  import AutocompleteInput from "./AutocompleteInput.svelte";
  import {
    asRows,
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
    type AccountTfIdfData,
    type ColumnMapping,
    type ImportPreset,
    type ImportPreviewRow,
    type ImportRule,
    type ImportTemplate,
    type StagedTransaction
  } from "$lib/import_helpers";
  import { parsePDFBuffer, parseSpreadsheetBuffer } from "$lib/statement_parsers";

  type ImportMode = "smart" | "template";
  let importMode = $state<ImportMode>("smart");

  // Shared metadata
  let accountTfIdf = $state<AccountTfIdfData | null>(null);
  let templates = $state<ImportTemplate[]>([]);
  let presets = $state<ImportPreset[]>([]);
  let ledgerFiles = $state<string[]>([]);

  // File & tabular state
  let uploadedFileName = $state("");
  let rawFileContent = $state("");
  let detectedFormat = $state<"csv" | "excel" | "pdf" | "ofx" | "qfx">("csv");
  let delimiter = $state(",");
  let tableData = $state<string[][]>([]);
  let tableRows = $state<Array<Record<string, string | number>>>([]);
  let columnCount = $state(0);
  let parseError = $state<string | null>(null);
  let statusMessage = $state<string | null>(null);
  let includeWarning = $state<string | null>(null);
  let lastImportBatch = $state<{
    target_file: string;
    committed_count: number;
    created_at: string;
  } | null>(null);
  let undoingImport = $state(false);
  let closingBalance = $state<{ date: string; amount: number; currency: string } | null>(null);
  let includeClosingBalance = $state(false);
  let lastImportedDate = $state("");
  let reviewQueueOpen = $state(false);
  let pendingTransactions = $state<
    Array<{
      transaction_id: string;
      date: string;
      payee: string;
      file_name: string;
      begin_line: number;
      end_line: number;
      postings: Array<{ account: string; amount: number; commodity: string; note?: string }>;
    }>
  >([]);
  let pendingLoading = $state(false);
  let approvingPending = $state(false);

  // ---- Smart Ingestion State ----
  let availableAccounts = $state<string[]>(runtime.accounts || []);
  let baseAccount = $state("");
  let baseAccountManuallyEdited = $state(false);
  let smartLoading = $state(false);
  let smartCommitting = $state(false);
  let stagedTransactions = $state<StagedTransaction[]>([]);
  let includedStaged = $state<boolean[]>([]);
  let stageFilter = $state<"all" | "ready" | "unassigned" | "duplicate" | "rule" | "suggested">(
    "all"
  );
  let rulePromptTx = $state<StagedTransaction | null>(null);
  let focusedRowPos = $state<number>(-1);
  const SMART_DRAFT_STORAGE_KEY = "paisa_smart_import_draft_v1";
  let draftHydrated = $state(false);
  let bulkAccount = $state("");
  let groupByDate = $state(true);
  let flagForReview = $state(true);
  let targetFile = $state("import.beancount");
  let smartPresetName = $state("");
  let smartDateFormat = $state("");
  let smartNumberFormat = $state("");
  let dateFormatAmbiguous = $state(false);
  let comparingDuplicateIndex = $state<number | null>(null);
  let savePresetName = $state("");
  let savePresetWithMapping = $state(false);

  // Column Mapper modal
  let columnMapping = $state<ColumnMapping | null>(null);
  let showColumnMapper = $state(false);
  let mapperAmountMode = $state<"split" | "single">("split");
  let mapperDraft = $state<ColumnMapping>({
    header_row: 0,
    date: 0,
    description: -1,
    debit: -1,
    credit: -1,
    amount: -1,
    dr_cr: -1,
    currency: -1
  });

  // Rule Studio modal
  let ruleStudioOpen = $state(false);
  let ruleTab = $state<"list" | "edit">("list");
  let rules = $state<ImportRule[]>([]);
  let rulesLoading = $state(false);
  let editingRule = $state<ImportRule>({
    name: "",
    priority: 100,
    enabled: true,
    payee_pattern: "",
    payee_match_type: "contains",
    memo_pattern: "",
    memo_match_type: "contains",
    tx_type: "any",
    target_account: "Expenses:Misc",
    tags: [],
    flag_for_review: false
  });
  let rawRuleTags = $state("");

  // Review Generated Ledger modal
  let reviewLedgerOpen = $state(false);
  let reviewLedgerContent = $state("");

  // ---- Classic Template Editor State ----
  let selectedTemplateName = $state("");
  let templateDraft = $state("");
  let saveTemplateAsName = $state("");
  let templateSaveModalOpen = $state(false);
  let selectedPresetName = $state("");
  let reverseRows = $state(false);
  let trimRows = $state(true);
  let previewRows = $state<ImportPreviewRow[]>([]);
  let includedPreviewRows = $state<boolean[]>([]);
  let renderedPreview = $state("");
  let previewRenderError = $state<string | null>(null);
  let saveToFileOpen = $state(false);
  let destinationFile = $state("");
  let savingToFile = $state(false);
  let newPresetName = $state("");

  const selectedTemplate = $derived(templates.find((t) => t.name === selectedTemplateName) ?? null);
  const selectedPreset = $derived(presets.find((p) => p.name === selectedPresetName) ?? null);

  const statementHeaderContext = $derived.by(() => {
    const parts: string[] = [];
    if (uploadedFileName) parts.push(uploadedFileName);
    if (rawFileContent) {
      const lines = rawFileContent.split(/\r?\n/);
      parts.push(...lines.slice(0, 100));
      if (lines.length > 100) parts.push(...lines.slice(-50));
    }
    for (let i = 0; i < Math.min(50, tableData.length); i++) {
      parts.push(tableData[i].join(" "));
    }
    return parts.join(" ").toLowerCase();
  });

  const orderedBaseAccounts = $derived(
    rankStatementAccounts(availableAccounts, statementHeaderContext, accountTfIdf)
  );

  const topSuggestedBaseAccount = $derived(
    guessStatementAccount(availableAccounts, statementHeaderContext, accountTfIdf)
  );

  $effect(() => {
    if (!baseAccountManuallyEdited && topSuggestedBaseAccount) {
      baseAccount = topSuggestedBaseAccount;
    }
  });

  const mapperHeaderColumns = $derived.by(() => {
    const row = tableData[mapperDraft.header_row] || [];
    const len = Math.max(row.length, columnCount);
    return Array.from({ length: len }, (_, idx) => {
      const label = String(row[idx] ?? "").trim();
      return {
        index: idx,
        label: label ? `Col ${idx + 1}: ${label}` : `Col ${idx + 1} (empty)`
      };
    });
  });

  const filteredStagedIndices = $derived.by(() =>
    stagedTransactions
      .map((tx, idx) => ({ tx, idx }))
      .filter(({ tx }) => {
        if (stageFilter === "duplicate") return Boolean(tx.is_duplicate);
        if (stageFilter === "unassigned") return !tx.selected_account;
        if (stageFilter === "ready") return !tx.is_duplicate && Boolean(tx.selected_account);
        if (stageFilter === "rule")
          return Boolean(tx.matched_rule_name || tx.confidence === "rule");
        if (stageFilter === "suggested")
          return !tx.selected_account && Boolean(tx.suggested_account);
        return true;
      })
      .map(({ idx }) => idx)
  );

  const ruleDryRun = $derived(
    ruleStudioOpen && ruleTab === "edit"
      ? evaluateRuleDryRun(editingRule, stagedTransactions, rules)
      : { matchCount: 0, overlappingRuleNames: [] }
  );

  $effect(() => {
    if (!draftHydrated || typeof localStorage === "undefined") return;
    try {
      if (stagedTransactions.length === 0) {
        localStorage.removeItem(SMART_DRAFT_STORAGE_KEY);
        return;
      }
      localStorage.setItem(
        SMART_DRAFT_STORAGE_KEY,
        JSON.stringify({
          uploadedFileName,
          detectedFormat,
          baseAccount,
          smartPresetName,
          targetFile,
          groupByDate,
          flagForReview,
          stagedTransactions,
          includedStaged
        })
      );
    } catch {
      // Ignore quota errors
    }
  });

  const selectedStagedCount = $derived(
    stagedTransactions.filter((_, i) => includedStaged[i]).length
  );
  const selectedPreviewCount = $derived(
    previewRows.filter((_, i) => includedPreviewRows[i]).length
  );
  const previewColumns = $derived.by(() => {
    const keys = new Set<string>();
    for (const r of previewRows) {
      for (const k of Object.keys(r.row || {})) {
        if (k !== "index") keys.add(k);
      }
    }
    return Array.from(keys).sort((a, b) => a.length - b.length || a.localeCompare(b));
  });

  $effect(() => {
    if (tableRows.length === 0 || !templateDraft.trim()) {
      renderedPreview = "";
      previewRenderError = null;
      return;
    }
    try {
      const selectedRows =
        previewRows.length === tableRows.length
          ? tableRows.filter((_, i) => includedPreviewRows[i])
          : tableRows;
      renderedPreview = renderTemplatePreview(
        templateDraft,
        selectedRows,
        { reverse: reverseRows, trim: trimRows },
        accountTfIdf
      );
      previewRenderError = null;
    } catch (e) {
      previewRenderError = e instanceof Error ? e.message : "Template render error";
    }
  });

  onMount(async () => {
    const [, tfIdfRes, tplRes, presetRes, filesRes, lastImportRes, lastPendingRes] =
      await Promise.all([
        !runtime.loaded || runtime.accounts.length === 0 ? loadRuntimeConfig() : Promise.resolve(),
        apiGet<AccountTfIdfData>("/api/account/tf_idf", { background: true }).catch(() => null),
        apiGet<{ templates?: ImportTemplate[] }>("/api/templates", { background: true }).catch(
          () => ({ templates: [] })
        ),
        apiGet<{ presets?: ImportPreset[] }>("/api/import/presets", { background: true }).catch(
          () => ({ presets: [] })
        ),
        apiGet<{ files?: Array<{ file_name?: string; name?: string }> }>("/api/editor/files", {
          background: true
        }).catch(() => ({ files: [] })),
        apiGet<{ last_import?: typeof lastImportBatch }>("/api/import/last", {
          background: true
        }).catch(() => ({ last_import: null })),
        apiGet<{ transactions?: typeof pendingTransactions }>("/api/import/pending", {
          background: true
        }).catch(() => ({ transactions: [] }))
      ]);
    lastImportBatch = lastImportRes.last_import ?? null;
    pendingTransactions = lastPendingRes.transactions ?? [];
    if (typeof localStorage !== "undefined") {
      try {
        const savedDraft = localStorage.getItem(SMART_DRAFT_STORAGE_KEY);
        if (savedDraft) {
          const parsed = JSON.parse(savedDraft) as {
            uploadedFileName?: string;
            detectedFormat?: typeof detectedFormat;
            baseAccount?: string;
            smartPresetName?: string;
            targetFile?: string;
            groupByDate?: boolean;
            flagForReview?: boolean;
            stagedTransactions?: StagedTransaction[];
            includedStaged?: boolean[];
          };
          if (Array.isArray(parsed.stagedTransactions) && parsed.stagedTransactions.length > 0) {
            uploadedFileName = parsed.uploadedFileName || "";
            detectedFormat = parsed.detectedFormat || "csv";
            baseAccount = parsed.baseAccount || "";
            smartPresetName = parsed.smartPresetName || "";
            targetFile = parsed.targetFile || "import.beancount";
            groupByDate = parsed.groupByDate ?? true;
            flagForReview = parsed.flagForReview ?? true;
            stagedTransactions = parsed.stagedTransactions;
            includedStaged =
              Array.isArray(parsed.includedStaged) &&
              parsed.includedStaged.length === parsed.stagedTransactions.length
                ? parsed.includedStaged
                : parsed.stagedTransactions.map(
                    (tx) => !tx.is_duplicate && Boolean(tx.selected_account)
                  );
            statusMessage = `Restored ${stagedTransactions.length} staged row(s) from draft.`;
          }
        }
      } catch {
        // Ignore corrupt draft
      }
      draftHydrated = true;
    }
    accountTfIdf = tfIdfRes;
    templates = tplRes.templates || [];
    presets = presetRes.presets || [];
    const mergedAccounts = new Set<string>(runtime.accounts || []);
    for (const acc of Object.keys(tfIdfRes?.index?.docs || {})) {
      if (acc) mergedAccounts.add(acc);
    }
    for (const p of presets) {
      for (const acc of Object.values(p.default_accounts || {})) {
        if (acc) mergedAccounts.add(acc);
      }
    }
    availableAccounts = Array.from(mergedAccounts).sort((a, b) => a.localeCompare(b));
    ledgerFiles = (filesRes.files || []).map((f) => f.file_name || f.name || "").filter(Boolean);
    if (ledgerFiles.length > 0) destinationFile = ledgerFiles[0];
    if (templates.length > 0) {
      selectedTemplateName = templates[0].name;
      templateDraft = templates[0].content || "";
      saveTemplateAsName = templates[0].name;
    }
    const generic = presets.find((p) => p.name === "Generic Bank CSV") || presets[0];
    if (generic) {
      selectedPresetName = generic.name;
      if (generic.delimiter) delimiter = generic.delimiter;
    }
  });

  async function parseFileToIngestPayload(file: File): Promise<{
    format: typeof detectedFormat;
    content: string;
    table: string[][];
    delim: string;
  }> {
    const ext = file.name.split(".").pop()?.toLowerCase();
    if (ext === "xlsx" || ext === "xls" || ext === "pdf") {
      const buffer = await file.arrayBuffer();
      const table =
        ext === "pdf" ? await parsePDFBuffer(buffer) : await parseSpreadsheetBuffer(buffer);
      return {
        format: ext === "pdf" ? "pdf" : "excel",
        content: toCSVContent(table),
        table,
        delim: ","
      };
    }
    const text = await file.text();
    if (ext === "ofx" || ext === "qfx" || text.includes("<OFX>") || text.includes("<STMTTRN>")) {
      return {
        format: ext === "qfx" ? "qfx" : "ofx",
        content: text,
        table: [],
        delim: ","
      };
    }
    const delim = ext === "tsv" || ext === "tab" ? "\t" : delimiter;
    const table = parseCSVText(text, delim);
    return {
      format: "csv",
      content: text,
      table,
      delim
    };
  }

  async function handleFileSelect(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const files = Array.from(input.files || []);
    if (files.length === 0) return;

    if (files.length > 1 && importMode === "smart") {
      smartLoading = true;
      parseError = null;
      statusMessage = null;
      includeWarning = null;
      rulePromptTx = null;
      focusedRowPos = -1;
      uploadedFileName = `${files.length} files (${files[0].name}, …)`;
      try {
        const combined: StagedTransaction[] = [];
        for (const f of files) {
          const parsed = await parseFileToIngestPayload(f);
          const res = await fetch("/api/import/statement", {
            method: "POST",
            headers: { "Content-Type": "application/json", ...authHeaders() },
            body: JSON.stringify({
              format: parsed.format,
              content:
                parsed.format === "csv" && parsed.table.length > 0
                  ? toCSVContent(parsed.table)
                  : parsed.content,
              delimiter: parsed.delim,
              date_format: smartDateFormat || undefined,
              number_format: smartNumberFormat || undefined,
              preset_name: smartPresetName || undefined,
              base_account: baseAccount
            })
          });
          if (res.ok) {
            const data = (await res.json()) as {
              transactions?: StagedTransaction[];
              suggested_base_account?: string;
            };
            if (!baseAccount && data.suggested_base_account) {
              baseAccount = data.suggested_base_account;
            }
            for (const tx of data.transactions || []) {
              combined.push(tx);
            }
          }
        }
        stagedTransactions = combined;
        includedStaged = combined.map((tx) => !tx.is_duplicate && Boolean(tx.selected_account));
        statusMessage = `Parsed ${combined.length} rows across ${files.length} statement files.`;
      } finally {
        smartLoading = false;
      }
      return;
    }

    const file = files[0];
    uploadedFileName = file.name;
    parseError = null;
    statusMessage = null;
    includeWarning = null;
    rulePromptTx = null;
    focusedRowPos = -1;
    columnMapping = null;
    showColumnMapper = false;
    baseAccountManuallyEdited = false;
    baseAccount = "";

    const ext = file.name.split(".").pop()?.toLowerCase();

    if (ext === "xlsx" || ext === "xls" || ext === "pdf") {
      try {
        const buffer = await file.arrayBuffer();
        if (ext === "pdf") {
          detectedFormat = "pdf";
          tableData = await parsePDFBuffer(buffer);
        } else {
          detectedFormat = "excel";
          tableData = await parseSpreadsheetBuffer(buffer);
        }
        columnCount = tableData[0]?.length || 0;
        tableRows = asRows(tableData);
        rawFileContent = toCSVContent(tableData);
      } catch (err) {
        parseError =
          err instanceof Error ? err.message : `Failed to parse ${ext.toUpperCase()} file`;
        tableData = [];
        tableRows = [];
        rawFileContent = "";
        return;
      }
    } else {
      rawFileContent = await file.text();

      if (
        ext === "ofx" ||
        ext === "qfx" ||
        rawFileContent.includes("<OFX>") ||
        rawFileContent.includes("<STMTTRN>")
      ) {
        detectedFormat = ext === "qfx" ? "qfx" : "ofx";
        tableData = [];
        tableRows = [];
        if (importMode === "smart") await runSmartIngest();
        return;
      }

      detectedFormat = "csv";
      if (ext === "tsv" || ext === "tab") {
        delimiter = "\t";
      }
      tableData = parseCSVText(rawFileContent, delimiter);
      columnCount = tableData[0]?.length || 0;
      tableRows = asRows(tableData);
    }

    const hint = (file.name + " " + rawFileContent.slice(0, 2000)).toLowerCase();
    for (const b of [
      { key: "kotak", name: "Kotak" },
      { key: "811", name: "Kotak" },
      { key: "icici", name: "ICICI" },
      { key: "sbi", name: "SBI" },
      { key: "hdfc", name: "HDFC" },
      { key: "chase", name: "Chase" }
    ]) {
      if (hint.includes(b.key)) {
        const foundPreset = presets.find((p) =>
          p.name.toLowerCase().includes(b.name.toLowerCase())
        );
        if (foundPreset) {
          selectedPresetName = foundPreset.name;
          if ((foundPreset as { preset_type?: string }).preset_type === "custom") {
            smartPresetName = foundPreset.name;
            if (foundPreset.delimiter && detectedFormat === "csv") {
              delimiter = foundPreset.delimiter;
              tableData = parseCSVText(rawFileContent, delimiter);
              columnCount = tableData[0]?.length || 0;
              tableRows = asRows(tableData);
            }
            if (foundPreset.date_format) smartDateFormat = foundPreset.date_format;
            const presetAcc =
              foundPreset.default_accounts?.account ||
              foundPreset.default_accounts?.asset ||
              foundPreset.default_accounts?.liability ||
              Object.values(foundPreset.default_accounts || {})[0];
            if (presetAcc && !baseAccount) baseAccount = presetAcc;
          }
        }
        const foundTpl = templates.find((t) => t.name.toLowerCase().includes(b.name.toLowerCase()));
        if (foundTpl) {
          selectedTemplateName = foundTpl.name;
          templateDraft = foundTpl.content || "";
          saveTemplateAsName = foundTpl.name;
        }
        break;
      }
    }

    if (importMode === "smart") {
      await runSmartIngest();
    } else if (importMode === "template") {
      await refreshImportPreview();
    }
  }

  function syncMapperDraft(mapping?: ColumnMapping | null) {
    if (mapping) {
      mapperDraft = { ...mapping };
      mapperAmountMode =
        mapping.amount >= 0 && mapping.debit < 0 && mapping.credit < 0 ? "single" : "split";
      return;
    }
    const firstNonEmpty = Math.max(
      0,
      tableData.findIndex((row) => row.some((c) => String(c ?? "").trim() !== ""))
    );
    mapperDraft = {
      header_row: firstNonEmpty,
      date: 0,
      description: columnCount > 1 ? 1 : -1,
      debit: columnCount > 2 ? 2 : -1,
      credit: columnCount > 3 ? 3 : -1,
      amount: -1,
      dr_cr: -1,
      currency: -1
    };
    mapperAmountMode = "split";
  }

  async function handleSmartPresetChange(name: string) {
    smartPresetName = name;
    columnMapping = null;
    const preset = presets.find((p) => p.name === name);
    if (preset) {
      if (preset.delimiter) {
        delimiter = preset.delimiter;
        if (rawFileContent && detectedFormat === "csv") {
          tableData = parseCSVText(rawFileContent, delimiter);
          columnCount = tableData[0]?.length || 0;
          tableRows = asRows(tableData);
        }
      }
      smartDateFormat = preset.date_format || "";
      smartNumberFormat = preset.column_mappings?.number_format || "";
      const presetAcc =
        preset.default_accounts?.account ||
        preset.default_accounts?.asset ||
        preset.default_accounts?.liability ||
        Object.values(preset.default_accounts || {})[0];
      if (presetAcc) baseAccount = presetAcc;
    } else {
      smartDateFormat = "";
    }
    if (rawFileContent.trim() || tableData.length > 0) {
      await runSmartIngest();
    }
  }

  async function runSmartIngest() {
    if (!rawFileContent.trim() && tableData.length === 0) return;
    smartLoading = true;
    parseError = null;
    statusMessage = null;
    comparingDuplicateIndex = null;
    try {
      const isTabular = detectedFormat !== "ofx" && detectedFormat !== "qfx";
      const contentToIngest =
        isTabular && tableData.length > 0 ? toCSVContent(tableData) : rawFileContent;
      const res = await fetch("/api/import/statement", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...authHeaders() },
        body: JSON.stringify({
          format: detectedFormat,
          content: contentToIngest,
          delimiter: detectedFormat === "csv" ? delimiter : ",",
          date_format: smartDateFormat || undefined,
          number_format: smartNumberFormat || undefined,
          preset_name: smartPresetName || undefined,
          base_account: baseAccount,
          column_mapping: columnMapping ?? undefined
        })
      });
      const data = (await res.json()) as {
        error?: string;
        message?: string;
        total_parsed?: number;
        auto_categorized?: number;
        possible_duplicates?: number;
        exact_duplicates?: number;
        in_batch_duplicates?: number;
        suggested_base_account?: string;
        closing_balance?: typeof closingBalance;
        last_imported_date?: string;
        date_format_ambiguous?: boolean;
        detected_mapping?: ColumnMapping;
        transactions?: StagedTransaction[];
      };
      if (!res.ok) {
        parseError = data.message || data.error || `Parse failed (${res.status})`;
        if (tableData.length > 0 && isTabular) {
          syncMapperDraft(columnMapping);
          showColumnMapper = true;
        }
        return;
      }

      closingBalance = data.closing_balance ?? null;
      lastImportedDate = data.last_imported_date || "";
      dateFormatAmbiguous = Boolean(data.date_format_ambiguous);
      if (!baseAccount && data.suggested_base_account) {
        baseAccount = data.suggested_base_account;
      }
      if (data.detected_mapping) syncMapperDraft(data.detected_mapping);

      stagedTransactions = (data.transactions || []).map((tx) => {
        if (!tx.selected_account && !tx.suggested_account && !tx.is_duplicate) {
          const query = extractShortNote(tx.payee, tx.memo);
          // Skip TF-IDF guessing if no meaningful payee remains (e.g. masked VPA only)
          if (query && !query.includes("@")) {
            const matches = findMatch(query, accountTfIdf);
            if (matches.length > 0) {
              const preferred = tx.is_debit
                ? matches.find(([acc, s]) => s >= 0.15 && acc.startsWith("Expenses:")) ||
                  matches.find(
                    ([acc, s]) =>
                      s >= 0.2 && (acc.startsWith("Liabilities:") || acc.startsWith("Assets:"))
                  )
                : matches.find(([acc, s]) => s >= 0.15 && acc.startsWith("Income:")) ||
                  matches.find(
                    ([acc, s]) =>
                      s >= 0.2 && (acc.startsWith("Assets:") || acc.startsWith("Liabilities:"))
                  );
              if (preferred) {
                return {
                  ...tx,
                  suggested_account: preferred[0],
                  selected_account: "",
                  confidence: "ai_suggested",
                  confidence_score: Math.min(99, Math.max(1, Math.round(preferred[1] * 100)))
                };
              }
            }
          }
        }
        return tx;
      });

      includedStaged = stagedTransactions.map(
        (tx) => !tx.is_duplicate && Boolean(tx.selected_account)
      );
      const suggestedCount = stagedTransactions.filter(
        (t) => !t.selected_account && Boolean(t.suggested_account)
      ).length;
      const exactDups = data.exact_duplicates ?? 0;
      const possibleDups = (data.possible_duplicates ?? 0) - exactDups;
      statusMessage = `Parsed ${data.total_parsed ?? stagedTransactions.length} rows (${data.auto_categorized ?? 0} rule-matched, ${suggestedCount} suggested, ${exactDups} exact duplicates, ${Math.max(0, possibleDups)} possible duplicates).`;
    } finally {
      smartLoading = false;
    }
  }

  async function applyColumnMapping() {
    columnMapping = {
      ...mapperDraft,
      debit: mapperAmountMode === "split" ? mapperDraft.debit : -1,
      credit: mapperAmountMode === "split" ? mapperDraft.credit : -1,
      amount: mapperAmountMode === "single" ? mapperDraft.amount : -1,
      dr_cr: mapperAmountMode === "single" ? mapperDraft.dr_cr : -1
    };

    if (savePresetWithMapping && savePresetName.trim()) {
      const colMap: Record<string, string> = {
        header_row: String(columnMapping.header_row),
        date: columnName(columnMapping.date)
      };
      if (columnMapping.description >= 0)
        colMap.description = columnName(columnMapping.description);
      if (columnMapping.debit >= 0) colMap.debit = columnName(columnMapping.debit);
      if (columnMapping.credit >= 0) colMap.credit = columnName(columnMapping.credit);
      if (columnMapping.amount >= 0) colMap.amount = columnName(columnMapping.amount);
      if (columnMapping.dr_cr >= 0) colMap.dr_cr = columnName(columnMapping.dr_cr);
      if (columnMapping.currency >= 0) colMap.currency = columnName(columnMapping.currency);
      if (smartNumberFormat) colMap.number_format = smartNumberFormat;

      const presetRes = await fetch("/api/import/presets", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...authHeaders() },
        body: JSON.stringify({
          name: savePresetName.trim(),
          column_mappings: colMap,
          date_format: smartDateFormat || "YYYY-MM-DD",
          delimiter: delimiter || ",",
          default_accounts: baseAccount.trim() ? { account: baseAccount.trim() } : {}
        })
      });
      if (presetRes.ok) {
        const pRes = await apiGet<{ presets?: ImportPreset[] }>("/api/import/presets").catch(
          () => ({
            presets: []
          })
        );
        presets = pRes.presets || [];
        smartPresetName = savePresetName.trim();
        savePresetWithMapping = false;
      }
    }

    await runSmartIngest();
    if (!parseError) showColumnMapper = false;
  }

  async function loadRules() {
    rulesLoading = true;
    try {
      const res = await apiGet<{ rules?: ImportRule[] }>("/api/rules").catch(() => ({ rules: [] }));
      rules = res.rules || [];
    } finally {
      rulesLoading = false;
    }
  }

  async function openRuleStudio(tx?: StagedTransaction) {
    ruleStudioOpen = true;
    if (tx) {
      if (tx.matched_rule_id || tx.matched_rule_name) {
        if (rules.length === 0) {
          await loadRules();
        } else {
          void loadRules();
        }
        const matched = rules.find(
          (r) =>
            (tx.matched_rule_id && r.id === tx.matched_rule_id) ||
            (tx.matched_rule_name && r.name === tx.matched_rule_name)
        );
        if (matched) {
          editingRule = { ...matched };
          rawRuleTags = (matched.tags || []).join(", ");
          ruleTab = "edit";
          return;
        }
      } else {
        void loadRules();
      }

      const payeeClean = extractShortNote(tx.payee, tx.memo);
      editingRule = {
        name: `Auto: ${payeeClean || tx.payee}`,
        priority: 100,
        enabled: true,
        payee_pattern: payeeClean || tx.payee,
        payee_match_type: "contains",
        memo_pattern: "",
        memo_match_type: "contains",
        tx_type: tx.is_debit ? "debit" : "credit",
        target_account: tx.selected_account || tx.suggested_account || "Expenses:Misc",
        tags: [],
        flag_for_review: false
      };
      rawRuleTags = "";
      ruleTab = "edit";
    } else {
      void loadRules();
      ruleTab = "list";
    }
  }

  async function saveRule() {
    if (!editingRule.name.trim() || !editingRule.target_account.trim()) return;
    editingRule.tags = rawRuleTags
      .split(",")
      .map((t) => t.trim())
      .filter(Boolean);
    const res = await fetch("/api/rules", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...authHeaders() },
      body: JSON.stringify(editingRule)
    });
    if (res.ok) {
      await loadRules();
      ruleTab = "list";
      if (stagedTransactions.length > 0) await runSmartIngest();
    }
  }

  async function deleteRule(id?: number) {
    if (!id) return;
    const res = await fetch(`/api/rules/${id}`, {
      method: "DELETE",
      headers: authHeaders()
    });
    if (res.ok) {
      rules = rules.filter((r) => r.id !== id);
      if (stagedTransactions.length > 0) await runSmartIngest();
    }
  }

  async function quickSaveRule(tx: StagedTransaction) {
    if (!tx.selected_account) return;
    const payeeClean = extractShortNote(tx.payee, tx.memo) || tx.payee;
    const ruleName = `Rule: ${payeeClean}`;
    const res = await fetch("/api/rules", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...authHeaders() },
      body: JSON.stringify({
        name: ruleName,
        payee_pattern: payeeClean,
        payee_match_type: "contains",
        tx_type: tx.is_debit ? "debit" : "credit",
        target_account: tx.selected_account,
        priority: 100,
        enabled: true
      })
    });
    if (res.ok) {
      const data = (await res.json().catch(() => ({}))) as { rule?: ImportRule };
      const savedName = data.rule?.name || ruleName;
      statusMessage = `Saved rule "${savedName}" -> ${tx.selected_account}`;
      stagedTransactions = stagedTransactions.map((t) => {
        const isSameTx = t === tx;
        const matchesPayee =
          !t.selected_account && t.payee.toLowerCase().includes(payeeClean.toLowerCase());
        if (isSameTx || matchesPayee) {
          return {
            ...t,
            selected_account: tx.selected_account,
            matched_rule_name: savedName,
            matched_rule_id: data.rule?.id ?? t.matched_rule_id,
            confidence: "rule"
          };
        }
        return t;
      });
    }
  }

  function applyBulkAccount(acc: string) {
    if (!acc) return;
    stagedTransactions = stagedTransactions.map((tx, idx) =>
      includedStaged[idx] ? { ...tx, selected_account: acc, confidence: "manual" } : tx
    );
    bulkAccount = "";
  }

  function acceptHighConfidenceSuggestions() {
    let accepted = 0;
    stagedTransactions = stagedTransactions.map((tx, idx) => {
      const score = tx.confidence_score ?? 0;
      const isHigh = score >= 80 || tx.confidence === "historical" || tx.confidence === "transfer";
      if (!tx.selected_account && tx.suggested_account && !tx.is_duplicate && isHigh) {
        accepted++;
        includedStaged[idx] = true;
        return { ...tx, selected_account: tx.suggested_account };
      }
      return tx;
    });
    statusMessage = `Accepted ${accepted} high-confidence suggestion(s).`;
  }

  function acceptAllSuggestions() {
    let accepted = 0;
    stagedTransactions = stagedTransactions.map((tx, idx) => {
      if (!tx.selected_account && tx.suggested_account && !tx.is_duplicate) {
        accepted++;
        includedStaged[idx] = true;
        return { ...tx, selected_account: tx.suggested_account };
      }
      return tx;
    });
    statusMessage = `Accepted ${accepted} suggested account(s).`;
  }

  function skipAllDuplicates() {
    let skipped = 0;
    includedStaged = stagedTransactions.map((tx, idx) => {
      if (tx.is_duplicate && includedStaged[idx]) {
        skipped++;
        return false;
      }
      return includedStaged[idx];
    });
    statusMessage = `Unchecked ${skipped} duplicate row(s).`;
  }

  function clearStagedDraft() {
    stagedTransactions = [];
    includedStaged = [];
    rulePromptTx = null;
    focusedRowPos = -1;
    uploadedFileName = "";
    rawFileContent = "";
    tableData = [];
    tableRows = [];
    if (typeof localStorage !== "undefined") {
      localStorage.removeItem(SMART_DRAFT_STORAGE_KEY);
    }
    statusMessage = "Cleared staged transactions.";
  }

  function handleWindowKeydown(e: KeyboardEvent) {
    if (importMode !== "smart" || stagedTransactions.length === 0) return;
    if (showColumnMapper || ruleStudioOpen || reviewLedgerOpen || reviewQueueOpen) return;
    const target = e.target as HTMLElement | null;
    const tag = target?.tagName?.toLowerCase();
    if (tag === "input" || tag === "textarea" || tag === "select" || target?.isContentEditable) {
      return;
    }
    const len = filteredStagedIndices.length;
    if (len === 0) return;

    if (e.key === "j" || e.key === "ArrowDown") {
      e.preventDefault();
      focusedRowPos = focusedRowPos < len - 1 ? focusedRowPos + 1 : 0;
    } else if (e.key === "k" || e.key === "ArrowUp") {
      e.preventDefault();
      focusedRowPos = focusedRowPos > 0 ? focusedRowPos - 1 : len - 1;
    } else if (e.key === "Enter" && focusedRowPos >= 0 && focusedRowPos < len) {
      const idx = filteredStagedIndices[focusedRowPos];
      const tx = stagedTransactions[idx];
      if (tx && !tx.selected_account && tx.suggested_account) {
        e.preventDefault();
        tx.selected_account = tx.suggested_account;
        includedStaged[idx] = !tx.is_duplicate;
      }
    } else if (e.key === "s" && focusedRowPos >= 0 && focusedRowPos < len) {
      e.preventDefault();
      const idx = filteredStagedIndices[focusedRowPos];
      includedStaged[idx] = !includedStaged[idx];
    }
  }

  function openReviewLedgerModal() {
    const selected = stagedTransactions.filter((_, i) => includedStaged[i]);
    if (selected.length === 0 || !baseAccount.trim()) return;
    reviewLedgerContent = generateLedgerText(
      selected,
      baseAccount.trim(),
      runtime.defaultCurrency || "INR",
      groupByDate,
      flagForReview
    );
    reviewLedgerOpen = true;
  }

  async function commitStaged(useRawReview = false) {
    const selected = stagedTransactions.filter((_, i) => includedStaged[i]);
    if (selected.length === 0 && (!useRawReview || !reviewLedgerContent.trim())) return;
    smartCommitting = true;
    try {
      const resolvedTarget = targetFile.trim() || "import.beancount";
      const res = await fetch("/api/import/commit", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...authHeaders() },
        body: JSON.stringify({
          base_account: baseAccount,
          commodity: runtime.defaultCurrency || "INR",
          group_by_date: groupByDate,
          flag_for_review: flagForReview,
          target_file: resolvedTarget,
          closing_balance: includeClosingBalance && closingBalance ? closingBalance : undefined,
          raw_content: useRawReview ? reviewLedgerContent : "",
          transactions: selected
        })
      });
      const data = (await res.json()) as {
        success?: boolean;
        committed_count?: number;
        target_file?: string;
        included_in_journal?: boolean;
        include_directive?: string;
        can_undo?: boolean;
        error?: { message?: string };
      };
      if (res.ok && data.success) {
        statusMessage = `Appended ${data.committed_count ?? selected.length} transactions to ${data.target_file || resolvedTarget}.`;
        parseError = null;
        if (data.included_in_journal === false && data.include_directive) {
          includeWarning = `Note: "${resolvedTarget}" is not included in your main journal yet. Add \`${data.include_directive}\` to your main journal so Paisa syncs and deduplicates these entries.`;
        } else {
          includeWarning = null;
        }
        if (data.can_undo) {
          lastImportBatch = {
            target_file: data.target_file || resolvedTarget,
            committed_count: data.committed_count ?? selected.length,
            created_at: new Date().toISOString()
          };
        }
        stagedTransactions = stagedTransactions.filter((_, i) => !includedStaged[i]);
        includedStaged = stagedTransactions.map(() => true);
        comparingDuplicateIndex = null;
        reviewLedgerOpen = false;
        void triggerSync({ journal: true });
      } else {
        parseError = data.error?.message || "Failed to commit transactions.";
      }
    } finally {
      smartCommitting = false;
    }
  }

  async function loadPendingImports() {
    pendingLoading = true;
    try {
      const res = await apiGet<{ transactions?: typeof pendingTransactions }>(
        "/api/import/pending",
        { background: true }
      ).catch(() => ({ transactions: [] }));
      pendingTransactions = res.transactions ?? [];
    } finally {
      pendingLoading = false;
    }
  }

  async function approvePendingItems(items: Array<{ file_name: string; begin_line: number }>) {
    if (items.length === 0 || approvingPending) return;
    approvingPending = true;
    try {
      const res = await fetch("/api/import/approve", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...authHeaders() },
        body: JSON.stringify({ items })
      });
      const data = (await res.json()) as { success?: boolean; approved_count?: number };
      if (res.ok && data.success) {
        const approvedKeys = new Set(items.map((it) => `${it.file_name}:${it.begin_line}`));
        pendingTransactions = pendingTransactions.filter(
          (tx) => !approvedKeys.has(`${tx.file_name}:${tx.begin_line}`)
        );
        statusMessage = `Approved ${data.approved_count ?? items.length} flagged transaction(s) (! -> *).`;
        void triggerSync({ journal: true });
      }
    } finally {
      approvingPending = false;
    }
  }

  function skipBeforeWatermark() {
    if (!lastImportedDate) return;
    let skipped = 0;
    includedStaged = stagedTransactions.map((tx, idx) => {
      if (tx.date <= lastImportedDate) {
        if (includedStaged[idx]) skipped++;
        return false;
      }
      return includedStaged[idx];
    });
    statusMessage = `Skipped ${skipped} row(s) on or before ${lastImportedDate}.`;
  }

  async function undoLastImport() {
    if (!lastImportBatch || undoingImport) return;
    undoingImport = true;
    parseError = null;
    try {
      const res = await fetch("/api/import/undo", {
        method: "POST",
        headers: authHeaders()
      });
      const data = (await res.json()) as {
        success?: boolean;
        reverted_count?: number;
        target_file?: string;
        error?: { message?: string };
      };
      if (res.ok && data.success) {
        statusMessage = `Reverted last import (${data.reverted_count ?? 0} entries removed from ${data.target_file}).`;
        lastImportBatch = null;
        includeWarning = null;
        void triggerSync({ journal: true });
      } else {
        parseError = data.error?.message || "Failed to undo last import.";
      }
    } finally {
      undoingImport = false;
    }
  }

  // ---- Classic Template Editor actions ----
  async function refreshImportPreview() {
    if (tableData.length === 0 || !selectedTemplateName) return;
    const res = await fetch("/api/import/preview", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...authHeaders() },
      body: JSON.stringify({
        template: selectedTemplateName,
        content: toCSVContent(tableData),
        delimiter,
        dry_run: true
      })
    });
    const data = (await res.json()) as {
      rows?: ImportPreviewRow[];
      error?: { message?: string };
    };
    if (!res.ok || data.error) {
      parseError = data.error?.message || "Failed to generate parsed preview";
      previewRows = [];
      includedPreviewRows = [];
      return;
    }
    parseError = null;
    previewRows = data.rows || [];
    includedPreviewRows = previewRows.map((r) => Boolean(r.valid));
  }

  async function saveTemplate(name: string) {
    const clean = name.trim();
    if (!clean) return;
    const res = await fetch("/api/templates/upsert", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...authHeaders() },
      body: JSON.stringify({ name: clean, content: templateDraft })
    });
    if (res.ok) {
      const r = await apiGet<{ templates?: ImportTemplate[] }>("/api/templates").catch(() => ({
        templates: []
      }));
      templates = r.templates || [];
      selectedTemplateName = clean;
      saveTemplateAsName = clean;
      templateSaveModalOpen = false;
      statusMessage = `Saved template "${clean}".`;
    }
  }

  async function deleteSelectedTemplate() {
    if (!selectedTemplate || selectedTemplate.template_type === "builtin") return;
    const res = await fetch("/api/templates/delete", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...authHeaders() },
      body: JSON.stringify({ name: selectedTemplate.name })
    });
    if (res.ok) {
      templates = templates.filter((t) => t.name !== selectedTemplate.name);
      selectedTemplateName = templates[0]?.name || "";
      templateDraft = templates[0]?.content || "";
      statusMessage = "Template deleted.";
    }
  }

  async function savePreset() {
    const clean = newPresetName.trim();
    if (!clean) return;
    const columnMappings = Object.fromEntries(
      Array.from({ length: columnCount }, (_, i) => [columnName(i), columnName(i)])
    );
    const res = await fetch("/api/import/presets", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...authHeaders() },
      body: JSON.stringify({
        name: clean,
        column_mappings: columnMappings,
        date_format: "",
        default_accounts: {},
        delimiter
      })
    });
    if (res.ok) {
      newPresetName = "";
      const r = await apiGet<{ presets?: ImportPreset[] }>("/api/import/presets").catch(() => ({
        presets: []
      }));
      presets = r.presets || [];
      selectedPresetName = clean;
      statusMessage = `Saved preset "${clean}".`;
    }
  }

  async function saveRenderedToFile() {
    if (!destinationFile.trim() || !renderedPreview.trim()) return;
    savingToFile = true;
    try {
      const res = await fetch("/api/editor/save", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...authHeaders() },
        body: JSON.stringify({
          name: destinationFile.trim(),
          content: renderedPreview,
          operation: "overwrite"
        })
      });
      const data = (await res.json()) as { saved?: boolean; message?: string };
      if (data.saved) {
        saveToFileOpen = false;
        statusMessage = `Saved rendered entries to ${destinationFile}.`;
        void triggerSync({ journal: true });
      } else {
        parseError = data.message || "Failed to save file.";
      }
    } finally {
      savingToFile = false;
    }
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<div class="space-y-4">
  <!-- Mode Switcher & Actions -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div
      class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5 text-xs"
    >
      <button
        type="button"
        onclick={() => (importMode = "smart")}
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md cursor-pointer {importMode ===
        'smart'
          ? 'bg-[var(--accent)] text-[var(--accent-fg)] font-semibold'
          : 'text-[var(--muted)] hover:text-[var(--text)]'}"
      >
        <WandSparkles class="w-3.5 h-3.5" />
        <span>Smart Ingestion</span>
      </button>
      <button
        type="button"
        onclick={() => {
          importMode = "template";
          if (tableData.length > 0 && previewRows.length === 0) void refreshImportPreview();
        }}
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md cursor-pointer {importMode ===
        'template'
          ? 'bg-[var(--accent)] text-[var(--accent-fg)] font-semibold'
          : 'text-[var(--muted)] hover:text-[var(--text)]'}"
      >
        <Code2 class="w-3.5 h-3.5" />
        <span>Template Editor</span>
      </button>
    </div>

    <div class="flex items-center gap-2">
      <button
        type="button"
        onclick={() => {
          reviewQueueOpen = true;
          void loadPendingImports();
        }}
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border border-[var(--border)] bg-[var(--surface)] hover:border-[var(--accent)] cursor-pointer"
      >
        <span>Review Queue ({pendingTransactions.length})</span>
      </button>
      <button
        type="button"
        onclick={() => openRuleStudio()}
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border border-[var(--border)] bg-[var(--surface)] hover:border-[var(--accent)] cursor-pointer"
      >
        <SlidersHorizontal class="w-3.5 h-3.5" />
        <span>Rule Studio</span>
      </button>
    </div>
  </div>

  {#if parseError}
    <div
      class="rounded-xl border border-[var(--loss)]/30 bg-[var(--loss)]/10 px-4 py-2.5 text-xs text-[var(--loss)] flex items-center justify-between gap-2"
    >
      <span>{parseError}</span>
      {#if tableData.length > 0 && detectedFormat !== "ofx" && detectedFormat !== "qfx"}
        <button
          type="button"
          onclick={() => {
            syncMapperDraft(columnMapping);
            showColumnMapper = true;
          }}
          class="px-2.5 py-1 rounded bg-[var(--surface)] border border-[var(--border)] text-[var(--text)] cursor-pointer shrink-0"
        >
          Map Columns
        </button>
      {/if}
    </div>
  {/if}

  {#if statusMessage}
    <div
      class="rounded-xl border border-[var(--gain)]/30 bg-[var(--gain)]/10 px-4 py-2 text-xs text-[var(--gain)]"
    >
      {statusMessage}
    </div>
  {/if}

  {#if includeWarning}
    <div
      class="rounded-xl border border-[var(--warning)]/40 bg-[var(--warning)]/10 px-4 py-2 text-xs text-[var(--warning)]"
    >
      {includeWarning}
    </div>
  {/if}

  {#if dateFormatAmbiguous}
    <div
      class="rounded-xl border border-[var(--warning)]/40 bg-[var(--warning)]/10 px-4 py-2 text-xs text-[var(--warning)] flex items-center justify-between gap-2"
    >
      <span>
        Dates in this statement are ambiguous (all day/month numbers are ≤ 12). Verify DD/MM vs
        MM/DD in Map Columns.
      </span>
      <button
        type="button"
        onclick={() => {
          syncMapperDraft(columnMapping);
          showColumnMapper = true;
        }}
        class="px-2 py-0.5 rounded bg-[var(--surface)] border border-[var(--border)] text-[var(--text)] cursor-pointer shrink-0"
      >
        Set Date Format
      </button>
    </div>
  {/if}

  {#if importMode === "smart"}
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
      <!-- Left Controls -->
      <div class="lg:col-span-4 space-y-4">
        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
        >
          <div class="font-semibold text-sm">1. Upload Statement</div>
          <label
            class="flex flex-col items-center justify-center gap-1.5 border border-dashed border-[var(--border)] hover:border-[var(--accent)] rounded-lg p-5 text-center cursor-pointer bg-[var(--surface-elevated)]/40"
          >
            <Upload class="w-5 h-5 text-[var(--muted)]" />
            <span class="font-medium"
              >{uploadedFileName || "Select CSV, TSV, TXT, Excel, PDF, OFX, or QFX"}</span
            >
            <span class="text-[11px] text-[var(--muted)]"
              >Skips header metadata, auto-detects format &amp; source account</span
            >
            <input
              type="file"
              multiple
              accept=".csv,.tsv,.txt,.ofx,.qfx,.xlsx,.xls,.pdf"
              onchange={handleFileSelect}
              class="hidden"
            />
          </label>
          {#if uploadedFileName}
            <div class="flex items-center justify-between text-[11px] text-[var(--muted)]">
              <span>File: <strong class="text-[var(--text)]">{uploadedFileName}</strong></span>
              <span class="px-1.5 py-0.5 rounded bg-[var(--surface-elevated)] uppercase font-mono"
                >{detectedFormat}</span
              >
            </div>
          {/if}
        </div>

        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
        >
          <div class="font-semibold text-sm">2. Statement Account &amp; Profile</div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="smart-preset"
              >Bank / CC / Broker Profile</label
            >
            <select
              id="smart-preset"
              value={smartPresetName}
              onchange={(e) =>
                handleSmartPresetChange((e.currentTarget as HTMLSelectElement).value)}
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
            >
              <option value="">Auto-detect format &amp; columns</option>
              {#each presets as p}
                <option value={p.name}>{p.name}</option>
              {/each}
            </select>
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="smart-base-acc"
              >Source / Bank Account</label
            >
            <AutocompleteInput
              id="smart-base-acc"
              value={baseAccount}
              suggestions={orderedBaseAccounts}
              placeholder={topSuggestedBaseAccount
                ? `Suggested: ${topSuggestedBaseAccount}`
                : "e.g. Assets:Checking:ICICI"}
              inputClass="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
              onChange={(next) => {
                baseAccount = next;
                baseAccountManuallyEdited = next.trim() !== "";
              }}
            />
            {#if topSuggestedBaseAccount && baseAccount !== topSuggestedBaseAccount}
              <div
                class="mt-1.5 flex items-center justify-between gap-2 text-[11px] text-[var(--muted)]"
              >
                <span class="truncate"
                  >Best guess: <strong class="text-[var(--text)]">{topSuggestedBaseAccount}</strong
                  ></span
                >
                <button
                  type="button"
                  onclick={() => {
                    baseAccount = topSuggestedBaseAccount;
                    baseAccountManuallyEdited = false;
                  }}
                  class="px-2 py-0.5 rounded bg-[var(--accent)]/15 text-[var(--accent)] font-medium cursor-pointer shrink-0"
                >
                  Use
                </button>
              </div>
            {/if}
            {#if lastImportedDate}
              <div
                class="mt-1.5 flex items-center justify-between gap-2 text-[11px] text-[var(--muted)]"
              >
                <span class="truncate"
                  >Last imported: <strong class="text-[var(--text)]">{lastImportedDate}</strong
                  ></span
                >
                {#if stagedTransactions.some((t) => t.date <= lastImportedDate)}
                  <button
                    type="button"
                    onclick={skipBeforeWatermark}
                    class="px-2 py-0.5 rounded border border-[var(--border)] hover:border-[var(--accent)] text-[var(--text)] cursor-pointer shrink-0"
                  >
                    Skip ≤ {lastImportedDate}
                  </button>
                {/if}
              </div>
            {/if}
          </div>

          <div class="flex items-end gap-2">
            <div class="w-20">
              <label class="block text-[var(--muted)] mb-1" for="smart-delim">Delimiter</label>
              <input
                id="smart-delim"
                type="text"
                maxlength="1"
                bind:value={delimiter}
                onblur={() => {
                  if (rawFileContent && detectedFormat === "csv") {
                    tableData = parseCSVText(rawFileContent, delimiter);
                    columnCount = tableData[0]?.length || 0;
                    tableRows = asRows(tableData);
                    void runSmartIngest();
                  }
                }}
                class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono outline-none"
              />
            </div>
            {#if tableData.length > 0 && detectedFormat !== "ofx" && detectedFormat !== "qfx"}
              <button
                type="button"
                onclick={() => {
                  syncMapperDraft(columnMapping);
                  showColumnMapper = true;
                }}
                class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
              >
                <Columns3 class="w-3.5 h-3.5" />
                <span>Map Columns</span>
              </button>
            {/if}
            <button
              type="button"
              disabled={smartLoading || (!rawFileContent && tableData.length === 0)}
              onclick={runSmartIngest}
              class="ml-auto px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer disabled:opacity-50"
            >
              {smartLoading ? "Parsing…" : "Re-analyze"}
            </button>
          </div>
        </div>

        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
        >
          <div class="font-semibold text-sm">3. Review &amp; Append to Ledger</div>
          <label class="flex items-center gap-2 text-[var(--muted)] cursor-pointer">
            <input type="checkbox" bind:checked={groupByDate} />
            <span>Create 1 entry per date (club entries)</span>
          </label>
          <label class="flex items-center gap-2 text-[var(--muted)] cursor-pointer">
            <input type="checkbox" bind:checked={flagForReview} />
            <span
              >Mark transactions with <code class="font-mono text-[var(--text)]">!</code> for review later</span
            >
          </label>
          {#if closingBalance}
            <label class="flex items-center gap-2 text-[var(--muted)] cursor-pointer">
              <input type="checkbox" bind:checked={includeClosingBalance} />
              <span>
                Append closing <code class="font-mono text-[var(--text)]">balance</code>
                ({closingBalance.date}:
                {formatMoney(closingBalance.amount)}
                {closingBalance.currency})
              </span>
            </label>
          {/if}
          <div>
            <label class="block text-[var(--muted)] mb-1" for="smart-target-file"
              >Save to file</label
            >
            <input
              id="smart-target-file"
              type="text"
              list="smart-target-files"
              bind:value={targetFile}
              placeholder="import.beancount"
              class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono outline-none"
            />
            <datalist id="smart-target-files">
              <option value="import.beancount"></option>
              {#each ledgerFiles as lf}
                <option value={lf}></option>
              {/each}
            </datalist>
          </div>
          {#if !runtime.readonly}
            <div class="grid grid-cols-1 gap-2">
              <button
                type="button"
                disabled={selectedStagedCount === 0 || !baseAccount.trim()}
                onclick={openReviewLedgerModal}
                class="w-full px-3 py-2 rounded-lg border border-[var(--accent)] text-[var(--accent)] font-medium hover:bg-[var(--accent)]/10 disabled:opacity-40 cursor-pointer"
              >
                Review / Edit Ledger ({selectedStagedCount})
              </button>
              <button
                type="button"
                disabled={selectedStagedCount === 0 || !baseAccount.trim() || smartCommitting}
                onclick={() => commitStaged(false)}
                class="w-full px-3 py-2 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium hover:opacity-90 disabled:opacity-40 cursor-pointer"
              >
                {smartCommitting ? "Committing…" : `Quick Commit (${selectedStagedCount})`}
              </button>
              {#if lastImportBatch}
                <button
                  type="button"
                  disabled={undoingImport}
                  onclick={undoLastImport}
                  class="w-full px-3 py-1.5 rounded-lg border border-[var(--loss)]/40 text-[var(--loss)] hover:bg-[var(--loss)]/10 disabled:opacity-40 cursor-pointer"
                >
                  {undoingImport
                    ? "Reverting…"
                    : `Undo Last Import (${lastImportBatch.committed_count})`}
                </button>
              {/if}
            </div>
          {/if}
        </div>
      </div>

      <!-- Right Staging Table -->
      <div class="lg:col-span-8">
        {#if stagedTransactions.length === 0}
          <div
            class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-10 text-center space-y-2"
          >
            <Sparkles class="w-8 h-8 text-[var(--muted)] mx-auto" />
            <p class="text-sm font-semibold">No Statement Staged</p>
            <p class="text-xs text-[var(--muted)]">
              Upload a bank statement (CSV, TXT, OFX, QFX) on the left to parse, detect duplicates,
              and auto-categorize transactions.
            </p>
          </div>
        {:else}
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
            <div class="px-4 py-3 border-b border-[var(--border)] space-y-2 text-xs">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex flex-wrap items-center gap-1.5">
                  {#each [{ id: "all", label: `All (${stagedTransactions.length})` }, { id: "ready", label: `Ready (${stagedTransactions.filter((t) => !t.is_duplicate && t.selected_account).length})` }, { id: "rule", label: `Rule (${stagedTransactions.filter((t) => t.matched_rule_name || t.confidence === "rule").length})` }, { id: "suggested", label: `Suggested (${stagedTransactions.filter((t) => !t.selected_account && t.suggested_account).length})` }, { id: "unassigned", label: `Unassigned (${stagedTransactions.filter((t) => !t.selected_account).length})` }, { id: "duplicate", label: `Duplicates (${stagedTransactions.filter((t) => t.is_duplicate).length})` }] as f}
                    <button
                      type="button"
                      onclick={() => {
                        stageFilter = f.id as typeof stageFilter;
                        focusedRowPos = -1;
                      }}
                      class="px-2.5 py-1 rounded-full border cursor-pointer {stageFilter === f.id
                        ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)] font-medium'
                        : 'border-[var(--border)] text-[var(--muted)] hover:text-[var(--text)]'}"
                    >
                      {f.label}
                    </button>
                  {/each}
                </div>

                <div class="flex items-center gap-1.5">
                  <input
                    type="text"
                    list="all-accounts-datalist"
                    bind:value={bulkAccount}
                    placeholder="Bulk assign account…"
                    class="px-2.5 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] outline-none w-44"
                  />
                  <button
                    type="button"
                    onclick={() => applyBulkAccount(bulkAccount)}
                    disabled={!bulkAccount || selectedStagedCount === 0}
                    class="px-2.5 py-1 rounded-md border border-[var(--border)] hover:border-[var(--accent)] disabled:opacity-40 cursor-pointer"
                  >
                    Apply
                  </button>
                </div>
              </div>

              <div class="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                <div class="flex flex-wrap items-center gap-1.5">
                  <button
                    type="button"
                    onclick={acceptHighConfidenceSuggestions}
                    class="px-2 py-0.5 rounded border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
                  >
                    Accept ≥ 80%
                  </button>
                  <button
                    type="button"
                    onclick={acceptAllSuggestions}
                    class="px-2 py-0.5 rounded border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
                  >
                    Accept All Suggested
                  </button>
                  <button
                    type="button"
                    onclick={skipAllDuplicates}
                    class="px-2 py-0.5 rounded border border-[var(--border)] hover:border-[var(--warning)] cursor-pointer"
                  >
                    Skip All Dups
                  </button>
                  <button
                    type="button"
                    onclick={clearStagedDraft}
                    class="px-2 py-0.5 rounded border border-[var(--border)] hover:border-[var(--loss)] text-[var(--muted)] hover:text-[var(--loss)] cursor-pointer"
                  >
                    Clear Staged
                  </button>
                </div>
                <span class="text-[var(--muted)] hidden sm:inline">
                  Keys: <code class="font-mono">j</code>/<code class="font-mono">k</code> move ·
                  <code class="font-mono">Enter</code> accept · <code class="font-mono">s</code> skip
                </span>
              </div>

              {#if rulePromptTx && rulePromptTx.selected_account && !runtime.readonly}
                {@const pNote =
                  extractShortNote(rulePromptTx.payee, rulePromptTx.memo) || rulePromptTx.payee}
                <div
                  class="rounded-lg border border-[var(--accent)]/40 bg-[var(--accent)]/10 px-3 py-1.5 flex flex-wrap items-center justify-between gap-2 text-[11px]"
                >
                  <span>
                    Always map <strong>{pNote}</strong> →
                    <code class="font-mono">{rulePromptTx.selected_account}</code>?
                  </span>
                  <div class="flex items-center gap-1.5">
                    <button
                      type="button"
                      onclick={async () => {
                        if (rulePromptTx) {
                          await quickSaveRule(rulePromptTx);
                          rulePromptTx = null;
                        }
                      }}
                      class="px-2 py-0.5 rounded bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
                    >
                      Save Rule
                    </button>
                    <button
                      type="button"
                      onclick={() => (rulePromptTx = null)}
                      class="px-2 py-0.5 rounded border border-[var(--border)] cursor-pointer"
                    >
                      Dismiss
                    </button>
                  </div>
                </div>
              {/if}
            </div>

            <datalist id="all-accounts-datalist">
              {#each availableAccounts as acc}
                <option value={acc}></option>
              {/each}
            </datalist>

            <div class="overflow-x-auto max-h-[600px] overflow-y-auto">
              <table class="w-full text-xs text-left">
                <thead
                  class="uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)] sticky top-0 z-10"
                >
                  <tr>
                    <th class="py-2 px-3">
                      <input
                        type="checkbox"
                        checked={stagedTransactions.length > 0 && includedStaged.every(Boolean)}
                        onchange={(e) => {
                          const checked = (e.currentTarget as HTMLInputElement).checked;
                          includedStaged = stagedTransactions.map(() => checked);
                        }}
                      />
                    </th>
                    <th class="py-2 px-3">Date</th>
                    <th class="py-2 px-3">Duplicate</th>
                    <th class="py-2 px-3">Payee / Memo</th>
                    <th class="py-2 px-3">Category Account</th>
                    <th class="py-2 px-3 text-right">Amount</th>
                    <th class="py-2 px-3 text-right">Rule</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-[var(--border)] tabular-nums">
                  {#each filteredStagedIndices as idx, pos}
                    {@const tx = stagedTransactions[idx]}
                    {@const confBadge = getConfidenceBadge(tx)}
                    <tr
                      onclick={() => (focusedRowPos = pos)}
                      class="hover:bg-[var(--surface-elevated)]/40 {tx.is_duplicate
                        ? 'opacity-65'
                        : ''} {focusedRowPos === pos
                        ? 'ring-1 ring-inset ring-[var(--accent)] bg-[var(--accent)]/5'
                        : ''}"
                    >
                      <td class="py-2 px-3">
                        <input type="checkbox" bind:checked={includedStaged[idx]} />
                      </td>
                      <td class="py-2 px-3 text-[var(--muted)] whitespace-nowrap">{tx.date}</td>
                      <td class="py-2 px-3 whitespace-nowrap">
                        {#if tx.is_duplicate}
                          <div class="flex items-center gap-1.5">
                            <span
                              class="px-1.5 py-0.5 rounded text-[10px] font-semibold {tx.duplicate_status ===
                              'exact'
                                ? 'bg-[var(--loss)]/15 text-[var(--loss)]'
                                : tx.duplicate_status === 'transfer'
                                  ? 'bg-[var(--accent)]/15 text-[var(--accent)]'
                                  : 'bg-[var(--warning)]/15 text-[var(--warning)]'}"
                              title={tx.duplicate_reason || "Possible duplicate"}
                            >
                              {tx.duplicate_status === "exact"
                                ? "Full Dup"
                                : tx.duplicate_status === "in_batch"
                                  ? "In-Batch"
                                  : tx.duplicate_status === "transfer"
                                    ? "Transfer"
                                    : "Possible"}
                            </span>
                            {#if tx.duplicate_match}
                              <button
                                type="button"
                                onclick={() =>
                                  (comparingDuplicateIndex =
                                    comparingDuplicateIndex === idx ? null : idx)}
                                class="px-1.5 py-0.5 rounded border border-[var(--border)] hover:border-[var(--accent)] text-[10px] cursor-pointer"
                              >
                                {comparingDuplicateIndex === idx ? "Hide" : "Compare"}
                              </button>
                            {/if}
                          </div>
                        {:else}
                          <span
                            class="px-1.5 py-0.5 rounded bg-[var(--surface-elevated)] text-[var(--muted)] text-[10px]"
                          >
                            New
                          </span>
                        {/if}
                      </td>
                      <td class="py-2 px-3 min-w-[200px] max-w-[280px]">
                        <div class="font-medium flex items-center gap-1.5">
                          <span class="truncate" title={tx.payee}>
                            {extractShortNote(tx.payee, tx.memo) || tx.payee || "—"}
                          </span>
                        </div>
                        {#if tx.memo || tx.payee}
                          <div
                            class="text-[11px] text-[var(--muted)] truncate"
                            title={tx.memo || tx.payee}
                          >
                            {tx.memo || tx.payee}
                          </div>
                        {/if}
                      </td>
                      <td class="py-2 px-3 min-w-[220px]">
                        <div class="flex items-center gap-1">
                          <input
                            type="text"
                            list="all-accounts-datalist"
                            bind:value={tx.selected_account}
                            onchange={() => {
                              if (
                                tx.selected_account &&
                                !tx.matched_rule_id &&
                                tx.confidence !== "rule"
                              ) {
                                rulePromptTx = tx;
                              }
                            }}
                            placeholder={tx.suggested_account || "Select account…"}
                            class="w-full px-2 py-1 rounded bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
                          />
                          {#if !tx.selected_account && tx.suggested_account}
                            <button
                              type="button"
                              title={`Accept suggestion: ${tx.suggested_account}`}
                              onclick={() => {
                                tx.selected_account = tx.suggested_account;
                                includedStaged[idx] = !tx.is_duplicate;
                              }}
                              class="p-1 rounded bg-[var(--accent)]/15 text-[var(--accent)] hover:bg-[var(--accent)]/25 cursor-pointer shrink-0"
                            >
                              <Check class="w-3.5 h-3.5" />
                            </button>
                          {/if}
                        </div>
                      </td>
                      <td
                        class="py-2 px-3 text-right font-semibold whitespace-nowrap {tx.is_debit
                          ? 'text-[var(--loss)]'
                          : 'text-[var(--gain)]'}"
                      >
                        <div>{tx.is_debit ? "-" : "+"}{formatMoney(tx.amount || 0)}</div>
                        {#if tx.units && tx.units > 0 && tx.commodity}
                          <div class="text-[10px] font-normal text-[var(--muted)]">
                            {tx.units.toFixed(4)}
                            {tx.commodity}
                            {#if tx.price && tx.price > 0}
                              @ {tx.price.toFixed(2)}
                            {/if}
                          </div>
                        {/if}
                      </td>
                      <td class="py-2 px-3 text-right whitespace-nowrap">
                        <div class="inline-flex items-center justify-end gap-1.5">
                          {#if tx.matched_rule_name || tx.confidence === "rule"}
                            <button
                              type="button"
                              onclick={() => openRuleStudio(tx)}
                              class="px-1.5 py-0.5 rounded bg-[var(--gain)]/15 text-[var(--gain)] text-[10px] font-medium max-w-[160px] truncate cursor-pointer hover:bg-[var(--gain)]/25"
                              title={tx.matched_rule_name
                                ? `Matched rule: ${tx.matched_rule_name} (click to edit)`
                                : "Matched rule (click to edit)"}
                            >
                              {tx.matched_rule_name ? `rule: ${tx.matched_rule_name}` : "rule"}
                            </button>
                          {:else if tx.confidence && tx.suggested_account}
                            <span
                              class="px-1.5 py-0.5 rounded bg-[var(--surface-elevated)] text-[var(--muted)] text-[10px]"
                              title={`Suggested via ${tx.confidence}`}
                            >
                              {tx.confidence === "ai_suggested" ? "tf-idf" : tx.confidence}
                            </span>
                          {/if}
                          {#if confBadge}
                            <span
                              class="px-1.5 py-0.5 rounded text-[10px] font-mono tabular-nums {confBadge.tone ===
                              'high'
                                ? 'bg-[var(--gain)]/15 text-[var(--gain)]'
                                : confBadge.tone === 'med'
                                  ? 'bg-[var(--accent)]/15 text-[var(--accent)]'
                                  : 'bg-[var(--warning)]/15 text-[var(--warning)]'}"
                              title={`Confidence: ${confBadge.label}`}
                            >
                              {confBadge.label}
                            </span>
                          {/if}
                          {#if tx.selected_account && !runtime.readonly && !tx.matched_rule_id && tx.confidence !== "rule"}
                            <button
                              type="button"
                              title="Quick save rule"
                              onclick={() => quickSaveRule(tx)}
                              class="p-1 rounded border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
                            >
                              <Save class="w-3 h-3" />
                            </button>
                          {/if}
                          <button
                            type="button"
                            title={tx.matched_rule_name || tx.confidence === "rule"
                              ? `Edit matched rule: ${tx.matched_rule_name || "rule"}`
                              : "Create rule in Rule Studio"}
                            onclick={() => openRuleStudio(tx)}
                            class="p-1 rounded border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
                          >
                            <SlidersHorizontal class="w-3 h-3" />
                          </button>
                        </div>
                      </td>
                    </tr>
                    {#if tx.is_duplicate && tx.duplicate_match && comparingDuplicateIndex === idx}
                      {@const match = tx.duplicate_match}
                      <tr class="bg-[var(--surface-elevated)]/50">
                        <td colspan="7" class="px-4 py-3">
                          <div class="grid grid-cols-1 md:grid-cols-2 gap-3 text-[11px]">
                            <div
                              class="rounded-lg border border-[var(--border)] bg-[var(--surface)] p-2.5 space-y-1"
                            >
                              <div class="font-semibold text-[var(--text)]">
                                Incoming Statement Entry
                              </div>
                              <div><span class="text-[var(--muted)]">Date:</span> {tx.date}</div>
                              <div>
                                <span class="text-[var(--muted)]">Account:</span>
                                {baseAccount || "—"}
                              </div>
                              <div>
                                <span class="text-[var(--muted)]">Amount:</span>
                                {tx.is_debit ? "-" : "+"}{formatMoney(tx.amount || 0)}
                                {tx.currency || ""}
                              </div>
                              <div>
                                <span class="text-[var(--muted)]">Description:</span>
                                {tx.payee}
                              </div>
                              <div>
                                <span class="text-[var(--muted)]">Category:</span>
                                {tx.selected_account || tx.suggested_account || "Unassigned"}
                              </div>
                            </div>
                            <div
                              class="rounded-lg border border-[var(--warning)]/40 bg-[var(--surface)] p-2.5 space-y-1"
                            >
                              <div class="flex items-center justify-between">
                                <span class="font-semibold text-[var(--warning)]"
                                  >Existing Ledger Match</span
                                >
                                <span class="text-[10px] text-[var(--muted)]"
                                  >{tx.duplicate_reason || ""}</span
                                >
                              </div>
                              <div><span class="text-[var(--muted)]">Date:</span> {match.date}</div>
                              <div>
                                <span class="text-[var(--muted)]">Account:</span>
                                {match.account || "—"}
                              </div>
                              <div>
                                <span class="text-[var(--muted)]">Amount:</span>
                                {formatMoney(match.amount || 0)}
                              </div>
                              <div>
                                <span class="text-[var(--muted)]">Description:</span>
                                {match.description || "—"}
                              </div>
                              <div>
                                <span class="text-[var(--muted)]">Category:</span>
                                {match.category || "—"}
                              </div>
                            </div>
                          </div>
                          <div class="mt-2 flex items-center justify-end gap-2">
                            <button
                              type="button"
                              onclick={() => {
                                includedStaged[idx] = false;
                                comparingDuplicateIndex = null;
                              }}
                              class="px-2.5 py-1 rounded border border-[var(--border)] hover:border-[var(--loss)] text-[var(--loss)] cursor-pointer"
                            >
                              Skip Duplicate
                            </button>
                            <button
                              type="button"
                              onclick={() => {
                                includedStaged[idx] = true;
                                comparingDuplicateIndex = null;
                              }}
                              class="px-2.5 py-1 rounded bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
                            >
                              Import Anyway
                            </button>
                          </div>
                        </td>
                      </tr>
                    {/if}
                  {/each}
                </tbody>
              </table>
            </div>
          </div>
        {/if}
      </div>
    </div>
  {:else if importMode === "template"}
    <!-- Classic Template Editor (Handlebars / Freemarker-style + Parsed Data + Rendered Postings) -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
      <!-- Left: Template Editor + Rendered Postings Preview -->
      <div class="lg:col-span-5 space-y-4">
        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
        >
          <div class="flex flex-wrap items-center gap-2">
            <select
              bind:value={selectedTemplateName}
              onchange={() => {
                const tpl = templates.find((t) => t.name === selectedTemplateName);
                templateDraft = tpl?.content || "";
                saveTemplateAsName = tpl?.name || "";
                if (tableData.length > 0) void refreshImportPreview();
              }}
              class="flex-1 min-w-[160px] px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
            >
              {#each templates as tpl}
                <option value={tpl.name}>
                  {tpl.name} ({tpl.template_type || "custom"})
                </option>
              {/each}
            </select>
            {#if !runtime.readonly}
              <button
                type="button"
                onclick={() => {
                  saveTemplateAsName = "";
                  templateSaveModalOpen = true;
                }}
                title="Create template"
                class="p-1.5 rounded-lg border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
              >
                <FilePlus2 class="w-3.5 h-3.5" />
              </button>
              <button
                type="button"
                disabled={selectedTemplate?.template_type === "builtin"}
                onclick={() => saveTemplate(selectedTemplateName)}
                title={selectedTemplate?.template_type === "builtin"
                  ? "Builtin templates cannot be overwritten"
                  : "Save template"}
                class="p-1.5 rounded-lg border border-[var(--border)] hover:border-[var(--accent)] disabled:opacity-40 cursor-pointer"
              >
                <Save class="w-3.5 h-3.5" />
              </button>
              <button
                type="button"
                disabled={selectedTemplate?.template_type === "builtin"}
                onclick={deleteSelectedTemplate}
                title="Delete custom template"
                class="p-1.5 rounded-lg border border-[var(--border)] hover:border-[var(--loss)] text-[var(--muted)] hover:text-[var(--loss)] disabled:opacity-40 cursor-pointer"
              >
                <Trash2 class="w-3.5 h-3.5" />
              </button>
            {/if}
          </div>

          <div>
            <div
              class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)] mb-1"
            >
              Template Editor (Handlebars)
            </div>
            <textarea
              bind:value={templateDraft}
              readonly={selectedTemplate?.template_type === "builtin" && runtime.readonly}
              spellcheck="false"
              rows="11"
              class="w-full p-3 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono text-[11px] leading-relaxed outline-none"
            ></textarea>
          </div>
        </div>

        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2.5 text-xs"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
              Rendered Postings Preview
            </span>
            <div class="flex items-center gap-1.5">
              <button
                type="button"
                disabled={!renderedPreview}
                onclick={() => navigator.clipboard.writeText(renderedPreview)}
                class="inline-flex items-center gap-1 px-2 py-1 rounded border border-[var(--border)] hover:border-[var(--accent)] disabled:opacity-40 cursor-pointer"
              >
                <Copy class="w-3 h-3" />
                <span>Copy</span>
              </button>
              {#if !runtime.readonly}
                <button
                  type="button"
                  disabled={!renderedPreview || selectedPreviewCount === 0}
                  onclick={() => (saveToFileOpen = true)}
                  class="inline-flex items-center gap-1 px-2.5 py-1 rounded bg-[var(--accent)] text-[var(--accent-fg)] font-medium disabled:opacity-40 cursor-pointer"
                >
                  <Save class="w-3 h-3" />
                  <span>Save to File</span>
                </button>
              {/if}
            </div>
          </div>
          {#if previewRenderError}
            <div class="p-2 rounded bg-[var(--loss)]/10 text-[var(--loss)]">
              {previewRenderError}
            </div>
          {/if}
          <pre
            class="p-3 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono text-[11px] leading-relaxed overflow-auto max-h-[340px] whitespace-pre-wrap">{renderedPreview ||
              "Upload a CSV file and select a template to preview generated postings."}</pre>
        </div>
      </div>

      <!-- Right: Upload, Presets, Parsed Data Table -->
      <div class="lg:col-span-7 space-y-4">
        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
        >
          <div class="flex flex-wrap items-end gap-3">
            <div class="flex-1 min-w-[200px]">
              <label class="block text-[var(--muted)] mb-1" for="tpl-file"
                >Statement CSV / TXT</label
              >
              <input
                id="tpl-file"
                type="file"
                accept=".csv,.txt"
                onchange={handleFileSelect}
                class="text-xs"
              />
            </div>
            <div class="w-44">
              <label class="block text-[var(--muted)] mb-1" for="tpl-preset">Preset</label>
              <select
                id="tpl-preset"
                bind:value={selectedPresetName}
                onchange={() => {
                  if (selectedPreset?.delimiter) delimiter = selectedPreset.delimiter;
                  if (rawFileContent) {
                    tableData = parseCSVText(rawFileContent, delimiter);
                    columnCount = tableData[0]?.length || 0;
                    tableRows = asRows(tableData);
                    void refreshImportPreview();
                  }
                }}
                class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                {#each presets as p}
                  <option value={p.name}>{p.name}</option>
                {/each}
              </select>
            </div>
            <div class="w-20">
              <label class="block text-[var(--muted)] mb-1" for="tpl-delim">Delimiter</label>
              <input
                id="tpl-delim"
                type="text"
                maxlength="1"
                bind:value={delimiter}
                onblur={() => {
                  if (rawFileContent) {
                    tableData = parseCSVText(rawFileContent, delimiter);
                    columnCount = tableData[0]?.length || 0;
                    tableRows = asRows(tableData);
                    void refreshImportPreview();
                  }
                }}
                class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono"
              />
            </div>
          </div>

          <div
            class="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-[var(--border)]/60"
          >
            <div class="flex items-center gap-4">
              <label class="inline-flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" bind:checked={reverseRows} />
                <span>Reverse</span>
              </label>
              <label class="inline-flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" bind:checked={trimRows} />
                <span>Trim</span>
              </label>
            </div>
            {#if !runtime.readonly}
              <div class="flex items-center gap-1.5">
                <input
                  type="text"
                  bind:value={newPresetName}
                  placeholder="Save preset as…"
                  class="px-2 py-1 rounded bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
                />
                <button
                  type="button"
                  onclick={savePreset}
                  disabled={!newPresetName.trim()}
                  class="px-2.5 py-1 rounded border border-[var(--border)] hover:border-[var(--accent)] disabled:opacity-40 cursor-pointer"
                >
                  Save Preset
                </button>
              </div>
            {/if}
          </div>
        </div>

        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
          <div
            class="px-4 py-2.5 border-b border-[var(--border)] flex items-center justify-between text-xs"
          >
            <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">
              Parsed Data ({previewRows.length} rows · {selectedPreviewCount} selected)
            </span>
            <button
              type="button"
              disabled={tableData.length === 0}
              onclick={refreshImportPreview}
              class="px-2.5 py-1 rounded border border-[var(--border)] hover:border-[var(--accent)] disabled:opacity-40 cursor-pointer"
            >
              Validate Rows
            </button>
          </div>
          {#if previewRows.length === 0}
            <div class="p-8 text-center text-xs text-[var(--muted)]">
              Upload a CSV/TXT file to inspect parsed rows and validation status.
            </div>
          {:else}
            <div class="overflow-x-auto max-h-[540px] overflow-y-auto">
              <table class="w-full text-xs text-left">
                <thead
                  class="uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)] sticky top-0 z-10"
                >
                  <tr>
                    <th class="py-2 px-3">
                      <input
                        type="checkbox"
                        checked={previewRows.length > 0 && includedPreviewRows.every(Boolean)}
                        onchange={(e) => {
                          const checked = (e.currentTarget as HTMLInputElement).checked;
                          includedPreviewRows = previewRows.map(() => checked);
                        }}
                      />
                    </th>
                    <th class="py-2 px-3">Status</th>
                    {#each previewColumns as col}
                      <th class="py-2 px-3">{col}</th>
                    {/each}
                  </tr>
                </thead>
                <tbody class="divide-y divide-[var(--border)]">
                  {#each previewRows as row, idx}
                    <tr class="hover:bg-[var(--surface-elevated)]/40">
                      <td class="py-1.5 px-3 whitespace-nowrap">
                        <label class="inline-flex items-center gap-1.5">
                          <input type="checkbox" bind:checked={includedPreviewRows[idx]} />
                          <span class="font-mono text-[var(--muted)]">{row.index}</span>
                        </label>
                      </td>
                      <td class="py-1.5 px-3">
                        {#if row.valid}
                          <span
                            class="px-1.5 py-0.5 rounded bg-[var(--gain)]/15 text-[var(--gain)] text-[10px] font-semibold"
                            >valid</span
                          >
                        {:else}
                          <span
                            class="px-1.5 py-0.5 rounded bg-[var(--loss)]/15 text-[var(--loss)] text-[10px] font-semibold"
                            >invalid</span
                          >
                          {#if row.errors?.length}
                            <div class="text-[10px] text-[var(--loss)] mt-0.5">
                              {row.errors.join("; ")}
                            </div>
                          {/if}
                        {/if}
                      </td>
                      {#each previewColumns as col}
                        <td class="py-1.5 px-3 max-w-[180px] truncate">{row.row?.[col] || ""}</td>
                      {/each}
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </div>
      </div>
    </div>
  {/if}
</div>

<!-- Column Mapper Modal -->
{#if showColumnMapper}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-3xl rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden text-xs"
    >
      <div class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between">
        <span class="text-sm font-semibold">Map Statement Columns</span>
        <button
          type="button"
          onclick={() => (showColumnMapper = false)}
          class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer">✕</button
        >
      </div>
      <div class="p-4 space-y-4 max-h-[75vh] overflow-y-auto">
        <div>
          <div class="font-semibold mb-1">1. Header Row (click a row to select)</div>
          <div class="border border-[var(--border)] rounded-lg overflow-auto max-h-44">
            <table class="w-full text-[11px] text-left">
              <tbody>
                {#each tableData.slice(0, 80) as row, idx}
                  <tr
                    onclick={() => (mapperDraft.header_row = idx)}
                    class="cursor-pointer border-b border-[var(--border)]/50 {mapperDraft.header_row ===
                    idx
                      ? 'bg-[var(--accent)]/15 font-semibold'
                      : 'hover:bg-[var(--surface-elevated)]'}"
                  >
                    <td class="py-1 px-2 whitespace-nowrap text-[var(--muted)]">Row {idx + 1}</td>
                    {#each row.slice(0, 8) as cell}
                      <td class="py-1 px-2 max-w-[130px] truncate">{cell}</td>
                    {/each}
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label class="block text-[var(--muted)] mb-1" for="cm-date"
              >Date Column (required)</label
            >
            <select
              id="cm-date"
              bind:value={mapperDraft.date}
              class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
            >
              {#each mapperHeaderColumns as col}
                <option value={col.index}>{col.label}</option>
              {/each}
            </select>
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="cm-desc"
              >Description / Payee Column</label
            >
            <select
              id="cm-desc"
              bind:value={mapperDraft.description}
              class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
            >
              <option value={-1}>— None —</option>
              {#each mapperHeaderColumns as col}
                <option value={col.index}>{col.label}</option>
              {/each}
            </select>
          </div>
        </div>

        <div class="flex items-center gap-4">
          <span class="font-semibold">Amount Format:</span>
          <label class="inline-flex items-center gap-1.5 cursor-pointer">
            <input type="radio" value="split" bind:group={mapperAmountMode} />
            <span>Separate Debit &amp; Credit</span>
          </label>
          <label class="inline-flex items-center gap-1.5 cursor-pointer">
            <input type="radio" value="single" bind:group={mapperAmountMode} />
            <span>Single Amount (+ optional Dr/Cr)</span>
          </label>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          {#if mapperAmountMode === "split"}
            <div>
              <label class="block text-[var(--muted)] mb-1" for="cm-deb">Debit / Outflow</label>
              <select
                id="cm-deb"
                bind:value={mapperDraft.debit}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value={-1}>— None —</option>
                {#each mapperHeaderColumns as col}
                  <option value={col.index}>{col.label}</option>
                {/each}
              </select>
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="cm-cred">Credit / Inflow</label>
              <select
                id="cm-cred"
                bind:value={mapperDraft.credit}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value={-1}>— None —</option>
                {#each mapperHeaderColumns as col}
                  <option value={col.index}>{col.label}</option>
                {/each}
              </select>
            </div>
          {:else}
            <div>
              <label class="block text-[var(--muted)] mb-1" for="cm-amt">Amount Column</label>
              <select
                id="cm-amt"
                bind:value={mapperDraft.amount}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value={-1}>— None —</option>
                {#each mapperHeaderColumns as col}
                  <option value={col.index}>{col.label}</option>
                {/each}
              </select>
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="cm-drcr">Dr / Cr Indicator</label>
              <select
                id="cm-drcr"
                bind:value={mapperDraft.dr_cr}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value={-1}>— None —</option>
                {#each mapperHeaderColumns as col}
                  <option value={col.index}>{col.label}</option>
                {/each}
              </select>
            </div>
          {/if}
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 pt-2 border-t border-[var(--border)]">
          <div>
            <label class="block text-[var(--muted)] mb-1" for="cm-date-fmt">Date Format</label>
            <select
              id="cm-date-fmt"
              bind:value={smartDateFormat}
              class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
            >
              <option value="">Auto-detect</option>
              <option value="DD/MM/YYYY">DD/MM/YYYY</option>
              <option value="MM/DD/YYYY">MM/DD/YYYY</option>
              <option value="YYYY-MM-DD">YYYY-MM-DD</option>
              <option value="DD-MM-YYYY">DD-MM-YYYY</option>
              <option value="DD-MM-YY">DD-MM-YY</option>
              <option value="D MMM YYYY">D MMM YYYY</option>
              <option value="DD-MMM-YYYY">DD-MMM-YYYY</option>
            </select>
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="cm-num-fmt">Number Format</label>
            <select
              id="cm-num-fmt"
              bind:value={smartNumberFormat}
              class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
            >
              <option value="">Auto / 1,234.56</option>
              <option value="1,234.56">1,234.56 (US/IN)</option>
              <option value="1.234,56">1.234,56 (EU)</option>
            </select>
          </div>
          <div class="space-y-1.5">
            <label class="inline-flex items-center gap-1.5 cursor-pointer">
              <input type="checkbox" bind:checked={savePresetWithMapping} />
              <span class="font-medium">Save as Bank / CC / Broker Profile</span>
            </label>
            {#if savePresetWithMapping}
              <input
                type="text"
                bind:value={savePresetName}
                placeholder="e.g. HDFC Savings CSV"
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
              />
            {/if}
          </div>
        </div>
      </div>
      <div class="px-4 py-3 border-t border-[var(--border)] flex items-center justify-between">
        <button
          type="button"
          onclick={async () => {
            columnMapping = null;
            await runSmartIngest();
            showColumnMapper = false;
          }}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer"
        >
          Reset to Auto-Detect
        </button>
        <div class="flex items-center gap-2">
          <button
            type="button"
            onclick={() => (showColumnMapper = false)}
            class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer"
          >
            Cancel
          </button>
          <button
            type="button"
            onclick={applyColumnMapping}
            class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
          >
            Apply &amp; Parse
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

<!-- Rule Studio Modal -->
{#if ruleStudioOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-2xl rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden text-xs"
    >
      <div class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between">
        <span class="text-sm font-semibold">Rule Studio</span>
        <div class="flex items-center gap-2">
          <button
            type="button"
            onclick={() => (ruleTab = "list")}
            class="px-2.5 py-1 rounded {ruleTab === 'list'
              ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
              : 'border border-[var(--border)]'} cursor-pointer"
          >
            Rules ({rules.length})
          </button>
          <button
            type="button"
            onclick={() => {
              editingRule = {
                name: "",
                priority: 100,
                enabled: true,
                payee_pattern: "",
                payee_match_type: "contains",
                memo_pattern: "",
                memo_match_type: "contains",
                tx_type: "any",
                target_account: "Expenses:Misc",
                tags: [],
                flag_for_review: false
              };
              rawRuleTags = "";
              ruleTab = "edit";
            }}
            class="px-2.5 py-1 rounded {ruleTab === 'edit'
              ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
              : 'border border-[var(--border)]'} cursor-pointer"
          >
            New Rule
          </button>
          <button
            type="button"
            onclick={() => (ruleStudioOpen = false)}
            class="ml-2 text-[var(--muted)] hover:text-[var(--text)] cursor-pointer">✕</button
          >
        </div>
      </div>

      <div class="p-4 max-h-[70vh] overflow-y-auto">
        {#if ruleTab === "list"}
          {#if rulesLoading}
            <div class="py-6 text-center text-[var(--muted)]">Loading rules…</div>
          {:else if rules.length === 0}
            <div class="py-6 text-center text-[var(--muted)]">
              No auto-categorization rules yet.
            </div>
          {:else}
            <div class="divide-y divide-[var(--border)]">
              {#each rules as r}
                <div class="py-2.5 flex items-center justify-between gap-3">
                  <div class="min-w-0">
                    <div class="font-semibold truncate">{r.name}</div>
                    <div class="text-[11px] text-[var(--muted)] truncate">
                      Payee {r.payee_match_type}: "{r.payee_pattern}" →
                      <span class="font-mono">{r.target_account}</span>
                    </div>
                  </div>
                  <div class="flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      onclick={() => {
                        editingRule = { ...r };
                        rawRuleTags = (r.tags || []).join(", ");
                        ruleTab = "edit";
                      }}
                      class="px-2 py-1 rounded border border-[var(--border)] cursor-pointer"
                    >
                      Edit
                    </button>
                    <button
                      type="button"
                      onclick={() => deleteRule(r.id)}
                      class="px-2 py-1 rounded border border-[var(--border)] text-[var(--loss)] cursor-pointer"
                    >
                      Delete
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        {:else}
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-name">Rule Name</label>
              <input
                id="rule-name"
                type="text"
                bind:value={editingRule.name}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-acc">Target Account</label>
              <input
                id="rule-acc"
                type="text"
                list="all-accounts-datalist"
                bind:value={editingRule.target_account}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-payee">Payee Pattern</label>
              <input
                id="rule-payee"
                type="text"
                bind:value={editingRule.payee_pattern}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-match">Match Type</label>
              <select
                id="rule-match"
                bind:value={editingRule.payee_match_type}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value="contains">Contains</option>
                <option value="exact">Exact</option>
                <option value="regex">Regex</option>
              </select>
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-txtype"
                >Transaction Type</label
              >
              <select
                id="rule-txtype"
                bind:value={editingRule.tx_type}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value="any">Any</option>
                <option value="debit">Debit (Outflow)</option>
                <option value="credit">Credit (Inflow)</option>
              </select>
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-tags"
                >Tags (comma separated)</label
              >
              <input
                id="rule-tags"
                type="text"
                bind:value={rawRuleTags}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </div>
          </div>
          {#if stagedTransactions.length > 0}
            <div
              class="mt-3 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/50 px-3 py-2 text-[11px] flex flex-wrap items-center justify-between gap-2"
            >
              <span>
                Dry-run: matches <strong>{ruleDryRun.matchCount}</strong> staged row(s)
              </span>
              {#if ruleDryRun.overlappingRuleNames.length > 0}
                <span class="text-[var(--warning)]">
                  Overlaps higher/equal priority rule(s): {ruleDryRun.overlappingRuleNames.join(
                    ", "
                  )}
                </span>
              {/if}
            </div>
          {/if}
          <div class="mt-4 flex justify-end gap-2">
            <button
              type="button"
              onclick={() => (ruleTab = "list")}
              class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer"
              >Cancel</button
            >
            <button
              type="button"
              onclick={saveRule}
              class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
              >Save Rule</button
            >
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}

<!-- Review Generated Ledger Modal -->
{#if reviewLedgerOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-3xl rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden text-xs"
    >
      <div class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between">
        <span class="text-sm font-semibold">Review &amp; Edit Generated Ledger Entries</span>
        <button
          type="button"
          onclick={() => (reviewLedgerOpen = false)}
          class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer">✕</button
        >
      </div>
      <div class="p-4 space-y-3">
        <div class="flex items-center justify-between">
          <span class="text-[var(--muted)]"
            >Edit generated postings before appending to your journal:</span
          >
          <label class="inline-flex items-center gap-1.5 cursor-pointer">
            <input
              type="checkbox"
              bind:checked={groupByDate}
              onchange={() => {
                const selected = stagedTransactions.filter((_, i) => includedStaged[i]);
                reviewLedgerContent = generateLedgerText(
                  selected,
                  baseAccount.trim(),
                  runtime.defaultCurrency || "INR",
                  groupByDate,
                  flagForReview
                );
              }}
            />
            <span>1 entry per date</span>
          </label>
        </div>
        <textarea
          bind:value={reviewLedgerContent}
          rows="16"
          spellcheck="false"
          class="w-full p-3 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono text-[11px] leading-relaxed outline-none"
        ></textarea>
      </div>
      <div class="px-4 py-3 border-t border-[var(--border)] flex justify-end gap-2">
        <button
          type="button"
          onclick={() => (reviewLedgerOpen = false)}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer">Cancel</button
        >
        <button
          type="button"
          disabled={smartCommitting || !reviewLedgerContent.trim()}
          onclick={() => commitStaged(true)}
          class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
        >
          {smartCommitting ? "Committing…" : "Confirm & Append to Ledger"}
        </button>
      </div>
    </div>
  </div>
{/if}

<!-- Create Template Modal -->
{#if templateSaveModalOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-md rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl p-4 space-y-3 text-xs"
    >
      <div class="text-sm font-semibold">Save Template As</div>
      <input
        type="text"
        bind:value={saveTemplateAsName}
        placeholder="Template name…"
        class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
      />
      <div class="flex justify-end gap-2">
        <button
          type="button"
          onclick={() => (templateSaveModalOpen = false)}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer">Cancel</button
        >
        <button
          type="button"
          disabled={!saveTemplateAsName.trim()}
          onclick={() => saveTemplate(saveTemplateAsName)}
          class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
        >
          Save
        </button>
      </div>
    </div>
  </div>
{/if}

<!-- Flagged (!) Review Queue Modal -->
{#if reviewQueueOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-3xl rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden text-xs"
    >
      <div
        class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between gap-2"
      >
        <div>
          <span class="text-sm font-semibold"
            >Pending Review Queue ({pendingTransactions.length})</span
          >
          <p class="text-[11px] text-[var(--muted)]">
            Entries marked with <code class="font-mono">!</code> awaiting review. Approve to mark as
            <code class="font-mono">*</code>.
          </p>
        </div>
        <div class="flex items-center gap-2">
          {#if pendingTransactions.length > 0 && !runtime.readonly}
            <button
              type="button"
              disabled={approvingPending}
              onclick={() =>
                approvePendingItems(
                  pendingTransactions.map((t) => ({
                    file_name: t.file_name,
                    begin_line: t.begin_line
                  }))
                )}
              class="px-2.5 py-1 rounded bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
            >
              {approvingPending ? "Approving…" : `Approve All (${pendingTransactions.length})`}
            </button>
          {/if}
          <button
            type="button"
            onclick={() => (reviewQueueOpen = false)}
            class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer">✕</button
          >
        </div>
      </div>

      <div class="p-4 max-h-[70vh] overflow-y-auto">
        {#if pendingLoading}
          <div class="py-8 text-center text-[var(--muted)]">Loading flagged transactions…</div>
        {:else if pendingTransactions.length === 0}
          <div class="py-8 text-center text-[var(--muted)]">
            No pending <code class="font-mono">!</code> transactions found.
          </div>
        {:else}
          <div class="divide-y divide-[var(--border)]">
            {#each pendingTransactions as ptx}
              <div class="py-3 flex items-start justify-between gap-3">
                <div class="min-w-0 space-y-1">
                  <div class="flex items-center gap-2">
                    <span class="font-mono text-[var(--muted)]">{ptx.date}</span>
                    <span
                      class="px-1.5 py-0.5 rounded bg-[var(--warning)]/15 text-[var(--warning)] font-mono text-[10px]"
                      >!</span
                    >
                    <span class="font-semibold truncate">{ptx.payee}</span>
                    <span class="text-[10px] text-[var(--muted)] font-mono truncate">
                      {ptx.file_name}:{ptx.begin_line}
                    </span>
                  </div>
                  <div class="space-y-0.5 pl-2 border-l border-[var(--border)]">
                    {#each ptx.postings as post}
                      <div class="flex items-center justify-between gap-4 font-mono text-[11px]">
                        <span class="truncate text-[var(--muted)]">{post.account}</span>
                        <span class="shrink-0">
                          {formatMoney(post.amount)}
                          {post.commodity}
                          {#if post.note}
                            <span class="text-[var(--muted)]"> ; {post.note}</span>
                          {/if}
                        </span>
                      </div>
                    {/each}
                  </div>
                </div>
                {#if !runtime.readonly}
                  <button
                    type="button"
                    disabled={approvingPending}
                    onclick={() =>
                      approvePendingItems([
                        { file_name: ptx.file_name, begin_line: ptx.begin_line }
                      ])}
                    class="px-2.5 py-1 rounded border border-[var(--gain)]/50 text-[var(--gain)] hover:bg-[var(--gain)]/10 cursor-pointer shrink-0 disabled:opacity-50"
                  >
                    Approve (*)
                  </button>
                {/if}
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}

<!-- Save Rendered Postings to File Modal -->
{#if saveToFileOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-md rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl p-4 space-y-3 text-xs"
    >
      <div class="text-sm font-semibold">Save Rendered Postings to Ledger File</div>
      <select
        bind:value={destinationFile}
        class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
      >
        {#each ledgerFiles as lf}
          <option value={lf}>{lf}</option>
        {/each}
      </select>
      <input
        type="text"
        bind:value={destinationFile}
        placeholder="Or enter relative ledger file path…"
        class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none font-mono"
      />
      <div class="flex justify-end gap-2">
        <button
          type="button"
          onclick={() => (saveToFileOpen = false)}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer">Cancel</button
        >
        <button
          type="button"
          disabled={savingToFile || !destinationFile.trim()}
          onclick={saveRenderedToFile}
          class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
        >
          {savingToFile ? "Saving…" : "Save"}
        </button>
      </div>
    </div>
  </div>
{/if}
