import {
  Activity,
  ChartBar,
  ChartLine,
  Coins,
  RefreshCw,
  Users,
} from "lucide-react";
import { motion } from "motion/react";
import { useState } from "react";
import { toast } from "sonner";
import { EmptyState, PageHeader, Panel, PanelHead, Spinner } from "@/components/common/Misc";
import { StatCard } from "@/components/common/StatCard";
import { AnimatedNumber } from "@/components/common/Misc";
import { Pill } from "@/components/common/Pill";
import { UsageChart } from "@/components/usage/UsageChart";
import { UsageSkeleton } from "@/components/skeletons/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { CreditMeter } from "@/components/accounts/AccountTable";
import { apiPost, type RefreshResult, type UsageSummary } from "@/lib/api";
import { qk, useRefresh, useUsageDay, useUsageDays, useUsageSummary } from "@/lib/queries";
import { credit, dateOnly, dateTime } from "@/lib/format";
import { cn } from "@/lib/utils";

function AccountRow({ a }: { a: UsageSummary["accounts"][number] }) {
  const unread = a.state === "unread";
  const unavailable = a.state === "unavailable";
  const unknown = unread || unavailable;
  const remaining = a.remaining ?? 0;
  const granted = a.granted ?? 0;
  const consumed = a.consumed ?? 0;
  const pctValue = granted > 0 ? (remaining / granted) * 100 : 0;
  const bar = pctValue <= 0 ? "bad" : pctValue < 20 ? "warn" : "";
  return (
    <tr className="border-t border-border/60 transition-colors hover:bg-accent/50">
      <td className="px-4 py-3 text-[13px]">
        {a.email || a.id}
        {a.state === "expired" ? (
          <Pill tone="muted" className="ml-2">
            已过期
          </Pill>
        ) : null}
      </td>
      {unknown ? (
        <td colSpan={5} className="px-4 py-2.5 text-[12px] text-muted-foreground">
          {unread ? "还没读" : "读不到"}
        </td>
      ) : (
        <>
          <td className="num px-4 py-3 text-right text-[13px]">{credit(remaining)}</td>
          <td className="px-4 py-3">
            <CreditMeter hasAmounts granted={granted} remaining={remaining} pctValue={pctValue} bar={bar} />
          </td>
          <td className="num px-4 py-3 text-right text-[13px]">{credit(granted)}</td>
          <td className="num px-4 py-3 text-right text-[13px]">{credit(consumed)}</td>
        </>
      )}
      <td className="whitespace-nowrap px-4 py-3 text-[12px] text-muted-foreground">{dateOnly(a.expires_at)}</td>
    </tr>
  );
}

