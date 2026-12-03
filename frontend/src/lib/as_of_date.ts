import { writable } from "svelte/store";

const STORAGE_KEY = "paisa-v2-as-of-date";
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

function readInitialAsOfDate(): string {
  if (typeof window === "undefined") return "";
  try {
    const fromUrl = new URLSearchParams(window.location.search).get("as_of_date") || "";
    if (DATE_RE.test(fromUrl)) return fromUrl;
    const saved = localStorage.getItem(STORAGE_KEY) || "";
    return DATE_RE.test(saved) ? saved : "";
  } catch {
    return "";
  }
}

export const globalAsOfDate = writable<string>(readInitialAsOfDate());

export function setGlobalAsOfDate(value: string): void {
  const clean = DATE_RE.test(value.trim()) ? value.trim() : "";
  globalAsOfDate.set(clean);
  if (typeof window !== "undefined") {
    try {
      if (clean) {
        localStorage.setItem(STORAGE_KEY, clean);
      } else {
        localStorage.removeItem(STORAGE_KEY);
      }
    } catch {
      // ignore storage errors
    }
  }
}

export function appendAsOfParam(path: string, asOfDate: string): string {
  const clean = asOfDate.trim();
  if (!DATE_RE.test(clean)) return path;
  const sep = path.includes("?") ? "&" : "?";
  return `${path}${sep}as_of_date=${encodeURIComponent(clean)}`;
}
