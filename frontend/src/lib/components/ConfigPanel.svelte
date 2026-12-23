<script lang="ts">
  import { page } from "$app/stores";
  import {
    ChevronDown,
    ChevronRight,
    Code2,
    Download,
    RotateCcw,
    Save,
    Search,
    X
  } from "lucide-svelte";
  import {
    apiGet,
    apiPost,
    appPath,
    authHeaders,
    featuresStore,
    runtime,
    triggerSync,
    updateConfig
  } from "$lib/api";
  import {
    ALL_SECTIONS,
    CONFIG_GROUPS,
    DEFAULT_SECTION_ID,
    filterConfigGroups
  } from "$lib/config_sections";
  import { isFeatureEnabled, normalizeFeaturesForSave, type FeaturesConfig } from "$lib/features";
  import ConfigSchemaField, { type JsonSchemaNode } from "./ConfigSchemaField.svelte";
  import FeaturesConfigSection from "./FeaturesConfigSection.svelte";

  let {
    initialConfig,
    schema,
    accounts = [],
    commodities = [],
    deprecatedKeys = []
  }: {
    initialConfig: Record<string, unknown>;
    schema: JsonSchemaNode;
    accounts?: string[];
    commodities?: string[];
    deprecatedKeys?: string[];
  } = $props();

  let activeSectionId = $state(DEFAULT_SECTION_ID);
  $effect(() => {
    const requestedSection = $page.url.searchParams.get("section");
    if (requestedSection && ALL_SECTIONS.some((s) => s.id === requestedSection)) {
      activeSectionId = requestedSection;
      rawMode = false;
    }
  });
  let draft = $state<Record<string, unknown>>({});
  let savedSnapshot = $state<Record<string, unknown>>({});
  let rawMode = $state(false);
  let rawJsonText = $state("");
  let saving = $state(false);
  let message = $state<string | null>(null);
  let error = $state<string | null>(null);

  let includeSecrets = $state(false);
  let downloadingBackup = $state(false);
  let previewingBackup = $state(false);
  let backupPreview = $state<{
    filename?: string;
    file_count?: number;
    total_bytes?: number;
    files?: Array<{ name: string; size: number; modified: string }>;
  } | null>(null);

  function deepClone<T>(v: T): T {
    return JSON.parse(JSON.stringify(v ?? {})) as T;
  }

  $effect(() => {
    if (initialConfig && Object.keys(savedSnapshot).length === 0) {
      draft = deepClone(initialConfig);
      savedSnapshot = deepClone(initialConfig);
      rawJsonText = JSON.stringify(initialConfig, null, 2);
    }
  });

  const activeSection = $derived(
    ALL_SECTIONS.find((s) => s.id === activeSectionId) ?? ALL_SECTIONS[0]
  );

  let sectionQuery = $state("");
  const visibleGroups = $derived(filterConfigGroups(CONFIG_GROUPS, sectionQuery));
  let advancedPathsOpen = $state(false);
  $effect(() => {
    try {
      advancedPathsOpen = localStorage.getItem("paisa-section:config-core-advanced-paths") === "1";
    } catch {}
  });
  function toggleAdvancedPaths() {
    advancedPathsOpen = !advancedPathsOpen;
    try {
      localStorage.setItem(
        "paisa-section:config-core-advanced-paths",
        advancedPathsOpen ? "1" : "0"
      );
    } catch {}
  }

  const primarySectionKeys = $derived(
    activeSection.schemaKeys.filter((k) => !(activeSection.advancedSchemaKeys || []).includes(k))
  );
  const advancedSectionKeys = $derived(activeSection.advancedSchemaKeys || []);

  const hasChanges = $derived(
    rawMode
      ? rawJsonText !== JSON.stringify(savedSnapshot, null, 2)
      : JSON.stringify(draft) !== JSON.stringify(savedSnapshot)
  );

  function sanitizeConfigForSave(cfg: Record<string, unknown>): Record<string, unknown> {
    const goals = cfg.goals as Record<string, unknown> | undefined;
    if (goals && Array.isArray(goals.life)) {
      goals.life = goals.life.map((item) => {
        if (!item || typeof item !== "object") return item;
        const g = { ...(item as Record<string, unknown>) };
        const goalType = g.type === "recurring" ? "recurring" : "milestone";
        g.type = goalType;
        if (!g.icon) g.icon = goalType === "recurring" ? "mdi:repeat" : "mdi:flag";
        if (g.inflation_rate === "") g.inflation_rate = null;
        if (goalType === "milestone") {
          if (g.start_date === "") delete g.start_date;
          if (g.end_date === "") delete g.end_date;
          if (g.frequency === "") delete g.frequency;
          if (typeof g.target_date === "string" && g.target_date.length > 7) {
            g.target_date = g.target_date.slice(0, 7);
          }
        } else {
          if (g.target_date === "") delete g.target_date;
          if (typeof g.start_date === "string" && g.start_date.length > 7) {
            g.start_date = g.start_date.slice(0, 7);
          }
          if (typeof g.end_date === "string" && g.end_date.length > 7) {
            g.end_date = g.end_date.slice(0, 7);
          }
        }
        return g;
      });
    }
    if (cfg.features && typeof cfg.features === "object") {
      const normalized = normalizeFeaturesForSave(cfg.features as FeaturesConfig);
      if (Object.keys(normalized).length === 0) {
        delete cfg.features;
      } else {
        cfg.features = normalized;
      }
    }
    return cfg;
  }

  async function saveChanges() {
    saving = true;
    message = null;
    error = null;
    try {
      const payload = sanitizeConfigForSave(
        rawMode ? (JSON.parse(rawJsonText) as Record<string, unknown>) : deepClone(draft)
      );
      const res = await updateConfig(payload);
      if (res.success) {
        draft = deepClone(payload);
        savedSnapshot = deepClone(payload);
        rawJsonText = JSON.stringify(payload, null, 2);
        message = "Configuration saved to paisa.yaml.";
        void triggerSync({ journal: true });
      } else {
        error = res.error || "Failed to save configuration.";
      }
    } catch (e) {
      error = e instanceof Error ? e.message : "Invalid configuration JSON";
    } finally {
      saving = false;
    }
  }

  function discardChanges() {
    draft = deepClone(savedSnapshot);
    rawJsonText = JSON.stringify(savedSnapshot, null, 2);
    message = null;
    error = null;
  }

  async function resetToDefaults() {
    if (!confirm("Reset configuration to defaults? Only journal_path and db_path will be kept.")) {
      return;
    }
    const minimal: Record<string, unknown> = {
      journal_path: savedSnapshot.journal_path,
      db_path: savedSnapshot.db_path
    };
    saving = true;
    error = null;
    message = null;
    try {
      const res = await updateConfig(minimal);
      if (res.success) {
        draft = deepClone(minimal);
        savedSnapshot = deepClone(minimal);
        rawJsonText = JSON.stringify(minimal, null, 2);
        message = "Configuration reset to defaults.";
      } else {
        error = res.error || "Failed to reset configuration.";
      }
    } finally {
      saving = false;
    }
  }

  async function downloadBackup() {
    if (downloadingBackup) return;
    downloadingBackup = true;
    try {
      const url = appPath(`/api/backup/export${includeSecrets ? "?include_secrets=true" : ""}`);
      const res = await fetch(url, { headers: authHeaders() });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const disp = res.headers.get("Content-Disposition");
      const m = disp?.match(/filename="?([^"]+)"?/);
      const filename = m?.[1] || "paisa-backup.zip";
      const blob = await res.blob();
      const blobUrl = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = blobUrl;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(blobUrl);
    } catch (e) {
      error = e instanceof Error ? e.message : "Backup download failed";
    } finally {
      downloadingBackup = false;
    }
  }

  async function previewBackup() {
    if (previewingBackup) return;
    previewingBackup = true;
    error = null;
    try {
      const url = `/api/backup/preview${includeSecrets ? "?include_secrets=true" : ""}`;
      backupPreview = await apiGet<NonNullable<typeof backupPreview>>(url, { background: true });
    } catch (e) {
      error = e instanceof Error ? e.message : "Failed to inspect backup contents";
    } finally {
      previewingBackup = false;
    }
  }
