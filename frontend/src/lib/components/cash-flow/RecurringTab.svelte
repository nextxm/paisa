<script lang="ts">
  import dayjs from "dayjs";
  import { formatMoney } from "$lib/api";

  export interface RecurringItem {
    name?: string;
    account?: string;
    payee?: string;
    narration?: string;
    amount?: number;
    next_date?: string;
    frequency?: string;
  }

  let {
    recurringItems,
    recurringView = $bindable<"calendar" | "list">("calendar")
  }: {
    recurringItems: RecurringItem[];
    recurringView: "calendar" | "list";
  } = $props();
</script>

<div class="space-y-4">
  <div class="flex items-center justify-between">
    <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
      Recurring Bills &amp; Income ({recurringItems.length})
    </span>
    <div
      class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5 text-xs"
    >
      <button
        type="button"
        class="px-2.5 py-1 rounded-md cursor-pointer {recurringView === 'calendar'
          ? 'bg-[var(--surface-elevated)] font-semibold'
          : 'text-[var(--muted)]'}"
        onclick={() => (recurringView = "calendar")}
      >
        Calendar Grid
      </button>
      <button
        type="button"
        class="px-2.5 py-1 rounded-md cursor-pointer {recurringView === 'list'
          ? 'bg-[var(--surface-elevated)] font-semibold'
          : 'text-[var(--muted)]'}"
        onclick={() => (recurringView = "list")}
      >
        List
      </button>
    </div>
  </div>

  {#if recurringItems.length === 0}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
    >
      No recurring transactions configured.
    </div>
  {:else if recurringView === "calendar"}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
      <div class="grid grid-cols-7 gap-2 text-xs">
        {#each Array.from({ length: 31 }, (_, i) => i + 1) as day}
          {@const itemsForDay = recurringItems.filter((it) => {
            if (!it.next_date) return false;
            return dayjs(it.next_date).date() === day;
          })}
          <div
            class="min-h-16 p-2 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40"
          >
            <div class="font-semibold text-[var(--muted)] tabular-nums">{day}</div>
            {#each itemsForDay as it}
              <div
                class="mt-1 px-1.5 py-0.5 rounded bg-[var(--accent)]/15 text-[var(--accent)] truncate text-[10px] font-medium"
              >
                {it.name || it.payee || it.account || "Bill"}
              </div>
            {/each}
          </div>
        {/each}
      </div>
    </div>
  {:else}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div class="divide-y divide-[var(--border)]">
        {#each recurringItems as item}
          <div class="px-4 py-3 flex items-center justify-between gap-3 text-sm">
            <div class="min-w-0">
              <div class="font-medium truncate">
                {item.name || item.payee || item.narration || item.account || "Recurring item"}
              </div>
              <div class="text-xs text-[var(--muted)]">
                {item.frequency || "Recurring"}
                {item.next_date ? ` · Next: ${item.next_date}` : ""}
              </div>
            </div>
            {#if item.amount !== undefined}
              <span class="font-semibold tabular-nums">{formatMoney(item.amount)}</span>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>
