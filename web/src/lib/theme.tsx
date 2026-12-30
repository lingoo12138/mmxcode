import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";

/**
 * 主题：明暗两态 × 六套强调色。
 *
 * 存的是「人挑的那个」，不是「算出来的那个」：选了「跟着系统」的人，系统
 * 换深浅的时候页面得跟着换。所以存的是 light / dark / system，落到
 * <html data-theme> 上的永远是算出来的 light 或 dark。
 *
 * 第一帧之前的那一段在 index.html 里（那里先读 localStorage 定下来，
 * 不然深色的人会看见一帧白闪）；这里管的是之后的切换。
 */

export type ThemeMode = "light" | "dark" | "system";
export type Resolved = "light" | "dark";
export type Accent = "indigo" | "cyan" | "emerald" | "violet" | "amber" | "rose";

export const THEME_KEY = "mmxcode-theme";
export const ACCENT_KEY = "mmxcode-accent";
export const DEFAULT_ACCENT: Accent = "indigo";

export const ACCENTS: { id: Accent; label: string; swatch: string }[] = [
  { id: "indigo", label: "靛蓝", swatch: "#1f5fd6" },
  { id: "cyan", label: "青", swatch: "#0e7490" },
  { id: "emerald", label: "翠绿", swatch: "#047857" },
  { id: "violet", label: "紫", swatch: "#6d28d9" },
  { id: "amber", label: "琥珀", swatch: "#f0a517" },
  { id: "rose", label: "玫红", swatch: "#be123c" },
];

const MODES: ThemeMode[] = ["light", "dark", "system"];
const ACCENT_IDS = new Set<string>(ACCENTS.map((a) => a.id));

function isMode(v: unknown): v is ThemeMode {
  return typeof v === "string" && (MODES as string[]).includes(v);
}

function isAccent(v: unknown): v is Accent {
  return typeof v === "string" && ACCENT_IDS.has(v);
}

/** 系统现在是深是浅。jsdom 和老浏览器里没有 matchMedia：按浅的算。 */
export function systemTheme(): Resolved {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return "light";
  }
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    // 存不下（隐私模式、被禁用）：当作没有，跟着系统走。
    return null;
  }
}

function write(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // 存不下就算了：这一次的切换在页面上还是生效的。
  }
}

/** 把主题落到 <html> 上。 */
export function applyTheme(mode: ThemeMode, accent: Accent) {
  const root = document.documentElement;
  root.setAttribute("data-theme", mode === "system" ? systemTheme() : mode);
  root.setAttribute("data-accent", accent);
}

type ThemeState = {
  mode: ThemeMode;
  /** resolved 是现在页面上真正是深还是浅。 */
  resolved: Resolved;
  accent: Accent;
  setMode: (mode: ThemeMode) => void;
  setAccent: (accent: Accent) => void;
  /** 浅 ↔ 深，一下换过去。 */
  toggle: () => void;
};

const ThemeContext = createContext<ThemeState | null>(null);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [mode, setModeState] = useState<ThemeMode>(() => {
    const v = read(THEME_KEY);
    return isMode(v) ? v : "system";
  });
  const [accent, setAccentState] = useState<Accent>(() => {
    const v = read(ACCENT_KEY);
    return isAccent(v) ? v : DEFAULT_ACCENT;
  });
  // 系统换了深浅：只有「跟着系统」的人要跟着换，所以它是一个状态。
  const [system, setSystem] = useState<Resolved>(systemTheme);

  useEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => setSystem(mq.matches ? "dark" : "light");
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  const resolved: Resolved = mode === "system" ? system : mode;

  useEffect(() => {
    applyTheme(mode, accent);
  }, [mode, accent, system]);

  const setMode = useCallback((next: ThemeMode) => {
    setModeState(next);
    write(THEME_KEY, next);
  }, []);

  const setAccent = useCallback((next: Accent) => {
    setAccentState(next);
    write(ACCENT_KEY, next);
  }, []);

  const toggle = useCallback(() => {
    setMode(resolved === "dark" ? "light" : "dark");
  }, [resolved, setMode]);

  const value = useMemo(
    () => ({ mode, resolved, accent, setMode, setAccent, toggle }),
    [mode, resolved, accent, setMode, setAccent, toggle],
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeState {
  const ctx = useContext(ThemeContext);
  if (!ctx) {
    throw new Error("useTheme 只能在 ThemeProvider 里面用");
  }
  return ctx;
}
