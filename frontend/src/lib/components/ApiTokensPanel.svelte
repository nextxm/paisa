<script lang="ts">
  import dayjs from "dayjs";
  import { onMount } from "svelte";
  import { Copy, Check, KeyRound, Trash2 } from "lucide-svelte";
  import { apiDelete, apiGet, apiPost } from "$lib/api";

  interface ApiTokenItem {
    id: number;
    name: string;
    prefix: string;
    created_at: string;
    last_used_at?: string | null;
  }

  interface CreatedTokenResponse {
    id: number;
    name: string;
    prefix: string;
    token: string;
    created_at: string;
  }

  let tokens = $state<ApiTokenItem[]>([]);
  let loading = $state(true);
  let creating = $state(false);
  let tokenName = $state("");
  let newlyCreatedToken = $state<CreatedTokenResponse | null>(null);
  let copied = $state(false);
  let errorMsg = $state<string | null>(null);

  async function loadTokens() {
    loading = true;
    errorMsg = null;
    try {
      const res = await apiGet<{ tokens?: ApiTokenItem[] }>("/api/auth/tokens");
      tokens = res.tokens || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : "Failed to load API tokens";
    } finally {
      loading = false;
    }
  }

  async function createToken(event: Event) {
    event.preventDefault();
    const trimmed = tokenName.trim();
    if (!trimmed || creating) return;

    creating = true;
    errorMsg = null;
    copied = false;
    try {
      const res = await apiPost<CreatedTokenResponse>("/api/auth/tokens", { name: trimmed });
      newlyCreatedToken = res;
      tokenName = "";
      await loadTokens();
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : "Failed to generate token";
    } finally {
      creating = false;
    }
  }

  async function revokeToken(id: number) {
    errorMsg = null;
    try {
      await apiDelete(`/api/auth/tokens/${id}`);
      if (newlyCreatedToken?.id === id) {
        newlyCreatedToken = null;
      }
      tokens = tokens.filter((t) => t.id !== id);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : "Failed to revoke token";
    }
  }

  async function copyToken() {
    if (!newlyCreatedToken) return;
    try {
      await navigator.clipboard.writeText(newlyCreatedToken.token);
      copied = true;
      setTimeout(() => (copied = false), 2000);
    } catch {
      errorMsg = "Unable to copy automatically — please copy the token manually.";
    }
  }

  onMount(loadTokens);
</script>

<div class="space-y-5">
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-4">
    <div class="flex items-start gap-3">
      <KeyRound class="w-5 h-5 text-[var(--accent)] mt-0.5 shrink-0" />
      <div>
        <h2 class="text-sm font-semibold">Mobile &amp; API Auth Tokens</h2>
        <p class="text-xs text-[var(--muted)] mt-0.5">
          Generate a token to link the Paisa Android app to this server. Revoking a token
          immediately disconnects that device.
        </p>
      </div>
    </div>

    <form class="flex flex-wrap items-center gap-3" onsubmit={createToken}>
      <input
        type="text"
        bind:value={tokenName}
        placeholder="Device name (e.g. Pixel 8)"
        class="flex-1 min-w-[220px] px-3 py-2 rounded-lg text-sm bg-[var(--surface-elevated)] border border-[var(--border)] text-[var(--text)] focus:outline-none focus:border-[var(--accent)]"
      />
      <button
        type="submit"
        disabled={creating || !tokenName.trim()}
        class="px-4 py-2 rounded-lg text-sm font-medium bg-[var(--accent)] text-[var(--accent-fg)] disabled:opacity-50 cursor-pointer"
      >
        {creating ? "Generating…" : "Generate Token"}
      </button>
    </form>

    {#if errorMsg}
      <p class="text-xs text-[var(--loss)]">{errorMsg}</p>
    {/if}

    {#if newlyCreatedToken}
      <div class="rounded-lg border border-[var(--accent)]/40 bg-[var(--accent)]/10 p-4 space-y-2">
        <div class="flex items-center justify-between gap-2">
          <span class="text-xs font-semibold text-[var(--text)]">
            Token created for “{newlyCreatedToken.name}” — copy it now (shown only once):
          </span>
          <button
            type="button"
            onclick={copyToken}
            class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
          >
            {#if copied}
              <Check class="w-3.5 h-3.5 text-[var(--gain)]" />
              Copied
            {:else}
              <Copy class="w-3.5 h-3.5" />
              Copy
            {/if}
          </button>
        </div>
        <div
          class="font-mono text-xs break-all select-all p-2.5 rounded bg-[var(--surface)] border border-[var(--border)]"
        >
          {newlyCreatedToken.token}
        </div>
      </div>
    {/if}
  </div>

  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
    <div class="px-5 py-3 border-b border-[var(--border)] flex items-center justify-between">
      <h3 class="text-sm font-semibold">Active Tokens ({tokens.length})</h3>
    </div>

    {#if loading}
      <div class="p-6 text-center text-xs text-[var(--muted)]">Loading tokens…</div>
    {:else if tokens.length === 0}
      <div class="p-6 text-center text-xs text-[var(--muted)]">
        No API tokens generated yet. Create one above to link your Android app.
      </div>
    {:else}
      <div class="divide-y divide-[var(--border)]">
        {#each tokens as tok (tok.id)}
          <div class="px-5 py-3 flex items-center justify-between gap-4">
            <div class="min-w-0">
              <div class="text-sm font-medium truncate">{tok.name}</div>
              <div class="text-xs text-[var(--muted)] font-mono mt-0.5">
                {tok.prefix}… · Created {dayjs(tok.created_at).format("DD MMM YYYY")}
                {#if tok.last_used_at}
                  · Last used {dayjs(tok.last_used_at).format("DD MMM YYYY HH:mm")}
                {/if}
              </div>
            </div>
            <button
              type="button"
              onclick={() => revokeToken(tok.id)}
              class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg text-xs font-medium text-[var(--loss)] hover:bg-[var(--loss)]/10 cursor-pointer shrink-0"
            >
              <Trash2 class="w-3.5 h-3.5" />
              Revoke
            </button>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>
