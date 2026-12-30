import { vi } from "vitest";

export type Answer = { status?: number; body?: unknown; text?: string };

/**
 * 把 fetch 换成一张表：键是「方法 路径」（路径不带查询串）。
 *
 * 每个回答都写成 {status?, body}：没有的路径回 404 —— 一个测试不碰网络。
 */
export function installFetch(routes: Record<string, (body: unknown, init?: RequestInit) => Answer>) {
  const spy = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
    const method = (init?.method || "GET").toUpperCase();
    const path = new URL(url, "http://localhost").pathname;
    const handler = routes[`${method} ${path}`];
    if (!handler) {
      return new Response(JSON.stringify({ error: `no such endpoint in the test: ${method} ${path}` }), {
        status: 404,
        headers: { "Content-Type": "application/json" },
      });
    }
    let parsed: unknown = undefined;
    if (typeof init?.body === "string") {
      try {
        parsed = JSON.parse(init.body);
      } catch {
        parsed = init.body;
      }
    }
    const answer = await handler(parsed, init);
    const status = answer.status ?? 200;
    const text = answer.text ?? JSON.stringify(answer.body ?? {});
    return new Response(text, { status, headers: { "Content-Type": "application/json" } });
  });
  vi.stubGlobal("fetch", spy);
  return spy;
}