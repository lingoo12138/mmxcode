import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { AccountsPage } from "@/pages/AccountsPage";
import type { AccountView, AccountsView } from "@/lib/api";
import { installFetch } from "@/test/mockFetch";

function account(over: Partial<AccountView>): AccountView {
  return {
    id: "acc_1",
    name: "一号",
    email: "one@example.com",
    status: "active",
    status_rank: 0,
    state: "正常",
    needs_login: false,
    last_error: "",
    proxy_url: "",
    proxy_group: "",
    has_amounts: true,
    granted: 600,
    remaining: 450,
    pct: 75,
    bar: "",
    plan: "Pro",
    windows_error: "",
    window_summary: "MiniMax-M2 61%",
    window_model: "MiniMax-M2",
    window_used: 61,
    has_window: true,
    checked_in: true,
    streak: 3,
    ...over,
  };
}

const accountsView: AccountsView = {
  accounts: [
    account({}),
    account({
      id: "acc_2",
      name: "二号",
      email: "two@example.com",
      status: "signed_out",
      status_rank: 1,
      state: "已登出",
      needs_login: true,
      has_amounts: false,
      remaining: 0,
      pct: 0,
      checked_in: false,
      streak: 0,
      last_error: "站点不认这个号了",
      proxy_group: "clash",
    }),
  ],
  groups: [{ name: "clash", global: false, count: 1 }],
  total_count: 2,
  active_count: 1,
  signed_out_count: 1,
  error_count: 0,
};

function mount(routes: Parameters<typeof installFetch>[0]) {
  const spy = installFetch(routes);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: 0 } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={["/accounts"]}>
        <AccountsPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return spy;
}

const baseRoutes = {
  "GET /api/accounts": () => ({ body: accountsView }),
  "GET /api/checkin": () => ({ body: { running: false, total: 0, done: 0, failed: 0, fixed: 0, message: "" } }),
};

describe("账号页", () => {
  it("列出账号和它们的数：积分、套餐、签到、出口", async () => {
    mount(baseRoutes);
    expect(await screen.findByText("一号")).toBeInTheDocument();
    expect(screen.getByText("二号")).toBeInTheDocument();
    expect(screen.getByText("450.00")).toBeInTheDocument();
    expect(screen.getByText("已签 3 天")).toBeInTheDocument();
    expect(screen.getByText("站点不认这个号了")).toBeInTheDocument();
    expect(screen.getByText("clash")).toBeInTheDocument();
  });

  it("按名字筛：筛掉的号就看不见了", async () => {
    mount(baseRoutes);
    await screen.findByText("一号");
    const user = userEvent.setup();
    await user.type(screen.getByRole("searchbox"), "二号");
    expect(screen.queryByText("一号")).not.toBeInTheDocument();
    expect(screen.getByText("二号")).toBeInTheDocument();
    expect(screen.getByText("筛出 1 / 2 个")).toBeInTheDocument();
  });

  it("按状态筛：点「已登出」只剩已登出的", async () => {
    mount(baseRoutes);
    await screen.findByText("一号");
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /已登出/ }));
    expect(screen.queryByText("一号")).not.toBeInTheDocument();
    expect(screen.getByText("二号")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^全部/ }));
    expect(screen.getByText("一号")).toBeInTheDocument();
  });

  it("点一行里的签到：给那个号发一次 POST", async () => {
    const spy = mount({
      ...baseRoutes,
      "POST /api/accounts/acc_1/checkin": () => ({ body: { outcome: "claimed", credit: 25, streak: 4 } }),
    });
    await screen.findByText("一号");
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "给 一号 签到" }));
    await waitFor(() => expect(spy).toHaveBeenCalledWith("/api/accounts/acc_1/checkin", expect.objectContaining({ method: "POST" })));
  });

  it("点一个号的名字：抽屉打开，能看见它的详情和改的地方", async () => {
    mount(baseRoutes);
    await screen.findByText("一号");
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "一号" }));
    expect(await screen.findByText("读一次额度")).toBeInTheDocument();
    expect(screen.getByText("立即签到")).toBeInTheDocument();
    expect(screen.getByLabelText("标签")).toHaveValue("一号");
    expect(screen.getByText("MiniMax-M2 61%")).toBeInTheDocument();
    // 抽屉里那个号没有密码：不摆密码，只摆「必填」之外的字段
    expect(screen.getAllByText("one@example.com").length).toBeGreaterThan(0);
  });
});