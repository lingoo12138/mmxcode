import { PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { NavLink } from "react-router-dom";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useOverview } from "@/lib/queries";
import { cn } from "@/lib/utils";
import { NAV_GROUPS } from "@/components/layout/nav";

/** 侧栏里的那几项。桌面和窄屏的抽屉共用这一份。 */
export function SidebarNav({ collapsed = false, onNavigate }: { collapsed?: boolean; onNavigate?: () => void }) {
  const { data } = useOverview();

  return (
    <nav className="flex flex-1 flex-col gap-5 overflow-y-auto px-3 py-2" aria-label="主导航">
      {NAV_GROUPS.map((group) => (
        <div key={group.title} className="flex flex-col gap-0.5">
          {!collapsed ? (
            <p className="px-3 pb-1.5 text-[10px] font-semibold uppercase tracking-[0.18em] text-rail-text/60">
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
                    "group relative flex h-9 items-center gap-2.5 rounded-xl px-3 text-[13px] font-medium outline-none transition-colors focus-visible:ring-1 focus-visible:ring-rail-text-hi",
                    collapsed && "justify-center px-0",
                    isActive
                      ? "bg-rail-current text-rail-text-hi shadow-[inset_0_0_0_1px_rgba(255,255,255,0.06)]"
                      : "text-rail-text hover:bg-rail-hover hover:text-rail-text-hi",
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    {isActive ? (
                      <span
                        className="absolute left-0 top-1/2 h-4 w-[3px] -translate-y-1/2 rounded-full bg-[var(--brand-bright)]"
                        aria-hidden="true"
                      />
                    ) : null}
                    <Icon
                      className={cn(
                        "h-4 w-4 shrink-0 transition-colors",
                        isActive ? "text-[var(--brand-bright)]" : "opacity-80 group-hover:opacity-100",
                      )}
                      aria-hidden="true"
                    />
                    {!collapsed ? <span className="flex-1 truncate">{item.label}</span> : null}
                    {!collapsed && item.to === "/accounts" && data ? (
                      <span className="num rounded-full bg-white/[0.07] px-1.5 py-px text-[10px] tabular-nums text-rail-text/90">
                        {data.total}
                      </span>
                    ) : null}
                  </>
                )}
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
  const { data } = useOverview();
  return (
    <aside
      className={cn(
        "rail fixed inset-y-0 left-0 z-40 hidden flex-col md:flex",
        "transition-[width] duration-200 ease-out",
        collapsed ? "w-14" : "w-56",
      )}
    >
      <NavLink
        to="/"
        className={cn(
          "flex h-16 items-center gap-3 px-4 outline-none",
          collapsed && "justify-center px-0",
        )}
        title="mmxcode"
      >
        <span className="grid h-9 w-9 shrink-0 place-items-center rounded-xl bg-[linear-gradient(135deg,var(--brand),var(--brand-2))] text-[13px] font-bold text-white shadow-[0_6px_18px_-6px_var(--brand-glow-strong),inset_0_1px_0_rgba(255,255,255,0.25)]">
          mx
        </span>
        {!collapsed ? (
          <span className="flex min-w-0 flex-col leading-tight">
            <span className="text-[15px] font-semibold tracking-tight text-rail-text-hi">mmxcode</span>
            <span className="text-[10px] font-medium uppercase tracking-[0.18em] text-rail-text/70">控制台</span>
          </span>
        ) : null}
      </NavLink>

      <SidebarNav collapsed={collapsed} />

      <div className="border-t border-rail-line p-3">
        {!collapsed ? (
          <div className="rounded-xl bg-white/[0.045] px-3 py-2.5 shadow-[inset_0_0_0_1px_rgba(255,255,255,0.05)]">
            <div className="flex items-center justify-between gap-2">
              <span className="flex items-center gap-2 text-[12px] font-medium text-rail-text-hi">
                <span className="pulse-dot text-[var(--good)]" aria-hidden="true">
                  <span className="h-1.5 w-1.5 rounded-full bg-current" />
                </span>
                网关在跑
              </span>
              <button
                type="button"
                onClick={onToggle}
                aria-expanded={!collapsed}
                aria-label="收起侧栏"
                title="收起侧栏"
                className="inline-flex h-6 w-6 items-center justify-center rounded-md text-rail-text hover:bg-rail-hover hover:text-rail-text-hi"
              >
                <PanelLeftClose className="h-3.5 w-3.5" />
              </button>
            </div>
            <p className="mt-1 pl-3.5 text-[11px] text-rail-text/70">
              {data ? `${data.active} 个号在线 · ${data.total} 个号在册` : "网关在跑"}
            </p>
          </div>
        ) : (
          <button
            type="button"
            onClick={onToggle}
            aria-expanded={!collapsed}
            aria-label="摊开侧栏"
            title="摊开侧栏"
            className="mx-auto flex h-9 w-9 items-center justify-center rounded-xl text-rail-text hover:bg-rail-hover hover:text-rail-text-hi"
          >
            <PanelLeftOpen className="h-4 w-4" />
          </button>
        )}
      </div>
    </aside>
  );
}
