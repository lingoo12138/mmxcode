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
      <span className="flex items-center gap-1.5 text-[12px] font-medium text-muted-foreground">
        <Icon className="h-3.5 w-3.5" aria-hidden="true" />
        <span>{label}</span>
      </span>
      {loading ? (
        <Skeleton className="my-1 h-7 w-24 rounded-md" />
      ) : (
        <span className="flex items-baseline gap-1 text-[22px] font-semibold leading-8 tracking-tight">
          <span className="num">{value}</span>
          {unit ? <span className="text-[12px] font-normal text-muted-foreground">{unit}</span> : null}
        </span>
      )}
      {foot ? <span className="block text-[12px] leading-4 text-muted-foreground">{foot}</span> : null}
    </>
  );

  const cls = cn(
    "surface lift group flex flex-col gap-1 rounded-xl p-3.5",
    tone === "warn" && "ring-1 ring-warn/30",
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
