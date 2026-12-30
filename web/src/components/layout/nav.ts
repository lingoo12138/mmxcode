import {
  ChartColumn,
  Globe,
  KeyRound,
  LayoutDashboard,
  LogIn,
  RefreshCw,
  Upload,
  Users,
  type LucideIcon,
} from "lucide-react";

export type NavItem = { to: string; label: string; icon: LucideIcon; end?: boolean };

export const NAV_GROUPS: { title: string; items: NavItem[] }[] = [
  {
    title: "看情况",
    items: [
      { to: "/", label: "概览", icon: LayoutDashboard, end: true },
      { to: "/accounts", label: "账号", icon: Users },
      { to: "/usage", label: "用量", icon: ChartColumn },
      { to: "/egress", label: "出口", icon: Globe },
    ],
  },
  {
    title: "动手",
    items: [
      { to: "/keys", label: "密钥", icon: KeyRound },
      { to: "/login", label: "登录", icon: LogIn },
      { to: "/import", label: "导入", icon: Upload },
      { to: "/relogin", label: "重登", icon: RefreshCw },
    ],
  },
];

export const PAGE_TITLES: Record<string, string> = {
  "/": "概览",
  "/accounts": "账号",
  "/usage": "用量",
  "/egress": "出口",
  "/keys": "密钥",
  "/login": "登录新账号",
  "/import": "导入",
  "/relogin": "重登",
  "/signin": "登录",
};

export function titleFor(pathname: string): string {
  if (PAGE_TITLES[pathname]) return PAGE_TITLES[pathname];
  const hit = Object.keys(PAGE_TITLES)
    .filter((p) => p !== "/")
    .find((p) => pathname.startsWith(p));
  return hit ? PAGE_TITLES[hit] : "mmxcode";
}
