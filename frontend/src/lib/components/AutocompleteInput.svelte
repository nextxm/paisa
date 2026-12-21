<script lang="ts">
  import { filterSuggestions } from "$lib/autocomplete";

  let {
    id,
    value = "",
    suggestions = [],
    placeholder = "",
    disabled = false,
    inputClass = "",
    onChange,
    onCommit
  }: {
    id?: string;
    value?: string;
    suggestions?: ReadonlyArray<string>;
    placeholder?: string;
    disabled?: boolean;
    inputClass?: string;
    onChange: (next: string) => void;
    onCommit?: (next: string) => void;
  } = $props();

  let open = $state(false);
  let activeIndex = $state(0);
  let inputEl = $state<HTMLInputElement | null>(null);
  let dropdownStyle = $state("");

  const filtered = $derived(open ? filterSuggestions(suggestions, value) : []);

  function updateDropdownPosition() {
    if (!inputEl || typeof window === "undefined") return;
    const rect = inputEl.getBoundingClientRect();
    const spaceBelow = window.innerHeight - rect.bottom;
    const openAbove = spaceBelow < 220 && rect.top > spaceBelow;
    const width = Math.max(rect.width, 220);
    const left = Math.min(rect.left, Math.max(8, window.innerWidth - width - 8));
    if (openAbove) {
      dropdownStyle = `position:fixed;left:${left}px;bottom:${window.innerHeight - rect.top + 4}px;width:${width}px;`;
    } else {
      dropdownStyle = `position:fixed;left:${left}px;top:${rect.bottom + 4}px;width:${width}px;`;
    }
  }

  function openDropdown() {
    if (disabled || suggestions.length === 0) return;
    updateDropdownPosition();
    open = true;
    activeIndex = 0;
  }

  function selectItem(item: string) {
    onChange(item);
    onCommit?.(item);
    open = false;
    activeIndex = 0;
  }

  function handleKeydown(e: KeyboardEvent) {
    if (!open && (e.key === "ArrowDown" || e.key === "ArrowUp") && suggestions.length > 0) {
      openDropdown();
      e.preventDefault();
      return;
    }
    if (!open || filtered.length === 0) {
      if (e.key === "Enter") {
        onCommit?.(value);
      }
      return;
    }

    if (e.key === "ArrowDown") {
      e.preventDefault();
      activeIndex = (activeIndex + 1) % filtered.length;
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      activeIndex = (activeIndex - 1 + filtered.length) % filtered.length;
    } else if (e.key === "Enter") {
      e.preventDefault();
      selectItem(filtered[activeIndex] ?? filtered[0]);
    } else if (e.key === "Escape") {
      open = false;
    }
  }
</script>

<div class="relative w-full">
  <input
    bind:this={inputEl}
    {id}
    type="text"
    {disabled}
    {placeholder}
    {value}
    autocomplete="off"
    onfocus={() => {
      openDropdown();
    }}
    onblur={() => {
      if (open) {
        open = false;
      }
      onCommit?.(value);
    }}
    oninput={(e) => {
      const next = (e.currentTarget as HTMLInputElement).value;
      onChange(next);
      updateDropdownPosition();
      open = true;
      activeIndex = 0;
    }}
    onkeydown={handleKeydown}
    class={inputClass}
  />

  {#if open && !disabled && filtered.length > 0}
    <ul
      role="listbox"
      style={dropdownStyle}
      class="z-50 max-h-52 overflow-y-auto rounded-lg border border-[var(--border)] bg-[var(--surface)] shadow-lg py-1 text-xs font-mono"
    >
      {#each filtered as item, idx (item)}
        <li role="option" aria-selected={idx === activeIndex}>
          <button
            type="button"
            onmousedown={(e) => {
              e.preventDefault();
              selectItem(item);
            }}
            onmouseenter={() => (activeIndex = idx)}
            class="w-full text-left px-3 py-1.5 cursor-pointer truncate {idx === activeIndex
              ? 'bg-[var(--accent)]/15 text-[var(--accent)] font-medium'
              : 'text-[var(--text)] hover:bg-[var(--surface-elevated)]'}"
          >
            {item}
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</div>
