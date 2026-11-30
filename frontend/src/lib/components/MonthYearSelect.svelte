<script lang="ts">
  import dayjs from "dayjs";

  let {
    value = $bindable(""),
    id,
    minYear = dayjs().year() - 5,
    maxYear = dayjs().year() + 50
  }: {
    value?: string;
    id?: string;
    minYear?: number;
    maxYear?: number;
  } = $props();

  const months = [
    { value: "01", label: "Jan" },
    { value: "02", label: "Feb" },
    { value: "03", label: "Mar" },
    { value: "04", label: "Apr" },
    { value: "05", label: "May" },
    { value: "06", label: "Jun" },
    { value: "07", label: "Jul" },
    { value: "08", label: "Aug" },
    { value: "09", label: "Sep" },
    { value: "10", label: "Oct" },
    { value: "11", label: "Nov" },
    { value: "12", label: "Dec" }
  ];

  const parsedYear = $derived.by(() => {
    const match = /^(\d{4})-(\d{2})/.exec((value || "").trim());
    return match ? Number(match[1]) : dayjs().year();
  });

  const parsedMonth = $derived.by(() => {
    const match = /^(\d{4})-(\d{2})/.exec((value || "").trim());
    return match ? match[2] : dayjs().format("MM");
  });

  const years = $derived.by(() => {
    const start = Math.min(minYear, parsedYear);
    const end = Math.max(maxYear, parsedYear);
    const list: number[] = [];
    for (let y = start; y <= end; y++) {
      list.push(y);
    }
    return list;
  });

  function update(nextYear: number, nextMonth: string) {
    value = `${nextYear}-${nextMonth}`;
  }
</script>

<div
  class="flex items-center rounded-md bg-[var(--surface)] border border-[var(--border)] overflow-hidden tabular-nums"
>
  <select
    {id}
    aria-label="Month"
    value={parsedMonth}
    onchange={(e) => update(parsedYear, (e.currentTarget as HTMLSelectElement).value)}
    class="w-1/2 px-1.5 py-1.5 bg-transparent outline-none cursor-pointer"
  >
    {#each months as m}
      <option value={m.value}>{m.label}</option>
    {/each}
  </select>
  <span class="h-4 w-px bg-[var(--border)] shrink-0"></span>
  <select
    aria-label="Year"
    value={parsedYear}
    onchange={(e) => update(Number((e.currentTarget as HTMLSelectElement).value), parsedMonth)}
    class="w-1/2 px-1.5 py-1.5 bg-transparent outline-none cursor-pointer"
  >
    {#each years as y}
      <option value={y}>{y}</option>
    {/each}
  </select>
</div>
