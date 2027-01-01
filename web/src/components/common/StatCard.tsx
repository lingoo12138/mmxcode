import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { cn } from "@/lib/utils";
import { Skeleton } from "@/components/ui/skeleton";

export type StatCardProps = {
  label: string;
  icon: LucideIcon;
  value: ReactNode;
  unit?: string;
  foot?: ReactNode;
  /** 有东西要人管的时候：边上亮一点。 */
  tone?: "plain" | "warn";
  to?: string;
  loading?: boolean;
};

/** 一张数卡：一个数，一个单位，底下一句解释。整张卡能点的时候像一块砖。 */
export function StatCard({ label, icon: Icon, value, unit, foot, tone = "plain", to, loading }: StatCardProps) {
  const body = (
    <>
      {tone === "warn" ? (
        <span
          className="pointer-events-none absolute -right-10 -top-12 h-32 w-32 rounded-full bg-warn opacity-15 blur-2xl"
          aria-hidden="true"
        />
      ) : null}
      <span className="flex items-start justify-between gap-3">
        <span className="flex min-w-0 flex-col">
          <span className="text-[11px] font-semibold uppercase tracking-[0.14em] text-muted-foreground">{label}</span>
          {loading ? (
            <Skeleton className="mt-2 h-8 w-24 rounded-lg" />
          ) : (
            <span className="mt-2 flex items-baseline gap-1.5">
              <span className="num text-[28px] font-semibold leading-none tracking-[-0.04em]">{value}</span>
              {unit ? <span className="text-[12px] font-medium text-muted-foreground">{unit}</span> : null}
            </span>
          )}
        </span>
        <span className={cn("tile h-10 w-10 shrink-0 rounded-xl", tone === "warn" && "!bg-warn-soft !text-warn")}>
          <Icon className="h-[18px] w-[18px]" aria-hidden="true" />
        </span>
      </span>
      {foot ? (
        <span className="mt-1 block border-t border-border/60 pt-2.5 text-[12px] leading-4 text-muted-foreground">
          {foot}
        </span>
      ) : null}
    </>
  );

  const cls = cn(
    "surface lift group relative flex flex-col overflow-hidden rounded-2xl p-4",
    tone === "warn" && "ring-1 ring-warn/25",
  );
  if (to) {
    return (
      <Link to={to} className={cn(cls, "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring")}>
        {body}
      </Link>
    );
  }
  return <div className={cls}>{body}</div>;
}
