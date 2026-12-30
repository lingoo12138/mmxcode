import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { ACCENT_KEY, THEME_KEY, ThemeProvider, useTheme } from "@/lib/theme";

function Probe() {
  const { mode, resolved, accent, setMode, setAccent, toggle } = useTheme();
  return (
    <div>
      <span data-testid="mode">{mode}</span>
      <span data-testid="resolved">{resolved}</span>
      <span data-testid="accent">{accent}</span>
      <button type="button" onClick={toggle}>
        换深浅
      </button>
      <button type="button" onClick={() => setAccent("emerald")}>
        换翠绿
      </button>
      <button type="button" onClick={() => setMode("system")}>
        跟着系统
      </button>
    </div>
  );
}

function mount() {
  return render(
    <ThemeProvider>
      <Probe />
    </ThemeProvider>,
  );
}

describe("主题", () => {
  it("默认跟着系统：jsdom 的系统是浅色", () => {
    mount();
    expect(screen.getByTestId("mode")).toHaveTextContent("system");
    expect(screen.getByTestId("resolved")).toHaveTextContent("light");
    expect(document.documentElement.getAttribute("data-theme")).toBe("light");
    expect(document.documentElement.getAttribute("data-accent")).toBe("indigo");
  });

  it("按一下换深浅：落到 <html> 上，也记进 localStorage", async () => {
    const user = userEvent.setup();
    mount();
    await user.click(screen.getByRole("button", { name: "换深浅" }));
    expect(document.documentElement.getAttribute("data-theme")).toBe("dark");
    expect(window.localStorage.getItem(THEME_KEY)).toBe("dark");
    expect(screen.getByTestId("resolved")).toHaveTextContent("dark");
  });

  it("换一套强调色：只改 data-accent，不改明暗", async () => {
    const user = userEvent.setup();
    mount();
    await user.click(screen.getByRole("button", { name: "换翠绿" }));
    expect(document.documentElement.getAttribute("data-accent")).toBe("emerald");
    expect(window.localStorage.getItem(ACCENT_KEY)).toBe("emerald");
    expect(document.documentElement.getAttribute("data-theme")).toBe("light");
  });

  it("存着的偏好下一次打开还在", () => {
    window.localStorage.setItem(THEME_KEY, "dark");
    window.localStorage.setItem(ACCENT_KEY, "rose");
    mount();
    expect(document.documentElement.getAttribute("data-theme")).toBe("dark");
    expect(document.documentElement.getAttribute("data-accent")).toBe("rose");
    expect(screen.getByTestId("accent")).toHaveTextContent("rose");
  });
});