import { writable } from "svelte/store";

const STORAGE_KEY = "kind-filters";

// Site default: an explicit empty filter — every kind ("n'importe quoi",
// ADR 0011). The store persists explicit picks; an absent entry means the
// default, and an explicit clear lands on the same state: both show
// everything.
function loadInitial(): string[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed)
      ? parsed.filter((k) => typeof k === "string")
      : [];
  } catch {
    return [];
  }
}

function createKindFilterStore() {
  const { subscribe, set, update } = writable<string[]>(loadInitial());

  function persist(kinds: string[]) {
    try {
      if (kinds.length === 0) localStorage.removeItem(STORAGE_KEY);
      else localStorage.setItem(STORAGE_KEY, JSON.stringify(kinds));
    } catch {
      // storage unavailable (private mode) — selection just won't persist
    }
  }

  return {
    subscribe,
    set: (kinds: string[]) => {
      persist(kinds);
      set(kinds);
    },
    toggle: (kind: string) => {
      update((kinds) => {
        const next = kinds.includes(kind)
          ? kinds.filter((k) => k !== kind)
          : [...kinds, kind];
        persist(next);
        return next;
      });
    },
    clear: () => {
      persist([]);
      set([]);
    },
  };
}

// Active event kinds shared by the landing categories, the Suggestions pane
// (chips) and the map (pin visibility). Defaults to every kind; an explicit
// clear is only kept for the current session (the URL carries it, see
// ADR 0011).
export const kindFilters = createKindFilterStore();
