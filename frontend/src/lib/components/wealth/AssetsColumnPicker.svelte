<script lang="ts">
  import {
    buildCustomColumnSpec,
    STATEMENT_COLUMNS,
    STATEMENT_PRESETS,
    type CustomStatementColumn,
    type StatementBuiltinColId
  } from "$lib/assets_statement_helpers";
  import { Plus, X } from "lucide-svelte";

  let {
    visibleCols = $bindable<StatementBuiltinColId[]>(),
    customCols = $bindable<CustomStatementColumn[]>(),
    onChange
  }: {
    visibleCols: StatementBuiltinColId[];
    customCols: CustomStatementColumn[];
    onChange: () => void;
  } = $props();

  let customKind = $state<"val" | "since" | "irr" | "abs">("since");
  let customStart = $state("");
  let customEnd = $state("");

  const groups: Array<"Core" | "History" | "Performance"> = ["Core", "History", "Performance"];

  function toggleCol(id: StatementBuiltinColId) {
    if (visibleCols.includes(id)) {
      visibleCols = visibleCols.filter((c) => c !== id);
    } else {
      visibleCols = [...visibleCols, id];
    }
    onChange();
  }

  function applyPreset(preset: "standard" | "performance" | "historical") {
    visibleCols = [...STATEMENT_PRESETS[preset]];
    onChange();
  }

  function addCustom() {
    const spec = buildCustomColumnSpec(customKind, customStart, customEnd);
    if (!spec) return;
    if (!customCols.some((c) => c.id === spec.id)) {
      customCols = [...customCols, spec];
      onChange();
    }
    customStart = "";
    customEnd = "";
  }

  function removeCustom(id: string) {
    customCols = customCols.filter((c) => c.id !== id);
    onChange();
  }
</script>

<div class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5 space-y-3 text-xs">
  <div
    class="flex flex-wrap items-center justify-between gap-2 pb-2 border-b border-[var(--border)]"
  >
    <span class="font-semibold text-[var(--text)]">Customize Statement Columns</span>
    <div class="flex flex-wrap items-center gap-1.5">
      <span class="text-[var(--muted)]">Presets:</span>
      {#each ["standard", "performance", "historical"] as p}
        <button
          type="button"
          onclick={() => applyPreset(p as "standard" | "performance" | "historical")}
          class="px-2 py-0.5 rounded border border-[var(--border)] bg-[var(--surface-elevated)] hover:border-[var(--accent)] capitalize cursor-pointer"
        >
          {p}
        </button>
      {/each}
    </div>
  </div>

  <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
    {#each groups as grp}
      <div class="space-y-1.5">
        <div class="text-[10px] font-semibold uppercase tracking-wider text-[var(--muted)]">
          {grp}
        </div>
        <div class="flex flex-col gap-1">
          {#each STATEMENT_COLUMNS.filter((c) => c.group === grp) as col (col.id)}
            <label class="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={visibleCols.includes(col.id)}
                onchange={() => toggleCol(col.id)}
                class="accent-[var(--accent)]"
              />
              <span>{col.label}</span>
            </label>
          {/each}
        </div>
      </div>
    {/each}
  </div>

  <div class="pt-2 border-t border-[var(--border)] space-y-2">
    <div class="text-[10px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Custom Date / Period Columns
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <select
        bind:value={customKind}
        class="px-2 py-1 rounded border border-[var(--border)] bg-[var(--surface-elevated)]"
      >
        <option value="since">Abs. Perf. Since Date</option>
        <option value="val">Value @ Date</option>
        <option value="irr">IRR Period</option>
        <option value="abs">Abs. Perf. Period</option>
      </select>
      <input
        type="date"
        bind:value={customStart}
        aria-label="Custom column start date"
        class="px-2 py-1 rounded border border-[var(--border)] bg-[var(--surface-elevated)]"
      />
      {#if customKind === "irr" || customKind === "abs"}
        <span class="text-[var(--muted)]">→</span>
        <input
          type="date"
          bind:value={customEnd}
          aria-label="Custom column end date"
          class="px-2 py-1 rounded border border-[var(--border)] bg-[var(--surface-elevated)]"
        />
      {/if}
      <button
        type="button"
        onclick={addCustom}
        class="inline-flex items-center gap-1 px-2.5 py-1 rounded bg-[var(--accent)] text-white font-medium cursor-pointer"
      >
        <Plus class="w-3.5 h-3.5" /> Add
      </button>
    </div>

    {#if customCols.length > 0}
      <div class="flex flex-wrap gap-1.5">
        {#each customCols as cc (cc.id)}
          <span
            class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-[var(--surface-elevated)] border border-[var(--border)]"
          >
            {cc.label}
            <button
              type="button"
              onclick={() => removeCustom(cc.id)}
              class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
              aria-label="Remove {cc.label}"
            >
              <X class="w-3 h-3" />
            </button>
          </span>
        {/each}
      </div>
    {/if}
  </div>
</div>
