import { describe, expect, it } from "vitest";
import { ApiError, UNAUTHORIZED_EVENT, api, apiDelete } from "@/lib/api";
import { installFetch } from "@/test/mockFetch";

describe("api", () => {
  it("401 的时候在 window 上喊一声「该登录了」", async () => {
    installFetch({
      "GET /api/overview": () => ({ status: 401, body: { error: "the key was refused" } }),
    });
    let heard = 0;
    const listener = () => {
      heard++;
    };
    window.addEventListener(UNAUTHORIZED_EVENT, listener);
    try {
      await expect(api("/api/overview")).rejects.toBeInstanceOf(ApiError);
    } finally {
      window.removeEventListener(UNAUTHORIZED_EVENT, listener);
    }
    expect(heard).toBe(1);
  });

  it("登录接口的 401 不喊：那句话是给登录卡片自己看的", async () => {
    installFetch({
      "POST /api/session": () => ({ status: 401, body: { error: "the key was refused" } }),
    });
    let heard = 0;
    const listener = () => {
      heard++;
    };
    window.addEventListener(UNAUTHORIZED_EVENT, listener);
    try {
      await expect(api("/api/session", { method: "POST", body: { key: "x" }, quiet401: true })).rejects.toThrow(
        "the key was refused",
      );
    } finally {
      window.removeEventListener(UNAUTHORIZED_EVENT, listener);
    }
    expect(heard).toBe(0);
  });

  it("回答里的那句话读得出来：JSON 的 error，或者一段文字", async () => {
    installFetch({
      "POST /api/weird": () => ({ status: 502, body: { error: "站点抽风了" } }),
      "DELETE /api/keys/x": () => ({ status: 500, text: "数据库没答上来" }),
    });
    await expect(api("/api/weird", { method: "POST" })).rejects.toThrow("站点抽风了");
    await expect(apiDelete("/api/keys/x")).rejects.toThrow("数据库没答上来");
  });

  it("一个对象交成 JSON，FormData 原样交", async () => {
    const spy = installFetch({
      "POST /api/echo": () => ({ body: { ok: true } }),
    });
    await api("/api/echo", { method: "POST", body: { key: "sk-1" } });
    const first = spy.mock.calls[0][1] as RequestInit;
    expect(first.body).toBe('{"key":"sk-1"}');
    expect((first.headers as Record<string, string>)["Content-Type"]).toBe("application/json");

    const fd = new FormData();
    fd.append("file", new Blob(["a@example.com|pw"]), "accounts.txt");
    await api("/api/echo", { method: "POST", body: fd });
    const second = spy.mock.calls[1][1] as RequestInit;
    expect(second.body).toBeInstanceOf(FormData);
    expect((second.headers as Record<string, string>)["Content-Type"]).toBeUndefined();
  });
});