<script lang="ts">
  import { onMount } from "svelte";
  import { apiPost, apiRequest, appPath } from "$lib/api";
  import Logo from "$lib/components/Logo.svelte";

  interface AuthProvidersResponse {
    password: boolean;
    oidc: {
      enabled: boolean;
      name: string;
    };
  }

  let username = $state("");
  let password = $state("");
  let loading = $state(false);
  let error = $state<string | null>(null);
  let passwordEnabled = $state(true);
  let oidcEnabled = $state(false);
  let oidcName = $state("OIDC");
  let showLocalLogin = $state(true);

  onMount(async () => {
    if (typeof window !== "undefined") {
      const params = new URLSearchParams(window.location.search);
      const urlError = params.get("error");
      if (urlError) {
        error = urlError;
      }
    }
    try {
      const providers = await apiRequest<AuthProvidersResponse>("/api/auth/providers", {
        method: "GET",
        background: true,
        skipAuthRedirect: true
      });
      if (typeof providers?.password === "boolean") {
        passwordEnabled = providers.password;
      }
      if (typeof providers?.oidc?.enabled === "boolean") {
        oidcEnabled = providers.oidc.enabled;
      }
      if (providers?.oidc?.name) {
        oidcName = providers.oidc.name;
      }
      if (oidcEnabled) {
        showLocalLogin = false;
      }
    } catch {
      // Fall back to password login form if providers endpoint is unreachable.
    }
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    loading = true;
    error = null;
    try {
      const data = await apiPost<{ token?: string }>(
        "/api/auth/login",
        { username, password },
        { background: true, skipAuthRedirect: true }
      );
      if (data.token) {
        try {
          localStorage.setItem("paisa_authenticated", "true");
          localStorage.removeItem("token");
        } catch {}
      }
      window.location.href = appPath("/");
    } catch (err) {
      error = err instanceof Error ? err.message : "Login failed";
    } finally {
      loading = false;
    }
  }
</script>

<div class="min-h-[75vh] flex items-center justify-center p-4">
  <div
    class="w-full max-w-sm rounded-xl bg-[var(--surface)] border border-[var(--border)] p-6 space-y-5"
  >
    <div class="flex items-center gap-2.5">
      <Logo size={28} />
      <div>
        <div class="flex items-center gap-2">
          <h1 class="text-lg font-semibold leading-tight">Sign in to Paisa</h1>
          <span
            class="px-1.5 py-0.5 rounded-full text-[10px] font-mono font-semibold bg-[var(--accent)]/15 text-[var(--accent)]"
          >
            v2
          </span>
        </div>
        <p class="text-xs text-[var(--muted)]">Personal Finance Manager</p>
      </div>
    </div>

    {#if error}
      <div
        class="rounded-lg bg-[var(--loss)]/10 border border-[var(--loss)]/30 px-3 py-2 text-xs text-[var(--loss)]"
      >
        {error}
      </div>
    {/if}

    {#if oidcEnabled}
      <a
        href={appPath("/api/auth/oidc/login")}
        class="block w-full text-center py-2.5 rounded-lg text-sm font-medium bg-[var(--accent)] text-[var(--accent-fg)] hover:opacity-90"
      >
        Sign in with {oidcName}
      </a>
    {/if}

    {#if passwordEnabled}
      {#if oidcEnabled && !showLocalLogin}
        <button
          type="button"
          onclick={() => (showLocalLogin = true)}
          class="w-full text-center text-xs text-[var(--muted)] hover:text-[var(--fg)] cursor-pointer"
        >
          Sign in with local account
        </button>
      {:else}
        <form class="space-y-3.5 text-sm" onsubmit={submit}>
          <div>
            <label class="block text-xs font-medium text-[var(--muted)] mb-1" for="login-user">
              Username
            </label>
            <input
              id="login-user"
              type="text"
              bind:value={username}
              class="w-full px-3 py-2 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
              required
            />
          </div>
          <div>
            <label class="block text-xs font-medium text-[var(--muted)] mb-1" for="login-pass">
              Password
            </label>
            <input
              id="login-pass"
              type="password"
              bind:value={password}
              class="w-full px-3 py-2 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
              required
            />
          </div>
          <button
            type="submit"
            disabled={loading}
            class="w-full py-2 rounded-lg text-sm font-medium bg-[var(--accent)] text-[var(--accent-fg)] hover:opacity-90 disabled:opacity-50 cursor-pointer"
          >
            {loading ? "Signing in…" : "Sign in"}
          </button>
        </form>
      {/if}
    {/if}
  </div>
</div>
