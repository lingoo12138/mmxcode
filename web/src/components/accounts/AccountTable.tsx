import { ArrowDown, ArrowUp, ArrowUpDown, Check, RefreshCw } from "lucide-react";
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { Checkbox } from "@/components/ui/checkbox";
import { IconAction, EmptyState, Spinner } from "@/components/common/Misc";
import { Pill, statusTone } from "@/components/common/Pill";
import type { AccountView } from "@/lib/api";
import { clipMail, hostOf, pct } from "@/lib/format";
import { cn } from "@/lib/utils";

type SortKey = "name" | "state" | "remaining" | "plan";
type Sort = { key: SortKey; dir: 1 | -1 } | null;

function barColor(bar: string): string {
  if (bar === "bad") return "bg-bad";
  if (bar === "warn") return "bg-warn";
  return "bg-primary";
}

/** 积分那一格：数 + 一条量表。读不到的号说读不到，不摆 0%。 */
export function CreditMeter({
  hasAmounts,
  remaining,
  granted,
  pctValue,
  bar,
}: {
  hasAmounts: boolean;
  remaining: number;
  granted: number;
  pctValue: number;
  bar: string;
}) {
  if (!hasAmounts) return <span className="text-[12px] font-medium text-warn">读不到</span>;
  const w = Math.max(0, Math.min(100, pctValue));
  return (
    <span className="flex flex-col gap-1">
      <span className="num whitespace-nowrap text-[13px]">
        {remaining.toFixed(2)} <span className="text-muted-foreground">/ {Math.round(granted)}</span>
      </span>
      <span className="flex items-center gap-1.5">
        <span className="h-1.5 w-20 overflow-hidden rounded-full bg-muted" aria-hidden="true">
          <span
            className={cn("block h-full rounded-full transition-[width] duration-500 ease-out", barColor(bar))}
            style={{ width: `${w}%` }}
          />
        </span>
        <span className="num text-[11px] text-muted-foreground">{pct(pctValue)}</span>
      </span>
    </span>
  );
}

function SortHead({
  label,
  sortKey,
  sort,
  onSort,
  className,
  numeric,
}: {
  label: string;
  sortKey: SortKey;
  sort: Sort;
  onSort: (key: SortKey) => void;
  className?: string;
  numeric?: boolean;
}) {
  const active = sort?.key === sortKey;
  const Icon = !active ? ArrowUpDown : sort?.dir === 1 ? ArrowUp : ArrowDown;
  return (
    <th
      scope="col"
      className={cn("px-3 py-3 text-left text-[11px] font-semibold uppercase tracking-[0.08em] text-muted-foreground", numeric && "text-right", className)}
      aria-sort={active ? (sort?.dir === 1 ? "ascending" : "descending") : "none"}
    >
      <button
        type="button"
        onClick={() => onSort(sortKey)}
        className="inline-flex items-center gap-1 hover:text-foreground"
      >
        {label}
        <Icon className={cn("h-3 w-3", !active && "opacity-40")} aria-hidden="true" />
      </button>
    </th>
  );
}

