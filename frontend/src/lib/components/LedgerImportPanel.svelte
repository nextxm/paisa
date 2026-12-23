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
    apiDelete,
    apiGet,
    apiPost,
    formatMoney,
    loadRuntimeConfig,
    runtime,
    triggerSync
  } from "$lib/api";
  import AutocompleteInput from "./AutocompleteInput.svelte";
  import ClassicTemplateEditor from "./import/ClassicTemplateEditor.svelte";
  import ColumnMapperModal from "./import/ColumnMapperModal.svelte";
  import PendingQueueModal from "./import/PendingQueueModal.svelte";
  import ReviewLedgerModal from "./import/ReviewLedgerModal.svelte";
  import RuleStudioModal from "./import/RuleStudioModal.svelte";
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
  let lastIngestedBaseAccount = $state("");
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
  let formatOptionsOpen = $state(false);
  let commitOptionsOpen = $state(false);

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

  let draftDirtyTick = $state(0);
  function touchDraft() {
    draftDirtyTick += 1;
  }

  $effect(() => {
    if (!draftHydrated || typeof localStorage === "undefined") return;
    const count = stagedTransactions.length;
    const _deps = [
      includedStaged.length,
      uploadedFileName,
      detectedFormat,
      baseAccount,
      smartPresetName,
      targetFile,
      groupByDate,
      flagForReview,
      draftDirtyTick
    ];
    void _deps;
    if (count === 0) {
      try {
        localStorage.removeItem(SMART_DRAFT_STORAGE_KEY);
      } catch {
        // Ignore quota errors
      }
      return;
    }
    const timer = setTimeout(() => {
      try {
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
    }, 400);
    return () => clearTimeout(timer);
  });

  const stageCounts = $derived.by(() => {
    let ready = 0;
    let rule = 0;
    let suggested = 0;
    let unassigned = 0;
    let duplicate = 0;
    for (const t of stagedTransactions) {
      if (t.is_duplicate) duplicate++;
      else if (t.selected_account) ready++;
      if (t.matched_rule_name || t.confidence === "rule") rule++;
      if (!t.selected_account) {
        unassigned++;
        if (t.suggested_account) suggested++;
      }
    }
    return {
      all: stagedTransactions.length,
      ready,
      rule,
      suggested,
      unassigned,
      duplicate
    };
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
        const failedFiles: string[] = [];
        for (const f of files) {
          try {
            const parsed = await parseFileToIngestPayload(f);
            const data = await apiPost<{
              transactions?: StagedTransaction[];
              suggested_base_account?: string;
            }>(
              "/api/import/statement",
              {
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
              },
              { background: true }
            );
            if (!baseAccount && data.suggested_base_account) {
              baseAccount = data.suggested_base_account;
            }
            for (const tx of data.transactions || []) {
              combined.push(tx);
            }
          } catch {
            failedFiles.push(f.name);
          }
        }
        stagedTransactions = combined;
        includedStaged = combined.map((tx) => !tx.is_duplicate && Boolean(tx.selected_account));
        if (failedFiles.length > 0) {
          parseError = `Failed to parse ${failedFiles.length} file(s): ${failedFiles.join(", ")}`;
        }
        statusMessage = `Parsed ${combined.length} rows across ${files.length - failedFiles.length} of ${files.length} statement files.`;
      } finally {
        smartLoading = false;
        input.value = "";
      }
      return;
    }

    const file = files[0];
    uploadedFileName = file.name;
    input.value = "";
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
      if (!baseAccount) {
        const guessed = guessStatementAccount(
          availableAccounts,
          statementHeaderContext,
          accountTfIdf
        );
        if (guessed) baseAccount = guessed;
      }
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
    lastIngestedBaseAccount = baseAccount.trim();
    try {
      const isTabular = detectedFormat !== "ofx" && detectedFormat !== "qfx";
      const contentToIngest =
        isTabular && tableData.length > 0 ? toCSVContent(tableData) : rawFileContent;
      const data = await apiPost<{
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
      }>(
        "/api/import/statement",
        {
          format: detectedFormat,
          content: contentToIngest,
          delimiter: detectedFormat === "csv" ? delimiter : ",",
          date_format: smartDateFormat || undefined,
          number_format: smartNumberFormat || undefined,
          preset_name: smartPresetName || undefined,
          base_account: baseAccount,
          column_mapping: columnMapping ?? undefined
        },
        { background: true }
      );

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
    } catch (e) {
      parseError = e instanceof Error ? e.message : "Failed to parse statement";
      if (tableData.length > 0 && detectedFormat !== "ofx" && detectedFormat !== "qfx") {
        syncMapperDraft(columnMapping);
        showColumnMapper = true;
      }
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

      await apiPost(
        "/api/import/presets",
        {
          name: savePresetName.trim(),
          column_mappings: colMap,
          date_format: smartDateFormat || "YYYY-MM-DD",
          delimiter: delimiter || ",",
          default_accounts: baseAccount.trim() ? { account: baseAccount.trim() } : {}
        },
        { background: true }
      );
      const pRes = await apiGet<{ presets?: ImportPreset[] }>("/api/import/presets", {
        background: true
      }).catch(() => ({ presets: [] }));
      presets = pRes.presets || [];
      smartPresetName = savePresetName.trim();
      savePresetWithMapping = false;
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
    await apiPost("/api/rules", editingRule, { background: true });
    await loadRules();
    ruleTab = "list";
    if (stagedTransactions.length > 0) await runSmartIngest();
  }

  async function deleteRule(id?: number) {
    if (!id) return;
    await apiDelete(`/api/rules/${id}`, undefined, { background: true });
    rules = rules.filter((r) => r.id !== id);
    if (stagedTransactions.length > 0) await runSmartIngest();
  }

  async function quickSaveRule(tx: StagedTransaction) {
    if (!tx.selected_account) return;
    const payeeClean = extractShortNote(tx.payee, tx.memo) || tx.payee;
    const ruleName = `Rule: ${payeeClean}`;
    const data = await apiPost<{ rule?: ImportRule }>(
      "/api/rules",
      {
        name: ruleName,
        payee_pattern: payeeClean,
        payee_match_type: "contains",
        tx_type: tx.is_debit ? "debit" : "credit",
        target_account: tx.selected_account,
        priority: 100,
        enabled: true
      },
      { background: true }
    );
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
    columnCount = 0;
    columnMapping = null;
    closingBalance = null;
    parseError = null;
    if (typeof localStorage !== "undefined") {
      localStorage.removeItem(SMART_DRAFT_STORAGE_KEY);
    }
    statusMessage = "Unloaded statement.";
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
      const data = await apiPost<{
        success?: boolean;
        committed_count?: number;
        target_file?: string;
        included_in_journal?: boolean;
        include_directive?: string;
        can_undo?: boolean;
        error?: { message?: string };
      }>(
        "/api/import/commit",
        {
          base_account: baseAccount,
          commodity: runtime.defaultCurrency || "INR",
          group_by_date: groupByDate,
          flag_for_review: flagForReview,
          target_file: resolvedTarget,
          closing_balance: includeClosingBalance && closingBalance ? closingBalance : undefined,
          raw_content: useRawReview ? reviewLedgerContent : "",
          transactions: selected
        },
        { background: true }
      );
      if (data.success) {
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
    } catch (e) {
      parseError = e instanceof Error ? e.message : "Failed to commit transactions.";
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
      const data = await apiPost<{ success?: boolean; approved_count?: number }>(
        "/api/import/approve",
        { items },
        { background: true }
      );
      if (data.success) {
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
      const data = await apiPost<{
        success?: boolean;
        reverted_count?: number;
        target_file?: string;
        error?: { message?: string };
      }>("/api/import/undo", undefined, { background: true });
      if (data.success) {
        statusMessage = `Reverted last import (${data.reverted_count ?? 0} entries removed from ${data.target_file}).`;
        lastImportBatch = null;
        includeWarning = null;
        void triggerSync({ journal: true });
      } else {
        parseError = data.error?.message || "Failed to undo last import.";
      }
    } catch (e) {
      parseError = e instanceof Error ? e.message : "Failed to undo last import.";
    } finally {
      undoingImport = false;
    }
  }

  // ---- Classic Template Editor actions ----
  async function refreshImportPreview() {
    if (tableData.length === 0 || !selectedTemplateName) return;
    try {
      const data = await apiPost<{
        rows?: ImportPreviewRow[];
        error?: { message?: string };
      }>(
        "/api/import/preview",
        {
          template: selectedTemplateName,
          content: toCSVContent(tableData),
          delimiter,
          dry_run: true
        },
        { background: true }
      );
      if (data.error) {
        parseError = data.error.message || "Failed to generate parsed preview";
        previewRows = [];
        includedPreviewRows = [];
        return;
      }
      parseError = null;
      previewRows = data.rows || [];
      includedPreviewRows = previewRows.map((r) => Boolean(r.valid));
    } catch (e) {
      parseError = e instanceof Error ? e.message : "Failed to generate parsed preview";
      previewRows = [];
      includedPreviewRows = [];
    }
  }

  async function saveTemplate(name: string) {
    const clean = name.trim();
    if (!clean) return;
    await apiPost(
      "/api/templates/upsert",
      { name: clean, content: templateDraft },
      { background: true }
    );
    const r = await apiGet<{ templates?: ImportTemplate[] }>("/api/templates", {
      background: true
    }).catch(() => ({ templates: [] }));
    templates = r.templates || [];
    selectedTemplateName = clean;
    saveTemplateAsName = clean;
    templateSaveModalOpen = false;
    statusMessage = `Saved template "${clean}".`;
  }

  async function deleteSelectedTemplate() {
    if (!selectedTemplate || selectedTemplate.template_type === "builtin") return;
    await apiPost("/api/templates/delete", { name: selectedTemplate.name }, { background: true });
    templates = templates.filter((t) => t.name !== selectedTemplate.name);
    selectedTemplateName = templates[0]?.name || "";
    templateDraft = templates[0]?.content || "";
    statusMessage = "Template deleted.";
  }

  async function savePreset() {
    const clean = newPresetName.trim();
    if (!clean) return;
    const columnMappings = Object.fromEntries(
      Array.from({ length: columnCount }, (_, i) => [columnName(i), columnName(i)])
    );
    await apiPost(
      "/api/import/presets",
      {
        name: clean,
        column_mappings: columnMappings,
        date_format: "",
        default_accounts: {},
        delimiter
      },
      { background: true }
    );
    newPresetName = "";
    const r = await apiGet<{ presets?: ImportPreset[] }>("/api/import/presets", {
      background: true
    }).catch(() => ({ presets: [] }));
    presets = r.presets || [];
    selectedPresetName = clean;
    statusMessage = `Saved preset "${clean}".`;
  }

  async function saveRenderedToFile() {
    if (!destinationFile.trim() || !renderedPreview.trim()) return;
    savingToFile = true;
    try {
      const data = await apiPost<{ saved?: boolean; message?: string }>(
        "/api/editor/save",
        {
          name: destinationFile.trim(),
          content: renderedPreview,
          operation: "overwrite"
        },
        { background: true }
      );
      if (data.saved) {
        saveToFileOpen = false;
        statusMessage = `Saved rendered entries to ${destinationFile}.`;
        void triggerSync({ journal: true });
      } else {
        parseError = data.message || "Failed to save file.";
      }
    } catch (e) {
      parseError = e instanceof Error ? e.message : "Failed to save file.";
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
    {#if stagedTransactions.length === 0}
      <!-- Clean Start: Focused Upload & Source Card -->
      <div class="max-w-2xl mx-auto space-y-4">
        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-4 text-xs"
        >
          <div class="flex items-center justify-between gap-2">
            <div>
              <div class="font-semibold text-sm">Import Statement</div>
              <p class="text-[11px] text-[var(--muted)] mt-0.5">
                Auto-detects format, source account, duplicates, and category rules
              </p>
            </div>
            <div class="flex items-center gap-2 shrink-0">
              {#if uploadedFileName || tableData.length > 0}
                <button
                  type="button"
                  onclick={clearStagedDraft}
                  class="px-2.5 py-1.5 rounded-lg border border-[var(--border)] text-[var(--muted)] hover:text-[var(--text)] hover:border-[var(--accent)] cursor-pointer"
                >
                  Unload File
                </button>
              {/if}
              {#if lastImportBatch && !runtime.readonly}
                <button
                  type="button"
                  disabled={undoingImport}
                  onclick={undoLastImport}
                  class="px-2.5 py-1.5 rounded-lg border border-[var(--loss)]/40 text-[var(--loss)] hover:bg-[var(--loss)]/10 disabled:opacity-40 cursor-pointer"
                >
                  {undoingImport
                    ? "Reverting…"
                    : `Undo Last Import (${lastImportBatch.committed_count})`}
                </button>
              {/if}
            </div>
          </div>

          <label
            class="flex flex-col items-center justify-center gap-2 border border-dashed border-[var(--border)] hover:border-[var(--accent)] rounded-xl p-8 text-center cursor-pointer bg-[var(--surface-elevated)]/40 transition-colors"
          >
            <Upload class="w-6 h-6 text-[var(--muted)]" />
            <span class="font-medium text-sm">
              {uploadedFileName || "Drop or select CSV, TSV, TXT, Excel, PDF, OFX, or QFX"}
            </span>
            <span class="text-[11px] text-[var(--muted)]">
              Skips bank header rows automatically · Supports multiple files
            </span>
            <input
              type="file"
              multiple
              accept=".csv,.tsv,.txt,.ofx,.qfx,.xlsx,.xls,.pdf"
              onchange={handleFileSelect}
              class="hidden"
            />
          </label>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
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
                  class="mt-1 flex items-center justify-between gap-2 text-[11px] text-[var(--muted)]"
                >
                  <span class="truncate">
                    Best guess: <strong class="text-[var(--text)]">{topSuggestedBaseAccount}</strong
                    >
                  </span>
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
            </div>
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
          </div>

          <div
            class="pt-1 border-t border-[var(--border)] flex flex-wrap items-center justify-between gap-2"
          >
            <button
              type="button"
              onclick={() => (formatOptionsOpen = !formatOptionsOpen)}
              class="text-[11px] text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
            >
              {formatOptionsOpen ? "▾" : "▸"} Format &amp; Delimiter Options
            </button>
            {#if detectedFormat !== "ofx" && detectedFormat !== "qfx"}
              <button
                type="button"
                disabled={tableData.length === 0}
                title={tableData.length === 0
                  ? "Upload a CSV/Excel/PDF statement to map columns"
                  : "Map statement columns"}
                onclick={() => {
                  syncMapperDraft(columnMapping);
                  showColumnMapper = true;
                }}
                class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-[var(--accent)]/60 text-[var(--accent)] hover:bg-[var(--accent)]/10 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer font-medium"
              >
                <Columns3 class="w-3.5 h-3.5" />
                <span>Map Columns</span>
              </button>
            {/if}
          </div>
          {#if formatOptionsOpen}
            <div class="flex flex-wrap items-end gap-2">
              <div class="w-24">
                <label class="block text-[var(--muted)] mb-1" for="smart-delim">Delimiter</label>
                <input
                  id="smart-delim"
                  type="text"
                  maxlength="1"
                  bind:value={delimiter}
                  class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono outline-none"
                />
              </div>
              {#if rawFileContent || tableData.length > 0}
                <button
                  type="button"
                  disabled={smartLoading}
                  onclick={runSmartIngest}
                  class="px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer disabled:opacity-50"
                >
                  {smartLoading ? "Parsing…" : "Re-analyze"}
                </button>
              {/if}
            </div>
          {/if}
        </div>
      </div>
    {:else}
      <!-- Full-Width Review Workspace -->
      <div class="space-y-3">
        <!-- Compact 1-Row Statement Context Bar -->
        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] px-4 py-3 text-xs space-y-2.5"
        >
          <div class="flex flex-wrap items-center gap-3">
            <div class="flex items-center gap-2 min-w-0">
              <Upload class="w-4 h-4 text-[var(--accent)] shrink-0" />
              <span class="font-semibold truncate max-w-[200px]" title={uploadedFileName}>
                {uploadedFileName || "Statement"}
              </span>
              {#if detectedFormat}
                <span
                  class="px-1.5 py-0.5 rounded bg-[var(--surface-elevated)] uppercase font-mono text-[10px]"
                >
                  {detectedFormat}
                </span>
              {/if}
              <label
                class="px-2 py-0.5 rounded border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer text-[11px] shrink-0"
              >
                <span>Change File</span>
                <input
                  type="file"
                  multiple
                  accept=".csv,.tsv,.txt,.ofx,.qfx,.xlsx,.xls,.pdf"
                  onchange={handleFileSelect}
                  class="hidden"
                />
              </label>
              <button
                type="button"
                onclick={clearStagedDraft}
                class="px-2 py-0.5 rounded border border-[var(--border)] text-[var(--muted)] hover:text-[var(--loss)] hover:border-[var(--loss)]/50 cursor-pointer text-[11px] shrink-0"
                title="Unload statement and clear staged rows"
              >
                Unload
              </button>
            </div>

            <div class="flex-1 min-w-[210px]">
              <AutocompleteInput
                id="smart-base-acc"
                value={baseAccount}
                suggestions={orderedBaseAccounts}
                placeholder={topSuggestedBaseAccount
                  ? `Source: ${topSuggestedBaseAccount}`
                  : "Source / Bank Account (e.g. Assets:Checking:ICICI)"}
                inputClass="w-full px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
                onChange={(next) => {
                  baseAccount = next;
                  baseAccountManuallyEdited = next.trim() !== "";
                }}
                onCommit={(next) => {
                  const trimmed = next.trim();
                  if (
                    importMode === "smart" &&
                    stagedTransactions.length > 0 &&
                    trimmed !== "" &&
                    trimmed !== lastIngestedBaseAccount
                  ) {
                    void runSmartIngest();
                  }
                }}
              />
            </div>

            <select
              id="smart-preset"
              aria-label="Bank / CC / Broker Profile"
              value={smartPresetName}
              onchange={(e) =>
                handleSmartPresetChange((e.currentTarget as HTMLSelectElement).value)}
              class="px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none max-w-[190px]"
            >
              <option value="">Auto-detect profile</option>
              {#each presets as p}
                <option value={p.name}>{p.name}</option>
              {/each}
            </select>

            {#if detectedFormat !== "ofx" && detectedFormat !== "qfx"}
              <button
                type="button"
                disabled={tableData.length === 0}
                title={tableData.length === 0
                  ? "Re-upload statement file to edit column mapping"
                  : "Map statement columns"}
                onclick={() => {
                  syncMapperDraft(columnMapping);
                  showColumnMapper = true;
                }}
                class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-[var(--border)] hover:border-[var(--accent)] disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer text-[11px] shrink-0"
              >
                <Columns3 class="w-3.5 h-3.5" />
                <span>Map Columns</span>
              </button>
            {/if}

            <button
              type="button"
              onclick={() => (formatOptionsOpen = !formatOptionsOpen)}
              class="px-2.5 py-1 rounded-lg border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer text-[11px] shrink-0"
            >
              Format {formatOptionsOpen ? "▴" : "▾"}
            </button>
          </div>

          {#if (topSuggestedBaseAccount && baseAccount !== topSuggestedBaseAccount) || lastImportedDate || formatOptionsOpen}
            <div
              class="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-[var(--border)]/70 text-[11px]"
            >
              <div class="flex flex-wrap items-center gap-3 text-[var(--muted)]">
                {#if topSuggestedBaseAccount && baseAccount !== topSuggestedBaseAccount}
                  <span>
                    Best guess: <strong class="text-[var(--text)]">{topSuggestedBaseAccount}</strong
                    >
                    <button
                      type="button"
                      onclick={() => {
                        baseAccount = topSuggestedBaseAccount;
                        baseAccountManuallyEdited = false;
                        if (
                          importMode === "smart" &&
                          stagedTransactions.length > 0 &&
                          baseAccount.trim() !== lastIngestedBaseAccount
                        ) {
                          void runSmartIngest();
                        }
                      }}
                      class="ml-1 px-1.5 py-0.5 rounded bg-[var(--accent)]/15 text-[var(--accent)] font-medium cursor-pointer"
                    >
                      Use
                    </button>
                  </span>
                {/if}
                {#if lastImportedDate}
                  <span>
                    Last imported: <strong class="text-[var(--text)]">{lastImportedDate}</strong>
                    {#if stagedTransactions.some((t) => t.date <= lastImportedDate)}
                      <button
                        type="button"
                        onclick={skipBeforeWatermark}
                        class="ml-1 px-1.5 py-0.5 rounded border border-[var(--border)] hover:border-[var(--accent)] text-[var(--text)] cursor-pointer"
                      >
                        Skip ≤ {lastImportedDate}
                      </button>
                    {/if}
                  </span>
                {/if}
              </div>

              {#if formatOptionsOpen}
                <div class="flex flex-wrap items-center gap-2">
                  <label
                    class="inline-flex items-center gap-1 text-[var(--muted)]"
                    for="smart-delim"
                  >
                    <span>Delimiter:</span>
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
                      class="w-10 px-1.5 py-0.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] font-mono text-center outline-none"
                    />
                  </label>
                  <button
                    type="button"
                    disabled={smartLoading || (!rawFileContent && tableData.length === 0)}
                    onclick={runSmartIngest}
                    class="px-2.5 py-0.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer disabled:opacity-50"
                  >
                    {smartLoading ? "Parsing…" : "Re-analyze"}
                  </button>
                </div>
              {/if}
            </div>
          {/if}
        </div>

        <!-- Full-Width Staging Table -->
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
          <div class="px-4 py-3 border-b border-[var(--border)] space-y-2 text-xs">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex flex-wrap items-center gap-1.5">
                {#each [{ id: "all", label: `All (${stageCounts.all})` }, { id: "ready", label: `Ready (${stageCounts.ready})` }, { id: "rule", label: `Rule (${stageCounts.rule})` }, { id: "suggested", label: `Suggested (${stageCounts.suggested})` }, { id: "unassigned", label: `Unassigned (${stageCounts.unassigned})` }, { id: "duplicate", label: `Duplicates (${stageCounts.duplicate})` }] as f}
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
                <div class="w-44">
                  <AutocompleteInput
                    value={bulkAccount}
                    suggestions={availableAccounts}
                    placeholder="Bulk assign account…"
                    inputClass="w-full px-2.5 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
                    onChange={(next) => {
                      bulkAccount = next;
                    }}
                  />
                </div>
                <button
                  type="button"
                  onclick={() => {
                    applyBulkAccount(bulkAccount);
                    touchDraft();
                  }}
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
                        <AutocompleteInput
                          value={tx.selected_account}
                          suggestions={availableAccounts}
                          placeholder={tx.suggested_account || "Select account…"}
                          inputClass="w-full px-2 py-1 rounded bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
                          onChange={(next) => {
                            tx.selected_account = next;
                            touchDraft();
                          }}
                          onCommit={(next) => {
                            if (next && !tx.matched_rule_id && tx.confidence !== "rule") {
                              rulePromptTx = tx;
                            }
                          }}
                        />
                        {#if !tx.selected_account && tx.suggested_account}
                          <button
                            type="button"
                            title={`Accept suggestion: ${tx.suggested_account}`}
                            onclick={() => {
                              tx.selected_account = tx.suggested_account;
                              includedStaged[idx] = !tx.is_duplicate;
                              touchDraft();
                            }}
                            class="p-1 rounded bg-[var(--accent)]/15 text-[var(--accent)] hover:bg-[var(--accent)]/25 cursor-pointer shrink-0"
                          >
                            <Check class="w-3.5 h-3.5" />
                          </button>
                        {/if}
                        <button
                          type="button"
                          title="Split across multiple accounts"
                          onclick={() => {
                            if (tx.splits && tx.splits.length > 0) {
                              tx.splits = undefined;
                            } else {
                              const firstAmt = Number((tx.amount || 0).toFixed(2));
                              tx.splits = [
                                {
                                  account:
                                    tx.selected_account || tx.suggested_account || "Expenses:Misc",
                                  amount: firstAmt
                                },
                                { account: "Expenses:Misc", amount: 0 }
                              ];
                              includedStaged[idx] = !tx.is_duplicate;
                            }
                          }}
                          class="px-1.5 py-0.5 rounded border text-[10px] cursor-pointer shrink-0 {tx.splits &&
                          tx.splits.length > 0
                            ? 'border-[var(--accent)] bg-[var(--accent)]/15 text-[var(--accent)] font-medium'
                            : 'border-[var(--border)] text-[var(--muted)] hover:border-[var(--accent)]'}"
                        >
                          Split
                        </button>
                      </div>
                      {#if tx.splits && tx.splits.length > 0}
                        {@const splitSum = tx.splits.reduce(
                          (s, sp) => s + (Number(sp.amount) || 0),
                          0
                        )}
                        {@const diff = (tx.amount || 0) - splitSum}
                        <div class="mt-1.5 pl-2 border-l-2 border-[var(--accent)]/40 space-y-1">
                          {#each tx.splits as sp, sIdx}
                            <div class="flex items-center gap-1">
                              <div class="flex-1 min-w-0">
                                <AutocompleteInput
                                  value={sp.account}
                                  suggestions={availableAccounts}
                                  placeholder="Account…"
                                  inputClass="w-full px-1.5 py-0.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] text-[11px] outline-none"
                                  onChange={(next) => {
                                    sp.account = next;
                                    touchDraft();
                                  }}
                                />
                              </div>
                              <input
                                type="number"
                                step="0.01"
                                bind:value={sp.amount}
                                class="w-20 px-1.5 py-0.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] text-[11px] text-right tabular-nums outline-none"
                              />
                              <button
                                type="button"
                                onclick={() => {
                                  tx.splits = tx.splits?.filter((_, j) => j !== sIdx);
                                  if (tx.splits && tx.splits.length === 0) tx.splits = undefined;
                                }}
                                class="text-[var(--muted)] hover:text-[var(--loss)] px-1 cursor-pointer"
                                title="Remove split"
                              >
                                ×
                              </button>
                            </div>
                          {/each}
                          <div class="flex items-center justify-between text-[10px]">
                            <button
                              type="button"
                              onclick={() => {
                                tx.splits = [
                                  ...(tx.splits || []),
                                  {
                                    account: "Expenses:Misc",
                                    amount: Math.max(0, Number(diff.toFixed(2)))
                                  }
                                ];
                              }}
                              class="text-[var(--accent)] hover:underline cursor-pointer"
                            >
                              + Add split
                            </button>
                            <span
                              class="tabular-nums {Math.abs(diff) < 0.01
                                ? 'text-[var(--gain)]'
                                : 'text-[var(--warning)]'}"
                            >
                              {Math.abs(diff) < 0.01 ? "Balanced" : `Remaining: ${diff.toFixed(2)}`}
                            </span>
                          </div>
                        </div>
                      {/if}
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

          <!-- Sticky Bottom Commit Bar -->
          <div
            class="px-4 py-3 border-t border-[var(--border)] bg-[var(--surface-elevated)]/40 flex flex-wrap items-center justify-between gap-3 text-xs"
          >
            <div class="flex flex-wrap items-center gap-2">
              <label class="text-[var(--muted)]" for="smart-target-file">Save to:</label>
              <input
                id="smart-target-file"
                type="text"
                list="smart-target-files"
                bind:value={targetFile}
                placeholder="import.beancount"
                class="w-44 px-2.5 py-1 rounded-lg bg-[var(--surface)] border border-[var(--border)] font-mono outline-none"
              />
              <datalist id="smart-target-files">
                <option value="import.beancount"></option>
                {#each ledgerFiles as lf}
                  <option value={lf}></option>
                {/each}
              </datalist>

              <div class="relative">
                <button
                  type="button"
                  onclick={() => (commitOptionsOpen = !commitOptionsOpen)}
                  class="px-2.5 py-1 rounded-lg border border-[var(--border)] bg-[var(--surface)] hover:border-[var(--accent)] cursor-pointer"
                >
                  Options {commitOptionsOpen ? "▴" : "▾"}
                </button>
                {#if commitOptionsOpen}
                  <div
                    class="absolute left-0 bottom-full mb-1.5 w-72 rounded-lg border border-[var(--border)] bg-[var(--surface)] shadow-lg p-3 space-y-2 z-20"
                  >
                    <label class="flex items-center gap-2 text-[var(--muted)] cursor-pointer">
                      <input type="checkbox" bind:checked={groupByDate} />
                      <span>Create 1 entry per date (club entries)</span>
                    </label>
                    <label class="flex items-center gap-2 text-[var(--muted)] cursor-pointer">
                      <input type="checkbox" bind:checked={flagForReview} />
                      <span>
                        Mark transactions with <code class="font-mono text-[var(--text)]">!</code>
                        for review
                      </span>
                    </label>
                    {#if closingBalance}
                      <label class="flex items-center gap-2 text-[var(--muted)] cursor-pointer">
                        <input type="checkbox" bind:checked={includeClosingBalance} />
                        <span>
                          Append closing <code class="font-mono text-[var(--text)]">balance</code>
                          ({closingBalance.date}: {formatMoney(closingBalance.amount)}
                          {closingBalance.currency})
                        </span>
                      </label>
                    {/if}
                  </div>
                {/if}
              </div>
            </div>

            {#if !runtime.readonly}
              <div class="flex flex-wrap items-center gap-2">
                {#if lastImportBatch}
                  <button
                    type="button"
                    disabled={undoingImport}
                    onclick={undoLastImport}
                    class="px-3 py-1.5 rounded-lg border border-[var(--loss)]/40 text-[var(--loss)] hover:bg-[var(--loss)]/10 disabled:opacity-40 cursor-pointer"
                  >
                    {undoingImport
                      ? "Reverting…"
                      : `Undo Last Import (${lastImportBatch.committed_count})`}
                  </button>
                {/if}
                <button
                  type="button"
                  disabled={selectedStagedCount === 0 || !baseAccount.trim()}
                  onclick={openReviewLedgerModal}
                  class="px-3 py-1.5 rounded-lg border border-[var(--accent)] text-[var(--accent)] font-medium hover:bg-[var(--accent)]/10 disabled:opacity-40 cursor-pointer"
                >
                  Review / Edit Ledger ({selectedStagedCount})
                </button>
                <button
                  type="button"
                  disabled={selectedStagedCount === 0 || !baseAccount.trim() || smartCommitting}
                  onclick={() => commitStaged(false)}
                  class="px-4 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium hover:opacity-90 disabled:opacity-40 cursor-pointer"
                >
                  {smartCommitting ? "Committing…" : `Quick Commit (${selectedStagedCount})`}
                </button>
              </div>
            {/if}
          </div>
        </div>
      </div>
    {/if}
  {:else if importMode === "template"}
    <ClassicTemplateEditor
      {templates}
      {presets}
      bind:selectedTemplateName
      {selectedTemplate}
      bind:templateDraft
      bind:saveTemplateAsName
      bind:templateSaveModalOpen
      bind:saveToFileOpen
      bind:selectedPresetName
      {selectedPreset}
      bind:delimiter
      {rawFileContent}
      bind:tableData
      bind:columnCount
      bind:tableRows
      bind:reverseRows
      bind:trimRows
      bind:newPresetName
      {previewRows}
      {previewColumns}
      bind:includedPreviewRows
      {selectedPreviewCount}
      {renderedPreview}
      {previewRenderError}
      onRefreshImportPreview={refreshImportPreview}
      onSaveTemplate={saveTemplate}
      onDeleteSelectedTemplate={deleteSelectedTemplate}
      onHandleFileSelect={handleFileSelect}
      onSavePreset={savePreset}
    />
  {/if}
</div>

<ColumnMapperModal
  bind:open={showColumnMapper}
  {tableData}
  bind:mapperDraft
  {mapperHeaderColumns}
  bind:mapperAmountMode
  bind:smartDateFormat
  bind:smartNumberFormat
  bind:savePresetWithMapping
  bind:savePresetName
  onReset={async () => {
    columnMapping = null;
    await runSmartIngest();
    showColumnMapper = false;
  }}
  onApply={applyColumnMapping}
/>

<RuleStudioModal
  bind:open={ruleStudioOpen}
  bind:ruleTab
  {rules}
  {rulesLoading}
  bind:editingRule
  bind:rawRuleTags
  {stagedTransactions}
  {ruleDryRun}
  onDeleteRule={deleteRule}
  onSaveRule={saveRule}
/>

<PendingQueueModal
  bind:open={reviewQueueOpen}
  {pendingTransactions}
  {pendingLoading}
  {approvingPending}
  onApprove={approvePendingItems}
/>

<ReviewLedgerModal
  bind:reviewLedgerOpen
  bind:reviewLedgerContent
  bind:groupByDate
  {smartCommitting}
  {stagedTransactions}
  {includedStaged}
  {baseAccount}
  {flagForReview}
  onCommitLedger={() => commitStaged(true)}
  bind:templateSaveModalOpen
  bind:saveTemplateAsName
  onSaveTemplate={saveTemplate}
  bind:saveToFileOpen
  bind:destinationFile
  {ledgerFiles}
  {savingToFile}
  onSaveRenderedToFile={saveRenderedToFile}
/>
