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
  next.searchParams.delete("view");
  const target = `${next.pathname}${next.search}${next.hash}`;
  if (target !== `${url.pathname}${url.search}${url.hash}`) {
    void goto(target, { replaceState: true, keepFocus: true, noScroll: true });
  }
}

export function setViewParam<T extends string>(url: URL, view: T, defaultView: T): void {
  const next = new URL(url);
  if (view === defaultView) {
    next.searchParams.delete("view");
  } else {
    next.searchParams.set("view", view);
  }
  const target = `${next.pathname}${next.search}${next.hash}`;
  if (target !== `${url.pathname}${url.search}${url.hash}`) {
    void goto(target, { replaceState: true, keepFocus: true, noScroll: true });
  }
}
