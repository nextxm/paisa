<script lang="ts">
  import dayjs from "dayjs";
  import { apiPost, formatMoney, formatShortDate, runtime, triggerSync } from "$lib/api";
  import { globalAsOfDate } from "$lib/as_of_date";
  import {
    normalizeRecurringItems,
    type NormalizedRecurringItem,
    type RawTransactionSequence
  } from "$lib/recurring_helpers";

  export type RecurringItem = RawTransactionSequence;

  let {
    recurringItems,
    recurringView = $bindable<"calendar" | "list">("calendar"),
    onPosted
  }: {
    recurringItems: RawTransactionSequence[];
    recurringView: "calendar" | "list";
    onPosted?: () => void | Promise<void>;
  } = $props();

  const normalized = $derived(
    normalizeRecurringItems(
      recurringItems,
      runtime.defaultCurrency || "INR",
      $globalAsOfDate || undefined
    )
  );
  const dueCount = $derived(normalized.filter((i) => i.isDue).length);

  let postingKey = $state<string | null>(null);
  let postDateByKey = $state<Record<string, string>>({});
  let statusMessage = $state<string | null>(null);
  let errorMessage = $state<string | null>(null);

  async function postRecurring(item: NormalizedRecurringItem) {
    if (item.postings.length < 2) {
      errorMessage = `Cannot post "${item.title}": template has fewer than 2 postings.`;
      return;
    }
    postingKey = item.key;
    statusMessage = null;
    errorMessage = null;
    try {
      const postDate = postDateByKey[item.key] || item.nextDate || dayjs().format("YYYY-MM-DD");
      await apiPost("/api/transaction/add", {
        date: postDate,
        payee: item.payee || item.title,
        narration: item.narration,
        postings: item.postings
      });
      statusMessage = `Posted "${item.title}" for ${postDate}.`;
      await triggerSync();
      await onPosted?.();
    } catch (e) {
      errorMessage = e instanceof Error ? e.message : "Failed to post recurring transaction.";
    } finally {
      postingKey = null;
    }
  }
</script>

<div class="space-y-4">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="flex items-center gap-2">
      <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
        Recurring Bills &amp; Income ({normalized.length})
      </span>
      {#if dueCount > 0}
        <span
          class="px-2 py-0.5 rounded-full text-[11px] font-medium bg-[var(--warning)]/15 text-[var(--warning)]"
        >
          {dueCount} due
        </span>
      {/if}
    </div>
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

  {#if statusMessage}
    <p class="text-xs text-[var(--gain)]">{statusMessage}</p>
  {/if}
  {#if errorMessage}
    <p class="text-xs text-[var(--loss)]">{errorMessage}</p>
  {/if}

  {#if normalized.length === 0}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
    >
      No recurring transactions configured.
    </div>
  {:else if recurringView === "calendar"}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
      <div class="grid grid-cols-7 gap-2 text-xs">
        {#each Array.from({ length: 31 }, (_, i) => i + 1) as day}
          {@const itemsForDay = normalized.filter((it) => {
            if (!it.nextDate) return false;
            return dayjs(it.nextDate).date() === day;
          })}
          <div
            class="min-h-16 p-2 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40"
          >
            <div class="font-semibold text-[var(--muted)] tabular-nums">{day}</div>
            {#each itemsForDay as it}
              <div
                class="mt-1 px-1.5 py-0.5 rounded truncate text-[10px] font-medium {it.isDue
                  ? 'bg-[var(--warning)]/20 text-[var(--warning)]'
                  : 'bg-[var(--accent)]/15 text-[var(--accent)]'}"
                title={`${it.title} · ${formatMoney(it.amount, it.commodity)} (${it.nextDate})`}
              >
                {it.title}
              </div>
            {/each}
          </div>
        {/each}
      </div>
    </div>
  {:else}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div class="divide-y divide-[var(--border)]">
        {#each normalized as item}
          <div class="px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-sm">
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="font-medium truncate">{item.title}</span>
                {#if item.isDue}
                  <span
                    class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-[var(--warning)]/15 text-[var(--warning)]"
                  >
                    Due
                  </span>
                {/if}
              </div>
              <div class="text-xs text-[var(--muted)] mt-0.5">
                {item.frequency}
                {item.lastDate ? ` · Last: ${formatShortDate(item.lastDate)}` : ""}
                {item.nextDate ? ` · Next: ${formatShortDate(item.nextDate)}` : ""}
              </div>
            </div>
            <div class="flex items-center gap-3 shrink-0">
              <span class="font-semibold tabular-nums">
                {formatMoney(item.amount, item.commodity)}
              </span>
              {#if !runtime.readonly && item.postings.length >= 2}
                <input
                  type="date"
                  value={postDateByKey[item.key] || item.nextDate || dayjs().format("YYYY-MM-DD")}
                  onchange={(e) => {
                    postDateByKey = {
                      ...postDateByKey,
                      [item.key]: e.currentTarget.value
                    };
                  }}
                  class="px-2 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] text-xs"
                />
                <button
                  type="button"
                  disabled={postingKey === item.key}
                  onclick={() => postRecurring(item)}
                  class="px-2.5 py-1 rounded-md bg-[var(--accent)] text-[var(--accent-fg)] text-xs font-medium cursor-pointer disabled:opacity-50"
                >
                  {postingKey === item.key ? "Posting…" : "Post Now"}
                </button>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>
