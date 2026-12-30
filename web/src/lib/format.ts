// 摆出来给人看的字：日子、数、地址。
//
// 服务端给的是机器的样子（RFC3339 的时间、浮点数），这里只做一件事：
// 把它们写成一个人一眼看得懂的样子。算数都留在服务端 —— 前端不重新
// 算一遍「还剩多少」。

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

function parse(value: string | null | undefined): Date | null {
  if (!value) return null;
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return null;
  // 零值时间（Go 的 0001-01-01）不是日子：当作没有。
  if (d.getFullYear() <= 1) return null;
  return d;
}

/** 2026-12-31 12:30 */
export function dateTime(value: string | null | undefined): string {
  const d = parse(value);
  if (!d) return "";
  return (
    `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ` +
    `${pad(d.getHours())}:${pad(d.getMinutes())}`
  );
}

/** 12-31 12:30 */
export function monthDayTime(value: string | null | undefined): string {
  const d = parse(value);
  if (!d) return "";
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** 2026-12-31 */
export function dateOnly(value: string | null | undefined): string {
  const d = parse(value);
  if (!d) return "";
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** 12-31 */
export function shortDay(day: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  if (!m) return day;
  return `${m[2]}-${m[3]}`;
}

/** 一个分，两位小数，千位分隔。 */
export function credit(n: number | null | undefined): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "—";
  return n.toLocaleString("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

/** 一个分，不要小数（卡片上的大数）。 */
export function whole(n: number | null | undefined): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "—";
  return Math.round(n).toLocaleString("zh-CN");
}

export function pct(n: number | null | undefined): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "0%";
  return `${Math.round(n)}%`;
}

/**
 * 地址里露得出来的那一截：协议 + 主机 + 端口。
 *
 * 凭据不在这里：屏上写的地址是去掉凭据的那一条，这里再兜一层。
 */
export function hostOf(url: string): string {
  if (!url) return "";
  try {
    const u = new URL(url);
    return `${u.protocol}//${u.host}`;
  } catch {
    return url;
  }
}

/** 邮箱太长的时候，中间用省略号。 */
export function clipMail(email: string): string {
  if (!email || email.length <= 28) return email;
  const at = email.indexOf("@");
  if (at <= 0) return email.slice(0, 26) + "…";
  const local = email.slice(0, at);
  const domain = email.slice(at);
  if (local.length <= 10) return email;
  return local.slice(0, 8) + "…" + domain;
}

/**
 * 只让真正的 网址 进 href：站点答上来的地址也可能是别的协议。
 *
 * 不是 http/https 的一律不给链接 —— 一个 javascript: 的地址摆在页面上，
 * 点一下就是一段脚本。
 */
export function safeURL(raw: string): string | null {
  if (!raw) return null;
  try {
    const u = new URL(raw);
    if (u.protocol === "http:" || u.protocol === "https:") return u.href;
  } catch {
    // 不是地址
  }
  return null;
}

/** 名字：有名字用名字，没有用邮箱，再没有用 ID。 */
export function who(name: string, email: string, id: string): string {
  return name || email || id;
}
