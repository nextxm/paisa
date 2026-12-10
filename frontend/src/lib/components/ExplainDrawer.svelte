<script lang="ts">
  import { Calendar, Calculator, Globe, X } from "lucide-svelte";
  import { formatMoney, formatShortDate } from "$lib/api";
  import type { ExplainData } from "$lib/explain";

  let {
    open = $bindable(false),
    loading = false,
    error = null,
    data = null
  }: {
    open: boolean;
    loading?: boolean;
    error?: string | null;
    data: ExplainData | null;
  } = $props();

  function close() {
    open = false;
  }

  function handleKeydown(e: KeyboardEvent) {
    if (open && e.key === "Escape") {
      close();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <div class="fixed inset-0 z-50 flex justify-end">
    <button
      type="button"
      class="fixed inset-0 bg-black/40 backdrop-blur-[1px]"
      aria-label="Close audit drawer"
      onclick={close}
    ></button>

    <aside
      class="relative z-10 w-full max-w-md bg-[var(--surface)] border-l border-[var(--border)] h-full flex flex-col shadow-xl"
      aria-label="Show your work audit drawer"
    >
      <div class="flex items-center justify-between px-5 py-4 border-b border-[var(--border)]">
        <div class="min-w-0">
          <div
            class="inline-flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-[var(--accent)]"
          >
            <Calculator class="w-3.5 h-3.5" />
            <span>Show Your Work</span>
          </div>
          <h2 class="text-base font-semibold mt-0.5 truncate">
            {data?.title || "Calculation Audit"}
          </h2>
        </div>
        <button
          type="button"
          class="p-1.5 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer"
          onclick={close}
          aria-label="Close"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <div class="flex-1 overflow-y-auto p-5 space-y-5 text-sm">
        {#if loading}
          <div class="py-12 text-center text-xs text-[var(--muted)]">
            Computing audit breakdown...
          </div>
        {:else if error}
          <div
            class="rounded-xl border border-[var(--loss)]/30 bg-[var(--loss)]/10 p-4 text-xs text-[var(--loss)]"
          >
            {error}
          </div>
        {:else if data}
          <div
            class="rounded-xl bg-[var(--surface-elevated)]/60 border border-[var(--border)] px-4 py-3 flex items-center justify-between gap-3"
          >
            <span class="text-xs font-medium uppercase tracking-wider text-[var(--muted)]">
              Result
            </span>
            <span class="text-lg font-bold tabular-nums">{data.formatted_value}</span>
          </div>

          <div class="space-y-1.5">
            <div class="text-xs font-medium uppercase tracking-wider text-[var(--muted)]">
              Formula
            </div>
            <div
              class="rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] p-3 font-mono text-xs leading-relaxed break-words"
            >
              {data.formula}
            </div>
            {#if data.formula_notes}
              <p class="text-xs text-[var(--muted)] leading-relaxed">{data.formula_notes}</p>
            {/if}
          </div>

          <div class="space-y-1.5">
            <div
              class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wider text-[var(--muted)]"
            >
              <Calendar class="w-3.5 h-3.5" />
              <span>Date Window</span>
            </div>
            <div
              class="rounded-xl border border-[var(--border)] px-3.5 py-2.5 flex items-center justify-between text-xs tabular-nums"
            >
              <span>
                {data.window_start ? formatShortDate(data.window_start) : "Inception"}
              </span>
              <span class="text-[var(--muted)]">→</span>
              <span class="font-medium">{formatShortDate(data.window_end)}</span>
            </div>
          </div>

          {#if data.steps && data.steps.length > 0}
            <div class="space-y-1.5">
              <div class="text-xs font-medium uppercase tracking-wider text-[var(--muted)]">
                Inputs &amp; Breakdown
              </div>
              <div class="rounded-xl border border-[var(--border)] divide-y divide-[var(--border)]">
                {#each data.steps as step}
                  <div class="px-3.5 py-2.5 flex items-start justify-between gap-3 text-xs">
                    <div class="min-w-0">
                      <div class="font-medium">{step.label}</div>
                      {#if step.detail}
                        <div class="text-[11px] text-[var(--muted)] mt-0.5">{step.detail}</div>
                      {/if}
                    </div>
                    <span class="font-semibold tabular-nums shrink-0 text-right">{step.value}</span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}

          {#if data.fx_rates && data.fx_rates.length > 0}
            <div class="space-y-1.5">
              <div
                class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wider text-[var(--muted)]"
              >
                <Globe class="w-3.5 h-3.5" />
                <span>FX Rates Applied</span>
              </div>
              <div class="rounded-xl border border-[var(--border)] divide-y divide-[var(--border)]">
                {#each data.fx_rates as fx}
                  <div class="px-3.5 py-2.5 flex items-center justify-between gap-3 text-xs">
                    <div>
                      <div class="font-medium">
                        {fx.base} → {fx.quote}
                      </div>
                      <div class="text-[11px] text-[var(--muted)]">
                        As of {formatShortDate(fx.date)} · {fx.derived ? "Derived" : "Direct"}
                      </div>
                    </div>
                    <span class="font-mono font-semibold tabular-nums">
                      {Number(fx.rate).toFixed(4)}
                    </span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}

          {#if data.cashflows && data.cashflows.length > 0}
            <div class="space-y-1.5">
              <div class="text-xs font-medium uppercase tracking-wider text-[var(--muted)]">
                Dated Cashflows ({data.cashflows.length})
              </div>
              <div
                class="rounded-xl border border-[var(--border)] divide-y divide-[var(--border)] max-h-64 overflow-y-auto"
              >
                {#each data.cashflows as cf}
                  {@const amt = Number(cf.amount) || 0}
                  <div class="px-3.5 py-2 flex items-center justify-between gap-3 text-xs">
                    <div class="min-w-0">
                      <div class="flex items-center gap-1.5">
                        <span class="font-medium tabular-nums">{formatShortDate(cf.date)}</span>
                        <span
                          class="px-1.5 py-0.2 rounded text-[10px] capitalize bg-[var(--surface-elevated)] border border-[var(--border)] text-[var(--muted)]"
                        >
                          {cf.kind}
                        </span>
                      </div>
                      {#if cf.note}
                        <div class="text-[11px] text-[var(--muted)] truncate">{cf.note}</div>
                      {/if}
                    </div>
                    <span
                      class="tabular-nums font-semibold shrink-0 {amt < 0
                        ? 'text-[var(--loss)]'
                        : 'text-[var(--gain)]'}"
                    >
                      {amt > 0 ? "+" : ""}{formatMoney(amt, data.currency)}
                    </span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}
        {/if}
      </div>
    </aside>
  </div>
{/if}
