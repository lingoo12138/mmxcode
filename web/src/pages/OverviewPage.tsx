import {
  AlertTriangle,
  ArrowUpRight,
  ChartLine,
  CheckCheck,
  CircleCheck,
  Coins,
  Globe,
  KeyRound,
  LogIn,
  Upload,
  Users,
} from "lucide-react";
import { motion } from "motion/react";
import { Link } from "react-router-dom";
import { Pill } from "@/components/common/Pill";
import { StatCard } from "@/components/common/StatCard";
import { Sparkline } from "@/components/common/Sparkline";
import { AnimatedNumber, EmptyState, PageHeader, Panel, PanelHead } from "@/components/common/Misc";
import { OverviewSkeleton } from "@/components/skeletons/PageSkeletons";
import { Button } from "@/components/ui/button";
import { useOverview, useUsageDays } from "@/lib/queries";
import { dateTime, monthDayTime, pct, shortDay, whole } from "@/lib/format";

export function OverviewPage() {
  const { data, isLoading, isError, error, refetch } = useOverview();
  const daysQ = useUsageDays(14);

  if (isLoading) return <OverviewSkeleton />;
  if (isError || !data) {
    return (
      <Panel className="p-6">
        <p className="text-sm text-bad">概览读不出来：{error instanceof Error ? error.message : "未知错误"}</p>
        <Button variant="outline" size="sm" className="mt-3" onClick={() => void refetch()}>
          再试一次
        </Button>
      </Panel>
    );
  }

  const totalPct = data.total > 0 ? (n: number) => `${((n / data.total) * 100).toFixed(0)}%` : () => "0%";
  const usedPct = data.granted > 0 ? (data.consumed / data.granted) * 100 : 0;
  const points = daysQ.data?.points ?? [];
  const spark = points.length > 1 ? points.map((p) => p.used) : [];
  const avg = spark.length ? spark.reduce((a, b) => a + b, 0) / spark.length : 0;

  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.2, ease: "easeOut" }}
      className="flex flex-col gap-4"
    >
      <PageHeader
        eyebrow="控制台"
        title="概览"
        lead="网关现在的样子：多少账号在站着，还剩多少积分，哪里出了事。"
        actions={
          <>
            <Button asChild variant="outline" size="sm">
              <Link to="/usage">
                <ChartLine className="h-3.5 w-3.5" />
                <span>看用量</span>
              </Link>
            </Button>
            <Button asChild size="sm">
              <Link to="/login">
                <LogIn className="h-3.5 w-3.5" />
                <span>登录新账号</span>
              </Link>
            </Button>
          </>
        }
      />

      {/* 主卡：剩下的积分是这一页的主角。 */}
      <section className="hero p-5 md:p-7">
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1.12fr)_minmax(0,1fr)] lg:items-center">
          <div className="min-w-0">
            <p className="eyebrow">
              <span className="pulse-dot text-[var(--brand-bright)]" aria-hidden="true">
                <span className="h-1.5 w-1.5 rounded-full bg-current" />
              </span>
              可用额度 · {data.readings ? `读于 ${monthDayTime(data.updated_at)}` : "还没读过账本"}
            </p>
            <div className="mt-3 flex flex-wrap items-end gap-x-3 gap-y-2">
              <span className="num text-[44px] font-semibold leading-[0.92] tracking-[-0.05em] md:text-[58px]">
                <AnimatedNumber value={data.remaining} format={whole} />
              </span>
              <span className="pb-1.5 text-[14px] font-medium text-muted-foreground">分可用</span>
              {data.granted > 0 ? (
                <span className="mb-2 rounded-full bg-card/70 px-2.5 py-1 text-[11px] font-medium text-muted-foreground shadow-[inset_0_0_0_1px_var(--border)]">
                  已用 {pct(usedPct)}
                </span>
              ) : null}
            </div>
            <dl className="mt-5 grid max-w-lg grid-cols-3 gap-3">
              {[
                { k: "总发放", v: whole(data.granted) },
                { k: "累计消耗", v: whole(data.consumed) },
                { k: "今天消耗", v: whole(data.used_today) },
              ].map((it) => (
                <div key={it.k} className="rounded-xl bg-card/50 px-3 py-2.5 shadow-[inset_0_0_0_1px_var(--border)]">
                  <dt className="text-[11px] font-medium text-muted-foreground">{it.k}</dt>
                  <dd className="num mt-0.5 text-[16px] font-semibold tracking-tight">{it.v}</dd>
                </div>
              ))}
            </dl>
          </div>

          <div className="rounded-2xl bg-card/50 p-4 shadow-[inset_0_0_0_1px_var(--border)] backdrop-blur-sm">
            <div className="flex items-center justify-between gap-3">
              <span className="text-[12px] font-semibold tracking-tight">近 14 天消耗</span>
              <span className="num text-[12px] text-muted-foreground">
                {spark.length ? `日均 ${whole(avg)} 分` : "还没有这一段的账"}
              </span>
            </div>
            {spark.length ? (
              <>
                <Sparkline values={spark} height={84} className="mt-3 h-[84px] w-full" />
                <div className="mt-1.5 flex justify-between text-[11px] text-muted-foreground">
                  <span>{shortDay(points[0].day)}</span>
                  <span>{shortDay(points[points.length - 1].day)}</span>
                </div>
              </>
            ) : (
              <p className="mt-6 pb-6 text-[12px] text-muted-foreground">
                {daysQ.isLoading ? "正在读…" : "账本里还没有这一段。"}
              </p>
            )}
          </div>
        </div>
      </section>

      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">
        <StatCard
          label="账号"
          icon={Users}
          value={<AnimatedNumber value={data.total} />}
          unit="个"
          foot={
            <span>
              正常 <span className="font-medium text-good">{data.active}</span>
            </span>
          }
          to="/accounts"
        />
        <StatCard
          label="今日签到"
          icon={CheckCheck}
          value={<AnimatedNumber value={data.checked_today} />}
          unit={`/ ${data.active}`}
          foot={
            data.waiting ? (
              <span>还有 {data.waiting} 个没签</span>
            ) : (
              <span className="text-good">能签的都签了</span>
            )
          }
          to="/accounts"
        />
        <StatCard
          label="出口"
          icon={Globe}
          value={<AnimatedNumber value={data.egress_ok} />}
          unit={`/ ${data.egress.length}`}
          foot={data.egress_untested ? `${data.egress_untested} 条没测过` : "都测过了"}
          to="/egress"
        />
        <StatCard
          label="聊天 key"
          icon={KeyRound}
          value={<AnimatedNumber value={data.keys_live} />}
          unit="把"
          foot={`已撤销 ${data.keys_revoked} 把`}
          to="/keys"
        />
        <StatCard
          label="需要处理"
          icon={AlertTriangle}
          value={<AnimatedNumber value={data.attention_count} />}
          unit="个"
          tone={data.attention_count ? "warn" : "plain"}
          foot={
            data.attention_count ? (
              <span className="text-warn">去账号页挑</span>
            ) : (
              <span className="text-good">没有坏的账号</span>
            )
          }
          to="/accounts"
        />
      </div>

      <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        <div className="flex flex-col gap-3">
          <Panel>
            <PanelHead
              icon={Users}
              title="账号健康"
              right={
                <Link to="/accounts" className="inline-flex items-center gap-1 hover:text-foreground">
                  全部账号 <ArrowUpRight className="h-3 w-3" aria-hidden="true" />
                </Link>
              }
            />
            <div className="px-5 pb-5">
              {data.total ? (
                <>
                  <div
                    className="flex h-2.5 w-full gap-0.5 overflow-hidden rounded-full"
                    role="img"
                    aria-label="账号状态分布"
                  >
                    <span
                      className="h-full rounded-full bg-good transition-[width] duration-500"
                      style={{ width: totalPct(data.active) }}
                    />
                    <span
                      className="h-full rounded-full bg-warn transition-[width] duration-500"
                      style={{ width: totalPct(data.signed_out) }}
                    />
                    <span
                      className="h-full rounded-full bg-bad transition-[width] duration-500"
                      style={{ width: totalPct(data.errored) }}
                    />
                  </div>
                  <div className="mt-4 grid grid-cols-3 gap-2">
                    {[
                      { label: "正常", value: data.active, tone: "bg-good", text: "text-good" },
                      { label: "已登出", value: data.signed_out, tone: "bg-warn", text: "text-warn" },
                      { label: "出错", value: data.errored, tone: "bg-bad", text: "text-bad" },
                    ].map((it) => (
                      <div key={it.label} className="rounded-xl bg-muted/50 px-3 py-2.5">
                        <div className="flex items-center gap-1.5 text-[11px] font-medium text-muted-foreground">
                          <span className={cnDot(it.tone)} aria-hidden="true" />
                          {it.label}
                        </div>
                        <div className="mt-1 flex items-baseline gap-1.5">
                          <span className={`num text-[20px] font-semibold leading-none tracking-tight ${it.text}`}>
                            {it.value}
                          </span>
                          <span className="num text-[11px] text-muted-foreground">{totalPct(it.value)}</span>
                        </div>
                      </div>
                    ))}
                  </div>
                </>
              ) : (
                <EmptyState icon={Users}>
                  还没有账号。{" "}
                  <Link to="/login" className="text-primary hover:underline">
                    去登录
                  </Link>
                  。
                </EmptyState>
              )}
            </div>
          </Panel>

          <Panel>
            <PanelHead
              icon={Globe}
              title="出口健康"
              right={
                <Link to="/egress" className="inline-flex items-center gap-1 hover:text-foreground">
                  去出口页 <ArrowUpRight className="h-3 w-3" aria-hidden="true" />
                </Link>
              }
            />
            {data.egress.length ? (
              <ul className="divide-y divide-border/60 pb-2">
                {data.egress.map((o) => (
                  <li key={o.name + o.url} className="flex items-center gap-3 px-5 py-3">
                    <Pill tone={o.ok ? "good" : o.checked ? "bad" : "muted"}>
                      {o.ok ? "可用" : o.checked ? "不可用" : "未检查"}
                    </Pill>
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="truncate text-[13px] font-medium">{o.name}</span>
                      <span className="truncate font-mono text-[11px] text-muted-foreground">{o.url}</span>
                    </span>
                  </li>
                ))}
              </ul>
            ) : (
              <EmptyState icon={Globe}>还没有在走的地址。</EmptyState>
            )}
          </Panel>
        </div>

        <div className="flex flex-col gap-3">
          <Panel>
            <PanelHead
              icon={AlertTriangle}
              title="需要处理"
              right={data.attention_count ? `${data.attention_count} 个` : undefined}
            />
            {data.attention.length ? (
              <ul className="divide-y divide-border/60 pb-2">
                {data.attention.map((a) => (
                  <li key={a.id}>
                    <Link
                      to={a.needs_login ? "/relogin" : `/accounts#acc-${a.id}`}
                      className="row-press flex items-center gap-3 px-5 py-3 transition-colors hover:bg-accent/70"
                    >
                      <Pill tone={a.status === "signed_out" ? "warn" : "bad"}>{a.state}</Pill>
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span className="truncate text-[13px] font-medium">{a.name || a.email || a.id}</span>
                        <span className="truncate text-[12px] text-muted-foreground">
                          {a.error || (a.needs_login ? "这个号得登回去" : "这个号掉线了，得重新登一次")}
                        </span>
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            ) : (
              <EmptyState icon={CircleCheck}>没有要处理的账号。</EmptyState>
            )}
            {data.attention_count > data.attention.length ? (
              <p className="px-5 pb-4 text-[12px] text-muted-foreground">
                还有 {data.attention_count - data.attention.length} 个没列出来。
                <Link to="/accounts" className="ml-1 text-primary hover:underline">
                  去账号页看
                </Link>
              </p>
            ) : null}
          </Panel>

          <Panel>
            <PanelHead
              icon={Upload}
              title="最近的导入"
              right={
                <Link to="/import" className="inline-flex items-center gap-1 hover:text-foreground">
                  去导入页 <ArrowUpRight className="h-3 w-3" aria-hidden="true" />
                </Link>
              }
            />
            {data.runs.length ? (
              <ul className="divide-y divide-border/60 pb-2">
                {data.runs.map((r) => (
                  <li key={r.id} className="flex items-center gap-3 px-5 py-3">
                    <Pill tone={r.failed ? "bad" : "good"}>{r.failed ? `失败 ${r.failed}` : `成功 ${r.ok}`}</Pill>
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="truncate text-[13px] font-medium">{r.source}</span>
                      <span className="text-[12px] text-muted-foreground">{dateTime(r.started_at)}</span>
                    </span>
                  </li>
                ))}
              </ul>
            ) : (
              <EmptyState icon={Upload}>还没有导入过账号。</EmptyState>
            )}
          </Panel>

          <div className="flex items-center gap-2 px-1 text-[11px] text-muted-foreground">
            <Coins className="h-3.5 w-3.5" aria-hidden="true" />
            积分读数每 30 秒刷新一次；点「看用量」看每一天的账。
          </div>
        </div>
      </div>
    </motion.div>
  );
}

/** 小圆点：图例里用。 */
function cnDot(tone: string): string {
  return `inline-block h-1.5 w-1.5 rounded-full ${tone}`;
}
