import { animate, motion, useMotionValue, useTransform } from "motion/react";
import { useEffect, type ReactNode } from "react";
import { Loader2, type LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";

/** 数从旧的值滚到新的值。 */
export function AnimatedNumber({
  value,
  format,
}: {
  value: number;
  format?: (n: number) => string;
}) {
  const mv = useMotionValue(value);
  const text = useTransform(mv, (v) => (format ? format(v) : Math.round(v).toLocaleString("zh-CN")));
  useEffect(() => {
    const reduced =
      typeof window !== "undefined" &&
      typeof window.matchMedia === "function" &&
      window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduced) {
      mv.set(value);
      return;
    }
    const controls = animate(mv, value, { duration: 0.55, ease: "easeOut" });
    return () => controls.stop();
  }, [value, mv]);
  return <motion.span className="num">{text}</motion.span>;
}

/** 按钮里转的那个圈。 */
export function Spinner({ className }: { className?: string }) {
  return <Loader2 className={cn("h-4 w-4 animate-spin", className)} aria-hidden="true" />;
}

/** 一页的头：一句说明 + 右边那几个动作。 */
export function PageHeader({
  lead,
  actions,
}: {
  lead?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-3 pb-1">
      <div className="min-w-0 max-w-2xl text-[13px] leading-5 text-muted-foreground">{lead}</div>
      {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
    </div>
  );
}

/** 一块内容：实体底色 + 一层影子。 */
export function Panel({
  className,
  children,
  as: As = "section",
}: {
  className?: string;
  children: ReactNode;
  as?: "section" | "div";
}) {
  return <As className={cn("surface rounded-xl", className)}>{children}</As>;
}

export function PanelHead({
  icon: Icon,
  title,
  right,
}: {
  icon?: LucideIcon;
  title: ReactNode;
  right?: ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-3 px-4 pb-2 pt-3.5">
      <h2 className="flex items-center gap-1.5 text-[13px] font-semibold tracking-tight">
        {Icon ? <Icon className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" /> : null}
        {title}
      </h2>
      {right ? <div className="flex items-center gap-2 text-[12px] text-muted-foreground">{right}</div> : null}
    </div>
  );
}

/** 没东西的时候：一个图标，一句话，一个去处。 */
export function EmptyState({
  icon: Icon,
  children,
  className,
}: {
  icon?: LucideIcon;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex flex-col items-center justify-center gap-2 px-4 py-10 text-center text-[13px] text-muted-foreground",
        className,
      )}
    >
      {Icon ? <Icon className="h-6 w-6 opacity-50" aria-hidden="true" /> : null}
      <div>{children}</div>
    </div>
  );
}

/** 表格里能点的那么一小下：图标按钮。 */
export function IconAction({
  label,
  onClick,
  children,
  className,
  disabled,
}: {
  label: string;
  onClick?: () => void;
  children: ReactNode;
  className?: string;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={onClick}
      disabled={disabled}
      className={cn(
        "inline-flex h-7 w-7 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-40",
        className,
      )}
    >
      {children}
    </button>
  );
}
