import { goto } from "$app/navigation";

export function readTabParam<T extends string>(url: URL, validTabs: readonly T[], fallback: T): T {
  const tab = url.searchParams.get("tab");
  if (tab && (validTabs as readonly string[]).includes(tab)) {
    return tab as T;
  }
  return fallback;
}

export function setTabParam<T extends string>(url: URL, tab: T, defaultTab: T): void {
  const next = new URL(url);
  if (tab === defaultTab) {
    next.searchParams.delete("tab");
  } else {
    next.searchParams.set("tab", tab);
  }
  const target = `${next.pathname}${next.search}${next.hash}`;
  if (target !== `${url.pathname}${url.search}${url.hash}`) {
    void goto(target, { replaceState: true, keepFocus: true, noScroll: true });
  }
}
