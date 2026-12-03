export type ThemeName = "swiss" | "legacy";

const STORAGE_KEY = "sortir-theme";

function isThemeName(value: string | null): value is ThemeName {
  return value === "swiss" || value === "legacy";
}

export class ThemeController {
  current = $state<ThemeName>("swiss");

  get legacy(): boolean {
    return this.current === "legacy";
  }

  constructor() {
    if (typeof window === "undefined") return;
    const requested = new URLSearchParams(window.location.search).get("theme");
    if (isThemeName(requested)) {
      this.set(requested);
      return;
    }
    try {
      const stored = localStorage.getItem(STORAGE_KEY);
      if (isThemeName(stored)) this.current = stored;
    } catch {
      // storage unavailable (private mode) — stay on the default
    }
  }

  set(name: ThemeName): void {
    this.current = name;
    if (typeof window === "undefined") return;
    try {
      localStorage.setItem(STORAGE_KEY, name);
    } catch {
      // storage unavailable (private mode) — the choice just won't persist
    }
  }
}

export const theme: ThemeController = new ThemeController();
