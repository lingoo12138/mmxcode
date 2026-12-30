import {
  AlertTriangle,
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
import { AnimatedNumber, EmptyState, PageHeader, Panel, PanelHead } from "@/components/common/Misc";
import { OverviewSkeleton } from "@/components/skeletons/PageSkeletons";
import { Button } from "@/components/ui/button";
import { useOverview } from "@/lib/queries";
import { dateTime, monthDayTime, whole } from "@/lib/format";

export function OverviewPage() {
  const { data, isLoading, isError, error, refetch } = useOverview();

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

  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.18, ease: "easeOut" }}
      className="flex flex-col gap-3"
    >
      <PageHeader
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

      <div className="grid grid-cols-2 gap-2 lg:grid-cols-4 xl:grid-cols-7">
        <StatCard
          label="账号"
          icon={Users}
          value={<AnimatedNumber value={data.total} />}
          unit="个"
          foot={<span className="text-good">正常 {data.active}</span>}
          to="/accounts"
        />
        <StatCard
          label="剩余积分"
          icon={Coins}
          value={<AnimatedNumber value={data.remaining} format={whole} />}
          unit="分"
          foot={
            <>
              一共发了 {whole(data.granted)}
              <span className="mx-1.5 opacity-50">·</span>
              {data.readings ? `读数于 ${monthDayTime(data.updated_at)}` : "还没读过账本"}
            </>
          }
          to="/usage"
        />
        <StatCard
          label="今天消耗"
          icon={ChartLine}
          value={<AnimatedNumber value={data.used_today} format={whole} />}
          unit="分"
          foot={data.today_accounts ? `${data.today_accounts} 个号在用` : "今天还没有账"}
          to="/usage"
        />
        <StatCard
          label="今日签到"
          icon={CheckCheck}
          value={<AnimatedNumber value={data.checked_today} />}
          unit={`/ ${data.active}`}
          foot={data.waiting ? `还有 ${data.waiting} 个没签` : <span className="text-good">能签的都签了</span>}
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

      <div className="grid grid-cols-1 gap-2 lg:grid-cols-2">
        <div className="flex flex-col gap-2">
          <Panel>
            <PanelHead
              icon={Users}
              title="账号健康"
              right={
                <Link to="/accounts" className="hover:text-foreground">
                  全部账号
                </Link>
              }
            />
            <div className="px-4 pb-4">
              {data.total ? (
                <>
                  <div className="flex h-2 w-full overflow-hidden rounded-full bg-muted" role="img" aria-label="账号状态分布">
                    <span className="h-full bg-good transition-[width] duration-500" style={{ width: totalPct(data.active) }} />
                    <span className="h-full bg-warn transition-[width] duration-500" style={{ width: totalPct(data.signed_out) }} />
                    <span className="h-full bg-bad transition-[width] duration-500" style={{ width: totalPct(data.errored) }} />
                  </div>
                  <div className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1 text-[12px] text-muted-foreground">
                    <span>
                      <span className="mr-1.5 inline-block h-2 w-2 rounded-full bg-good" />
                      正常 {data.active}（{totalPct(data.active)}）
                    </span>
                    <span>
                      <span className="mr-1.5 inline-block h-2 w-2 rounded-full bg-warn" />
                      已登出 {data.signed_out}（{totalPct(data.signed_out)}）
                    </span>
                    <span>
                      <span className="mr-1.5 inline-block h-2 w-2 rounded-full bg-bad" />
                      出错 {data.errored}（{totalPct(data.errored)}）
                    </span>
                  </div>
                </>
              ) : (
                <EmptyState icon={Users}>
                  还没有账号。<Link to="/login" className="text-primary hover:underline">去登录</Link>。
                </EmptyState>
              )}
            </div>
          </Panel>

          <Panel>
            <PanelHead
              icon={Globe}
              title="出口健康"
              right={
                <Link to="/egress" className="hover:text-foreground">
                  去出口页
                </Link>
              }
            />
            {data.egress.length ? (
              <ul className="divide-y divide-border/60 pb-1">
                {data.egress.map((o) => (
                  <li key={o.name + o.url} className="flex items-center gap-3 px-4 py-2.5">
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

        <div className="flex flex-col gap-2">
          <Panel>
            <PanelHead
              icon={AlertTriangle}
              title="需要处理"
              right={data.attention_count ? `${data.attention_count} 个` : undefined}
            />
            {data.attention.length ? (
              <ul className="divide-y divide-border/60 pb-1">
                {data.attention.map((a) => (
                  <li key={a.id}>
                    <Link
                      to={a.needs_login ? "/relogin" : `/accounts#acc-${a.id}`}
                      className="row-press flex items-center gap-3 px-4 py-2.5 hover:bg-accent"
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
              <p className="px-4 pb-3 text-[12px] text-muted-foreground">
                还有 {data.attention_count - data.attention.length} 个没列出来。
                <Link to="/accounts" className="ml-1 text-primary hover:underline">去账号页看</Link>
              </p>
            ) : null}
          </Panel>

          <Panel>
            <PanelHead
              icon={Upload}
              title="最近的导入"
              right={
                <Link to="/import" className="hover:text-foreground">
                  去导入页
                </Link>
              }
            />
            {data.runs.length ? (
              <ul className="divide-y divide-border/60 pb-1">
                {data.runs.map((r) => (
                  <li key={r.id} className="flex items-center gap-3 px-4 py-2.5">
                    <Pill tone={r.failed ? "bad" : "good"}>
                      {r.failed ? `失败 ${r.failed}` : `成功 ${r.ok}`}
                    </Pill>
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
        </div>
      </div>
    </motion.div>
  );
}
