// 后台的单页应用跟 Go 那边说话的那一层。
//
// 只有一件事要做对：401。
//
// 页面对任何页面路径都回 index.html，秘密在数据里。数据那扇门没会话的
// 时候答 401 —— 这里把 401 变成一声「该登录了」（一个 window 事件），
// 应用听见了就摆出登录卡片。登录成功，卡片收起来，刚才没取到的数据
// 再取一遍。

/** 没会话的时候在 window 上喊一声。 */
export const UNAUTHORIZED_EVENT = "mmxcode:unauthorized";

export class ApiError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export async function signIn(key: string): Promise<void> {
  await api<{ ok: boolean }>("/api/session", {
    method: "POST",
    body: { key },
    quiet401: true,
  });
}

export async function signOut(): Promise<void> {
  try {
    await api<{ ok: boolean }>("/api/session", { method: "DELETE", quiet401: true });
  } catch {
    // 签不出去也就还是那样：cookie 没了更好，没没掉也是那张旧的票。
  }
}

/** 把回答里的那句话读出来：JSON 的 error，或者一段文字。 */
function messageFrom(text: string, json: unknown, fallback: string): string {
  if (json && typeof json === "object") {
    const obj = json as Record<string, unknown>;
    if (typeof obj.error === "string" && obj.error.trim()) return obj.error;
    if (obj.error && typeof obj.error === "object") {
      const inner = obj.error as Record<string, unknown>;
      if (typeof inner.message === "string" && inner.message.trim()) return inner.message;
    }
    if (typeof obj.message === "string" && obj.message.trim()) return obj.message;
  }
  const body = text.trim();
  return body || fallback;
}

export type ApiOptions = {
  method?: string;
  /** 一个对象 → JSON；FormData 原样交。 */
  body?: unknown;
  signal?: AbortSignal;
  /** 401 不喊那一声（登录接口自己用）。 */
  quiet401?: boolean;
};

export async function api<T>(path: string, opts: ApiOptions = {}): Promise<T> {
  const { method = "GET", body, signal, quiet401 } = opts;
  const headers: Record<string, string> = { Accept: "application/json" };
  let payload: BodyInit | undefined;
  if (body instanceof FormData) {
    payload = body;
  } else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    payload = JSON.stringify(body);
  }

  let res: Response;
  try {
    res = await fetch(path, { method, headers, body: payload, signal, credentials: "same-origin" });
  } catch (e) {
    if (e instanceof DOMException && e.name === "AbortError") throw e;
    throw new ApiError("连不上网关", 0);
  }

  const text = await res.text();
  let json: unknown = null;
  if (text) {
    try {
      json = JSON.parse(text);
    } catch {
      json = null;
    }
  }

  if (res.status === 401) {
    if (!quiet401 && typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent(UNAUTHORIZED_EVENT));
    }
    throw new ApiError(messageFrom(text, json, "需要登录"), 401);
  }
  if (!res.ok) {
    throw new ApiError(messageFrom(text, json, `请求失败（${res.status}）`), res.status);
  }
  return json as T;
}

export const apiGet = <T>(path: string) => api<T>(path);
export const apiPost = <T>(path: string, body?: unknown) => api<T>(path, { method: "POST", body });
export const apiPatch = <T>(path: string, body?: unknown) => api<T>(path, { method: "PATCH", body });
export const apiDelete = <T>(path: string) => api<T>(path, { method: "DELETE" });

// ------------------------------------------------------------- 数据的形状
//
// 字段名跟 Go 那边一模一样（lower_snake_case）：两边对得上，改一边的时候
// 另一边的编译/字段名会替人看见。

export type AccountStatus = "active" | "signed_out" | "error" | string;

export type AccountView = {
  id: string;
  name: string;
  email: string;
  status: AccountStatus;
  status_rank: number;
  state: string;
  needs_login: boolean;
  last_error: string;
  proxy_url: string;
  proxy_group: string;
  has_amounts: boolean;
  granted: number;
  remaining: number;
  pct: number;
  bar: "" | "warn" | "bad" | string;
  plan: string;
  windows_error: string;
  window_summary: string;
  window_model: string;
  window_used: number;
  has_window: boolean;
  checked_in: boolean;
  streak: number;
};

export type GroupBrief = { name: string; global: boolean; count: number };

export type AccountsView = {
  accounts: AccountView[];
  groups: GroupBrief[];
  total_count: number;
  active_count: number;
  signed_out_count: number;
  error_count: number;
};

export type AttentionView = {
  id: string;
  name: string;
  email: string;
  status: string;
  error: string;
  needs_login: boolean;
  state: string;
};

export type OutletView = {
  name: string;
  url: string;
  ok: boolean;
  checked: boolean;
  error: string;
};

export type ImportBrief = {
  id: string;
  source: string;
  started_at: string;
  ok: number;
  failed: number;
};