export function UsagePage() {
  const summary = useUsageSummary();
  const [days, setDays] = useState(30);
  const daysQ = useUsageDays(days);
  const [pickedDay, setPickedDay] = useState<string | null>(null);
  const dayQ = useUsageDay(pickedDay);
  const refresh = useRefresh();
  const [refreshing, setRefreshing] = useState(false);
  const [note, setNote] = useState("");

  async function refreshAll() {
    setRefreshing(true);
    setNote("");
    try {
      const res = await apiPost<RefreshResult>("/api/usage/refresh");
      let text = `读了 ${res.refreshed} 个账号，失败 ${res.failed}`;
      if (res.skipped > 0) text += `，跳过 ${res.skipped}`;
      const reasons = res.reasons ?? [];
      if (reasons.length) text += `。${reasons.join("；")}`;
      setNote(text);
      if (res.failed > 0 || reasons.length) toast.warning(text);
      else toast.success(text);
      refresh(qk.usage, qk.usageDays(days), qk.overview);
    } catch (e) {
      const text = e instanceof Error ? e.message : String(e);
      setNote(`失败：${text}`);
      toast.error(text);
    } finally {
      setRefreshing(false);
    }
  }

  if (summary.isLoading) return <UsageSkeleton />;
  if (summary.isError || !summary.data) {
    return (
      <Panel className="p-6">
        <p className="text-sm text-bad">
          用量读不出来：{summary.error instanceof Error ? summary.error.message : "未知错误"}
        </p>
        <Button variant="outline" size="sm" className="mt-3" onClick={() => void summary.refetch()}>
          再试一次
        </Button>
      </Panel>
    );
  }

  const sum = summary.data;
  const points = daysQ.data?.points ?? [];
  const hasUsage = points.some((p) => p.used > 0);
  const rowsWithUsage = points.filter((p) => p.used > 0);

  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.18, ease: "easeOut" }}
      className="flex flex-col gap-4"
    >
      <PageHeader
        eyebrow="账本"
        title="用量"
        lead="每个账号的积分。页面上是上一次读数时的数，按一下就是现在读一遍。"
        actions={
          <>
            {note ? (
              <span className="max-w-md text-[12px] text-muted-foreground" role="status" aria-live="polite">
                {note}
              </span>
            ) : null}
            <Button size="sm" onClick={() => void refreshAll()} disabled={refreshing}>
              {refreshing ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
              <span>{refreshing ? "正在读账本…" : "刷新账本"}</span>
            </Button>
          </>
        }
      />

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard
          label="总发放"
          icon={Coins}
          value={<AnimatedNumber value={sum.total_granted} format={(n) => credit(n)} />}
          unit="分"
          foot="站点一共发下来的"
        />
        <StatCard
          label="总消耗"
          icon={Activity}
          value={<AnimatedNumber value={sum.total_consumed} format={(n) => credit(n)} />}
          unit="分"
          foot="账本上累计用掉的"
        />
        <StatCard
          label="总剩余"
          icon={ChartBar}
          value={<AnimatedNumber value={sum.total_remaining} format={(n) => credit(n)} />}
          unit="分"
          foot={sum.expires_at ? `最近过期 ${dateOnly(sum.expires_at)}` : "没有会过期的批次"}
        />
        <StatCard
          label="今天消耗"
          icon={ChartLine}
          value={<AnimatedNumber value={daysQ.data?.used_today ?? 0} format={(n) => credit(n)} />}
          unit="分"
          foot={
            daysQ.data?.today_accounts
              ? `${daysQ.data.today_accounts} 个号在用`
              : "今天还没有账"
          }
        />
      </div>

      <Panel>
        <PanelHead
          icon={ChartLine}
          title={`最近 ${daysQ.data?.days ?? days} 天的消耗`}
          right={
            <div className="inline-flex items-center rounded-full bg-muted p-0.5" role="group" aria-label="看多少天">
              {[7, 30].map((n) => (
                <button
                  key={n}
                  type="button"
                  onClick={() => {
                    setDays(n);
                    setPickedDay(null);
                  }}
                  aria-pressed={days === n}
                  className={cn(
                    "rounded-full px-3 py-1 text-[12px] font-medium transition-colors",
                    days === n
                      ? "bg-card text-foreground shadow-[var(--shadow-card)]"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {n} 天
                </button>
              ))}
            </div>
          }
        />
        <div className="px-4 pb-4">
          {daysQ.isLoading ? (
            <div className="flex h-[260px] items-center justify-center">
              <Spinner className="h-5 w-5 text-muted-foreground" />
            </div>
          ) : daysQ.isError ? (
            <EmptyState>账本读不出来：{daysQ.error instanceof Error ? daysQ.error.message : "未知错误"}</EmptyState>
          ) : !hasUsage ? (
            <EmptyState icon={ChartLine}>还没有这一段的账。读过的账号每一天都会留下一行。</EmptyState>
          ) : (
            <>
              <UsageChart
                points={points}
                selectedDay={pickedDay}
                onPickDay={(d) => setPickedDay((cur) => (cur === d ? null : d))}
              />
              <Accordion type="single" collapsible className="mt-1 px-1">
                <AccordionItem value="table" className="border-b-0">
                  <AccordionTrigger className="py-2 text-[12px] text-muted-foreground hover:no-underline">
                    表格
                  </AccordionTrigger>
                  <AccordionContent>
                    <div className="overflow-x-auto">
                      <table className="w-full text-left text-[12px]">
                        <caption className="sr-only">每天用掉的积分</caption>
                        <thead>
                          <tr className="text-muted-foreground">
                            <th scope="col" className="px-2 py-1.5 font-medium">日子</th>
                            <th scope="col" className="px-2 py-1.5 text-right font-medium">消耗</th>
                            <th scope="col" className="px-2 py-1.5 text-right font-medium">用掉的号</th>
                          </tr>
                        </thead>
                        <tbody>
                          {rowsWithUsage.map((p) => (
                            <tr
                              key={p.day}
                              onClick={() => setPickedDay((cur) => (cur === p.day ? null : p.day))}
                              className={cn(
                                "row-press cursor-pointer border-t border-border/60 hover:bg-accent",
                                pickedDay === p.day && "bg-brand-tint/50",
                              )}
                            >
                              <td className="px-2 py-1.5">{p.day}</td>
                              <td className="num px-2 py-1.5 text-right">{credit(p.used)}</td>
                              <td className="num px-2 py-1.5 text-right">{p.accounts}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </AccordionContent>
                </AccordionItem>
              </Accordion>
            </>
          )}
        </div>
      </Panel>

      {pickedDay ? (
        <Panel>
          <PanelHead
            icon={Users}
            title={`${pickedDay} 是哪些号在用`}
            right={
              <button
                type="button"
                onClick={() => setPickedDay(null)}
                className="text-[12px] text-muted-foreground hover:text-foreground"
              >
                看全部
              </button>
            }
          />
          <div className="px-4 pb-3">
            {dayQ.isLoading ? (
              <div className="flex items-center gap-2 py-3 text-[12px] text-muted-foreground">
                <Spinner className="h-3.5 w-3.5" /> 正在读这一天…
              </div>
            ) : dayQ.isError ? (
              <p className="py-2 text-[12px] text-bad">
                读不出来：{dayQ.error instanceof Error ? dayQ.error.message : "未知错误"}
              </p>
            ) : !dayQ.data || dayQ.data.accounts.length === 0 ? (
              <p className="py-2 text-[12px] text-muted-foreground">这一天没有账号用到积分。</p>
            ) : (
              <ul className="divide-y divide-border/60">
                {dayQ.data.accounts.map((a) => (
                  <li key={a.id} className="flex items-center gap-3 py-2">
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="truncate text-[13px] font-medium">{a.name || a.id}</span>
                      <span className="truncate font-mono text-[11px] text-muted-foreground">{a.id}</span>
                    </span>
                    <Pill tone="muted">{credit(a.used)} 分</Pill>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </Panel>
      ) : null}

      <div className="flex flex-wrap gap-x-4 gap-y-1 text-[12px] text-muted-foreground">
        <span>
          {sum.readings
            ? `读数时间：${dateTime(sum.updated_at)}`
            : "还没有读过任何一个账号的积分。"}
        </span>
        {sum.accounts_unavailable > 0 ? (
          <span className="text-bad">有 {sum.accounts_unavailable} 个账号的积分读不到。</span>
        ) : null}
        {sum.accounts_unread > 0 ? <span>有 {sum.accounts_unread} 个账号的积分还没读过。</span> : null}
        {sum.accounts_expired > 0 ? (
          <span>有 {sum.accounts_expired} 个账号的积分已经过期，没有算进总数。</span>
        ) : null}
      </div>

      <div className="surface overflow-x-auto rounded-2xl">
        <table className="w-full text-left">
          <caption className="sr-only">每个账号的积分</caption>
          <thead>
            <tr className="text-[11px] uppercase tracking-[0.08em] text-muted-foreground">
              <th scope="col" className="px-4 py-3 font-semibold">账号</th>
              <th scope="col" className="px-4 py-3 text-right font-semibold">剩余</th>
              <th scope="col" className="px-4 py-3 font-semibold">还剩多少</th>
              <th scope="col" className="px-4 py-3 text-right font-semibold">总积分</th>
              <th scope="col" className="px-4 py-3 text-right font-semibold">消耗</th>
              <th scope="col" className="px-4 py-3 font-semibold">过期</th>
            </tr>
          </thead>
          <tbody>
            {sum.accounts.map((a) => (
              <AccountRow key={a.id} a={a} />
            ))}
            {sum.accounts.length === 0 ? (
              <tr>
                <td colSpan={6}>
                  <EmptyState>还没有账号可以算。</EmptyState>
                </td>
              </tr>
            ) : null}
          </tbody>
        </table>
      </div>
    </motion.div>
  );
}