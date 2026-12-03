import { writable } from "svelte/store";
import { runtime } from "$lib/api";

const STORAGE_KEY = "paisa-v2-as-of-date";
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

export function todayISODate(): string {
  const runtimeNow = typeof runtime.now === "string" ? runtime.now.slice(0, 10) : "";
  if (DATE_RE.test(runtimeNow)) return runtimeNow;
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, "0");
  const d = String(now.getDate()).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

function readInitialAsOfDate(): string {
  if (typeof window === "undefined") return "";
  try {
    const fromUrl = new URLSearchParams(window.location.search).get("as_of_date") || "";
    if (DATE_RE.test(fromUrl) && fromUrl !== todayISODate()) return fromUrl;
    const saved = localStorage.getItem(STORAGE_KEY) || "";
    return DATE_RE.test(saved) && saved !== todayISODate() ? saved : "";
  } catch {
    return "";
  }
}

export const globalAsOfDate = writable<string>(readInitialAsOfDate());

export function setGlobalAsOfDate(value: string): void {
  const trimmed = value.trim();
  const clean = DATE_RE.test(trimmed) && trimmed !== todayISODate() ? trimmed : "";
  globalAsOfDate.set(clean);
  if (typeof window !== "undefined") {
    try {
      if (clean) {
        localStorage.setItem(STORAGE_KEY, clean);
      } else {
        localStorage.removeItem(STORAGE_KEY);
      }
      const url = new URL(window.location.href);
      if (clean) {
        url.searchParams.set("as_of_date", clean);
      } else {
        url.searchParams.delete("as_of_date");
      }
      window.history.replaceState({}, "", url.toString());
    } catch {
      // ignore storage/history errors
    }
  }
}

export function appendAsOfParam(path: string, asOfDate: string): string {
  const clean = asOfDate.trim();
  if (!DATE_RE.test(clean)) return path;
  const sep = path.includes("?") ? "&" : "?";
  return `${path}${sep}as_of_date=${encodeURIComponent(clean)}`;
}