export function AccountTable({
  accounts,
  selected,
  onSelectedChange,
  onOpen,
  onCheckin,
  checkinBusy,
}: {
  /** 已经筛过的那几个：表格只管排和画。 */
  accounts: AccountView[];
  selected: Set<string>;
  onSelectedChange: (next: Set<string>) => void;
  onOpen: (acc: AccountView) => void;
  onCheckin: (acc: AccountView) => void;
  checkinBusy?: string | null;
}) {
  const [sort, setSort] = useState<Sort>(null);

  function toggleSort(key: SortKey) {
    setSort((s) => {
      if (!s || s.key !== key) return { key, dir: 1 };
      if (s.dir === 1) return { key, dir: -1 };
      return null;
    });
  }

  const rows = useMemo(() => {
    if (!sort) return accounts;
    const pick = (a: AccountView): string | number => {
      switch (sort.key) {
        case "name":
          return (a.name || a.email || a.id).toLowerCase();
        case "state":
          return a.status_rank;
        case "remaining":
          return a.remaining;
        case "plan":
          return (a.plan || "").toLowerCase();
      }
    };
    return [...accounts].sort((a, b) => {
      const x = pick(a);
      const y = pick(b);
      if (x < y) return -sort.dir;
      if (x > y) return sort.dir;
      return 0;
    });
  }, [accounts, sort]);

  const visibleIds = rows.map((a) => a.id);
  const pickedVisible = visibleIds.filter((id) => selected.has(id));
  const allChecked = visibleIds.length > 0 && pickedVisible.length === visibleIds.length;
  const someChecked = pickedVisible.length > 0 && !allChecked;

  function toggleAll(checked: boolean | "indeterminate") {
    const next = new Set(selected);
    if (checked === true) visibleIds.forEach((id) => next.add(id));
    else visibleIds.forEach((id) => next.delete(id));
    onSelectedChange(next);
  }

  function toggleOne(id: string, checked: boolean | "indeterminate") {
    const next = new Set(selected);
    if (checked === true) next.add(id);
    else next.delete(id);
    onSelectedChange(next);
  }

  return (
    <div className="surface overflow-x-auto rounded-2xl md:overflow-visible">
      <table className="w-full border-separate border-spacing-0 text-left">
        <caption className="sr-only">账号清单，一共 {accounts.length} 个账号</caption>
        <thead className="md:sticky md:top-[68px] md:z-10">
          <tr className="bg-card/95 backdrop-blur-md">
            <th scope="col" className="w-10 rounded-tl-2xl px-3 py-3">
              <Checkbox
                aria-label="全选（筛出来的那些）"
                checked={allChecked ? true : someChecked ? "indeterminate" : false}
                onCheckedChange={toggleAll}
              />
            </th>
            <SortHead label="账号" sortKey="name" sort={sort} onSort={toggleSort} />
            <SortHead label="状态" sortKey="state" sort={sort} onSort={toggleSort} />
            <SortHead label="积分" sortKey="remaining" sort={sort} onSort={toggleSort} className="w-[170px]" numeric />
            <SortHead label="套餐" sortKey="plan" sort={sort} onSort={toggleSort} />
            <th scope="col" className="px-3 py-3 text-left text-[11px] font-semibold uppercase tracking-[0.08em] text-muted-foreground">出口</th>
            <th scope="col" className="px-3 py-3 text-left text-[11px] font-semibold uppercase tracking-[0.08em] text-muted-foreground">今日签到</th>
            <th scope="col" className="rounded-tr-2xl px-3 py-3">
              <span className="sr-only">操作</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((acc) => {
            const checked = selected.has(acc.id);
            const name = acc.name || acc.email || acc.id;
            return (
              <AccountRows
                key={acc.id}
                acc={acc}
                name={name}
                checked={checked}
                onToggle={(v) => toggleOne(acc.id, v)}
                onOpen={() => onOpen(acc)}
                onCheckin={() => onCheckin(acc)}
                checkinBusy={checkinBusy === acc.id}
              />
            );
          })}
          {rows.length === 0 ? (
            <tr>
              <td colSpan={8} className="px-4">
                <EmptyState>
                  {accounts.length === 0 ? (
                    <>
                      还没有账号。<Link to="/login" className="text-primary hover:underline">去登录</Link>。
                    </>
                  ) : (
                    "没有符合的账号。换个词试试，或者把上面的药丸点回「全部」。"
                  )}
                </EmptyState>
              </td>
            </tr>
          ) : null}
        </tbody>
      </table>
    </div>
  );
}