</script>

<div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
  <!-- Left Section Nav -->
  <aside
    class="lg:col-span-3 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3 space-y-4 h-fit"
  >
    <div class="relative px-1">
      <Search class="w-3.5 h-3.5 text-[var(--muted)] absolute left-3 top-1/2 -translate-y-1/2" />
      <input
        type="text"
        bind:value={sectionQuery}
        placeholder="Search settings…"
        aria-label="Search settings"
        class="w-full pl-8 pr-7 py-1.5 rounded-lg bg-[var(--surface)] border border-[var(--border)] text-xs outline-none focus:border-[var(--accent)]"
      />
      {#if sectionQuery}
        <button
          type="button"
          onclick={() => (sectionQuery = "")}
          aria-label="Clear settings search"
          class="absolute right-2.5 top-1/2 -translate-y-1/2 text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
        >
          <X class="w-3.5 h-3.5" />
        </button>
      {/if}
    </div>
    {#if visibleGroups.length === 0}
      <p class="px-2 text-xs text-[var(--muted)]">No matching settings.</p>
    {/if}
    {#each visibleGroups as group}
      <div class="space-y-1.5">
        <div class="px-2 text-xs font-bold uppercase tracking-wider text-[var(--text)]">
          {group.label}
        </div>
        <div class="ml-2.5 pl-2.5 border-l border-[var(--border)] space-y-0.5">
          {#each group.sections.filter((sec) => sec.id !== "backup" || isFeatureEnabled($featuresStore, "global_ui", "backup")) as sec}
            <button
              type="button"
              onclick={() => {
                if (rawMode && rawJsonText !== JSON.stringify(draft, null, 2)) {
                  try {
                    const parsed = JSON.parse(rawJsonText);
                    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
                      draft = parsed as Record<string, unknown>;
                    }
                  } catch {
                    if (
                      !confirm(
                        "Raw JSON has unsaved or invalid edits. Discard them and switch section?"
                      )
                    ) {
                      return;
                    }
                    rawJsonText = JSON.stringify(draft, null, 2);
                  }
                }
                activeSectionId = sec.id;
                rawMode = false;
              }}
              class="w-full text-left px-2.5 py-1.5 rounded-lg text-[13px] cursor-pointer transition-colors {!rawMode &&
              activeSectionId === sec.id
                ? 'bg-[var(--accent)]/15 text-[var(--accent)] font-semibold'
                : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)]'}"
            >
              {sec.label}
            </button>
          {/each}
        </div>
      </div>
    {/each}
  </aside>

  <!-- Right Form / Raw Editor -->
  <div class="lg:col-span-9 space-y-4">
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div
        class="px-5 py-3.5 border-b border-[var(--border)] flex flex-wrap items-center justify-between gap-3"
      >
        <div>
          <h2 class="text-sm font-semibold">
            {rawMode ? "Raw Configuration (JSON / paisa.yaml)" : activeSection.label}
          </h2>
          <p class="text-xs text-[var(--muted)]">
            {rawMode
              ? "Advanced view of the full paisa.yaml configuration object"
              : activeSection.description}
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2 text-xs">
          <button
            type="button"
            onclick={() => {
              error = null;
              if (!rawMode) {
                rawJsonText = JSON.stringify(draft, null, 2);
              } else {
                try {
                  draft = JSON.parse(rawJsonText) as Record<string, unknown>;
                } catch (e) {
                  error = e instanceof Error ? `Invalid JSON: ${e.message}` : "Invalid JSON";
                  return;
                }
              }
              rawMode = !rawMode;
            }}
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
          >
            <Code2 class="w-3.5 h-3.5" />
            <span>{rawMode ? "Form View" : "Raw JSON"}</span>
          </button>

          {#if !runtime.readonly}
            {#if hasChanges}
              <button
                type="button"
                onclick={discardChanges}
                class="px-2.5 py-1.5 rounded-lg border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
              >
                Discard
              </button>
            {/if}
            <button
              type="button"
              onclick={resetToDefaults}
              title="Reset to defaults"
              class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[var(--border)] text-[var(--muted)] hover:text-[var(--loss)] cursor-pointer"
            >
              <RotateCcw class="w-3.5 h-3.5" />
              <span>Reset</span>
            </button>
            <button
              type="button"
              disabled={saving || (!hasChanges && !rawMode)}
              onclick={saveChanges}
              class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium disabled:opacity-45 cursor-pointer"
            >
              <Save class="w-3.5 h-3.5" />
              <span>{saving ? "Saving…" : "Save Config"}</span>
            </button>
          {/if}
        </div>
      </div>

      {#if deprecatedKeys.length > 0 && !message}
        <div
          class="px-5 py-2.5 bg-[var(--warning)]/15 text-xs text-[var(--warning)] border-b border-[var(--border)] flex flex-wrap items-center justify-between gap-2"
        >
          <span>
            Removed/deprecated settings in <code>paisa.yaml</code> were ignored on startup:
            <strong class="font-mono">{deprecatedKeys.join(", ")}</strong>. Save the configuration
            to clean up your file.
          </span>
        </div>
      {/if}
      {#if message}
        <div
          class="px-5 py-2 bg-[var(--gain)]/10 text-xs text-[var(--gain)] border-b border-[var(--border)]"
        >
          {message}
        </div>
      {/if}
      {#if error}
        <div
          class="px-5 py-2 bg-[var(--loss)]/10 text-xs text-[var(--loss)] border-b border-[var(--border)]"
        >
          {error}
        </div>
      {/if}

      <div class="p-5 space-y-4">
        {#if rawMode}
          <textarea
            bind:value={rawJsonText}
            readonly={runtime.readonly}
            rows="22"
            spellcheck="false"
            class="w-full p-4 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono text-xs outline-none focus:border-[var(--accent)]"
          ></textarea>
        {:else if activeSectionId === "features"}
          <FeaturesConfigSection
            features={(draft.features as FeaturesConfig) || {}}
            readonly={runtime.readonly}
            onChange={(next) => {
              draft = { ...draft, features: next };
              rawJsonText = JSON.stringify(draft, null, 2);
            }}
          />
        {:else if activeSectionId === "backup"}
          <div
            class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/30 p-4 space-y-3 text-xs"
          >
            <div class="font-semibold text-sm">Full System Backup (.zip)</div>
            <p class="text-[var(--muted)]">
              Includes all ledger journal files, <code>paisa.yaml</code>, and sheet templates/data.
              Excludes the SQLite cache DB.
            </p>
            <label class="flex items-center gap-2 cursor-pointer">
              <input type="checkbox" bind:checked={includeSecrets} />
              <span>Include password hashes in <code>paisa.yaml</code> (default is sanitized)</span>
            </label>
            <div class="flex flex-wrap items-center gap-2">
              <button
                type="button"
                disabled={downloadingBackup}
                onclick={downloadBackup}
                class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
              >
                <Download class="w-3.5 h-3.5" />
                <span>{downloadingBackup ? "Preparing…" : "Download Backup (.zip)"}</span>
              </button>
              <button
                type="button"
                disabled={previewingBackup}
                onclick={previewBackup}
                class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-[var(--border)] bg-[var(--surface)] hover:border-[var(--accent)] cursor-pointer disabled:opacity-50"
              >
                <span>{previewingBackup ? "Inspecting…" : "Preview Contents"}</span>
              </button>
            </div>
            {#if backupPreview}
              <div
                class="rounded-lg border border-[var(--border)] bg-[var(--surface)] p-3 space-y-2"
              >
                <div class="flex items-center justify-between text-[11px] text-[var(--muted)]">
                  <span>
                    {backupPreview.filename} · {backupPreview.file_count ?? 0} files
                  </span>
                  <span class="tabular-nums">
                    {((backupPreview.total_bytes || 0) / 1024).toFixed(1)} KB uncompressed
                  </span>
                </div>
                <div
                  class="max-h-44 overflow-y-auto divide-y divide-[var(--border)]/60 font-mono text-[11px]"
                >
                  {#each backupPreview.files || [] as f}
                    <div class="py-1 flex items-center justify-between gap-3">
                      <span class="truncate">{f.name}</span>
                      <span class="text-[var(--muted)] shrink-0 tabular-nums">
                        {(f.size / 1024).toFixed(1)} KB
                      </span>
                    </div>
                  {/each}
                </div>
              </div>
            {/if}
          </div>
        {:else}
          {#key activeSectionId}
            {#each primarySectionKeys as key (key)}
              {#if schema?.properties?.[key]}
                <ConfigSchemaField
                  fieldKey={key}
                  bind:value={draft[key]}
                  schema={schema.properties[key]}
                  {accounts}
                  {commodities}
                  required={(schema.required || []).includes(key)}
                  readonly={runtime.readonly}
                />
              {/if}
            {/each}
            {#if advancedSectionKeys.length > 0}
              <div class="pt-2 border-t border-[var(--border)]">
                <button
                  type="button"
                  onclick={toggleAdvancedPaths}
                  aria-expanded={advancedPathsOpen}
                  class="flex items-center gap-1.5 text-xs font-medium text-[var(--muted)] hover:text-[var(--text)] cursor-pointer py-1"
                >
                  {#if advancedPathsOpen}
                    <ChevronDown class="w-3.5 h-3.5" />
                  {:else}
                    <ChevronRight class="w-3.5 h-3.5" />
                  {/if}
                  <span>Advanced Paths</span>
                  <span class="text-[11px] font-normal">
                    ({advancedSectionKeys.join(", ")})
                  </span>
                </button>
                {#if advancedPathsOpen}
                  <div class="mt-3 space-y-4">
                    {#each advancedSectionKeys as key (key)}
                      {#if schema?.properties?.[key]}
                        <ConfigSchemaField
                          fieldKey={key}
                          bind:value={draft[key]}
                          schema={schema.properties[key]}
                          {accounts}
                          {commodities}
                          required={(schema.required || []).includes(key)}
                          readonly={runtime.readonly}
                        />
                      {/if}
                    {/each}
                  </div>
                {/if}
              </div>
            {/if}
          {/key}
        {/if}
      </div>
    </div>
  </div>
</div>
