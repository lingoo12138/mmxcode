import { PanelLeftClose, PanelLeftOpen, Plug } from "lucide-react";
import { NavLink } from "react-router-dom";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useOverview } from "@/lib/queries";
import { cn } from "@/lib/utils";
import { NAV_GROUPS } from "@/components/layout/nav";

/** 侧栏里的那几项。桌面和窄屏的抽屉共用这一份。 */
export function SidebarNav({ collapsed = false, onNavigate }: { collapsed?: boolean; onNavigate?: () => void }) {
  const { data } = useOverview();

  return (
    <nav className="flex flex-1 flex-col gap-4 overflow-y-auto px-2 py-1" aria-label="主导航">
      {NAV_GROUPS.map((group) => (
        <div key={group.title} className="flex flex-col gap-0.5">
          {!collapsed ? (
            <p className="px-2 pb-1 pt-2 text-[11px] font-medium uppercase tracking-wider text-rail-text/70">
              {group.title}
            </p>
          ) : (
            <div className="my-2 h-px bg-rail-line" aria-hidden="true" />
          )}
          {group.items.map((item) => {
            const Icon = item.icon;
            const link = (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                onClick={onNavigate}
                className={({ isActive }) =>
                  cn(
                    "group flex h-[34px] items-center gap-2.5 rounded-md px-2.5 text-[13px] font-medium outline-none transition-colors focus-visible:ring-1 focus-visible:ring-rail-text-hi",
                    collapsed && "justify-center px-0",
                    isActive
                      ? "bg-rail-current text-rail-text-hi"
                      : "text-rail-text hover:bg-rail-hover hover:text-rail-text-hi",
                  )
                }
              >
                <Icon className="h-4 w-4 shrink-0" aria-hidden="true" />
                {!collapsed ? <span className="flex-1 truncate">{item.label}</span> : null}
                {!collapsed && item.to === "/accounts" && data ? (
                  <span className="num text-[11px] tabular-nums text-rail-text/80">{data.total}</span>
                ) : null}
              </NavLink>
            );
            if (!collapsed) return link;
            return (
              <Tooltip key={item.to}>
                <TooltipTrigger asChild>{link}</TooltipTrigger>
                <TooltipContent side="right">{item.label}</TooltipContent>
              </Tooltip>
            );
          })}
        </div>
      ))}
    </nav>
  );
}

/** 桌面上的那条深色玻璃轨。 */
export function Sidebar({
  collapsed,
  onToggle,
}: {
  collapsed: boolean;
  onToggle: () => void;
}) {
  return (
    <aside
      className={cn(
        "rail fixed inset-y-0 left-0 z-40 hidden flex-col md:flex",
        "transition-[width] duration-200 ease-out",
        collapsed ? "w-14" : "w-52",
      )}
    >
      <NavLink
        to="/"
        className={cn(
          "flex h-14 items-center gap-2 px-3 outline-none",
          collapsed && "justify-center px-0",
        )}
        title="mmxcode"
      >
        <span className="grid h-7 w-7 shrink-0 place-items-center rounded-lg bg-primary text-[12px] font-bold text-primary-foreground shadow-sm">
          mx
        </span>
        {!collapsed ? (
          <span className="text-[14px] font-semibold tracking-tight text-rail-text-hi">mmxcode</span>
        ) : null}
      </NavLink>
      <SidebarNav collapsed={collapsed} />
      <div className="flex items-center justify-between gap-2 border-t border-rail-line px-3 py-3">
        {!collapsed ? (
          <span className="flex items-center gap-1.5 text-[12px] text-rail-text">
            <Plug className="h-3.5 w-3.5" aria-hidden="true" />
            <span>网关在跑</span>
            <span className="ml-0.5 h-1.5 w-1.5 rounded-full bg-good" aria-hidden="true" />
          </span>
        ) : null}
        <button
          type="button"
          onClick={onToggle}
          aria-expanded={!collapsed}
          aria-label={collapsed ? "摊开侧栏" : "收起侧栏"}
          title={collapsed ? "摊开侧栏" : "收起侧栏"}
          className={cn(
            "inline-flex h-7 w-7 items-center justify-center rounded-md text-rail-text hover:bg-rail-hover hover:text-rail-text-hi",
            collapsed && "mx-auto",
          )}
        >
          {collapsed ? <PanelLeftOpen className="h-4 w-4" /> : <PanelLeftClose className="h-4 w-4" />}
        </button>
      </div>
    </aside>
  );
}
