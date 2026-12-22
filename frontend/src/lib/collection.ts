import { get, writable } from "svelte/store";

export interface CollectionConfig {
  id: string;
  name: string;
  accounts: string[];
  exclude_accounts?: string[];
}

export const COLLECTION_STORAGE_KEY = "paisa-active-collection";

function readInitialCollection(): string {
  if (typeof window === "undefined") return "";
  try {
    const fromUrl = new URLSearchParams(window.location.search).get("collection") || "";
    if (fromUrl.trim()) return fromUrl.trim();
    return (localStorage.getItem(COLLECTION_STORAGE_KEY) || "").trim();
  } catch {
    return "";
  }
}

export const activeCollection = writable<string>(readInitialCollection());

export function getActiveCollection(): string {
  return get(activeCollection).trim();
}

export function setActiveCollection(id: string): void {
  const clean = id.trim();
  activeCollection.set(clean);
  if (typeof window !== "undefined") {
    try {
      if (clean) {
        localStorage.setItem(COLLECTION_STORAGE_KEY, clean);
      } else {
        localStorage.removeItem(COLLECTION_STORAGE_KEY);
      }
      const url = new URL(window.location.href);
      if (clean) {
        url.searchParams.set("collection", clean);
      } else {
        url.searchParams.delete("collection");
      }
      window.history.replaceState({}, "", url.toString());
    } catch {
      // ignore storage/history errors
    }
  }
}

export function appendCollectionParam(path: string, collectionId: string): string {
  const clean = collectionId.trim();
  if (!clean) return path;
  const sep = path.includes("?") ? "&" : "?";
  return `${path}${sep}collection=${encodeURIComponent(clean)}`;
}