function AccountRows({
  acc,
  name,
  checked,
  onToggle,
  onOpen,
  onCheckin,
  checkinBusy,
}: {
  acc: AccountView;
  name: string;
  checked: boolean;
  onToggle: (checked: boolean | "indeterminate") => void;
  onOpen: () => void;
  onCheckin: () => void;
  checkinBusy: boolean;
}) {
  return (
    <>
      <tr
        id={`acc-${acc.id}`}
        data-status={acc.status}
        data-state={acc.state}
        className={cn(
          "row-press cursor-pointer border-t border-border/60 transition-colors hover:bg-accent/50",
          checked && "bg-brand-tint/40",
        )}
        onClick={(e) => {
          if ((e.target as HTMLElement).closest("button, a, input, [role=checkbox]")) return;
          onOpen();
        }}
      >
        <td className="px-3 py-3 align-middle">
          <Checkbox
            aria-label={`选 ${name}`}
            checked={checked}
            onCheckedChange={onToggle}
            onClick={(e) => e.stopPropagation()}
          />
        </td>
        <td className="max-w-[280px] px-3 py-3 align-middle">
          <span className="flex items-center gap-2.5">
            <span
              className={cn(
                "grid h-8 w-8 shrink-0 place-items-center rounded-xl text-[12px] font-semibold",
                acc.status === "active"
                  ? "bg-good-soft text-good"
                  : acc.status === "signed_out"
                    ? "bg-warn-soft text-warn"
                    : "bg-bad-soft text-bad",
              )}
              aria-hidden="true"
            >
              {(acc.name || acc.email || acc.id).slice(0, 1).toUpperCase()}
            </span>
            <span className="flex min-w-0 flex-col">
              <button
                type="button"
                className="block max-w-full truncate text-left text-[13px] font-medium hover:text-primary"
                title={acc.name}
                onClick={(e) => {
                  e.stopPropagation();
                  onOpen();
                }}
              >
                {acc.name || "未命名"}
              </button>
              <span className="block truncate text-[11px] text-muted-foreground" title={acc.email}>
                {acc.email ? clipMail(acc.email) : "没有邮箱"}
              </span>
            </span>
          </span>
        </td>
        <td className="whitespace-nowrap px-3 py-3 align-middle">
          <Pill tone={statusTone(acc.status)}>{acc.status === "active" ? "正常" : acc.state}</Pill>
        </td>
        <td className="whitespace-nowrap px-3 py-3 align-middle">
          <CreditMeter
            hasAmounts={acc.has_amounts}
            remaining={acc.remaining}
            granted={acc.granted}
            pctValue={acc.pct}
            bar={acc.bar}
          />
        </td>
        <td className="whitespace-nowrap px-3 py-3 align-middle">
          <span className="block text-[13px]">
            {acc.plan || acc.window_model || <span className="text-muted-foreground">未知</span>}
          </span>
          {acc.has_window ? (
            <span className="block text-[11px] text-muted-foreground" title={acc.window_model}>
              已用 {Math.round(acc.window_used)}%
            </span>
          ) : null}
        </td>
        <td className="max-w-[180px] whitespace-nowrap px-3 py-3 align-middle">
          {acc.proxy_group ? (
            <span className="truncate text-[13px]">{acc.proxy_group}</span>
          ) : acc.proxy_url ? (
            <span className="block truncate font-mono text-[11px] text-muted-foreground" title={acc.proxy_url}>
              {hostOf(acc.proxy_url)}
            </span>
          ) : (
            <span className="text-muted-foreground">跟随全局</span>
          )}
        </td>
        <td className="whitespace-nowrap px-3 py-3 align-middle">
          {acc.checked_in ? (
            <Pill tone="good">已签 {acc.streak} 天</Pill>
          ) : (
            <Pill tone="muted">未签</Pill>
          )}
        </td>
        <td className="whitespace-nowrap px-3 py-3 text-right align-middle">
          <span className="inline-flex items-center gap-0.5">
            {acc.needs_login ? (
              <Link
                to="/relogin"
                title="去重登页把这个号登回去"
                aria-label="去重登页把这个号登回去"
                className="inline-flex h-7 w-7 items-center justify-center rounded-md text-warn hover:bg-accent"
              >
                <RefreshCw className="h-3.5 w-3.5" />
              </Link>
            ) : null}
            <IconAction
              label={`给 ${name} 签到`}
              onClick={onCheckin}
              disabled={checkinBusy}
            >
              {checkinBusy ? <Spinner className="h-3.5 w-3.5" /> : <Check className="h-3.5 w-3.5" />}
            </IconAction>
          </span>
        </td>
      </tr>
      {acc.last_error ? (
        <tr className={cn(checked && "bg-brand-tint/40")}>
          <td colSpan={8} className="px-3 pb-2 pt-0">
            <div
              className="flex items-start gap-2 rounded-lg bg-bad-soft/80 px-3 py-2 text-[12px] leading-4 text-bad"
              title={acc.last_error}
            >
              <span className="shrink-0 font-medium">{acc.state}</span>
              <span className="line-clamp-2 min-w-0 break-all">{acc.last_error}</span>
            </div>
          </td>
        </tr>
      ) : null}
    </>
  );
}
