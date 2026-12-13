<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, formatMoney, formatShortDate } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";

  interface PolicyRenewalStatus {
    name: string;
    type: string;
    cover_amount: number | string;
    renewal_date?: string;
    days_remaining?: number | null;
    status: "active" | "renewing_soon" | "expired";
  }

  interface ProtectionChecklistResponse {
    as_of_date: string;
    term_life_cover: number | string;
    recommended_term_life: number | string;
    term_life_gap: number | string;
    term_life_adequate: boolean;
    health_cover: number | string;
    recommended_health_cover: number | string;
    health_cover_adequate: boolean;
    policies: PolicyRenewalStatus[];
    verified_nominee_count: number;
    total_active_asset_count: number;
    unverified_nominee_accounts: string[];
    readiness_score: number;
  }

  let data = $state<ProtectionChecklistResponse | null>(null);

  async function loadProtection() {
    try {
      const url = appendAsOfParam("/api/health/protection", $globalAsOfDate);
      data = await apiGet<ProtectionChecklistResponse>(url, { background: true });
    } catch {
      // handled by apiGet
    }
  }

  onMount(() => {
    void loadProtection();
  });
</script>

{#if data}
  <section
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-4 text-xs"
  >
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <h2 class="text-sm font-semibold">Protection & Estate Readiness</h2>
        <p class="text-[11px] text-[var(--muted)]">
          Term Life cover, Health insurance renewals & active account nominee audit
        </p>
      </div>
      <span
        class="px-3 py-1 rounded-full text-xs font-semibold tabular-nums {data.readiness_score >= 75
          ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
          : data.readiness_score >= 45
            ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
            : 'bg-rose-500/15 text-rose-600 dark:text-rose-400'}"
      >
        Readiness: {data.readiness_score} / 100
      </span>
    </div>

    <div class="grid grid-cols-1 md:grid-cols-3 gap-3 tabular-nums">
      <div
        class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3 space-y-1"
      >
        <div class="flex items-center justify-between">
          <span class="text-[10px] uppercase tracking-wider text-[var(--muted)]"
            >Term Life Cover</span
          >
          <span
            class="px-2 py-0.5 rounded-full text-[10px] font-semibold {data.term_life_adequate
              ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
              : 'bg-amber-500/15 text-amber-600 dark:text-amber-400'}"
          >
            {data.term_life_adequate ? "Adequate" : "Gap"}
          </span>
        </div>
        <div class="text-base font-semibold">{formatMoney(Number(data.term_life_cover))}</div>
        <div class="text-[11px] text-[var(--muted)]">
          Target (12× inc + debt): {formatMoney(Number(data.recommended_term_life))}
        </div>
      </div>

      <div
        class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3 space-y-1"
      >
        <div class="flex items-center justify-between">
          <span class="text-[10px] uppercase tracking-wider text-[var(--muted)]"
            >Health Insurance</span
          >
          <span
            class="px-2 py-0.5 rounded-full text-[10px] font-semibold {data.health_cover_adequate
              ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
              : 'bg-amber-500/15 text-amber-600 dark:text-amber-400'}"
          >
            {data.health_cover_adequate ? "Adequate" : "Review"}
          </span>
        </div>
        <div class="text-base font-semibold">{formatMoney(Number(data.health_cover))}</div>
        <div class="text-[11px] text-[var(--muted)]">
          Baseline target: {formatMoney(Number(data.recommended_health_cover))}
        </div>
      </div>

      <div
        class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3 space-y-1"
      >
        <div class="flex items-center justify-between">
          <span class="text-[10px] uppercase tracking-wider text-[var(--muted)]"
            >Account Nominees</span
          >
          <span class="text-[10px] text-[var(--muted)]">
            {data.verified_nominee_count} / {data.total_active_asset_count} verified
          </span>
        </div>
        <div class="text-base font-semibold">
          {data.total_active_asset_count > 0
            ? `${Math.round((data.verified_nominee_count / data.total_active_asset_count) * 100)}%`
            : "100%"}
        </div>
        <div class="text-[11px] text-[var(--muted)]">
          Set <code class="px-1 rounded bg-[var(--surface-elevated)]">nominee_verified: true</code> in
          config
        </div>
      </div>
    </div>

    {#if data.policies.length > 0}
      <div class="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)] px-3">
        {#each data.policies as pol}
          <div class="py-2 flex items-center justify-between gap-2 tabular-nums">
            <div>
              <span class="font-medium">{pol.name}</span>
              <span class="text-[11px] text-[var(--muted)] ml-2">
                Cover: {formatMoney(Number(pol.cover_amount))}
              </span>
            </div>
            <div class="flex items-center gap-2">
              {#if pol.renewal_date}
                <span class="text-[11px] text-[var(--muted)]">
                  Renews {formatShortDate(pol.renewal_date)}
                </span>
              {/if}
              <span
                class="px-2 py-0.5 rounded-full text-[10px] font-medium {pol.status === 'expired'
                  ? 'bg-rose-500/15 text-rose-600 dark:text-rose-400'
                  : pol.status === 'renewing_soon'
                    ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
                    : 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'}"
              >
                {pol.status === "expired"
                  ? "Expired"
                  : pol.status === "renewing_soon"
                    ? `${pol.days_remaining}d left`
                    : "Active"}
              </span>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </section>
{/if}
