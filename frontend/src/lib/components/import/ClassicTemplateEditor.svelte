<script lang="ts">
  import { Copy, FilePlus2, Save, Trash2 } from "lucide-svelte";
  import { runtime } from "$lib/api";
  import {
    asRows,
    parseCSVText,
    type ImportPreset,
    type ImportPreviewRow,
    type ImportTemplate
  } from "$lib/import_helpers";

  let {
    templates,
    presets,
    selectedTemplateName = $bindable(""),
    selectedTemplate,
    templateDraft = $bindable(""),
    saveTemplateAsName = $bindable(""),
    templateSaveModalOpen = $bindable(false),
    saveToFileOpen = $bindable(false),
    selectedPresetName = $bindable(""),
    selectedPreset,
    delimiter = $bindable(","),
    rawFileContent,
    tableData = $bindable<string[][]>([]),
    columnCount = $bindable(0),
    tableRows = $bindable<Array<Record<string, string | number>>>([]),
    reverseRows = $bindable(false),
    trimRows = $bindable(false),
    newPresetName = $bindable(""),
    previewRows,
    previewColumns,
    includedPreviewRows = $bindable<boolean[]>([]),
    selectedPreviewCount,
    renderedPreview,
    previewRenderError,
    onRefreshImportPreview,
    onSaveTemplate,
    onDeleteSelectedTemplate,
    onHandleFileSelect,
    onSavePreset
  }: {
    templates: ImportTemplate[];
    presets: ImportPreset[];
    selectedTemplateName: string;
    selectedTemplate: ImportTemplate | null | undefined;
    templateDraft: string;
    saveTemplateAsName: string;
    templateSaveModalOpen: boolean;
    saveToFileOpen: boolean;
    selectedPresetName: string;
    selectedPreset: ImportPreset | null | undefined;
    delimiter: string;
    rawFileContent: string;
    tableData: string[][];
    columnCount: number;
    tableRows: Array<Record<string, string | number>>;
    reverseRows: boolean;
    trimRows: boolean;
    newPresetName: string;
    previewRows: ImportPreviewRow[];
    previewColumns: string[];
    includedPreviewRows: boolean[];
    selectedPreviewCount: number;
    renderedPreview: string;
    previewRenderError: string | null;
    onRefreshImportPreview: () => Promise<void> | void;
    onSaveTemplate: (name: string) => Promise<void> | void;
    onDeleteSelectedTemplate: () => Promise<void> | void;
    onHandleFileSelect: (e: Event) => Promise<void> | void;
    onSavePreset: () => Promise<void> | void;
  } = $props();
</script>

<div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
  <!-- Left: Template Editor + Rendered Postings Preview -->
  <div class="lg:col-span-5 space-y-4">
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs">
      <div class="flex flex-wrap items-center gap-2">
        <select
          bind:value={selectedTemplateName}
          onchange={() => {
            const tpl = templates.find((t) => t.name === selectedTemplateName);
            templateDraft = tpl?.content || "";
            saveTemplateAsName = tpl?.name || "";
            if (tableData.length > 0) void onRefreshImportPreview();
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
            onclick={() => onSaveTemplate(selectedTemplateName)}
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
            onclick={onDeleteSelectedTemplate}
            title="Delete custom template"
            class="p-1.5 rounded-lg border border-[var(--border)] hover:border-[var(--loss)] text-[var(--muted)] hover:text-[var(--loss)] disabled:opacity-40 cursor-pointer"
          >
            <Trash2 class="w-3.5 h-3.5" />
          </button>
        {/if}
      </div>

      <div>
        <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)] mb-1">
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
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs">
      <div class="flex flex-wrap items-end gap-3">
        <div class="flex-1 min-w-[200px]">
          <label class="block text-[var(--muted)] mb-1" for="tpl-file">Statement CSV / TXT</label>
          <input
            id="tpl-file"
            type="file"
            accept=".csv,.txt"
            onchange={onHandleFileSelect}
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
                void onRefreshImportPreview();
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
                void onRefreshImportPreview();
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
              onclick={onSavePreset}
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
          onclick={onRefreshImportPreview}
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
