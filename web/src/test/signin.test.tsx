import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { SignInCard } from "@/components/auth/SignInCard";
import { installFetch } from "@/test/mockFetch";

function mount(onSignedIn?: () => void) {
  return render(
    <MemoryRouter initialEntries={["/signin"]}>
      <SignInCard onSignedIn={onSignedIn} />
    </MemoryRouter>,
  );
}

describe("登录卡片", () => {
  it("没填 key 不交", async () => {
    const spy = installFetch({});
    const user = userEvent.setup();
    mount();
    await user.click(screen.getByRole("button", { name: /进入/ }));
    expect(await screen.findByText("填上 API key")).toBeInTheDocument();
    expect(spy).not.toHaveBeenCalled();
  });

  it("key 不对：说一句，不把人放进去", async () => {
    installFetch({
      "POST /api/session": () => ({ status: 401, body: { error: "the key was refused" } }),
    });
    const onSignedIn = vi.fn();
    const user = userEvent.setup();
    mount(onSignedIn);
    await user.type(screen.getByLabelText("后台登录密钥"), "sk-wrong");
    await user.click(screen.getByRole("button", { name: /进入/ }));
    expect(await screen.findByRole("alert")).toHaveTextContent("密钥不对，再试一次");
    expect(onSignedIn).not.toHaveBeenCalled();
  });

  it("key 对了：交的是 JSON，然后把人放进去", async () => {
    const spy = installFetch({
      "POST /api/session": () => ({ body: { ok: true } }),
    });
    const onSignedIn = vi.fn();
    const user = userEvent.setup();
    mount(onSignedIn);
    await user.type(screen.getByLabelText("后台登录密钥"), "sk-right");
    await user.click(screen.getByRole("button", { name: /进入/ }));
    await vi.waitFor(() => expect(onSignedIn).toHaveBeenCalledTimes(1));
    const [url, init] = spy.mock.calls[0];
    expect(url).toBe("/api/session");
    expect(init?.method).toBe("POST");
    expect(init?.body).toBe(JSON.stringify({ key: "sk-right" }));
    expect((init?.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
  });
});