export type OverviewView = {
  total: number;
  active: number;
  signed_out: number;
  errored: number;
  attention: AttentionView[];
  attention_count: number;
  remaining: number;
  granted: number;
  consumed: number;
  readings: number;
  unread: number;
  unavailable: number;
  expired: number;
  updated_at: string;
  checked_today: number;
  waiting: number;
  used_today: number;
  today_accounts: number;
  egress: OutletView[];
  egress_ok: number;
  egress_untested: number;
  keys_live: number;
  keys_revoked: number;
  runs: ImportBrief[];
  has_keys: boolean;
};

export type AccountUsage = {
  id: string;
  email?: string;
  granted: number | null;
  consumed: number | null;
  remaining: number | null;
  expires_at: string | null;
  state: "read" | "expired" | "unavailable" | "unread" | string;
};

export type UsageSummary = {
  total_granted: number;
  total_consumed: number;
  total_remaining: number;
  expires_at: string | null;
  updated_at: string;
  accounts_unavailable: number;
  accounts_expired: number;
  accounts_unread: number;
  readings: number;
  accounts: AccountUsage[];
};

export type UsageDayPoint = { day: string; used: number; accounts: number };

export type UsageDaysView = {
  days: number;
  from: string;
  to: string;
  used_today: number;
  today_accounts: number;
  points: UsageDayPoint[];
};

export type UsageDayView = {
  day: string;
  used: number;
  accounts: { id: string; name: string; used: number }[];
};

export type EgressGroupView = {
  name: string;
  global: boolean;
  count: number;
  addrs: string[];
  accounts: number;
};

export type EgressView = {
  groups: EgressGroupView[];
  outlets: OutletView[];
};

export type PendingSignin = { id: string; user_code: string; url: string };
export type SigninsView = { pending: PendingSignin | null };

export type ImportResult = {
  email: string;
  ok: boolean;
  stage: string;
  code: number;
  message: string;
  account_id?: string;
  whole?: boolean;
};

export type ImportRunView = {
  id: string;
  source: string;
  started_at: string;
  finished_at: string | null;
  total: number;
  ok: number;
  failed: number;
  whole: string;
  results: ImportResult[] | null;
};

export type ImportRunsView = {
  runs: ImportRunView[];
  password_note: string;
  text_lines: number;
};

/** GET /api/import/{id} 的回答：results 是存下来的那一串 JSON 字。 */
export type ImportRunProgress = {
  id: string;
  source: string;
  total: number;
  ok: number;
  failed: number;
  results: string;
  finished_at: boolean;
};

export type ReloginAccount = {
  id: string;
  name: string;
  email: string;
  why: string;
  error: string;
  can: boolean;
};

export type ReloginView = { accounts: ReloginAccount[]; can: number };

export type APIKeyView = {
  id: string;
  name: string;
  prefix: string;
  created_at: string;
  revoked_at: string | null;
};

export type NewKey = { id: string; name: string; key: string; prefix: string };

export type RefreshResult = {
  refreshed: number;
  failed: number;
  skipped: number;
  reasons: string[];
};

export type ReloginResult = { fixed: number; failed: number; reasons: string[] };

export type CheckinResult = {
  outcome: string;
  credit?: number;
  streak?: number;
  message?: string;
  refused?: boolean;
  signed_out?: boolean;
};

export type CheckinRunState = {
  running: boolean;
  total: number;
  done: number;
  failed: number;
  fixed: number;
  message: string;
};

export type AccountSnapshot = {
  HasAmounts?: boolean;
  Granted?: number;
  Remaining?: number;
  Plan?: string;
  WindowsJSON?: string;
  WindowsError?: string;
  Error?: string;
};

/** 签到结果的那句话。 */
export function outcomeWords(out: CheckinResult | null | undefined): string {
  switch (out?.outcome) {
    case "claimed":
      return out.message || `领到 ${out.credit ?? 0}`;
    case "done":
      return out.message || "今天已经签过了";
    case "ineligible":
      return "这个号不能签";
    case "not_subscribed":
      return "国际站的每日签到只对订阅用户开放 —— 这个号没有付费套餐，签不了";
    case "inactive":
      return "今天还不能签";
    case "failed":
      if (out.signed_out) return "站点不认这个号了，已经推到重登页";
      return out.message || "签到没成";
    default:
      return out?.outcome || "";
  }
}

/** 签到之后那一格的字：签过的说签了几天，不能签的说不能签。 */
export function checkedWord(out: CheckinResult): { word: string; tone: "good" | "bad" | "muted" } | null {
  switch (out.outcome) {
    case "claimed":
    case "done":
      return { word: `已签 ${out.streak || 1} 天`, tone: "good" };
    case "ineligible":
    case "not_subscribed":
      return { word: "不能签", tone: "muted" };
    case "inactive":
      return { word: "今天还不能签", tone: "muted" };
    case "failed":
      return { word: "签到失败", tone: "bad" };
    default:
      return null;
  }
}

/** 导入走的是哪条路。 */
export function routeName(stage: string): string {
  if (stage === "session") return "会话";
  if (stage === "password") return "密码";
  if (stage === "token") return "令牌";
  return "";
}
