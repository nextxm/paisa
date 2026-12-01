<script lang="ts">
  interface Props {
    label?: string;
  }

  let { label = "Loading..." }: Props = $props();
</script>

<div
  class="h-64 rounded-xl bg-[var(--surface)] border border-[var(--border)] flex flex-col items-center justify-center gap-3 text-sm text-[var(--muted)]"
  role="status"
  aria-live="polite"
>
  <span
    class="w-6 h-6 rounded-full border-2 border-[var(--border)] border-t-[var(--accent)] animate-spin"
  ></span>
  <span>{label}</span>
</div>
